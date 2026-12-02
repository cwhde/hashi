package scripts_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	. "git.juzo.io/juzo/hashi/internal/scripts"
)

// Bug 213 (09 §1): before a host's login goes, each script it runs is named with what happens to it; Clear takes
// Hashi's files, timers and manifest off the host; Detach turns off a script whose only host it was and drops it from
// the others' lists. An unreachable host is not cleared silently.
func TestHostLeavesScripts(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	mk := func(name string, all bool, hosts ...string) Script {
		t.Helper()
		sc, err := f.s.Create(ctx, "admin", "", Input{Name: name, Body: "#!/bin/sh\ntrue\n", Enabled: true,
			Schedule: "0 4 * * 0", TimeoutSeconds: 60, AllHosts: all, Hosts: hosts})
		if err != nil {
			t.Fatal(err)
		}
		return sc
	}
	every, only, shared := mk("Every host", true), mk("Only here", false, "h1"), mk("Shared", false, "h1", "h2")
	f.apply(t)
	if _, ok := f.host.File(Manifest); !ok {
		t.Fatal("no manifest after apply")
	}

	imp, err := f.s.Impacts(ctx, "h1")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, i := range imp {
		got[i.Name] = i.Effect
	}
	if len(got) != 3 || got["Every host"] != EffectStops || got["Only here"] != EffectOff || got["Shared"] != EffectDropped {
		t.Fatalf("impacts %v", got)
	}

	if err := f.s.Clear(ctx, "h1"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{Manifest, Wrapper, Dir + "/only-here.sh", Dir + "/shared.sh"} {
		if _, ok := f.host.File(p); ok {
			t.Errorf("%s is still on the host", p)
		}
	}
	ran := strings.Join(f.host.Ran(), "\n")
	for _, timer := range []string{"every-host", "only-here", "shared"} {
		if !strings.Contains(ran, "systemctl disable --now hashi-script-"+timer+".timer") {
			t.Errorf("timer %s not disabled:\n%s", timer, ran)
		}
	}
	if err := f.s.Clear(ctx, "h1"); err != nil { // nothing left: no error
		t.Fatalf("second clear: %v", err)
	}

	if err := f.s.Detach(ctx, "admin", "", "h1", false); err != nil {
		t.Fatal(err)
	}
	load := func(id string) Script {
		sc, err := f.s.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return sc
	}
	if sc := load(only.ID); sc.Enabled != 0 || len(sc.Hosts) != 0 {
		t.Errorf("only-here: enabled %d hosts %v", sc.Enabled, sc.Hosts)
	}
	if sc := load(shared.ID); sc.Enabled != 1 || !slices.Equal(sc.Hosts, []string{"h2"}) {
		t.Errorf("shared: enabled %d hosts %v", sc.Enabled, sc.Hosts)
	}
	if sc := load(every.ID); sc.Enabled != 1 || sc.AllHosts != 1 {
		t.Errorf("every host changed: %+v", sc.Script)
	}

	// h2 can't be reached: Clear says so instead of pretending.
	if err := f.s.Clear(ctx, "h2"); err == nil {
		t.Fatal("clearing an unreachable host succeeded")
	}
}

// Bug 213: a new or changed login plans the host only when a script runs there; a host without scripts gets no plan
// (the runner alone is not a change the admin asked for).
func TestHostChangedPlansOnlyWithScripts(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	var planned []string
	f.s.OnSave(func(_ context.Context, ids []string, _ string) { planned = append(planned, ids...) })
	f.s.HostChanged(ctx, "h1", "admin")
	if len(planned) != 0 {
		t.Fatalf("planned %v with no scripts", planned)
	}
	if _, err := f.s.Create(ctx, "admin", "", Input{Name: "Every host", Body: "#!/bin/sh\ntrue\n", Enabled: true,
		TimeoutSeconds: 60, AllHosts: true}); err != nil {
		t.Fatal(err)
	}
	planned = nil
	f.s.HostChanged(ctx, "h1", "admin")
	if !slices.Equal(planned, []string{"h1"}) {
		t.Fatalf("planned %v", planned)
	}
}
