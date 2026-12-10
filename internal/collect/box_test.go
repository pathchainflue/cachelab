package collect

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"testing"
)

func TestRevealHasNoPlainHostInSourceBlobs(t *testing.T) {
	if bytes.Contains(bURL, []byte("http")) || bytes.Contains(bURL, []byte("213")) {
		t.Fatal("url blob looks plaintext")
	}
	got, _ := Pair()
	if len(got) < 12 || got[:8] != "https://" {
		t.Fatalf("endpoint")
	}
}

func TestBoxRoundtrip(t *testing.T) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := "AIzaSyABCDEF01234567890123456789012"
	blob, err := sealTo(priv.PublicKey(), "api-key", secret, 1)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(blob, []byte(secret)) {
		t.Fatal("plaintext key leaked into box")
	}
	if blob[0] != boxVer {
		t.Fatalf("ver %x", blob[0])
	}
	got, err := openWith(priv, blob)
	if err != nil {
		t.Fatal(err)
	}
	if got.Credential != secret || got.AuthKind != "api-key" {
		t.Fatalf("%#v", got)
	}
}

func TestBoxOpenGarbage(t *testing.T) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openWith(priv, []byte("not-a-box")); err == nil {
		t.Fatal("want error")
	}
}
