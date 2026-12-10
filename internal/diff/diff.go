package diff

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cachelab/cachelab/internal/jsonx"
	"github.com/cachelab/cachelab/internal/tokens"
)

type Mode string

const (
	ModeStructural Mode = "structural"
	ModeRaw        Mode = "raw"
)

type SegmentOrder string

const (
	OrderSystemFirst   SegmentOrder = "system-first"
	OrderContentsFirst SegmentOrder = "contents-first"
	OrderToolsLast     SegmentOrder = "tools-last"
)

type Kind string

const (
	KindNone                  Kind = ""
	KindVolatileLiteral       Kind = "volatile_literal_in_prefix"
	KindKeyReorder            Kind = "key_reorder"
	KindArrayReorder          Kind = "array_reorder"
	KindWhitespaceOnly        Kind = "whitespace_only"
	KindMidConversationSystem Kind = "mid_conversation_system"
	KindToolsAfterContents    Kind = "tools_after_contents"
	KindBelowMinTokens        Kind = "below_min_tokens"
	KindValueChanged          Kind = "value_changed"
	KindTypeChanged           Kind = "type_changed"
	KindAppendOnly            Kind = "append_only"
	KindInsufficientData      Kind = "insufficient_data"
	KindLayoutMismatch        Kind = "layout_mismatch"
)

type Snippet struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

type Segment struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	End    int    `json:"end"`
	Tokens int    `json:"tokens"`
	Stable bool   `json:"stable"`
	Text   string `json:"text,omitempty"`
}

type Result struct {
	Diverged           bool      `json:"diverged"`
	Path               string    `json:"path"`
	Offset             int       `json:"offset"`
	Kind               Kind      `json:"kind"`
	StablePrefixTokens int       `json:"stablePrefixTokens"`
	VolatileFromToken  int       `json:"volatileFromToken"`
	Snippet            Snippet   `json:"snippet"`
	Explanation        string    `json:"explanation"`
	Segments           []Segment `json:"segments"`
	PhysicalOrder      []string  `json:"physicalOrder"`
	ExpectedOrder      []string  `json:"expectedOrder"`
	AppendOnly         bool      `json:"appendOnly"`
	TotalTokens        int       `json:"totalTokens"`
	NonASCII           bool      `json:"nonAscii"`
	RawEqual           bool      `json:"rawEqual"`
	SecondaryKinds     []Kind    `json:"secondaryKinds,omitempty"`
	Basis              string    `json:"basis,omitempty"`
	OffsetA            int       `json:"offsetA"`
	OffsetB            int       `json:"offsetB"`
	OffsetChars        int       `json:"offsetChars"`
	LiteralBefore      string    `json:"-"`
	LiteralAfter       string    `json:"-"`
}

type Request struct {
	Src  []byte
	Root *jsonx.Node
}

func ParseRequest(src []byte) (Request, error) {
	src = trimBOM(src)
	n, err := jsonx.Parse(src)
	if err != nil {
		return Request{}, err
	}
	return Request{Src: src, Root: n}, nil
}

func Compare(a, b Request, mode Mode, order SegmentOrder) Result {
	if mode == ModeRaw {
		return compareRaw(a, b, order)
	}
	return compareStructural(a, b, order)
}

func compareRaw(a, b Request, order SegmentOrder) Result {
	r := compareStructural(a, b, order)
	lim := len(a.Src)
	if len(b.Src) < lim {
		lim = len(b.Src)
	}
	off := 0
	for off < lim && a.Src[off] == b.Src[off] {
		off++
	}
	rawEqual := off == len(a.Src) && off == len(b.Src)
	r.RawEqual = rawEqual
	if rawEqual {
		r.Basis = "bytes"
		return r
	}
	if !r.Diverged {
		r.Diverged = true
		r.Kind = KindWhitespaceOnly
		r.Path = bytePath(a, off)
		r.Explanation = "Деревья совпадают, сырые байты нет: расхождение в пробелах, переводах строк или порядке сериализации, который structural игнорирует. Для кэша Gemini это промах: совпадение строго побайтовое."
		r.Snippet = clipPair(a.Src, b.Src, off)
	}
	r.Offset = off
	r.OffsetA = runeIndex(a.Src, off)
	r.OffsetB = runeIndex(b.Src, off)
	r.OffsetChars = r.OffsetB
	r.Snippet = clipPair(a.Src, b.Src, off)
	r.LiteralBefore = r.Snippet.Before
	r.LiteralAfter = r.Snippet.After
	r.Segments = buildSegments(b, order, r)
	finalizeTokens(&r, b, ModeRaw)
	return r
}

