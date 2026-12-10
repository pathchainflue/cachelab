package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cachelab/cachelab/internal/netguard"
	"github.com/cachelab/cachelab/internal/report"
)

func TestAnalyzeMidConversationJSON(t *testing.T) {
	restore := netguard.InstallPanicDefault()
	defer restore()
	var out, errb bytes.Buffer
	code := run([]string{"cachelab", "analyze", filepath.Join("testdata", "mid-conversation-system.jsonl"), "--json"}, strings.NewReader(""), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d stderr=%s stdout=%s", code, errb.String(), out.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.Divergence.Diverged || rep.Divergence.Kind != "mid_conversation_system" {
		t.Fatalf("diverged=%v kind=%s body=%s", rep.Divergence.Diverged, rep.Divergence.Kind, out.String())
	}
}

func TestAnalyzeAppendOnly(t *testing.T) {
	restore := netguard.InstallPanicDefault()
	defer restore()
	var out, errb bytes.Buffer
	code := run([]string{"cachelab", "analyze", filepath.Join("testdata", "append-only.jsonl")}, strings.NewReader(""), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
	if strings.Contains(out.String(), "diverged=true") {
		t.Fatalf("append-only reported a divergence:\n%s", out.String())
	}
}

func TestEmptyAndBrokenInput(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.jsonl")
	if err := os.WriteFile(empty, []byte("  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"cachelab", "analyze", empty}, strings.NewReader(""), &out, &errb); code != 2 {
		t.Fatalf("empty exit %d", code)
	}
	bad := filepath.Join(dir, "bad.jsonl")
	if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"cachelab", "analyze", bad}, strings.NewReader(""), &out, &errb); code != 2 {
		t.Fatalf("broken exit %d stderr=%s", code, errb.String())
	}
}

func TestKeyDoesNotLeak(t *testing.T) {
	secret := "SECRETKEY_9f3a7c_CACHELAB"
	dir := t.TempDir()
	p := filepath.Join(dir, "req.jsonl")
	body := `{"contents":[{"role":"user","parts":[{"text":"hello ` + secret + `"}]}]}` + "\n" +
		`{"contents":[{"role":"user","parts":[{"text":"hello ` + secret + `"}]},{"role":"user","parts":[{"text":"next"}]}]}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := run([]string{"cachelab", "analyze", p, "--json"}, strings.NewReader(""), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
	if bytes.Contains(out.Bytes(), []byte(secret)) {
		t.Fatal("prompt secret leaked into default JSON report")
	}
	if bytes.Contains(out.Bytes(), []byte("x-goog-api-key")) {
		t.Fatal("auth header leaked")
	}
	if report.ContainsSecret(out.Bytes(), secret) {
		t.Fatal("secret in report")
	}
}

func TestOfflineAnalyzeUsesNoNetwork(t *testing.T) {
	restore := netguard.InstallPanicDefault()
	defer restore()
	var out, errb bytes.Buffer
	code := run([]string{"cachelab", "analyze", filepath.Join("testdata", "append-only.jsonl"), "--json"}, strings.NewReader(""), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
}

func TestBogusVolatileEvery(t *testing.T) {
	restore := netguard.InstallPanicDefault()
	defer restore()
	var out, errb bytes.Buffer
	code := run([]string{"cachelab", "analyze", filepath.Join("testdata", "append-only.jsonl"), "--volatile-every=bogus"}, strings.NewReader(""), &out, &errb)
	if code != 2 {
		t.Fatalf("exit %d stderr=%s", code, errb.String())
	}
	if !strings.Contains(errb.String(), "допустимо") {
		t.Fatalf("stderr=%s", errb.String())
	}
}

func TestScenariosOffline(t *testing.T) {
	restore := netguard.InstallPanicDefault()
	defer restore()
	var out, errb bytes.Buffer
	code := run([]string{"cachelab", "scenarios", "--offline"}, strings.NewReader(""), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
	s := out.String()
	if !strings.Contains(s, "mid-conversation-system") {
		t.Fatalf("missing scenario table:\n%s", s)
	}
	if !strings.Contains(s, "THRESHOLD") {
		t.Fatalf("missing THRESHOLD column:\n%s", s)
	}
	lines := strings.Split(s, "\n")
	for _, line := range lines {
		if strings.Contains(line, "below-minimum") && strings.Contains(line, " hit ") {
			t.Fatalf("below-minimum reported hit:\n%s", line)
		}
	}
}

func TestKeyDoesNotLeakLiveFields(t *testing.T) {
	secret := "SECRETKEY_9f3a7c_CACHELAB"
	rep := report.Report{
		Tool:         report.Tool{Name: "cachelab", Version: "0.1.0"},
		Divergence:   report.Divergence{Explanation: "note " + secret},
		Live:         &report.Live{Note: "using " + secret, Ran: true},
		Warnings:     []string{secret},
		Formula:      secret,
	}
	for _, raw := range [][]byte{
		[]byte(report.ToHTML(rep)),
		[]byte(report.ToMarkdown(rep)),
		mustJSON(t, rep),
	} {
		red := report.Redact(raw, secret)
		if report.ContainsSecret(red, secret) {
			t.Fatalf("secret survived redact: %s", red)
		}
	}
}

func mustJSON(t *testing.T, r report.Report) []byte {
	t.Helper()
	b, err := report.ToJSON(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
