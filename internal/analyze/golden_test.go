package analyze

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cachelab/cachelab/internal/diff"
	"github.com/cachelab/cachelab/internal/report"
)

var updateGoldens = flag.Bool("update", false, "update golden files")

type goldenCase struct {
	Name         string
	File         string
	Model        string
	Every        string
	Mode         diff.Mode
	WantKind     string
	WantPasses   bool
	WantRec      bool
	ReasonSubstr string
}

func TestGolden(t *testing.T) {
	pr := pricesFile(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	cases := []goldenCase{
		{Name: "append-hydrogen", File: "append-only.jsonl", Model: "gemini-4-hydrogen", WantKind: "append_only", WantPasses: true, WantRec: false},
		{Name: "append-flash", File: "append-only.jsonl", Model: "gemini-3.8-flash", WantKind: "append_only", WantPasses: true, WantRec: false},
		{Name: "mid-flash", File: "mid-conversation-system.jsonl", Model: "gemini-3.8-flash", WantKind: "mid_conversation_system", WantPasses: true, WantRec: false, ReasonSubstr: "почините префикс"},
		{Name: "volatile-date", File: "volatile-prefix.jsonl", Model: "gemini-3.8-flash", WantKind: "volatile_literal_in_prefix", WantPasses: true, WantRec: false},
		{Name: "volatile-id-request", File: "volatile-id.jsonl", Model: "gemini-3.8-flash", Every: "request", WantKind: "volatile_literal_in_prefix", WantPasses: true, WantRec: false},
		{Name: "below-min", File: "below-minimum.jsonl", Model: "gemini-2.5-flash", WantKind: "below_min_tokens", WantPasses: false, WantRec: false},
		{Name: "whitespace-raw", File: filepath.Join("tiny", "whitespace-only.jsonl"), Model: "gemini-4-hydrogen", Mode: diff.ModeRaw, WantKind: "whitespace_only", WantPasses: false, WantRec: false},
		{Name: "single", File: filepath.Join("tiny", "single.jsonl"), Model: "gemini-4-hydrogen", WantKind: "insufficient_data", WantPasses: false, WantRec: false},
	}
	dir := filepath.Join("..", "..", "testdata", "golden")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		c := c
		t.Run(c.Name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("..", "..", "testdata", c.File))
			if err != nil {
				t.Fatal(err)
			}
			mode := c.Mode
			if mode == "" {
				mode = diff.ModeStructural
			}
			rep, err := Run(b, Options{
				Model: c.Model, Mode: mode, Prices: pr, VolatileEvery: c.Every,
				Now: now, Version: "0.1.0", RequestsPerMonth: 10000, TTLHours: 1,
			})
			if err != nil {
				t.Fatal(err)
			}
			if rep.Divergence.Kind != c.WantKind {
				t.Fatalf("kind=%s want %s expl=%s", rep.Divergence.Kind, c.WantKind, rep.Divergence.Explanation)
			}
			if rep.Thresholds.Passes != c.WantPasses {
				t.Fatalf("passes=%v want %v tokens=%d min=%d", rep.Thresholds.Passes, c.WantPasses, rep.Prefix.StableTokens, rep.Thresholds.MinimumTokens)
			}
			if rep.ExplicitVerdict.Recommended != c.WantRec {
				t.Fatalf("recommended=%v reason=%s", rep.ExplicitVerdict.Recommended, rep.ExplicitVerdict.Reason)
			}
			if c.ReasonSubstr != "" && !bytes.Contains([]byte(rep.ExplicitVerdict.Reason), []byte(c.ReasonSubstr)) {
				t.Fatalf("reason=%s want substr %s", rep.ExplicitVerdict.Reason, c.ReasonSubstr)
			}
			if c.Name == "volatile-id-request" {
				h := parseHit(t, rep, "implicit")
				if h != 0 {
					t.Fatalf("h=%v want 0", h)
				}
			}
			got, err := report.ToJSON(rep)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, c.Name+".json")
			if *updateGoldens {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run go test ./internal/analyze -update): %v", path, err)
			}
			var gotV, wantV map[string]json.RawMessage
			if err := json.Unmarshal(got, &gotV); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(want, &wantV); err != nil {
				t.Fatal(err)
			}
			for _, k := range []string{"divergence", "thresholds", "explicitVerdict", "cost", "prefix"} {
				if !bytes.Equal(gotV[k], wantV[k]) {
					t.Fatalf("%s mismatch\ngot  %s\nwant %s", k, gotV[k], wantV[k])
				}
			}
		})
	}
}