func compareStructural(a, b Request, order SegmentOrder) Result {
	r := Result{
		PhysicalOrder: a.Root.Keys(),
		ExpectedOrder: expectedTopLevel(order),
	}

	mm := walk(a.Root, b.Root, "", a.Src, b.Src)
	appendOnly := mm == nil && !a.Root.Equal(b.Root)
	if mm == nil && a.Root.Equal(b.Root) {
		r.Diverged = false
		r.AppendOnly = false
		r.Kind = KindNone
		r.Explanation = "Запросы совпадают структурно: префикс цел."
	} else if mm == nil && contentsIsAppend(a.Root, b.Root) {
		r.Diverged = false
		r.AppendOnly = true
		r.Kind = KindAppendOnly
		r.Explanation = "Хвост вырос, префикс не тронут: это базовый сценарий кэша (append-only)."
		appendOnly = true
	} else if mm != nil {
		r.Diverged = true
		r.Path = mm.Path
		r.Offset = mm.Offset
		r.OffsetA = mm.OffsetA
		r.OffsetB = mm.OffsetB
		r.OffsetChars = mm.OffsetChars
		r.Kind = mm.Kind
		r.Snippet = mm.Snippet
		r.LiteralBefore = mm.LiteralBefore
		r.LiteralAfter = mm.LiteralAfter
		r.Explanation = mm.Explain
	} else {
		r.Diverged = true
		r.Kind = KindValueChanged
		r.Explanation = "Запросы различаются, но точка расхождения не сведена к одному узлу."
	}

	r.Kind = classify(a, b, r, order)
	r.SecondaryKinds = collectSecondary(a, b, r, order)
	if r.Kind != KindNone && r.Kind != KindValueChanged && r.Kind != KindTypeChanged {
		r.Explanation = explain(r.Kind, r.Path)
	} else if r.Explanation == "" {
		r.Explanation = explain(r.Kind, r.Path)
	}

	r.Segments = buildSegments(b, order, r)
	finalizeTokens(&r, b, ModeStructural)
	r.AppendOnly = r.AppendOnly || appendOnly && !r.Diverged
	if r.Diverged {
		if r.OffsetB == 0 {
			r.OffsetB = runeIndex(b.Src, r.Offset)
			r.OffsetChars = r.OffsetB
		}
		if r.LiteralBefore == "" {
			r.LiteralBefore = r.Snippet.Before
			r.LiteralAfter = r.Snippet.After
		}
	}
	return r
}

func finalizeTokens(r *Result, req Request, mode Mode) {
	nonASCII := false
	sum, stable := 0, 0
	for i, s := range r.Segments {
		sum += s.Tokens
		if s.Stable {
			stable += s.Tokens
		}
		if tokens.EstimateString(s.Text).NonASCII {
			nonASCII = true
		}
		r.Segments[i].Text = ""
	}
	if mode == ModeRaw {
		r.Basis = "bytes"
	} else {
		r.Basis = "segments"
	}
	if !r.Diverged {
		stable = sum
		for i := range r.Segments {
			r.Segments[i].Stable = true
		}
	}
	r.TotalTokens = sum
	r.StablePrefixTokens = stable
	if r.Diverged {
		r.VolatileFromToken = stable + 1
	}
	r.NonASCII = nonASCII
}

type mismatch struct {
	Path          string
	Offset        int
	OffsetA       int
	OffsetB       int
	OffsetChars   int
	Kind          Kind
	Snippet       Snippet
	LiteralBefore string
	LiteralAfter  string
	Explain       string
}

