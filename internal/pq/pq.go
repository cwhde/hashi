// Package pq records which key exchange Hashi's outbound connections to systems it doesn't run ended up with
// (invariant 23): they prefer post-quantum, fall back only because the other side can't, and the connection shows it.
package pq

import (
	"crypto/tls"
	"net/http"
	"sync"
)

// PostQuantum reports whether a TLS key exchange is post-quantum (a pure ML-KEM or a hybrid with one).
func PostQuantum(id tls.CurveID) bool {
	switch id {
	case tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024, tls.MLKEM1024:
		return true
	}
	return false
}

// Seen keeps the last key exchange per connection key, in memory: after a restart a connection is unknown until it
// talks again.
type Seen struct {
	mu sync.Mutex
	m  map[string]bool
}

// NewSeen returns an empty record.
func NewSeen() *Seen { return &Seen{m: map[string]bool{}} }

// Record notes one finished handshake under key. Plain HTTP (no TLS) is not recorded.
func (s *Seen) Record(key string, cs *tls.ConnectionState) {
	if s == nil || cs == nil || key == "" {
		return
	}
	s.mu.Lock()
	s.m[key] = PostQuantum(cs.CurveID)
	s.mu.Unlock()
}

// All returns every recorded key with whether its last handshake was post-quantum.
func (s *Seen) All() map[string]bool {
	out := map[string]bool{}
	if s == nil {
		return out
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.m {
		out[k] = v
	}
	return out
}

// Transport records each response's handshake under key(request). A nil Base is http.DefaultTransport.
type Transport struct {
	Base http.RoundTripper
	Seen *Seen
	Key  func(*http.Request) string
}

// RoundTrip sends the request and records the handshake of the connection that answered.
func (t Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	resp, err := base.RoundTrip(r)
	if err == nil && resp.TLS != nil && t.Key != nil {
		t.Seen.Record(t.Key(r), resp.TLS)
	}
	return resp, err
}

// Keys the Connections page reads (one per row kind; AdGuard and sign-in rows add their own part).
const (
	KeyDNS        = "dns"
	KeyGeoIP      = "geoip"
	KeyAdGuard    = "adguard:"     // + connection id
	KeySignInHost = "signin-host:" // + the provider's host name; the API maps it to the provider
)

// Fixed is a Key that files every request under one key.
func Fixed(key string) func(*http.Request) string { return func(*http.Request) string { return key } }

// ByHost files requests under prefix + the request's host name.
func ByHost(prefix string) func(*http.Request) string {
	return func(r *http.Request) string { return prefix + r.URL.Hostname() }
}

// Wrap returns a copy of c whose transport records under key. A nil c is a client with no timeout.
func Wrap(c *http.Client, s *Seen, key func(*http.Request) string) *http.Client {
	out := &http.Client{}
	if c != nil {
		*out = *c //nolint:govet // copying the client's settings, not a lock
	}
	out.Transport = Transport{Base: out.Transport, Seen: s, Key: key}
	return out
}
