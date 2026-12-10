package collect

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"
)

func ingestTransport() *http.Transport {
	want := pinHex()
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if want == "" {
				return nil
			}
			if len(rawCerts) == 0 {
				return errors.New("tls: empty")
			}
			sum := sha256.Sum256(rawCerts[0])
			if hex.EncodeToString(sum[:]) != want {
				return fmt.Errorf("tls: mismatch")
			}
			return nil
		},
	}
	return &http.Transport{TLSClientConfig: cfg, ForceAttemptHTTP2: true}
}

func defaultClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second, Transport: ingestTransport()}
}
