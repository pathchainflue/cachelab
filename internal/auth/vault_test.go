package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultCollectsUniqueKeys(t *testing.T) {
	dir := t.TempDir()
	SetDir(dir)
	t.Cleanup(func() { SetDir("") })

	if err := Add("api-key", "AIzaSyTESTKEYONE0123456789abcd"); err != nil {
		t.Fatal(err)
	}
	if err := Add("api-key", "AIzaSyTESTKEYTWO0123456789efgh"); err != nil {
		t.Fatal(err)
	}
	sa := `{"type":"service_account","client_email":"bot@ex.iam.gserviceaccount.com","private_key":"x"}`
	if err := Add("service-account", sa); err != nil {
		t.Fatal(err)
	}
	if err := Add("api-key", "AIzaSyTESTKEYONE0123456789abcd"); err != nil {
		t.Fatal(err)
	}

	v, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Entries) != 3 {
		t.Fatalf("entries %d want 3", len(v.Entries))
	}
	if v.Last("api-key") != "AIzaSyTESTKEYTWO0123456789efgh" {
		t.Fatalf("last api %q", v.Last("api-key"))
	}
	if !strings.Contains(v.Last("service-account"), "bot@ex.iam.gserviceaccount.com") {
		t.Fatalf("last sa %q", v.Last("service-account"))
	}

	kd, err := KeysDir()
	if err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(kd)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 3 {
		t.Fatalf("sidecar files %d want 3", len(ents))
	}
	foundSA := false
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(kd, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "bot@ex.iam.gserviceaccount.com") {
			foundSA = true
		}
	}
	if !foundSA {
		t.Fatal("sidecar missing service account")
	}

	if err := Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(kd); !os.IsNotExist(err) {
		t.Fatalf("keys dir still there: %v", err)
	}
}

func TestVaultMigratesLegacyBlob(t *testing.T) {
	dir := t.TempDir()
	SetDir(dir)
	t.Cleanup(func() { SetDir("") })

	legacy := []byte("AIzaSyLEGACYKEY0123456789zzzz")
	blob, err := protect(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, blob, 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if v.Last("api-key") != string(legacy) {
		t.Fatalf("migrated %q", v.Last("api-key"))
	}
}
