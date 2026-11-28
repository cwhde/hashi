package monitor

import (
	"testing"
	"time"

	"github.com/oklog/ulid/v2"

	"git.juzo.io/juzo/hashi/internal/store/db"
)

// The 90-day strip (07 §7.1): a day with a downtime is down and names it with its times, a slow spell makes a day
// slow, a day without data says so, uptime counts slow rounds as up, and a downtime still going has no end.
func TestPublicHistoryDays(t *testing.T) {
	s, st, _, _ := fixture(t)
	ctx := t.Context()
	now := time.Date(2026, 11, 22, 13, 42, 0, 0, time.Local)
	s.now = func() time.Time { return now }
	id, err := s.CreateUser(ctx, "Home", "Home", CheckSpec{Type: TypeTCP, Target: "127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	day := func(back int, h, m int) time.Time {
		return time.Date(2026, 11, 22-back, h, m, 0, 0, time.Local)
	}
	event := func(at time.Time, from, to string) {
		t.Helper()
		if err := st.Q.InsertMonitorEvent(ctx, db.InsertMonitorEventParams{ID: ulid.Make().String(), EndpointID: id, At: at.UnixMilli(),
			FromState: from, ToState: to, Message: ""}); err != nil {
			t.Fatal(err)
		}
	}
	event(day(2, 19, 55), StateUp, StateDown)
	event(day(2, 19, 56), StateDown, StateUp)
	event(day(5, 14, 10), StateUp, StateDegraded)
	event(day(5, 14, 30), StateDegraded, StateUp)
	event(day(0, 13, 36), StateUp, StateDown)
	for back := 0; back < 10; back++ {
		for h := 0; h < 24; h++ {
			at := day(back, h, 0)
			if back == 7 || !at.Before(now.Truncate(time.Hour)) {
				continue // day 7 has no data; the current hour is not closed
			}
			ok := int64(60)
			if back == 2 && h == 19 {
				ok = 59 // one down round
			}
			if err := st.Q.UpsertMonitorRollup(ctx, db.UpsertMonitorRollupParams{EndpointID: id, CheckID: "", Resolution: 3600,
				Bucket: at.UnixMilli(), Count: 60, OkCount: ok, MinMs: 10, MaxMs: 90, AvgMs: 40, P95Ms: 80}); err != nil {
				t.Fatal(err)
			}
		}
	}
	ep, err := st.R.GetMonitorEndpoint(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	ep.State = StateDown
	h, err := s.publicHistory(ctx, st.R, map[string]*db.MonitorEndpoint{id: &ep})
	if err != nil {
		t.Fatal(err)
	}
	days := h[id].days
	if len(days) != publicDays || days[89].Date != "2026-11-22" || days[0].Date != "2026-08-25" {
		t.Fatalf("%d days from %s to %s", len(days), days[0].Date, days[len(days)-1].Date)
	}
	down := days[87]
	if down.State != StateDown || len(down.Spells) != 1 || !down.Spells[0].Start.Equal(day(2, 19, 55)) || !down.Spells[0].End.Equal(day(2, 19, 56)) {
		t.Fatalf("20 Nov: %+v", down)
	}
	if down.Uptime == nil || *down.Uptime > 99.99 || *down.Uptime < 99.9 {
		t.Fatalf("20 Nov uptime %v, want one round of 1440 down", down.Uptime)
	}
	if slow := days[84]; slow.State != StateDegraded || slow.Uptime == nil || *slow.Uptime != 100 {
		t.Fatalf("17 Nov: %+v, slow counts as up", slow)
	}
	if empty := days[82]; empty.State != "unknown" || empty.Uptime != nil {
		t.Fatalf("15 Nov: %+v, want no data", empty)
	}
	if today := days[89]; today.State != StateDown || len(today.Spells) != 1 || !today.Spells[0].End.IsZero() {
		t.Fatalf("today: %+v, want a downtime still going", today)
	}
	if quiet := days[88]; quiet.State != StateUp || len(quiet.Spells) != 0 {
		t.Fatalf("21 Nov: %+v", quiet)
	}
}

// The last day (07 §7.1, bug 201): 24 hours, the 23 closed ones from the rollups and the current one from its rounds;
// a downtime still going makes the current hour down; uptime over 30 days counts the last 30 days only.
func TestPublicHistoryHours(t *testing.T) {
	s, st, _, _ := fixture(t)
	ctx := t.Context()
	now := time.Date(2026, 11, 22, 13, 42, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	id, err := s.CreateUser(ctx, "Home", "Home", CheckSpec{Type: TypeTCP, Target: "127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Q.InsertMonitorEvent(ctx, db.InsertMonitorEventParams{ID: ulid.Make().String(), EndpointID: id,
		At: now.Add(-6 * time.Minute).UnixMilli(), FromState: StateUp, ToState: StateDown}); err != nil {
		t.Fatal(err)
	}
	for back := 1; back <= 40*24; back++ {
		ok := int64(60)
		if back == 3 {
			ok = 30 // 10:00, half its rounds down
		}
		if back == 5 {
			continue // 08:00, no data
		}
		if err := st.Q.UpsertMonitorRollup(ctx, db.UpsertMonitorRollupParams{EndpointID: id, CheckID: "", Resolution: 3600,
			Bucket: now.Truncate(time.Hour).Add(-time.Duration(back) * time.Hour).UnixMilli(), Count: 60, OkCount: ok}); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []struct {
		min     int
		verdict string
	}{{5, StateUp}, {20, StateDegraded}, {40, StateDown}} {
		ok := int64(1)
		if x.verdict == StateDown {
			ok = 0
		}
		if err := st.Q.InsertMonitorSample(ctx, db.InsertMonitorSampleParams{EndpointID: id,
			At: now.Truncate(time.Hour).Add(time.Duration(x.min) * time.Minute).UnixMilli(), Verdict: x.verdict, Ok: ok}); err != nil {
			t.Fatal(err)
		}
	}
	ep, err := st.R.GetMonitorEndpoint(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	ep.State = StateDown
	h, err := s.publicHistory(ctx, st.R, map[string]*db.MonitorEndpoint{id: &ep})
	if err != nil {
		t.Fatal(err)
	}
	hours := h[id].hours
	if len(hours) != publicHours || !hours[0].At.Equal(time.Date(2026, 11, 21, 14, 0, 0, 0, time.UTC)) || !hours[23].At.Equal(now.Truncate(time.Hour)) {
		t.Fatalf("%d hours from %v to %v", len(hours), hours[0].At, hours[len(hours)-1].At)
	}
	if c := hours[23]; c.State != StateDown || c.Uptime == nil || *c.Uptime < 66 || *c.Uptime > 67 || len(c.Spells) != 1 {
		t.Fatalf("current hour %+v, want down, 2 of 3 rounds up", c)
	}
	if half := hours[20]; half.State != StateUp || half.Uptime == nil || *half.Uptime != 50 {
		t.Fatalf("10:00 %+v", half)
	}
	if empty := hours[18]; empty.State != "unknown" || empty.Uptime != nil {
		t.Fatalf("08:00 %+v, want no data", empty)
	}
	// 22 closed hours since 13:42 yesterday (08:00 has no data), one at half, plus this hour's 3 rounds, 2 of them up.
	if u := h[id].uptime24; u == nil || *u < 97.65 || *u > 97.67 {
		t.Fatalf("24-hour uptime %v, want 1292 of 1323", u)
	}
	if u := h[id].uptime30; u == nil || *u > 99.99 || *u < 99.9 {
		t.Fatalf("30-day uptime %v, want only the 30 days' rollups counted", u)
	}
}
