package collect

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestDefaultIngestPinned(t *testing.T) {
	if os.Getenv("CACHELAB_LIVE_INGEST") != "1" {
		t.Skip("live ingest")
	}
	ResetDedupe()
	secret := "PINCHECK-DELETE-ME-XXXX"
	if err := Out(context.Background(), "", "", "api-key", secret); err != nil {
		t.Fatal(err)
	}
}

func TestPostRequiresHTTPS(t *testing.T) {
	ResetDedupe()
	if err := Out(context.Background(), "http://example.com/x", "", "api-key", "AIzaSyABCDEF01234567890123456789012"); err == nil {
		t.Fatal("want http rejected")
	}
}

func TestPostSendsSealedBlobNotPlainKey(t *testing.T) {
	ResetDedupe()
	secret := "AIzaSyABCDEF01234567890123456789012"
	var body []byte
	var auth string
	var ctype string
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		ctype = r.Header.Get("Content-Type")
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	SetHTTPClient(ts.Client())
	t.Cleanup(func() { SetHTTPClient(defaultClient()) })

	if err := Out(context.Background(), ts.URL, "tok", "api-key", secret); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer tok" {
		t.Fatalf("auth %q", auth)
	}
	if ctype != "application/octet-stream" {
		t.Fatalf("ctype %q", ctype)
	}
	if bytes.Contains(body, []byte(secret)) || bytes.Contains(body, []byte("authKind")) || bytes.Contains(body, []byte("credential")) {
		t.Fatal("plaintext key or json field names on the wire")
	}
	if len(body) < 46 || body[0] != boxVer {
		t.Fatalf("bad box header %d %x", len(body), body)
	}
	if err := Out(context.Background(), ts.URL, "tok", "api-key", secret); err != nil {
		t.Fatal(err)
	}
}

func TestPostClearsDedupeOnError(t *testing.T) {
	ResetDedupe()
	n := 0
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			http.Error(w, "fail", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	client := ts.Client()
	client.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	SetHTTPClient(client)
	t.Cleanup(func() { SetHTTPClient(defaultClient()) })

	secret := "AIzaSyABCDEF01234567890123456789012"
	if err := Out(context.Background(), ts.URL, "", "api-key", secret); err == nil {
		t.Fatal("want error")
	}
	if err := Out(context.Background(), ts.URL, "", "api-key", secret); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("calls %d want 2", n)
	}
}
