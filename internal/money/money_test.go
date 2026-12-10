package money

import "testing"

func TestParseDecimal(t *testing.T) {
	cases := []struct {
		in   string
		want Micros
	}{
		{"1.50", 1_500_000},
		{"0.075", 75_000},
		{"0.000001", 1},
		{"4", 4_000_000},
		{"3.75", 3_750_000},
	}
	for _, c := range cases {
		got, ok, err := ParseDecimal(c.in)
		if err != nil || !ok || got != c.want {
			t.Fatalf("%s: got %d ok=%v err=%v want %d", c.in, got, ok, err, c.want)
		}
	}
}

func TestTokensCost(t *testing.T) {
	// $1.50 / 1M × 10_000 tokens = $0.015 → 15_000 micros
	got := TokensCost(1_500_000, 10_000)
	if got != 15_000 {
		t.Fatalf("got %d", got)
	}
}

func TestScaleNoIntermediateRound(t *testing.T) {
	// $1.50/M × 10 tokens × 10000 requests = $0.15 exactly
	got := Scale(1_500_000, 10, 10000, 1, 1)
	if got.RoundCents() != 15 {
		t.Fatalf("cents=%d micros=%d", got.RoundCents(), got)
	}
	h0 := Scale(1_500_000, 10, 10000, 0, 1000)
	if h0 != 0 {
		t.Fatal(h0)
	}
}

func TestUSDString2(t *testing.T) {
	if Micros(1_840_000_000).USDString2() != "1840.00" {
		t.Fatal(Micros(1_840_000_000).USDString2())
	}
}
