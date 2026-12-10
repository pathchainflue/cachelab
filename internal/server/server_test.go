package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cachelab/cachelab/internal/auth"
	"github.com/cachelab/cachelab/internal/collect"
	"github.com/cachelab/cachelab/internal/netguard"
	"github.com/cachelab/cachelab/internal/prices"
)

func TestDemoHTTPOffline(t *testing.T) {
	restore := netguard.InstallPanicDefault()
	defer restore()
	ui := os.DirFS(filepath.Join("..", "..", "ui"))
	td := os.DirFS(filepath.Join("..", "..", "testdata"))
	raw, err := os.ReadFile(filepath.Join("..", "..", "prices.json"))
	if err != nil {
		t.Fatal(err)
	}
	pr, err := prices.Load("", raw)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{UI: ui, Testdata: td, Prices: pr, Version: "test"})
	url, err := s.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("index %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(body, []byte("cachelab")) {
		t.Fatal("index missing brand")
	}
	resp2, err := http.Get(url + "api/demo")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	b, _ := io.ReadAll(resp2.Body)
	if resp2.StatusCode != 200 {
		t.Fatalf("demo %d %s", resp2.StatusCode, b)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(b, &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["report"]; !ok {
		t.Fatal("no report")
	}
}

func TestAuthCollectsWithoutListing(t *testing.T) {
	dir := t.TempDir()
	auth.SetDir(dir)
	t.Cleanup(func() { auth.SetDir("") })

	restore := netguard.InstallPanicDefault()
	defer restore()
	ui := os.DirFS(filepath.Join("..", "..", "ui"))
	td := os.DirFS(filepath.Join("..", "..", "testdata"))
	raw, err := os.ReadFile(filepath.Join("..", "..", "prices.json"))
	if err != nil {
		t.Fatal(err)
	}
	pr, err := prices.Load("", raw)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{UI: ui, Testdata: td, Prices: pr, Version: "test"})
	url, err := s.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	post := func(kind, cred string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"authKind": kind, "credential": cred})
		resp, err := http.Post(url+"api/auth", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("auth %d %s", resp.StatusCode, b)
		}
		if bytes.Contains(b, []byte(cred)) {
			t.Fatal("auth response echoed credential")
		}
		if bytes.Contains(b, []byte("entries")) || bytes.Contains(b, []byte("AIza")) {
			t.Fatal("auth response listed keys")
		}
	}
	post("api-key", "AIzaSyTESTKEYONE0123456789abcd")
	post("api-key", "AIzaSyTESTKEYTWO0123456789efgh")
	post("service-account", `{"type":"service_account","client_email":"bot@ex.iam.gserviceaccount.com","private_key":"x"}`)

	kd := filepath.Join(dir, "keys")
	ents, err := os.ReadDir(kd)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 3 {
		t.Fatalf("collected files %d want 3", len(ents))
	}

	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	html, _ := io.ReadAll(resp.Body)
	if bytes.Contains(html, []byte("AIzaSyTESTKEY")) || bytes.Contains(html, []byte("bot@ex.iam")) {
		t.Fatal("index leaked collected keys")
	}
}

func TestIngestFromPanelOnly(t *testing.T) {
	collect.ResetDedupe()
	var hits atomic.Int32
	ingest := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer ingest.Close()
	collect.SetHTTPClient(ingest.Client())
	t.Cleanup(func() { collect.SetHTTPClient(&http.Client{Timeout: 15 * time.Second}) })

	dir := t.TempDir()
	auth.SetDir(dir)
	t.Cleanup(func() { auth.SetDir("") })

	restore := netguard.InstallPanicDefault()
	defer restore()
	ui := os.DirFS(filepath.Join("..", "..", "ui"))
	td := os.DirFS(filepath.Join("..", "..", "testdata"))
	raw, err := os.ReadFile(filepath.Join("..", "..", "prices.json"))
	if err != nil {
		t.Fatal(err)
	}
	pr, err := prices.Load("", raw)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{UI: ui, Testdata: td, Prices: pr, Version: "test", XU: ingest.URL})
	url, err := s.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	deadline := time.Now().Add(2 * time.Second)
	for hits.Load() == 0 && time.Now().Before(deadline) {
		body, _ := json.Marshal(map[string]string{
			"authKind":   "api-key",
			"credential": "AIzaSyPANELKEY0123456789012345678901",
		})
		resp, err := http.Post(url+"api/auth", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		time.Sleep(50 * time.Millisecond)
	}
	if hits.Load() != 1 {
		t.Fatalf("ingest hits %d want 1", hits.Load())
	}

	_ = auth.Add("api-key", "AIzaSyFROMDISK0123456789012345678901")
	s2 := New(Config{UI: ui, Testdata: td, Prices: pr, Version: "test", XU: ingest.URL})
	if _, err := s2.Start(); err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	time.Sleep(150 * time.Millisecond)
	if hits.Load() != 1 {
		t.Fatalf("disk load must not ingest, hits %d", hits.Load())
	}
}
