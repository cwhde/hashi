package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"git.juzo.io/juzo/hashi/internal/audit"
	"git.juzo.io/juzo/hashi/internal/auth"
	"git.juzo.io/juzo/hashi/internal/clientip"
	"git.juzo.io/juzo/hashi/internal/edge"
	"git.juzo.io/juzo/hashi/internal/httpapi/gen"
	"git.juzo.io/juzo/hashi/internal/ipsets"
	"git.juzo.io/juzo/hashi/internal/rules"
	"git.juzo.io/juzo/hashi/internal/secrets"
	"git.juzo.io/juzo/hashi/internal/services"
	"git.juzo.io/juzo/hashi/internal/settings"
	"git.juzo.io/juzo/hashi/internal/store"
	"git.juzo.io/juzo/hashi/internal/store/db"
	"git.juzo.io/juzo/hashi/internal/store/storetest"
	"git.juzo.io/juzo/hashi/internal/vault"
)

type lockdownEnv struct {
	st    *store.Store
	s     *Server
	srv   *httptest.Server
	cache *LockdownCache
}

// newLockdownEnv: an app whose rule set lets everyone in (allow all, fallback none), Hashi's admin service, the
// sign-in provider's own service, and a default provider.
func newLockdownEnv(t *testing.T, withProvider bool) lockdownEnv {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	al := audit.New([]byte("k"))
	v, _ := vault.New(bytes.Repeat([]byte{7}, vault.KeySize), 1)
	if err := settings.Put(ctx, st.Q, settings.General{RootDomain: "example.com", AdminDomain: "hashi.example.com",
		InternalURL: "http://192.0.2.5:3340", SyncIntervalSeconds: 3600, TrustedProxies: []string{}}); err != nil {
		t.Fatal(err)
	}
	rec, _ := v.Seal(vault.Service, "dns.token", secrets.New("t"))
	_ = st.Q.InsertSecret(ctx, rec)
	_ = st.Q.InsertDNSProvider(ctx, db.InsertDNSProviderParams{ID: "p1", Name: "h", Type: "hetzner", DefaultTtl: 3600,
		TokenSecretID: rec.ID, Health: "healthy", CreatedAt: 1, UpdatedAt: 1})
	_ = st.Q.InsertDNSZone(ctx, db.InsertDNSZoneParams{ID: "z1", ProviderID: "p1", ProviderZoneID: "1", Name: "example.com", CreatedAt: 1})
	now := time.Now()
	app, err := services.Create(ctx, st.Q, services.Service{Name: "app", Slug: "app", Kind: services.KindHTTP,
		DomainMode: services.ModeSubdomain, HostName: "app.example.com", Enabled: true,
		Target: services.Target{Address: "192.0.2.20", Port: 8080}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services.Create(ctx, st.Q, services.Service{Name: "sso", Slug: "sso", Kind: services.KindHTTP,
		DomainMode: services.ModeSubdomain, HostName: "sso.example.com", Enabled: true,
		Target: services.Target{Address: "192.0.2.21", Port: 9011}}, now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := services.EnsureSystem(ctx, st.Q, now); err != nil {
		t.Fatal(err)
	}
	if err := rules.EnsureRoots(ctx, st.Q, now); err != nil {
		t.Fatal(err)
	}
	g, _ := rules.Load(ctx, st.R)
	all, _ := st.R.GetIPSetBySystemKey(ctx, sql.NullString{String: ipsets.SystemAll, Valid: true})
	for _, rs := range g {
		if rs.Kind == rules.KindServiceRoot && !strings.HasPrefix(rs.ServiceID, "-") {
			entries := []rules.Entry{{Type: rules.EntryItem, AppliesTo: all.ID, Action: rules.ActionNone, Enabled: true}}
			if rs.ServiceID == app.ID {
				if err := rules.PutEntries(ctx, st.Q, rs.ID, entries, rules.ActionNone, false, now); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if withProvider {
		sec, _ := v.Seal(vault.Service, "oidc:p1", secrets.New("s"))
		if err := st.Tx(ctx, func(q *db.Queries) error {
			if err := q.InsertSecret(ctx, sec); err != nil {
				return err
			}
			return q.InsertOIDCProvider(ctx, db.InsertOIDCProviderParams{ID: "p1", Name: "SSO", Issuer: "https://sso.example.com/",
				ClientID: "c", SecretID: sec.ID, Scopes: "openid", IsDefault: 1})
		}); err != nil {
			t.Fatal(err)
		}
	}
	sets := ipsets.NewService(st, al, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	eng := edge.NewEngine(st, sets, slog.Default())
	eng.UseOwn(func(context.Context) ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix(ownClient + "/32")}, nil
	})
	if err := eng.Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	cache := &LockdownCache{}
	s := &Server{Store: st, Audit: al, Vault: v, Sessions: auth.NewManager(st, al, []byte("csrf")), Edge: eng,
		SSO: edge.NewSSO(st, v, http.DefaultClient, time.Now), Lockdown: cache, Settings: settings.New(st),
		IP: clientip.New([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	s.Settings.Subscribe(func(c settings.Category) {
		if l, ok := c.(settings.Lockdown); ok {
			cache.Set(l)
		}
	})
	srv := httptest.NewServer(s.Handler(http.NewServeMux()))
	t.Cleanup(srv.Close)
	return lockdownEnv{st: st, s: s, srv: srv, cache: cache}
}

// forward asks forward auth about one request from client.
func (e lockdownEnv) forward(t *testing.T, client, host string, browser bool, cookie string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+forwardAuthPath, nil)
	req.Header.Set("X-Forwarded-For", client)
	req.Header.Set("X-Forwarded-Host", host)
	req.Header.Set("X-Forwarded-Uri", "/")
	req.Header.Set("X-Forwarded-Method", http.MethodGet)
	if browser {
		req.Header.Set("Accept", "text/html")
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: edge.CookieSession, Value: cookie})
	}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

const (
	publicClient  = "198.51.100.7"
	privateClient = "10.0.0.5"
	netbirdClient = "100.64.0.9"
	// ownClient stands for a firewall host's public address or one in its host-access sets.
	ownClient = "203.0.113.44"
)

// 06 §19.5, Level 1: a public request without an edge session reaches no app, even one whose rules allow everyone;
// private sources, the admin's own addresses and signed-in public requests pass; Hashi's admin and the sign-in provider stay reachable.
func TestLockdownLevel1NeedsSignIn(t *testing.T) {
	e := newLockdownEnv(t, true)
	if code, _ := e.forward(t, publicClient, "app.example.com", false, ""); code != http.StatusNoContent {
		t.Fatalf("off: %d", code)
	}
	for _, level := range []int{settings.LockdownSignIn, settings.LockdownClosed} {
		e.cache.Set(settings.Lockdown{Level: level})
		if code, loc := e.forward(t, publicClient, "app.example.com", true, ""); code != http.StatusFound ||
			!strings.HasPrefix(loc, "https://hashi.example.com"+edgeLoginPath) {
			t.Fatalf("level %d, public browser: %d %q", level, code, loc)
		}
		if code, _ := e.forward(t, publicClient, "app.example.com", false, ""); code != http.StatusUnauthorized {
			t.Fatalf("level %d, public API client: %d", level, code)
		}
		for _, c := range []string{privateClient, netbirdClient, ownClient} {
			if code, _ := e.forward(t, c, "app.example.com", false, ""); code != http.StatusNoContent {
				t.Fatalf("level %d, private %s: %d", level, c, code)
			}
		}
		if code, _ := e.forward(t, publicClient, "app.example.com", false, e.s.SSO.MonitorCookie()); code != http.StatusNoContent {
			t.Fatalf("level %d, signed in: %d", level, code)
		}
		if code, _ := e.forward(t, publicClient, "app.example.com", false, "forged"); code != http.StatusUnauthorized {
			t.Fatalf("level %d, a cookie that is no session: %d", level, code)
		}
		if code, _ := e.forward(t, publicClient, "hashi.example.com", true, ""); code != http.StatusNoContent {
			t.Fatalf("level %d, Hashi's admin: %d", level, code)
		}
		if code, _ := e.forward(t, publicClient, "sso.example.com", true, ""); code == http.StatusUnauthorized || code == http.StatusFound {
			t.Fatalf("level %d, the sign-in provider's own service: %d", level, code)
		}
	}
	e.cache.Set(settings.Lockdown{})
	if code, _ := e.forward(t, publicClient, "app.example.com", false, ""); code != http.StatusNoContent {
		t.Fatalf("off again: %d", code)
	}
}

// 06 §19.3, §19.5: Level 2 is refused from a public source and applies from a private one; Level 1 needs a default
// sign-in provider; Off works from anywhere. Every switch is audited.
func TestLockdownSwitch(t *testing.T) {
	ctx := context.Background()
	from := func(addr string) context.Context {
		return context.WithValue(ctx, ctxKey{}, &request{ip: netip.MustParseAddr(addr)})
	}
	put := func(e lockdownEnv, addr string, level int) (gen.PutLockdownResponseObject, error) {
		return e.s.PutLockdown(from(addr), gen.PutLockdownRequestObject{Body: &gen.PutLockdownJSONRequestBody{Level: gen.LockdownInputLevel(level)}})
	}
	stored := func(e lockdownEnv) int {
		v, err := settings.Get[settings.Lockdown](ctx, e.st.R)
		if err != nil {
			t.Fatal(err)
		}
		return v.Level
	}

	none := newLockdownEnv(t, false)
	if _, err := put(none, privateClient, settings.LockdownSignIn); err == nil || stored(none) != 0 {
		t.Fatalf("Level 1 without a sign-in provider: %v", err)
	}

	e := newLockdownEnv(t, true)
	if _, err := put(e, publicClient, settings.LockdownClosed); err == nil || stored(e) != 0 {
		t.Fatalf("Level 2 from a public source: %v", err)
	}
	r, err := put(e, publicClient, settings.LockdownSignIn)
	if err != nil || stored(e) != 1 || r.(gen.PutLockdown200JSONResponse).Lockdown.PrivateSource {
		t.Fatalf("Level 1 from a public source: %+v %v", r, err)
	}
	if code, _ := e.forward(t, publicClient, "app.example.com", false, ""); code != http.StatusUnauthorized {
		t.Fatalf("the switch reached forward auth: %d", code)
	}
	if _, err := put(e, privateClient, settings.LockdownClosed); err != nil || stored(e) != 2 {
		t.Fatalf("Level 2 from a private source: %v", err)
	}
	if _, err := put(e, publicClient, settings.LockdownOff); err != nil || stored(e) != 0 {
		t.Fatalf("off from a public source: %v", err)
	}
	g, err := e.s.GetLockdown(from(netbirdClient), gen.GetLockdownRequestObject{})
	if body := g.(gen.GetLockdown200JSONResponse); err != nil || !body.PrivateSource || !body.SignInReady || body.Level != 0 {
		t.Fatalf("get: %+v %v", body, err)
	}
	events, err := e.st.R.ListAuditEvents(ctx, db.ListAuditEventsParams{Lim: 50})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range events {
		if ev.Action == "lockdown.switched" {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("%d lockdown audit events, want 3", n)
	}
}
