package analyze

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cachelab/cachelab/internal/diff"
	"github.com/cachelab/cachelab/internal/models"
	"github.com/cachelab/cachelab/internal/money"
	"github.com/cachelab/cachelab/internal/prices"
	"github.com/cachelab/cachelab/internal/report"
)

func pricesFile(t *testing.T) prices.File {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "prices.json"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := prices.Load("", b)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestMidConversationJSONSchema(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "mid-conversation-system.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(b, Options{Model: "gemini-4-hydrogen", Mode: diff.ModeStructural, Prices: pricesFile(t)})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Divergence.Diverged || rep.Divergence.Kind != "mid_conversation_system" {
		t.Fatalf("got diverged=%v kind=%s expl=%s", rep.Divergence.Diverged, rep.Divergence.Kind, rep.Divergence.Explanation)
	}
	raw, err := report.ToJSON(rep)
	if err != nil {
		t.Fatal(err)
	}
	var generic map[string]json.RawMessage
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	if _, ok := generic["schemaVersion"]; !ok {
		t.Fatal("missing schemaVersion")
	}
}

func TestAppendOnlyNoDiverge(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "append-only.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(b, Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Divergence.Diverged {
		t.Fatalf("append-only diverged kind=%s path=%s", rep.Divergence.Kind, rep.Divergence.Path)
	}
}

func TestBelowMinimum(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "below-minimum.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(b, Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Thresholds.Passes {
		t.Fatal("expected fail threshold")
	}
	if rep.Divergence.Kind != "below_min_tokens" {
		t.Fatalf("kind=%s", rep.Divergence.Kind)
	}
}

