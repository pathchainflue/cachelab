// Package jsonx parses JSON into an ordered tree with byte offsets.
// map[string]any is never used: object key order is part of the value.
package jsonx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"unicode"
	"unicode/utf8"
)

type Kind uint8

const (
	KindNull Kind = iota
	KindBool
	KindNumber
	KindString
	KindArray
	KindObject
)

type Field struct {
	Key       string
	KeyOffset int
	Value     *Node
}

type Node struct {
	Kind   Kind
	Offset int
	End    int
	Str    string
	Num    json.Number
	Bool   bool
	Fields []Field
	Elems  []*Node
	Parent *Node `json:"-"`
}

func (n *Node) Raw(src []byte) []byte {
	if n == nil || n.Offset < 0 || n.End > len(src) || n.Offset > n.End {
		return nil
	}
	return src[n.Offset:n.End]
}

func (n *Node) Field(name string) *Node {
	if n == nil || n.Kind != KindObject {
		return nil
	}
	for _, f := range n.Fields {
		if f.Key == name {
			return f.Value
		}
	}
	return nil
}

func (n *Node) KeyIndex(name string) int {
	if n == nil {
		return -1
	}
	for i, f := range n.Fields {
		if f.Key == name {
			return i
		}
	}
	return -1
}

func (n *Node) Keys() []string {
	if n == nil {
		return nil
	}
	out := make([]string, len(n.Fields))
	for i, f := range n.Fields {
		out[i] = f.Key
	}
	return out
}

func (n *Node) AsString() (string, bool) {
	if n == nil {
		return "", false
	}
	if n.Kind == KindString {
		return n.Str, true
	}
	return "", false
}

func Parse(src []byte) (*Node, error) {
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	n, err := parseNode(dec, src)
	if err != nil {
		return nil, err
	}
	// trailing junk?
	tok, err := dec.Token()
	if err == io.EOF {
		return n, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("jsonx: trailing token %v after top-level value", tok)
}

func parseNode(dec *json.Decoder, src []byte) (*Node, error) {
	hint := dec.InputOffset()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	start := tokenStart(src, int(hint), int(dec.InputOffset()))
	end := int(dec.InputOffset())
	n := &Node{Offset: start, End: end}
	switch t := tok.(type) {
	case nil:
		n.Kind = KindNull
	case bool:
		n.Kind = KindBool
		n.Bool = t
	case json.Number:
		n.Kind = KindNumber
		n.Num = t
	case string:
		n.Kind = KindString
		n.Str = t
	case json.Delim:
		switch t {
		case '{':
			n.Kind = KindObject
			if err := parseObject(dec, src, n); err != nil {
				return nil, err
			}
		case '[':
			n.Kind = KindArray
			if err := parseArray(dec, src, n); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("jsonx: unexpected delimiter %q at %d", t, start)
		}
	default:
		return nil, fmt.Errorf("jsonx: unexpected token %T at %d", tok, start)
	}
	return n, nil
}

func parseObject(dec *json.Decoder, src []byte, n *Node) error {
	for {
		hint := dec.InputOffset()
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := tok.(json.Delim); ok && d == '}' {
			n.End = int(dec.InputOffset())
			return nil
		}
		key, ok := tok.(string)
		if !ok {
			return fmt.Errorf("jsonx: object key must be string at %d", hint)
		}
		keyOff := tokenStart(src, int(hint), int(dec.InputOffset()))
		val, err := parseNode(dec, src)
		if err != nil {
			return err
		}
		val.Parent = n
		n.Fields = append(n.Fields, Field{Key: key, KeyOffset: keyOff, Value: val})
	}
}

func parseArray(dec *json.Decoder, src []byte, n *Node) error {
	for {
		hint := dec.InputOffset()
		// Peek by decoding; if ']', done. Decoder doesn't have Peek Token
		// without consuming, so we consume and if not delim, we have to
		// re-parse... Token() is the only API. Use Token then if not ']',
		// the token is the first token of the next value — we cannot push back.
		//
		// Standard approach: after '[', loop Buffered isn't enough.
		// We use Decoder.More().
		if !dec.More() {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			if d, ok := tok.(json.Delim); !ok || d != ']' {
				return fmt.Errorf("jsonx: expected ] at %d", hint)
			}
			n.End = int(dec.InputOffset())
			return nil
		}
		el, err := parseNode(dec, src)
		if err != nil {
			return err
		}
		el.Parent = n
		n.Elems = append(n.Elems, el)
	}
}

func skipWS(src []byte, i int) int {
	return tokenStart(src, i, len(src))
}

func tokenStart(src []byte, i, end int) int {
	if end > len(src) {
		end = len(src)
	}
	for i < end {
		r, w := utf8.DecodeRune(src[i:])
		if unicode.IsSpace(r) || r == ':' || r == ',' {
			i += w
			continue
		}
		return i
	}
	return i
}

func (n *Node) Equal(o *Node) bool {
	if n == nil || o == nil {
		return n == o
	}
	if n.Kind != o.Kind {
		return false
	}
	switch n.Kind {
	case KindNull:
		return true
	case KindBool:
		return n.Bool == o.Bool
	case KindNumber:
		return n.Num == o.Num
	case KindString:
		return n.Str == o.Str
	case KindArray:
		if len(n.Elems) != len(o.Elems) {
			return false
		}
		for i := range n.Elems {
			if !n.Elems[i].Equal(o.Elems[i]) {
				return false
			}
		}
		return true
	case KindObject:
		if len(n.Fields) != len(o.Fields) {
			return false
		}
		for i := range n.Fields {
			if n.Fields[i].Key != o.Fields[i].Key {
				return false
			}
			if !n.Fields[i].Value.Equal(o.Fields[i].Value) {
				return false
			}
		}
		return true
	}
	return false
}

// EqualUnordered is structural equality ignoring object key order (not array order).
func (n *Node) EqualUnordered(o *Node) bool {
	if n == nil || o == nil {
		return n == o
	}
	if n.Kind != o.Kind {
		return false
	}
	if n.Kind != KindObject {
		if n.Kind == KindArray {
			if len(n.Elems) != len(o.Elems) {
				return false
			}
			for i := range n.Elems {
				if !n.Elems[i].EqualUnordered(o.Elems[i]) {
					return false
				}
			}
			return true
		}
		return n.Equal(o)
	}
	if len(n.Fields) != len(o.Fields) {
		return false
	}
	for _, f := range n.Fields {
		ov := o.Field(f.Key)
		if ov == nil || !f.Value.EqualUnordered(ov) {
			return false
		}
	}
	return true
}
