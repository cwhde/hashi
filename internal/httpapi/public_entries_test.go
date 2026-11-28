package httpapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"git.juzo.io/juzo/hashi/internal/appicons"
	"git.juzo.io/juzo/hashi/internal/audit"
	"git.juzo.io/juzo/hashi/internal/httpapi/gen"
	"git.juzo.io/juzo/hashi/internal/monitor"
	"git.juzo.io/juzo/hashi/internal/secrets"
	"git.juzo.io/juzo/hashi/internal/services"
	"git.juzo.io/juzo/hashi/internal/settings"
	"git.juzo.io/juzo/hashi/internal/store/db"
	"git.juzo.io/juzo/hashi/internal/store/storetest"
	"git.juzo.io/juzo/hashi/internal/vault"
)

var onePixel = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func entriesServer(t *testing.T) (*Server, context.Context) {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	if err := settings.Put(ctx, st.Q, settings.General{RootDomain: "example.com", AdminDomain: "hashi.example.com",
		InternalURL: "http://192.0.2.5:3340", SyncIntervalSeconds: 3600}); err != nil {
		t.Fatal(err)
	}
	v, _ := vault.New(bytes.Repeat([]byte{7}, vault.KeySize), 1)
	rec, _ := v.Seal(vault.Service, "dns.token", secrets.New("t"))
	if err := st.Q.InsertSecret(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := st.Q.InsertDNSProvider(ctx, db.InsertDNSProviderParams{ID: "p1", Name: "hetzner", Type: "hetzner", DefaultTtl: 3600,
		TokenSecretID: rec.ID, Health: "healthy", CreatedAt: 1, UpdatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if err := st.Q.InsertDNSZone(ctx, db.InsertDNSZoneParams{ID: "z1", ProviderID: "p1", ProviderZoneID: "1", Name: "example.com", ZoneTtl: 3600, CreatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := services.EnsureSystem(ctx, st.Q, time.Now()); err != nil {
		t.Fatal(err)
	}
	mon := monitor.New(st, func(context.Context) error { return nil }, nil, nil)
	if _, err := mon.CreateUser(ctx, "Lamp", "Home", monitor.CheckSpec{Type: monitor.TypeTCP, Target: "127.0.0.1:1"}); err != nil {
		t.Fatal(err)
	}
	if err := mon.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	icons, err := appicons.New(st, t.TempDir(), appicons.NewFinder(), nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return &Server{Store: st, Monitor: mon, AppIcons: icons, Audit: audit.New([]byte("k")), Settings: settings.New(st)}, ctx
}

func layoutEntries(t *testing.T, s *Server, ctx context.Context) (int64, map[string]gen.PublicLayoutEntry) {
	t.Helper()
	r, err := s.GetPublicLayout(ctx, gen.GetPublicLayoutRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	l := gen.PublicLayout(r.(gen.GetPublicLayout200JSONResponse))
	out := map[string]gen.PublicLayoutEntry{}
	for _, g := range l.Groups {
		for _, e := range g.Entries {
			out[e.Name] = e
		}
	}
	return l.Version, out
}

// 07 §7 (bug 199): Hashi's own entry has the admin address as its web address and an Apps switch, off at first; turned
// on, the apps page lists it with its mark, and a later change of the admin service keeps the owner's choice.
func TestHashiOnTheAppsPage(t *testing.T) {
	s, ctx := entriesServer(t)
	version, all := layoutEntries(t, s, ctx)
	h, ok := all["Hashi"]
	if !ok || !h.CanApps || h.Apps || h.Url == nil || *h.Url != "https://hashi.example.com/" || h.Mark == nil || !*h.Mark {
		t.Fatalf("Hashi entry %+v", h)
	}
	yes := true
	if _, err := s.PutPublicLayout(ctx, gen.PutPublicLayoutRequestObject{Body: &gen.PublicLayoutSave{Version: version, Other: []string{h.Key, all["Lamp"].Key},
		Groups: []struct {
			Entries []string `json:"entries"`
			Id      *string  `json:"id,omitempty"`
			Name    string   `json:"name"`
		}{},
		Switches: &[]struct {
			Apps   *bool  `json:"apps,omitempty"`
			Entry  string `json:"entry"`
			Status *bool  `json:"status,omitempty"`
		}{{Entry: h.Key, Apps: &yes}}}}); err != nil {
		t.Fatal(err)
	}
	r, err := s.GetPublicApps(ctx, gen.GetPublicAppsRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	var found *gen.PublicApp
	for _, g := range r.(gen.GetPublicApps200JSONResponse).Groups {
		for _, a := range g.Apps {
			if a.Name == "Hashi" {
				found = &a
			}
		}
	}
	if found == nil || found.Url != "https://hashi.example.com/" || found.Mark == nil || !*found.Mark {
		t.Fatalf("apps page: Hashi %+v", found)
	}
	if err := settings.Put(ctx, s.Store.Q, settings.General{RootDomain: "example.com", AdminDomain: "admin.example.com",
		InternalURL: "http://192.0.2.5:3340", SyncIntervalSeconds: 3600}); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := services.EnsureSystem(ctx, s.Store.Q, time.Now()); err != nil || !changed {
		t.Fatalf("admin domain change: %v %v", changed, err)
	}
	if _, all = layoutEntries(t, s, ctx); !all["Hashi"].Apps || *all["Hashi"].Url != "https://admin.example.com/" {
		t.Fatalf("after the admin domain changed: %+v", all["Hashi"])
	}
}

// 07 §9.1 (bug 200): an entry that is not an app, a user monitor here, still has an icon to change, and the status
// page shows it.
func TestEveryEntryHasAnIcon(t *testing.T) {
	s, ctx := entriesServer(t)
	_, all := layoutEntries(t, s, ctx)
	lamp := all["Lamp"]
	if lamp.CanApps || lamp.IconApp == nil {
		t.Fatalf("Lamp %+v", lamp)
	}
	if _, err := s.AppIcons.Upload(ctx, *lamp.IconApp, onePixel); err != nil {
		t.Fatal(err)
	}
	if _, all = layoutEntries(t, s, ctx); all["Lamp"].Icon == nil {
		t.Fatalf("Lamp after the upload %+v", all["Lamp"])
	}
	if err := s.Monitor.Update(ctx, lamp.Key[len("endpoint:"):], monitor.Settings{Group: "Home", Public: true, IntervalSeconds: 60, TimeoutSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	r, err := s.GetPublicStatus(ctx, gen.GetPublicStatusRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range r.(gen.GetPublicStatus200JSONResponse).Groups {
		for _, e := range g.Entries {
			if e.Name == "Lamp" && e.Icon == nil {
				t.Fatal("the status page shows Lamp without its icon")
			}
		}
	}
}

// 07 §7.1 (bug 201): the status page offers the ranges Settings → Public pages picked, shortest first, and opens with
// the chosen one; a default that is not offered is refused. Every entry carries the last day's 24 hours.
func TestStatusRangesSetting(t *testing.T) {
	s, ctx := entriesServer(t)
	get := func() gen.GetPublicStatus200JSONResponse {
		t.Helper()
		r, err := s.GetPublicStatus(ctx, gen.GetPublicStatusRequestObject{})
		if err != nil {
			t.Fatal(err)
		}
		return r.(gen.GetPublicStatus200JSONResponse)
	}
	if p := get(); !slices.Equal(p.Ranges, []gen.StatusRange{"hour", "day", "month", "90d"}) || p.DefaultRange != "90d" {
		t.Fatalf("defaults %v %v", p.Ranges, p.DefaultRange)
	}
	put := func(ranges []gen.StatusRange, def gen.StatusRange) error {
		_, err := s.PutDashboardSettings(ctx, gen.PutDashboardSettingsRequestObject{Body: &gen.DashboardSettings{DefaultSort: "group",
			NewServicesVisible: true, StatusRanges: ranges, StatusDefaultRange: def}})
		return err
	}
	if err := put([]gen.StatusRange{"90d", "hour"}, "day"); status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("a default that is not offered: %v", err)
	}
	if err := put([]gen.StatusRange{}, "day"); status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("no range: %v", err)
	}
	if err := put([]gen.StatusRange{"90d", "hour"}, "hour"); err != nil {
		t.Fatal(err)
	}
	if p := get(); !slices.Equal(p.Ranges, []gen.StatusRange{"hour", "90d"}) || p.DefaultRange != "hour" {
		t.Fatalf("after the save %v %v", p.Ranges, p.DefaultRange)
	}
	_, all := layoutEntries(t, s, ctx)
	if err := s.Monitor.Update(ctx, all["Lamp"].Key[len("endpoint:"):], monitor.Settings{Group: "Home", Public: true, IntervalSeconds: 60, TimeoutSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	g := get().Groups
	if len(g) != 1 || len(g[0].Entries) != 1 {
		t.Fatalf("status page %+v", g)
	}
	if h := g[0].Entries[0].Hours; len(h) != 24 || h[23].At.After(time.Now()) || !h[22].At.Add(time.Hour).Equal(h[23].At) || h[23].State != "unknown" {
		t.Fatalf("hours %+v", h)
	}
}