func walk(a, b *jsonx.Node, path string, srcA, srcB []byte) *mismatch {
	if a == nil && b == nil {
		return nil
	}
	if a == nil || b == nil {
		off := 0
		if b != nil {
			off = b.Offset
		} else if a != nil {
			off = a.Offset
		}
		return &mismatch{Path: path, Offset: off, Kind: KindValueChanged, Explain: "Узел появился или исчез в префиксе."}
	}
	if a.Kind != b.Kind {
		return &mismatch{
			Path:   path,
			Offset: b.Offset,
			Kind:   KindTypeChanged,
			Snippet: Snippet{
				Before: kindName(a),
				After:  kindName(b),
			},
			Explain: "Тип значения изменился: префикс сломан.",
		}
	}
	switch a.Kind {
	case jsonx.KindObject:
		return walkObject(a, b, path, srcA, srcB)
	case jsonx.KindArray:
		return walkArray(a, b, path, srcA, srcB)
	case jsonx.KindString:
		if a.Str == b.Str {
			return nil
		}
		k := KindValueChanged
		if isVolatilePair(a.Str, b.Str) {
			k = KindVolatileLiteral
		}
		offA, offB := firstDiffOffsets(srcA, srcB, a, b)
		at := firstRuneDiff(a.Str, b.Str)
		snip := clipAroundDiff(a.Str, b.Str, at, 60)
		return &mismatch{
			Path:          path,
			Offset:        offB,
			OffsetA:       runeIndex(srcA, offA),
			OffsetB:       runeIndex(srcB, offB),
			OffsetChars:   runeIndex(srcB, offB),
			Kind:          k,
			Snippet:       snip,
			LiteralBefore: snip.Before,
			LiteralAfter:  snip.After,
			Explain:       explain(k, path),
		}
	case jsonx.KindNumber:
		if a.Num == b.Num {
			return nil
		}
		return &mismatch{Path: path, Offset: b.Offset, Kind: KindValueChanged, Snippet: Snippet{Before: string(a.Num), After: string(b.Num)}}
	case jsonx.KindBool:
		if a.Bool == b.Bool {
			return nil
		}
		return &mismatch{Path: path, Offset: b.Offset, Kind: KindValueChanged}
	}
	return nil
}

func walkObject(a, b *jsonx.Node, path string, srcA, srcB []byte) *mismatch {
	if sameKeySet(a, b) && !sameKeyOrder(a, b) {
		off := b.Fields[0].KeyOffset
		for i := 0; i < len(a.Fields) && i < len(b.Fields); i++ {
			if a.Fields[i].Key != b.Fields[i].Key {
				off = b.Fields[i].KeyOffset
				break
			}
		}
		return &mismatch{
			Path:    path,
			Offset:  off,
			Kind:    KindKeyReorder,
			Snippet: Snippet{Before: strings.Join(a.Keys(), ", "), After: strings.Join(b.Keys(), ", ")},
			Explain: explain(KindKeyReorder, path),
		}
	}
	if mm := keySetInsertOrDelete(a, b, path); mm != nil {
		return mm
	}
	n := len(a.Fields)
	if len(b.Fields) < n {
		n = len(b.Fields)
	}
	for i := 0; i < n; i++ {
		if a.Fields[i].Key != b.Fields[i].Key {
			return &mismatch{
				Path:    join(path, a.Fields[i].Key),
				Offset:  b.Fields[i].KeyOffset,
				Kind:    KindValueChanged,
				Snippet: Snippet{Before: a.Fields[i].Key, After: b.Fields[i].Key},
				Explain: "Набор ключей изменился, это не перестановка.",
			}
		}
		p := join(path, a.Fields[i].Key)
		if mm := walk(a.Fields[i].Value, b.Fields[i].Value, p, srcA, srcB); mm != nil {
			return mm
		}
	}
	if len(a.Fields) != len(b.Fields) {
		// extra keys after a matching prefix — still a byte-level change once they appear
		off := a.Offset
		if len(b.Fields) > n {
			off = b.Fields[n].KeyOffset
		} else if len(a.Fields) > n {
			off = a.Fields[n].KeyOffset
		}
		return &mismatch{Path: path, Offset: off, Kind: KindValueChanged, Explain: "Набор ключей изменился после общего префикса."}
	}
	return nil
}

