package tokens

import (
	"unicode"
	"unicode/utf8"
)

// Coefficient is characters per estimated token, from Google's pricing notes:
// "4 characters result in approximately 1 text token including white space."
const Coefficient = 4.0

const DefaultMarginPct = 15
const NonASCIIMarginPct = 25

type Estimate struct {
	Tokens      int
	Source      string // "estimated" | "exact"
	Coefficient float64
	MarginPct   int
	NonASCII    bool
	Runes       int
	Bytes       int
}

func EstimateBytes(b []byte) Estimate {
	return EstimateString(string(b))
}

func EstimateString(s string) Estimate {
	runes := 0
	nonASCII := false
	for _, r := range s {
		runes++
		if r > unicode.MaxASCII {
			nonASCII = true
		}
	}
	if runes == 0 {
		runes = 0
	}
	margin := DefaultMarginPct
	if nonASCII {
		margin = NonASCIIMarginPct
	}
	tok := runes / 4
	if runes > 0 && tok == 0 {
		tok = 1
	}
	return Estimate{
		Tokens:      tok,
		Source:      "estimated",
		Coefficient: Coefficient,
		MarginPct:   margin,
		NonASCII:    nonASCII,
		Runes:       runes,
		Bytes:       len(s),
	}
}

func CollectText(s string, nonASCII *bool) string {
	if *nonASCII {
		return s
	}
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if r > unicode.MaxASCII {
			*nonASCII = true
			break
		}
		i += w
	}
	return s
}

// Band describes the estimate relative to a cache activation threshold.
func Band(tokens, threshold, marginPct int) string {
	if threshold <= 0 {
		return ""
	}
	lo := tokens * (100 - marginPct) / 100
	hi := tokens * (100 + marginPct) / 100
	switch {
	case hi < threshold:
		return "below"
	case lo < threshold && hi >= threshold:
		return "near"
	default:
		return "above"
	}
}
