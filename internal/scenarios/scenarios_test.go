package scenarios

import (
	"os"
	"testing"

	"github.com/cachelab/cachelab/internal/analyze"
	"github.com/cachelab/cachelab/internal/prices"
)

func TestWantKindVerdict(t *testing.T) {
	raw, err := os.ReadFile("../../prices.json")
	if err != nil {
		t.Fatal(err)
	}
	pr, err := prices.Load("", raw)
	if err != nil {
		t.Fatal(err)
	}
	td := os.DirFS("../../testdata")
	rows := RunOffline(td, analyze.Options{Model: "gemini-4-hydrogen", Prices: pr})
	if len(rows) == 0 {
		t.Fatal("no rows")
	}
	for _, r := range rows {
		if r.Verdict != "PASS" && r.Verdict != "FAIL" {
			t.Fatalf("%s verdict=%q", r.ID, r.Verdict)
		}
		if r.WantKind == "" {
			t.Fatalf("%s empty wantKind", r.ID)
		}
		if r.Kind == r.WantKind && r.Verdict != "PASS" {
			t.Fatalf("%s kind matches want but verdict=%s", r.ID, r.Verdict)
		}
		if r.Kind != r.WantKind && r.Verdict != "FAIL" {
			t.Fatalf("%s kind=%s want=%s verdict=%s", r.ID, r.Kind, r.WantKind, r.Verdict)
		}
	}
}