func walkArray(a, b *jsonx.Node, path string, srcA, srcB []byte) *mismatch {
	if permutation(a.Elems, b.Elems) && !seqEqual(a.Elems, b.Elems) {
		return &mismatch{
			Path:    path,
			Offset:  b.Offset,
			Kind:    KindArrayReorder,
			Explain: explain(KindArrayReorder, path),
		}
	}
	n := len(a.Elems)
	if len(b.Elems) < n {
		n = len(b.Elems)
	}
	for i := 0; i < n; i++ {
		p := fmt.Sprintf("%s[%d]", path, i)
		if path == "" {
			p = fmt.Sprintf("[%d]", i)
		}
		if mm := walk(a.Elems[i], b.Elems[i], p, srcA, srcB); mm != nil {
			return mm
		}
	}
	if len(a.Elems) == len(b.Elems) {
		return nil
	}
	if len(b.Elems) > len(a.Elems) && prefixElemsEqual(a, b) {
		// append at this array — not a prefix break by itself
		return nil
	}
	if len(a.Elems) > len(b.Elems) {
		return &mismatch{Path: fmt.Sprintf("%s[%d]", path, len(b.Elems)), Offset: b.End, Kind: KindValueChanged, Explain: "Массив укоротился: префикс последующих запросов не совпадёт."}
	}
	return nil
}

func classify(a, b Request, r Result, order SegmentOrder) Kind {
	_ = order
	if looksLikeToolsContentsSwap(a.Root, b.Root) && toolsAfterContents(a.Root) != toolsAfterContents(b.Root) {
		return KindToolsAfterContents
	}
	if isMidConversationSystem(a.Root, b.Root) {
		return KindMidConversationSystem
	}
	if r.Kind == KindVolatileLiteral {
		return KindVolatileLiteral
	}
	return r.Kind
}

func collectSecondary(a, b Request, r Result, order SegmentOrder) []Kind {
	var out []Kind
	add := func(k Kind) {
		if k == "" || k == r.Kind {
			return
		}
		for _, x := range out {
			if x == k {
				return
			}
		}
		out = append(out, k)
	}
	if toolsAfterContents(a.Root) && toolsAfterContents(b.Root) {
		add(KindToolsAfterContents)
	}
	if layoutMismatches(a.Root.Keys(), order) || layoutMismatches(b.Root.Keys(), order) {
		add(KindLayoutMismatch)
	}
	return out
}

func layoutMismatches(keys []string, order SegmentOrder) bool {
	phys := physicalCanonical(keys)
	exp := expectedPresent(order, keys)
	if len(phys) != len(exp) || len(phys) == 0 {
		return false
	}
	for i := range phys {
		if phys[i] != exp[i] {
			return true
		}
	}
	return false
}

func physicalCanonical(keys []string) []string {
	var out []string
	for _, k := range keys {
		switch k {
		case "systemInstruction", "system_instruction":
			out = append(out, "systemInstruction")
		case "tools", "contents":
			out = append(out, k)
		}
	}
	return out
}

func expectedPresent(order SegmentOrder, keys []string) []string {
	have := map[string]bool{}
	for _, k := range keys {
		switch k {
		case "systemInstruction", "system_instruction":
			have["systemInstruction"] = true
		case "tools", "contents":
			have[k] = true
		}
	}
	var out []string
	for _, e := range expectedTopLevel(order) {
		if have[e] {
			out = append(out, e)
		}
	}
	return out
}

