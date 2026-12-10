package diff

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// LoadRequests accepts JSONL, a JSON array of requests, or a single object.
func LoadRequests(src []byte) ([]Request, error) {
	src = bytes.TrimSpace(trimBOM(src))
	if len(src) == 0 {
		return nil, fmt.Errorf("empty input")
	}
	if src[0] == '[' {
		var raws []json.RawMessage
		if err := json.Unmarshal(src, &raws); err != nil {
			return nil, fmt.Errorf("json array: %w", err)
		}
		if len(raws) == 0 {
			return nil, fmt.Errorf("empty array")
		}
		out := make([]Request, 0, len(raws))
		for i, r := range raws {
			req, err := ParseRequest(r)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i, err)
			}
			out = append(out, req)
		}
		return out, nil
	}
	if src[0] == '{' && !looksLikeJSONL(src) {
		req, err := ParseRequest(src)
		if err != nil {
			return nil, err
		}
		return []Request{req}, nil
	}
	return loadJSONL(src)
}

func looksLikeJSONL(src []byte) bool {
	nl := bytes.IndexByte(src, '\n')
	if nl < 0 {
		return false
	}
	rest := bytes.TrimSpace(src[nl+1:])
	return len(rest) > 0 && rest[0] == '{'
}

func loadJSONL(src []byte) ([]Request, error) {
	lines := splitLines(src)
	var out []Request
	for i, line := range lines {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		req, err := ParseRequest(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		out = append(out, req)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty input")
	}
	return out, nil
}

func splitLines(src []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i, c := range src {
		if c == '\n' {
			lines = append(lines, src[start:i])
			start = i + 1
		}
	}
	if start <= len(src) {
		lines = append(lines, src[start:])
	}
	return lines
}

func CompareMany(reqs []Request, mode Mode, order SegmentOrder) (Result, int, int) {
	if len(reqs) == 0 {
		return Result{Explanation: "нет запросов"}, 0, 0
	}
	if len(reqs) == 1 {
		r := Compare(reqs[0], reqs[0], mode, order)
		r.Diverged = false
		r.Kind = KindInsufficientData
		r.Explanation = explain(KindInsufficientData, "")
		r.AppendOnly = false
		return r, 0, 0
	}
	best := Compare(reqs[0], reqs[1], mode, order)
	ai, bi := 0, 1
	for i := 1; i < len(reqs)-1; i++ {
		r := Compare(reqs[i], reqs[i+1], mode, order)
		if r.StablePrefixTokens < best.StablePrefixTokens {
			best = r
			ai, bi = i, i+1
		}
		if r.Diverged && !best.Diverged {
			best = r
			ai, bi = i, i+1
		}
	}
	return best, ai, bi
}

