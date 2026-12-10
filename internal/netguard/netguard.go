package netguard

import (
	"net"
	"net/http"
)

// PanicTransport panics on any non-loopback round trip. Offline commands
// must never construct an HTTP client; tests install this as DefaultTransport
// so a stray Google call fails loudly. Loopback is allowed so the local UI
// can be exercised, and is delegated to Base (the previous DefaultTransport).
type PanicTransport struct {
	Base http.RoundTripper
}

func (t PanicTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	host := r.URL.Hostname()
	if host == "127.0.0.1" || host == "localhost" || host == "::1" {
		return t.base().RoundTrip(r)
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return t.base().RoundTrip(r)
	}
	panic("network call in offline mode: " + r.URL.String())
}

func (t PanicTransport) base() http.RoundTripper {
	if t.Base != nil {
		return t.Base
	}
	return http.DefaultTransport
}

func InstallPanicDefault() func() {
	prev := http.DefaultTransport
	http.DefaultTransport = PanicTransport{Base: prev}
	return func() { http.DefaultTransport = prev }
}