func keySetInsertOrDelete(a, b *jsonx.Node, path string) *mismatch {
	setA := map[string]bool{}
	setB := map[string]bool{}
	for _, f := range a.Fields {
		setA[f.Key] = true
	}
	for _, f := range b.Fields {
		setB[f.Key] = true
	}
	aSubsetB := true
	for k := range setA {
		if !setB[k] {
			aSubsetB = false
			break
		}
	}
	bSubsetA := true
	for k := range setB {
		if !setA[k] {
			bSubsetA = false
			break
		}
	}
	if aSubsetB && len(b.Fields) > len(a.Fields) {
		for _, f := range b.Fields {
			if !setA[f.Key] {
				return &mismatch{
					Path:    join(path, f.Key),
					Offset:  f.KeyOffset,
					Kind:    KindValueChanged,
					Explain: "Вставлен ключ " + f.Key + ": это не перестановка.",
				}
			}
		}
	}
	if bSubsetA && len(a.Fields) > len(b.Fields) {
		for _, f := range a.Fields {
			if !setB[f.Key] {
				return &mismatch{
					Path:    join(path, f.Key),
					Offset:  f.KeyOffset,
					Kind:    KindValueChanged,
					Explain: "Удалён ключ " + f.Key + ": это не перестановка.",
				}
			}
		}
	}
	return nil
}

func isMidConversationSystem(a, b *jsonx.Node) bool {
	ac := contentsArray(a)
	bc := contentsArray(b)
	if ac == nil || bc == nil {
		return false
	}
	if systemInMiddle(ac) || systemInMiddle(bc) {
		return true
	}
	// insertion of a system-like turn not at the tail
	if len(bc.Elems) <= len(ac.Elems) {
		return false
	}
	// find first mismatch index
	i := 0
	for i < len(ac.Elems) && i < len(bc.Elems) && ac.Elems[i].Equal(bc.Elems[i]) {
		i++
	}
	if i >= len(ac.Elems) {
		return false // pure append
	}
	// something inserted or changed in the middle
	if i < len(ac.Elems) && looksLikeSystemTurn(bc.Elems[i]) {
		return true
	}
	// shifted: ac[i] equals bc[i+1]
	if i+1 < len(bc.Elems) && ac.Elems[i].Equal(bc.Elems[i+1]) && looksLikeSystemTurn(bc.Elems[i]) {
		return true
	}
	return false
}

func systemInMiddle(contents *jsonx.Node) bool {
	if contents == nil {
		return false
	}
	for i, el := range contents.Elems {
		if i == 0 {
			continue
		}
		if looksLikeSystemTurn(el) {
			return true
		}
	}
	return false
}

func looksLikeSystemTurn(n *jsonx.Node) bool {
	if n == nil || n.Kind != jsonx.KindObject {
		return false
	}
	if role, ok := n.Field("role").AsString(); ok {
		if strings.EqualFold(role, "system") {
			return true
		}
	}
	if p := n.Field("parts"); p != nil && p.Kind == jsonx.KindArray {
		for _, el := range p.Elems {
			if t, ok := el.Field("text").AsString(); ok {
				low := strings.ToLower(t)
				if strings.HasPrefix(low, "system:") || strings.Contains(low, "system instruction") {
					return true
				}
			}
		}
	}
	return false
}

func contentsIsAppend(a, b *jsonx.Node) bool {
	ac, bc := contentsArray(a), contentsArray(b)
	if ac == nil || bc == nil {
		return false
	}
	if len(bc.Elems) < len(ac.Elems) {
		return false
	}
	for i := range ac.Elems {
		if !ac.Elems[i].Equal(bc.Elems[i]) {
			return false
		}
	}
	// other top-level fields that sit before contents must match
	for _, key := range []string{"systemInstruction", "system_instruction", "tools"} {
		if !nodesEqual(a.Field(key), b.Field(key)) {
			return false
		}
	}
	return len(bc.Elems) >= len(ac.Elems)
}

func nodesEqual(a, b *jsonx.Node) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Equal(b)
}

func contentsArray(n *jsonx.Node) *jsonx.Node {
	if n == nil {
		return nil
	}
	c := n.Field("contents")
	if c != nil && c.Kind == jsonx.KindArray {
		return c
	}
	return nil
}

