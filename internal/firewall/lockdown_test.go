package firewall

import (
	"bytes"
	"context"
	"testing"

	"git.juzo.io/juzo/hashi/internal/secrets"
	"git.juzo.io/juzo/hashi/internal/services"
	"git.juzo.io/juzo/hashi/internal/settings"
	"git.juzo.io/juzo/hashi/internal/store/db"
	"git.juzo.io/juzo/hashi/internal/vault"
)

// 06 §19: Level 1 closes every public stream port, Level 2 every port forward; Off renders the exact table from before,
// so background sync builds the closed state while a level is on and nothing reopens by itself.
func TestLockdownClosesPorts(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	v, _ := vault.New(bytes.Repeat([]byte{7}, vault.KeySize), 1)
	rec, _ := v.Seal(vault.Service, "dns.token", secrets.New("t"))
	if err := e.st.Q.InsertSecret(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := e.st.Q.InsertDNSProvider(ctx, db.InsertDNSProviderParams{ID: "p1", Name: "hetzner", Type: "hetzner", DefaultTtl: 3600,
		TokenSecretID: rec.ID, Health: "healthy", CreatedAt: 1, UpdatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.Q.InsertDNSZone(ctx, db.InsertDNSZoneParams{ID: "z1", ProviderID: "p1", ProviderZoneID: "1", Name: "example.com", ZoneTtl: 3600, CreatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	h, err := e.m.Save(ctx, "admin", "", "", managedInput(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.Validate(ctx, h.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.m.ConfirmOwnership(ctx, "admin", "", h.ID); err != nil {
		t.Fatal(err)
	}
	for _, s := range []services.Service{
		{Name: "wiki", Slug: "wiki", Kind: services.KindHTTP, DomainMode: services.ModeSubdomain, HostName: "wiki.example.com",
			Enabled: true, Target: services.Target{Address: "10.32.0.20", Port: 80}},
		{Name: "game", Slug: "game", Kind: services.KindTCP, DomainMode: services.ModeSubdomain, HostName: "game.example.com",
			Enabled: true, PublicPort: 25565, Target: services.Target{Address: "10.32.0.20", Port: 25565}},
		{Name: "voice", Slug: "voice", Kind: services.KindUDP, DomainMode: services.ModeSubdomain, HostName: "voice.example.com",
			Enabled: true, PublicPort: 9987, Target: services.Target{Address: "10.32.0.20", Port: 9987}},
	} {
		if _, err := services.Create(ctx, e.st.Q, s, now); err != nil {
			t.Fatal(err)
		}
	}
	level := func(l int) {
		t.Helper()
		if err := settings.Put(ctx, e.st.Q, settings.Lockdown{Level: l}); err != nil {
			t.Fatal(err)
		}
	}
	published := func() map[int]bool {
		t.Helper()
		ps, err := e.m.ports(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[int]bool{}
		for _, p := range ps {
			out[p.Port] = true
		}
		return out
	}
	table := func() []byte {
		t.Helper()
		d, err := e.m.Rendered(ctx, h.ID)
		if err != nil {
			t.Fatal(err)
		}
		return d.Table
	}
	before := table()
	if p := published(); !p[80] || !p[443] || !p[25565] || !p[9987] {
		t.Fatalf("off: %v", p)
	}
	level(settings.LockdownSignIn)
	if p := published(); !p[80] || !p[443] || p[25565] || p[9987] {
		t.Fatalf("level 1 keeps 80/443 only: %v", p)
	}
	level(settings.LockdownClosed)
	if p := published(); len(p) != 0 {
		t.Fatalf("level 2 closes every port forward: %v", p)
	}
	if bytes.Equal(table(), before) {
		t.Fatal("level 2 rendered the same table")
	}
	level(settings.LockdownOff)
	if !bytes.Equal(table(), before) {
		t.Fatal("off must render the table from before, byte for byte")
	}
}