func TestEmptyInput(t *testing.T) {
	_, err := Run(nil, Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	_, err = Run([]byte("   \n"), Options{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBrokenJSON(t *testing.T) {
	_, err := Run([]byte("{"), Options{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func scenarioCents(t *testing.T, c *report.Cost, name string) int64 {
	t.Helper()
	if c == nil {
		t.Fatal("nil cost")
	}
	for _, s := range c.Scenarios {
		if s.Name == name {
			m, ok, err := money.ParseDecimal(strings.TrimSpace(string(s.MonthlyUSD)))
			if err != nil || !ok {
				t.Fatalf("%s: parse %s: %v", name, s.MonthlyUSD, err)
			}
			return m.RoundCents()
		}
	}
	t.Fatalf("no scenario %s", name)
	return 0
}

func TestP0_1_VolatileExplicitNotRecommended(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "volatile-prefix.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(b, Options{Model: "gemini-2.5-pro", Prices: pricesFile(t), RequestsPerMonth: 10000})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExplicitVerdict.Recommended {
		t.Fatalf("recommended=true reason=%s", rep.ExplicitVerdict.Reason)
	}
	if !strings.Contains(rep.ExplicitVerdict.Reason, "почините префикс") {
		t.Fatalf("reason=%s", rep.ExplicitVerdict.Reason)
	}
	impl := scenarioCents(t, rep.Cost, "implicit")
	exp := scenarioCents(t, rep.Cost, "explicit")
	if exp < impl {
		t.Fatalf("explicit %d cents < implicit %d cents", exp, impl)
	}
}

func TestP0_2_ImplicitNotMoreExpensiveThanNoCache(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "key-reorder.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(b, Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t), VolatileEvery: "request"})
	if err != nil {
		t.Fatal(err)
	}
	no := scenarioCents(t, rep.Cost, "no-cache")
	im := scenarioCents(t, rep.Cost, "implicit")
	if im != no {
		t.Fatalf("h=0: implicit %d != no-cache %d", im, no)
	}
}

func TestP0_2_PropertyNoCacheGteImplicit(t *testing.T) {
	pr := pricesFile(t)
	info := models.Lookup("gemini-4-hydrogen")
	res := pr.Resolve(info.ID, pr.AsOf)
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 200; i++ {
		tokensN := int64(rng.Intn(20000) + 1)
		n := int64(rng.Intn(20000) + 1)
		h := int(rng.Intn(1001))
		got := monthlyPair(res, tokensN, 0, n, h)
		if got.noCache < got.implicit || got.implicit < 0 {
			t.Fatalf("tokens=%d n=%d h=%d no=%d impl=%d", tokensN, n, h, got.noCache, got.implicit)
		}
		if h == 0 && got.noCache != got.implicit {
			t.Fatalf("h=0 no=%d impl=%d", got.noCache, got.implicit)
		}
	}
}

func TestP0_2_PropertyH1IsFivePercent(t *testing.T) {
	pr := pricesFile(t)
	res := pr.Resolve("gemini-4-hydrogen", pr.AsOf)
	got := monthlyPair(res, 8000, 0, 10000, 1000)
	// cache read 0.075 / input 1.50 = 5%
	want := got.noCache.MulRatio(5, 100)
	if abs64(got.implicit.RoundCents()-want.RoundCents()) > 1 {
		t.Fatalf("h=1 implicit cents=%d want≈%d (5%% of no-cache %d)", got.implicit.RoundCents(), want.RoundCents(), got.noCache.RoundCents())
	}
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func TestP0_5_VolatileEveryDaySaves(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "demo.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	day, err := Run(b, Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t), VolatileEvery: "day", RequestsPerMonth: 10000})
	if err != nil {
		t.Fatal(err)
	}
	req, err := Run(b, Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t), VolatileEvery: "request", RequestsPerMonth: 10000})
	if err != nil {
		t.Fatal(err)
	}
	if day.Cost == nil || day.Cost.Range == nil || day.Cost.Assumption == "" {
		t.Fatal("expected range and assumption")
	}
	no := scenarioCents(t, day.Cost, "no-cache")
	im := scenarioCents(t, day.Cost, "implicit")
	if im >= no {
		t.Fatalf("day: expected savings implicit %d < no-cache %d", im, no)
	}
	h := parseHit(t, day, "implicit")
	if h < 0.99 {
		t.Fatalf("day h=%v want >0.99", h)
	}
	noR := scenarioCents(t, req.Cost, "no-cache")
	imR := scenarioCents(t, req.Cost, "implicit")
	if imR != noR {
		t.Fatalf("request: implicit %d != no-cache %d", imR, noR)
	}
}

func parseHit(t *testing.T, rep report.Report, name string) float64 {
	t.Helper()
	for _, s := range rep.Cost.Scenarios {
		if s.Name == name {
			m, ok, err := money.ParseDecimal(strings.TrimSpace(string(s.AssumedHitRate)))
			if err != nil || !ok {
				t.Fatalf("hit parse %s: %s %v", name, s.AssumedHitRate, err)
			}
			return float64(m) / 1e6
		}
	}
	t.Fatalf("no hit for %s", name)
	return 0
}

func TestP1_4_SingleRequestInsufficient(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tiny", "single.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(b, Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Divergence.Kind != "insufficient_data" {
		t.Fatalf("kind=%s", rep.Divergence.Kind)
	}
	if rep.Thresholds.Passes {
		t.Fatal("passes should be false")
	}
	if rep.ExplicitVerdict.Recommended {
		t.Fatal("recommended")
	}
	if len(rep.Cost.Scenarios) != 1 || rep.Cost.Scenarios[0].Name != "no-cache" {
		t.Fatalf("scenarios=%v", rep.Cost.Scenarios)
	}
}

func TestP0_6_SegmentSum(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	pr := pricesFile(t)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []diff.Mode{diff.ModeStructural, diff.ModeRaw} {
			rep, err := Run(b, Options{Model: "gemini-4-hydrogen", Mode: mode, Prices: pr})
			if err != nil {
				t.Fatalf("%s %s: %v", f, mode, err)
			}
			sum := 0
			for _, s := range rep.Segments {
				sum += s.Tokens
			}
			got := rep.Prefix.StableTokens + rep.Prefix.VolatileTokens
			if sum != got {
				t.Fatalf("%s mode=%s sum(segments)=%d stable+vol=%d", filepath.Base(f), mode, sum, got)
			}
		}
	}
}

func TestP0_DivergedExplicitWritesEqualsN(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "key-reorder.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	n := int64(10000)
	rep, err := Run(b, Options{Model: "gemini-2.5-pro", Prices: pricesFile(t), VolatileEvery: "request", RequestsPerMonth: n})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Divergence.Diverged {
		t.Fatal("expected diverged")
	}
	if rep.Cost.ExplicitWrites == nil || *rep.Cost.ExplicitWrites != n {
		t.Fatalf("writes=%v want %d", rep.Cost.ExplicitWrites, n)
	}
}

func TestP0_1_RequestNotRecommended(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "append-only.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{"gemini-2.5-flash", "gemini-2.5-pro"} {
		rep, err := Run(b, Options{Model: model, Prices: pricesFile(t), VolatileEvery: "request", RequestsPerMonth: 10000})
		if err != nil {
			t.Fatal(err)
		}
		if rep.ExplicitVerdict.Recommended {
			t.Fatalf("%s recommended=true reason=%s", model, rep.ExplicitVerdict.Reason)
		}
		impl := scenarioCents(t, rep.Cost, "implicit")
		exp := scenarioCents(t, rep.Cost, "explicit")
		if exp < impl {
			t.Fatalf("%s explicit %d < implicit %d", model, exp, impl)
		}
	}
}

func TestP0_2_AutoDaySnippetAndHit(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "volatile-prefix.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(b, Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t), IncludeSnippets: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Divergence.Snippet == nil {
		t.Fatal("no snippet")
	}
	if rep.Divergence.Snippet.Before == rep.Divergence.Snippet.After {
		t.Fatalf("identical snippets %q", rep.Divergence.Snippet.Before)
	}
	if !strings.Contains(rep.Divergence.Snippet.Before, "2026-12-09") {
		t.Fatalf("before=%q", rep.Divergence.Snippet.Before)
	}
	if !strings.Contains(rep.Divergence.Snippet.After, "2026-12-10") {
		t.Fatalf("after=%q", rep.Divergence.Snippet.After)
	}
	if !strings.Contains(rep.Cost.Assumption, "принято day") {
		t.Fatalf("assumption=%s", rep.Cost.Assumption)
	}
	h := parseHit(t, rep, "implicit")
	if h < 0.9 {
		t.Fatalf("h=%v", h)
	}
}

func TestP0_3_HourUnits(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "append-only.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(b, Options{Model: "gemini-2.5-flash", Prices: pricesFile(t), VolatileEvery: "hour", RequestsPerMonth: 10000, TTLHours: 1})
	if err != nil {
		t.Fatal(err)
	}
	reason := rep.ExplicitVerdict.Reason
	if !strings.Contains(reason, "за окно TTL") {
		t.Fatalf("reason=%s", reason)
	}
	if strings.Contains(reason, "10000") && !strings.Contains(reason, "невозможно при вашей нагрузке") && strings.Contains(reason, "покрывает") {
		t.Fatalf("monthly load used as window load: %s", reason)
	}
	if strings.Contains(reason, "N=63") && !strings.Contains(reason, "невозможно") {
		t.Fatalf("63 without impossible note: %s", reason)
	}
}

func TestP0_4_TTLWritesAndStorage(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "demo.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	pr := pricesFile(t)
	run := func(every string, ttl int64) report.Report {
		t.Helper()
		rep, err := Run(b, Options{Model: "gemini-2.5-flash", Prices: pr, VolatileEvery: every, TTLHours: ttl, RequestsPerMonth: 10000})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	day1 := run("day", 1)
	day24 := run("day", 24)
	hour1 := run("hour", 1)
	hour24 := run("hour", 24)
	wantWrites := func(rep report.Report, n int64, label string) {
		t.Helper()
		if rep.Cost == nil || rep.Cost.ExplicitWrites == nil {
			t.Fatalf("%s: missing explicitWrites", label)
		}
		if *rep.Cost.ExplicitWrites != n {
			t.Fatalf("%s writes=%d want %d assumption=%s", label, *rep.Cost.ExplicitWrites, n, rep.Cost.Assumption)
		}
	}
	wantWrites(day1, 720, "day ttl=1")
	wantWrites(day24, 30, "day ttl=24")
	wantWrites(hour24, 720, "hour ttl=24")
	expDay1 := scenarioCents(t, day1.Cost, "explicit")
	expDay24 := scenarioCents(t, day24.Cost, "explicit")
	if expDay24 > expDay1 {
		t.Fatalf("day explicit ttl=24 (%d¢) > ttl=1 (%d¢) — longer TTL must not cost more", expDay24, expDay1)
	}
	expHour1 := scenarioCents(t, hour1.Cost, "explicit")
	expHour24 := scenarioCents(t, hour24.Cost, "explicit")
	if expHour1 < expHour24 {
		t.Fatalf("hour explicit ttl=1 (%d¢) < ttl=24 (%d¢)", expHour1, expHour24)
	}
	for _, rec := range []struct {
		label string
		rep   report.Report
	}{{"day1", day1}, {"day24", day24}, {"hour1", hour1}, {"hour24", hour24}} {
		if !strings.Contains(rec.rep.Cost.Assumption, "токено-час") {
			t.Fatalf("%s assumption missing token-hour units: %s", rec.label, rec.rep.Cost.Assumption)
		}
	}
}

func TestP2_BogusVolatileEvery(t *testing.T) {
	_, err := Run([]byte(`{"a":1}`+"\n"+`{"a":1}`), Options{VolatileEvery: "bogus", Prices: pricesFile(t)})
	if err == nil || !strings.Contains(err.Error(), "допустимо") {
		t.Fatalf("err=%v", err)
	}
}

func TestU2_CyrillicOffsetChars(t *testing.T) {
	a := `{"contents":[{"role":"user","parts":[{"text":"Привет мир"}]}]}`
	b := `{"contents":[{"role":"user","parts":[{"text":"Привет мир!"}]}]}`
	rep, err := Run([]byte(a+"\n"+b), Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Divergence.OffsetChars <= 0 {
		t.Fatalf("offsetChars=%d", rep.Divergence.OffsetChars)
	}
	if rep.Divergence.Offset <= rep.Divergence.OffsetChars {
		t.Fatalf("expected byte offset %d > rune offset %d", rep.Divergence.Offset, rep.Divergence.OffsetChars)
	}
	rb := []rune(b)
	if rep.Divergence.OffsetB >= len(rb) || rb[rep.Divergence.OffsetB] != '!' {
		t.Fatalf("offsetB=%d char=%q", rep.Divergence.OffsetB, string(rb[min(rep.Divergence.OffsetB, len(rb)-1)]))
	}
}

func TestFixturesMinTokens(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	skip := map[string]bool{"below-minimum.jsonl": true}
	for _, f := range files {
		base := filepath.Base(f)
		if skip[base] {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := Run(b, Options{Model: "gemini-4-hydrogen", Prices: pricesFile(t)})
		if err != nil {
			t.Fatal(err)
		}
		total := rep.Prefix.StableTokens + rep.Prefix.VolatileTokens
		if total < 7000 {
			t.Fatalf("%s total tokens %d < 7000", base, total)
		}
	}
}