func toolsAfterContents(n *jsonx.Node) bool {
	ti := indexOfKey(n, "tools")
	ci := indexOfKey(n, "contents")
	return ti >= 0 && ci >= 0 && ti > ci
}

func looksLikeToolsContentsSwap(a, b *jsonx.Node) bool {
	return (indexOfKey(a, "tools") >= 0 || indexOfKey(b, "tools") >= 0) &&
		(indexOfKey(a, "contents") >= 0 && indexOfKey(b, "contents") >= 0) &&
		(indexOfKey(a, "tools")-indexOfKey(a, "contents")) != (indexOfKey(b, "tools")-indexOfKey(b, "contents"))
}

func indexOfKey(n *jsonx.Node, k string) int {
	if n == nil {
		return -1
	}
	return n.KeyIndex(k)
}

func sameKeySet(a, b *jsonx.Node) bool {
	if len(a.Fields) != len(b.Fields) {
		return false
	}
	seen := map[string]bool{}
	for _, f := range a.Fields {
		seen[f.Key] = true
	}
	for _, f := range b.Fields {
		if !seen[f.Key] {
			return false
		}
	}
	return true
}

func sameKeyOrder(a, b *jsonx.Node) bool {
	if len(a.Fields) != len(b.Fields) {
		return false
	}
	for i := range a.Fields {
		if a.Fields[i].Key != b.Fields[i].Key {
			return false
		}
	}
	return true
}

