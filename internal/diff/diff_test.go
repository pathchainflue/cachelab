package diff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, name string) []Request {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	reqs, err := LoadRequests(b)
	if err != nil {
		t.Fatal(err)
	}
	return reqs
}

func TestMidConversationSystem(t *testing.T) {
	reqs := load(t, "mid-conversation-system.jsonl")
	r := Compare(reqs[0], reqs[1], ModeStructural, OrderSystemFirst)
	if !r.Diverged {
		t.Fatalf("expected diverged: %+v", r)
	}
	if r.Kind != KindMidConversationSystem {
		t.Fatalf("kind=%s path=%s", r.Kind, r.Path)
	}
}

func TestAppendOnly(t *testing.T) {
	reqs := load(t, "append-only.jsonl")
	r := Compare(reqs[0], reqs[1], ModeStructural, OrderSystemFirst)
	if r.Diverged {
		t.Fatalf("append-only should not diverge: kind=%s path=%s expl=%s", r.Kind, r.Path, r.Explanation)
	}
}

func TestToolsAfterContents(t *testing.T) {
	reqs := load(t, "tools-after-contents.jsonl")
	r := Compare(reqs[0], reqs[1], ModeStructural, OrderSystemFirst)
	if !r.Diverged || r.Kind != KindToolsAfterContents {
		t.Fatalf("kind=%s diverged=%v path=%s", r.Kind, r.Diverged, r.Path)
	}
}

func TestVolatilePrefix(t *testing.T) {
	reqs := load(t, "volatile-prefix.jsonl")
	r := Compare(reqs[0], reqs[1], ModeStructural, OrderSystemFirst)
	if !r.Diverged || r.Kind != KindVolatileLiteral {
		t.Fatalf("kind=%s diverged=%v", r.Kind, r.Diverged)
	}
}

func TestKeyReorder(t *testing.T) {
	reqs := load(t, "key-reorder.jsonl")
	r := Compare(reqs[0], reqs[1], ModeStructural, OrderSystemFirst)
	if !r.Diverged || r.Kind != KindKeyReorder {
		t.Fatalf("kind=%s diverged=%v", r.Kind, r.Diverged)
	}
}

func TestWhitespaceRaw(t *testing.T) {
	a, err := ParseRequest([]byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseRequest([]byte("{\n  \"contents\": [ { \"role\": \"user\", \"parts\": [ { \"text\": \"hi\" } ] } ]\n}"))
	if err != nil {
		t.Fatal(err)
	}
	st := Compare(a, b, ModeStructural, OrderSystemFirst)
	if st.Diverged {
		t.Fatalf("structural should ignore whitespace: %+v", st)
	}
	rw := Compare(a, b, ModeRaw, OrderSystemFirst)
	if !rw.Diverged || rw.Kind != KindWhitespaceOnly {
		t.Fatalf("raw kind=%s diverged=%v", rw.Kind, rw.Diverged)
	}
	sum := 0
	stable := 0
	for _, s := range rw.Segments {
		sum += s.Tokens
		if s.Stable {
			stable += s.Tokens
		}
	}
	if sum != rw.TotalTokens || stable != rw.StablePrefixTokens {
		t.Fatalf("basis mismatch sum=%d total=%d stableSeg=%d stable=%d", sum, rw.TotalTokens, stable, rw.StablePrefixTokens)
	}
}

func TestClipCentersOnFirstDiff(t *testing.T) {
	a := strings.Repeat("Policy A. ", 80) + "Today is 2026-12-09. " + strings.Repeat("Policy B. ", 80)
	b := strings.Repeat("Policy A. ", 80) + "Today is 2026-12-10. " + strings.Repeat("Policy B. ", 80)
	sn := clipStr(a, b)
	if sn.Before == sn.After {
		t.Fatalf("identical clip %q", sn.Before)
	}
	if !strings.Contains(sn.Before, "2026-12-09") || !strings.Contains(sn.After, "2026-12-10") {
		t.Fatalf("before=%q after=%q", sn.Before, sn.After)
	}
}

func TestLiteralLooksScheduledIgnoresHeadTailClip(t *testing.T) {
	reqs := load(t, "volatile-prefix.jsonl")
	r := Compare(reqs[0], reqs[1], ModeStructural, OrderSystemFirst)
	if !r.LiteralLooksScheduled() {
		t.Fatalf("expected date/uuid at divergence; snippet=%q / %q literal=%q / %q", r.Snippet.Before, r.Snippet.After, r.LiteralBefore, r.LiteralAfter)
	}
}

func TestP1_3_KeyInsertNotReorder(t *testing.T) {
	a, err := ParseRequest([]byte(`{"a":1,"c":3}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseRequest([]byte(`{"a":1,"b":2,"c":3}`))
	if err != nil {
		t.Fatal(err)
	}
	r := Compare(a, b, ModeStructural, OrderSystemFirst)
	if r.Kind == KindKeyReorder {
		t.Fatalf("insert classified as key_reorder path=%s", r.Path)
	}
	if r.Kind != KindValueChanged {
		t.Fatalf("kind=%s want value_changed", r.Kind)
	}
}

func TestP1_1_StaticToolsAfterNotPrimary(t *testing.T) {
	// both payloads put tools after contents AND also change a date — primary must be the date
	sys := `{"systemInstruction":{"parts":[{"text":"Today is 2026-12-09"}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}],"tools":[{"functionDeclarations":[{"name":"x"}]}]}`
	sys2 := `{"systemInstruction":{"parts":[{"text":"Today is 2026-12-10"}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}],"tools":[{"functionDeclarations":[{"name":"x"}]}]}`
	a, err := ParseRequest([]byte(sys))
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseRequest([]byte(sys2))
	if err != nil {
		t.Fatal(err)
	}
	r := Compare(a, b, ModeStructural, OrderSystemFirst)
	if r.Kind != KindVolatileLiteral {
		t.Fatalf("kind=%s want volatile_literal_in_prefix (not tools_after)", r.Kind)
	}
}

func TestStreamToolHistory(t *testing.T) {
	reqs := load(t, "stream-tool-history.jsonl")
	r := Compare(reqs[0], reqs[1], ModeStructural, OrderSystemFirst)
	if !r.Diverged {
		t.Fatal("expected diverged")
	}
	if r.Kind != KindArrayReorder && r.Kind != KindValueChanged {
		t.Fatalf("kind=%s", r.Kind)
	}
}
