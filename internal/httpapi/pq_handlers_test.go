package httpapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"testing"

	"git.juzo.io/juzo/hashi/internal/httpapi/gen"
	"git.juzo.io/juzo/hashi/internal/pq"
	"git.juzo.io/juzo/hashi/internal/secrets"
	"git.juzo.io/juzo/hashi/internal/store/db"
	"git.juzo.io/juzo/hashi/internal/store/storetest"
	"git.juzo.io/juzo/hashi/internal/vault"
)

// Each connection that talked shows its last key exchange; a sign-in provider takes its issuer host's entry.
func TestConnectionsPostQuantum(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	v, _ := vault.New(bytes.Repeat([]byte{7}, vault.KeySize), 1)
	sec, err := v.Seal(vault.Service, "oidc:p1", secrets.New("s"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Tx(ctx, func(q *db.Queries) error {
		if err := q.InsertSecret(ctx, sec); err != nil {
			return err
		}
		return q.InsertOIDCProvider(ctx, db.InsertOIDCProviderParams{ID: "p1", Name: "SSO", Issuer: "https://sso.example.com",
			ClientID: "c", SecretID: sec.ID, Scopes: "openid"})
	}); err != nil {
		t.Fatal(err)
	}
	seen := pq.NewSeen()
	seen.Record(pq.KeyDNS, &tls.ConnectionState{CurveID: tls.X25519MLKEM768})
	seen.Record(pq.KeyAdGuard+"a1", &tls.ConnectionState{CurveID: tls.X25519})
	seen.Record(pq.KeySignInHost+"sso.example.com", &tls.ConnectionState{CurveID: tls.CurveP256})
	r, err := (&Server{Store: st, PQ: seen}).GetConnectionsPostQuantum(ctx, gen.GetConnectionsPostQuantumRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range r.(gen.GetConnectionsPostQuantum200JSONResponse).Connections {
		got[c.Key] = c.PostQuantum
	}
	if len(got) != 3 || !got["dns"] || got["adguard:a1"] || got["signin:p1"] {
		t.Fatalf("got %v", got)
	}
}
