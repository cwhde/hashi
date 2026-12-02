package firewall

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Bug 213 (05 §1.1): a host behind a router may have an SSH login. It needs a pinned key; an edit without an address
// keeps it; reading the host stores facts and health but never its addresses; RemoveLogin forgets it (a managed host
// keeps its login); CheckDelete changes nothing.
func TestRouterHostLogin(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	in := HostInput{Name: "home", EdgeMode: ModeExternalNAT, PublicIPOverride: "198.51.100.44", Host: "10.0.9.1", User: "root"}
	if _, err := e.m.Save(ctx, "admin", "", "", in); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a login without a pinned key: %v", err)
	}
	in.HostKey = hostKey(t)
	home, err := e.m.Save(ctx, "admin", "", "", in)
	if err != nil {
		t.Fatal(err)
	}
	if home.SshHost != "10.0.9.1" || len(home.HostKey) == 0 {
		t.Fatalf("login not stored: %q", home.SshHost)
	}
	// The host page saves its settings without the login fields: the login stays.
	if home, err = e.m.Save(ctx, "admin", "", home.ID, HostInput{Name: "home", EdgeMode: ModeExternalNAT, PublicIPOverride: "198.51.100.44"}); err != nil {
		t.Fatal(err)
	}
	if home.SshHost != "10.0.9.1" || len(home.HostKey) == 0 {
		t.Fatalf("an edit dropped the login: %q", home.SshHost)
	}

	if _, err := e.m.Validate(ctx, home.ID); err != nil {
		t.Fatalf("read the router host: %v", err)
	}
	row, _ := e.st.R.GetFirewallHost(ctx, home.ID)
	if row.Health != "healthy" || !strings.Contains(row.FactsJson, "Debian") || row.PublicIp != "" || row.InternalIpsJson != "[]" ||
		row.SetupRuleset != "" {
		t.Fatalf("health %s public %q internal %s ruleset %d facts %.60s", row.Health, row.PublicIp, row.InternalIpsJson,
			len(row.SetupRuleset), row.FactsJson)
	}

	if err := e.m.CheckDelete(ctx, home.ID); err != nil {
		t.Fatalf("check delete: %v", err)
	}
	if _, err := e.st.R.GetFirewallHost(ctx, home.ID); err != nil {
		t.Fatal("CheckDelete deleted the host")
	}

	if err := e.m.RemoveLogin(ctx, "admin", "", home.ID, false); err != nil {
		t.Fatal(err)
	}
	row, _ = e.st.R.GetFirewallHost(ctx, home.ID)
	if row.SshHost != "" || len(row.HostKey) != 0 || row.HostKeyFingerprint != "" {
		t.Fatalf("login left: %q %d", row.SshHost, len(row.HostKey))
	}
	if _, err := e.m.Validate(ctx, home.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("read without a login: %v", err)
	}

	edge, err := e.m.Save(ctx, "admin", "", "", managedInput(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.m.RemoveLogin(ctx, "admin", "", edge.ID, false); !errors.Is(err, ErrInvalid) {
		t.Fatalf("removing a managed host's login: %v", err)
	}
}
