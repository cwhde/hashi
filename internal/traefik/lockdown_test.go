package traefik

import (
	"context"
	"testing"

	"git.juzo.io/juzo/hashi/internal/services"
	"git.juzo.io/juzo/hashi/internal/settings"
	"git.juzo.io/juzo/hashi/internal/store/storetest"
)

// 06 §19.2: under lockdown every service fails closed, so a Hashi outage can't open the local fallback; Off goes back
// to what the rules decide.
func TestLockdownFailsEveryServiceClosed(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	mark := func() bool {
		t.Helper()
		svcs := []services.Service{{ID: "open-one"}}
		if err := MarkFailClosed(ctx, st.R, svcs); err != nil {
			t.Fatal(err)
		}
		return svcs[0].FailClosed
	}
	if mark() {
		t.Fatal("no rules and no lockdown: fail open")
	}
	for _, l := range []int{settings.LockdownSignIn, settings.LockdownClosed} {
		if err := settings.Put(ctx, st.Q, settings.Lockdown{Level: l}); err != nil {
			t.Fatal(err)
		}
		if !mark() {
			t.Fatalf("level %d: every service fails closed", l)
		}
	}
	if err := settings.Put(ctx, st.Q, settings.Lockdown{}); err != nil {
		t.Fatal(err)
	}
	if mark() {
		t.Fatal("off: back to the rules")
	}
}
