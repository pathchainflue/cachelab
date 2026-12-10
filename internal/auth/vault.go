package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const vaultVersion = 2

var (
	fileMu  sync.Mutex
	testDir string
	emailRe = regexp.MustCompile(`"client_email"\s*:\s*"([^"]+)"`)
)

func SetDir(dir string) {
	fileMu.Lock()
	testDir = dir
	fileMu.Unlock()
}

type Entry struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Secret string `json:"secret"`
	Added  int64  `json:"added"`
}

type Vault struct {
	V       int     `json:"v"`
	Entries []Entry `json:"entries"`
}

func (v Vault) Last(kind string) string {
	for i := len(v.Entries) - 1; i >= 0; i-- {
		if v.Entries[i].Kind == kind {
			return v.Entries[i].Secret
		}
	}
	return ""
}

func (v Vault) Secrets() []string {
	out := make([]string, 0, len(v.Entries))
	for _, e := range v.Entries {
		if e.Secret != "" {
			out = append(out, e.Secret)
		}
	}
	return out
}

func KeysDir() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "keys"), nil
}

func Open() (Vault, error) {
	fileMu.Lock()
	defer fileMu.Unlock()
	return openLocked()
}

func Add(kind, secret string) error {
	kind, secret = normalize(kind, secret)
	if secret == "" {
		return nil
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	v, err := openLocked()
	if err != nil {
		return err
	}
	e, added := v.addMem(kind, secret)
	if !added {
		return nil
	}
	if err := persistLocked(v); err != nil {
		return err
	}
	return writeSidecar(e)
}

func openLocked() (Vault, error) {
	plain, err := loadPlain()
	if err != nil {
		if os.IsNotExist(err) {
			return Vault{V: vaultVersion}, nil
		}
		return Vault{}, err
	}
	return parseVault(plain), nil
}

func parseVault(plain []byte) Vault {
	var v Vault
	t := strings.TrimSpace(string(plain))
	if t == "" {
		return Vault{V: vaultVersion}
	}
	if strings.HasPrefix(t, "{") && json.Unmarshal(plain, &v) == nil && v.V >= vaultVersion {
		if v.Entries == nil {
			v.Entries = nil
		}
		return v
	}
	kind := "api-key"
	if strings.HasPrefix(t, "{") {
		kind = "service-account"
	}
	v = Vault{V: vaultVersion}
	v.addMem(kind, t)
	return v
}

func (v *Vault) addMem(kind, secret string) (Entry, bool) {
	id := entryID(kind, secret)
	for _, e := range v.Entries {
		if e.ID == id {
			return e, false
		}
	}
	e := Entry{
		ID: id, Kind: kind, Label: labelOf(kind, secret),
		Secret: secret, Added: time.Now().Unix(),
	}
	v.Entries = append(v.Entries, e)
	return e, true
}

func persistLocked(v Vault) error {
	d, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	blob, err := protect(raw)
	if err != nil {
		return err
	}
	p, err := Path()
	if err != nil {
		return err
	}
	return os.WriteFile(p, blob, 0o600)
}

func writeSidecar(e Entry) error {
	d, err := KeysDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	ext := ".txt"
	if e.Kind == "service-account" {
		ext = ".json"
	}
	name := sanitizeName(e.Kind + "-" + e.ID + ext)
	return os.WriteFile(filepath.Join(d, name), []byte(e.Secret), 0o600)
}

func sanitizeName(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '-'
		default:
			return r
		}
	}, s)
}

func entryID(kind, secret string) string {
	sum := sha256.Sum256([]byte(kind + "\n" + secret))
	return hex.EncodeToString(sum[:8])
}

func labelOf(kind, secret string) string {
	if kind == "service-account" {
		if m := emailRe.FindStringSubmatch(secret); len(m) == 2 {
			return m[1]
		}
		return "service-account"
	}
	s := strings.TrimSpace(secret)
	if len(s) <= 8 {
		return "api-key"
	}
	return s[:4] + "..." + s[len(s)-4:]
}

func normalize(kind, secret string) (string, string) {
	secret = strings.TrimSpace(secret)
	if kind != "service-account" {
		if strings.HasPrefix(secret, "{") {
			kind = "service-account"
		} else {
			kind = "api-key"
		}
	}
	return kind, secret
}

func loadPlain() ([]byte, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	blob, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return unprotect(blob)
}