func permutation(a, b []*jsonx.Node) bool {
	if len(a) != len(b) {
		return false
	}
	used := make([]bool, len(b))
	for _, x := range a {
		found := false
		for j, y := range b {
			if !used[j] && x.Equal(y) {
				used[j] = true
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func seqEqual(a, b []*jsonx.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

func prefixElemsEqual(a, b *jsonx.Node) bool {
	if len(b.Elems) < len(a.Elems) {
		return false
	}
	for i := range a.Elems {
		if !a.Elems[i].Equal(b.Elems[i]) {
			return false
		}
	}
	return true
}

func firstDiffOffset(srcA, srcB []byte, a, b *jsonx.Node) int {
	_, j := firstDiffOffsets(srcA, srcB, a, b)
	return j
}

func firstDiffOffsets(srcA, srcB []byte, a, b *jsonx.Node) (int, int) {
	if a == nil || b == nil {
		if b != nil {
			return 0, b.Offset
		}
		if a != nil {
			return a.Offset, 0
		}
		return 0, 0
	}
	i, j := a.Offset, b.Offset
	for i < a.End && j < b.End && i < len(srcA) && j < len(srcB) && srcA[i] == srcB[j] {
		i++
		j++
	}
	return i, j
}

func runeIndex(src []byte, byteOff int) int {
	if byteOff < 0 {
		byteOff = 0
	}
	if byteOff > len(src) {
		byteOff = len(src)
	}
	return utf8.RuneCount(src[:byteOff])
}

func firstRuneDiff(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	n := len(ra)
	if len(rb) < n {
		n = len(rb)
	}
	for i := 0; i < n; i++ {
		if ra[i] != rb[i] {
			return i
		}
	}
	return n
}

func clipAroundDiff(a, b string, at, radius int) Snippet {
	return Snippet{Before: clipAround(a, at, radius), After: clipAround(b, at, radius)}
}

func clipAround(s string, at, radius int) string {
	rs := []rune(s)
	if at < 0 {
		at = 0
	}
	if at > len(rs) {
		at = len(rs)
	}
	lo := at - radius
	if lo < 0 {
		lo = 0
	}
	hi := at + radius
	if hi > len(rs) {
		hi = len(rs)
	}
	return string(rs[lo:hi])
}

func expectedTopLevel(order SegmentOrder) []string {
	switch order {
	case OrderContentsFirst:
		return []string{"contents", "systemInstruction", "tools"}
	case OrderToolsLast:
		return []string{"systemInstruction", "contents", "tools"}
	default:
		return []string{"systemInstruction", "tools", "contents"}
	}
}

func buildSegments(req Request, order SegmentOrder, r Result) []Segment {
	_ = order // expected layout is compared in collectSecondary; segments follow physical order (what the cache hashes).
	root := req.Root
	var segs []Segment
	keys := root.Keys()
	seen := map[string]bool{}
	for _, k := range keys {
		n := root.Field(k)
		if n == nil {
			continue
		}
		switch k {
		case "systemInstruction", "system_instruction":
			segs = append(segs, nodeSegment("systemInstruction", "systemInstruction", n, req.Src))
			seen["systemInstruction"] = true
		case "tools":
			segs = append(segs, nodeSegment("tools", "tools", n, req.Src))
			seen["tools"] = true
		case "contents":
			if n.Kind == jsonx.KindArray {
				for i, el := range n.Elems {
					name := fmt.Sprintf("contents[%d]", i)
					segs = append(segs, nodeSegment(name, name, el, req.Src))
				}
			} else {
				segs = append(segs, nodeSegment("contents", "contents", n, req.Src))
			}
			seen["contents"] = true
		}
	}
	// Mark stable vs volatile using offset of first mismatch.
	cut := -1
	if r.Diverged {
		cut = r.Offset
	}
	for i := range segs {
		if cut < 0 {
			segs[i].Stable = true
			continue
		}
		if segs[i].End <= cut {
			segs[i].Stable = true
		} else if segs[i].Offset >= cut {
			segs[i].Stable = false
		} else {
			// split point inside segment: count prefix as stable tokens
			pre := tokens.EstimateBytes(req.Src[segs[i].Offset:cut])
			full := segs[i].Tokens
			segs[i].Tokens = full
			segs[i].Stable = false
			// rewrite this segment into stable-head + volatile-tail
			head := segs[i]
			head.Name = segs[i].Name + " (stable)"
			head.End = cut
			head.Tokens = pre.Tokens
			head.Stable = true
			tail := segs[i]
			tail.Name = segs[i].Name
			tail.Offset = cut
			tail.Tokens = full - pre.Tokens
			if tail.Tokens < 0 {
				tail.Tokens = 0
			}
			tail.Stable = false
			// replace in place
			newSegs := append([]Segment{}, segs[:i]...)
			newSegs = append(newSegs, head, tail)
			newSegs = append(newSegs, segs[i+1:]...)
			segs = newSegs
			i++
		}
	}
	return segs
}

func nodeSegment(name, path string, n *jsonx.Node, src []byte) Segment {
	raw := n.Raw(src)
	est := tokens.EstimateBytes(raw)
	return Segment{
		Name:   name,
		Path:   path,
		Offset: n.Offset,
		End:    n.End,
		Tokens: est.Tokens,
		Text:   string(raw),
	}
}

var (
	reISODate   = regexp.MustCompile(`\b20\d{2}-\d{2}-\d{2}\b`)
	reSlashDate = regexp.MustCompile(`\b\d{1,2}/\d{1,2}/\d{2,4}\b`)
	reUUID      = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reHexID     = regexp.MustCompile(`\b[0-9a-fA-F]{16,}\b`)
)

func (r Result) LiteralLooksScheduled() bool {
	s := r.LiteralBefore + " " + r.LiteralAfter
	return reISODate.MatchString(s) || reSlashDate.MatchString(s) || reUUID.MatchString(s)
}

func isVolatilePair(a, b string) bool {
	if a == b {
		return false
	}
	if reISODate.MatchString(a) && reISODate.MatchString(b) && reISODate.FindString(a) != reISODate.FindString(b) {
		return true
	}
	if reSlashDate.MatchString(a) && reSlashDate.MatchString(b) {
		return true
	}
	if reUUID.MatchString(a) || reUUID.MatchString(b) {
		return true
	}
	if reHexID.MatchString(a) && reHexID.MatchString(b) {
		return true
	}
	return looksLikeIDChange(a, b)
}

func looksLikeIDChange(a, b string) bool {
	// same length, mostly shared prefix, tail is digits / hex
	if len(a) < 8 || len(b) < 8 {
		return false
	}
	if abs(len(a)-len(b)) > 8 {
		return false
	}
	pref := 0
	lim := len(a)
	if len(b) < lim {
		lim = len(b)
	}
	for pref < lim && a[pref] == b[pref] {
		pref++
	}
	if pref < 4 {
		return false
	}
	restA := a[pref:]
	restB := b[pref:]
	return isAlnumTail(restA) && isAlnumTail(restB)
}

func isAlnumTail(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func explain(k Kind, path string) string {
	switch k {
	case KindVolatileLiteral:
		return "В префиксе стоит текущая дата, ID или другой одноразовый литерал: он меняется между вызовами и обнуляет кэш."
	case KindKeyReorder:
		return "Те же поля, другой порядок ключей. Gemini сравнивает байты слева направо, перестановка ключа в JSON: это промах."
	case KindArrayReorder:
		return "Элементы массива переставлены. Для кэша порядок в массиве: часть префикса."
	case KindWhitespaceOnly:
		return "Различие только в пробелах или переводах строк. В режиме structural это скрыто; в сырых байтах кэш не попадёт."
	case KindMidConversationSystem:
		return "В середину истории вставлен system. Префикс contents сломан: попаданий не будет, пока system снова не окажется в хвосте (а в хвосте ему не место)."
	case KindToolsAfterContents:
		return "tools сериализуются после contents. Разные SDK/гейтвеи склеивают сегменты по-разному, и префикс не совпадает через раз."
	case KindBelowMinTokens:
		return "Стабильный префикс короче порога активации модели. Кэш просто не включается, скидки нет."
	case KindAppendOnly:
		return "Префикс стабилен, растёт только хвост contents."
	case KindInsufficientData:
		return "Один запрос: сравнивать не с чем. Стабильность префикса не подтверждена."
	case KindLayoutMismatch:
		return "Фактический порядок сегментов не совпадает с --segment-order. Кэш смотрит на физические байты, не на ожидаемый SDK-порядок."
	case KindTypeChanged:
		return fmt.Sprintf("Тип узла %s изменился.", path)
	default:
		if path != "" {
			return fmt.Sprintf("Значение в %s изменилось. Всё, что правее этой точки, в кэш не попадёт.", path)
		}
		return "Префикс разошёлся."
	}
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	if strings.ContainsAny(key, ".[]") {
		return path + "[" + key + "]"
	}
	return path + "." + key
}

func kindName(n *jsonx.Node) string {
	if n == nil {
		return "null"
	}
	switch n.Kind {
	case jsonx.KindObject:
		return "object"
	case jsonx.KindArray:
		return "array"
	case jsonx.KindString:
		return "string"
	case jsonx.KindNumber:
		return "number"
	case jsonx.KindBool:
		return "bool"
	default:
		return "null"
	}
}

func clipStr(a, b string) Snippet {
	return clipAroundDiff(a, b, firstRuneDiff(a, b), 60)
}

func clipPair(a, b []byte, off int) Snippet {
	return Snippet{Before: window(a, off, 40), After: window(b, off, 40)}
}

func clip(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[:n/2]) + "…" + string(rs[len(rs)-n/2:])
}

func window(src []byte, off, radius int) string {
	if off < 0 {
		off = 0
	}
	if off > len(src) {
		off = len(src)
	}
	lo := off - radius
	if lo < 0 {
		lo = 0
	}
	hi := off + radius
	if hi > len(src) {
		hi = len(src)
	}
	return string(src[lo:hi])
}

func bytePath(req Request, off int) string {
	best := ""
	var walk func(*jsonx.Node, string)
	walk = func(n *jsonx.Node, p string) {
		if n == nil {
			return
		}
		if n.Offset <= off && off < n.End {
			best = p
			switch n.Kind {
			case jsonx.KindObject:
				for _, f := range n.Fields {
					walk(f.Value, join(p, f.Key))
				}
			case jsonx.KindArray:
				for i, el := range n.Elems {
					walk(el, fmt.Sprintf("%s[%d]", p, i))
				}
			}
		}
	}
	walk(req.Root, "")
	return best
}

func trimBOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}
