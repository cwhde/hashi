package pq

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A server that can't do ML-KEM is still reached (outbound is a preference) and the connection is marked; one that
// can is marked post-quantum.
func TestRecordsWhatTheServerOffered(t *testing.T) {
	seen := NewSeen()
	for key, curves := range map[string][]tls.CurveID{"classical": {tls.X25519}, "pq": nil} {
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		srv.TLS = &tls.Config{CurvePreferences: curves}
		srv.StartTLS()
		defer srv.Close()
		c := Wrap(srv.Client(), seen, Fixed(key))
		resp, err := c.Get(srv.URL)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		_ = resp.Body.Close()
	}
	if got := seen.All(); len(got) != 2 || got["classical"] || !got["pq"] {
		t.Fatalf("seen = %v", got)
	}
}
