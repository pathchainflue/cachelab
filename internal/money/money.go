// Package money does USD arithmetic in integer millionths of a dollar.
// Never use float64 for a billed total.
package money

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// Micros is millionths of a USD. $1.50 = 1_500_000.
type Micros int64

const (
	Million       Micros = 1_000_000
	Cent          Micros = 10_000
	MillionTokens        = 1_000_000
)

func FromCents(cents int64) Micros { return Micros(cents) * Cent }

// ParseDecimal accepts "1.50", "0.075", "4". Empty or "null" → (0, false, nil).
func ParseDecimal(s string) (Micros, bool, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		return 0, false, nil
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	if strings.Count(s, ".") > 1 {
		return 0, false, fmt.Errorf("money: bad decimal %q", s)
	}
	wholeStr, fracStr, _ := strings.Cut(s, ".")
	if wholeStr == "" {
		wholeStr = "0"
	}
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("money: bad decimal %q", s)
	}
	if len(fracStr) > 6 {
		fracStr = fracStr[:6]
	}
	for len(fracStr) < 6 {
		fracStr += "0"
	}
	frac, err := strconv.ParseInt(fracStr, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("money: bad decimal %q", s)
	}
	v := Micros(whole)*Million + Micros(frac)
	if neg {
		v = -v
	}
	return v, true, nil
}

func (m Micros) Add(n Micros) Micros { return m + n }
func (m Micros) Sub(n Micros) Micros { return m - n }
func (m Micros) MulInt(n int64) Micros {
	return m * Micros(n)
}

// MulRatio multiplies by num/den with rounding half away from zero.
func (m Micros) MulRatio(num, den int64) Micros {
	if den == 0 {
		return 0
	}
	prod := int64(m) * num
	if prod >= 0 {
		return Micros((prod + den/2) / den)
	}
	return Micros((prod - den/2) / den)
}

// TokensCost is price-per-million-tokens × tokenCount / 1e6.
func TokensCost(pricePerMillion Micros, tokens int64) Micros {
	return Scale(pricePerMillion, tokens, 1, 1, 1)
}

// Scale is pricePerMillion × tokens × n × num / (1_000_000 × den), truncated toward zero.
// One division, no per-request rounding. Used for monthly totals.
func Scale(pricePerMillion Micros, tokens, n, num, den int64) Micros {
	if pricePerMillion == 0 || tokens <= 0 || n <= 0 || num == 0 || den == 0 {
		return 0
	}
	z := big.NewInt(int64(pricePerMillion))
	z.Mul(z, big.NewInt(tokens))
	z.Mul(z, big.NewInt(n))
	z.Mul(z, big.NewInt(num))
	z.Quo(z, big.NewInt(MillionTokens*den))
	return Micros(z.Int64())
}

// RoundCents half-up to the nearest cent.
func (m Micros) RoundCents() int64 {
	if m >= 0 {
		return (int64(m) + int64(Cent)/2) / int64(Cent)
	}
	return (int64(m) - int64(Cent)/2) / int64(Cent)
}

// USDString2 is a 2-decimal dollar amount from integer cents.
func (m Micros) USDString2() string {
	cents := m.RoundCents()
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// JSONNumber2 emits a JSON number with 2 decimal places, no float64.
func (m Micros) JSONNumber2() string {
	return m.USDString2()
}

func (m Micros) String() string { return m.USDString2() }
