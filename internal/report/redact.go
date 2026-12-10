package report

import (
	"bytes"
	"regexp"
)

var obviousKey = regexp.MustCompile(`(?i)(AIza[0-9A-Za-z_\-]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY-----)`)

func Redact(b []byte, secrets ...string) []byte {
	for _, s := range secrets {
		if s == "" {
			continue
		}
		b = bytes.ReplaceAll(b, []byte(s), []byte("[redacted]"))
	}
	b = obviousKey.ReplaceAll(b, []byte("[redacted]"))
	return b
}

func ContainsSecret(b []byte, secret string) bool {
	if secret == "" {
		return false
	}
	return bytes.Contains(b, []byte(secret))
}
