package monitor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oklog/ulid/v2"

	"git.juzo.io/juzo/hashi/internal/adguard"
	"git.juzo.io/juzo/hashi/internal/pulse"
	"git.juzo.io/juzo/hashi/internal/services"
	"git.juzo.io/juzo/hashi/internal/settings"
	"git.juzo.io/juzo/hashi/internal/store"
	"git.juzo.io/juzo/hashi/internal/store/db"
	"git.juzo.io/juzo/hashi/internal/words"
)

// Job kinds and intervals (invariant 15).
const (
	JobChecks   = "monitor.checks"
	JobRollup   = "monitor.rollup"
	JobRetain   = "monitor.retention"
	CheckTick   = 10 * time.Second
	RollupTick  = time.Minute
	RetainTick  = time.Hour
	parallelMax = 8
)

// Source types of endpoints.
const (
	SourceService  = "service"
	SourceDNS      = "dns_record"
	SourceFirewall = "firewall_host"
	SourceTraefik  = "traefik"
	SourceHashi    = "hashi"
	SourceUser     = "user"
	SourceAdGuard  = "adguard"
	SourcePulse    = "pulse"
)

// Errors the API maps.
var (
	ErrNotFound = errors.New("endpoint not found")
	ErrInvalid  = errors.New("invalid")
	ErrSourced  = errors.New("this endpoint follows what it watches: remove or change that instead")
	ErrStale    = errors.New("changed elsewhere: reload")
)

// Notifier receives state changes, in the transaction that records them.
type Notifier interface {
	StateChanged(ctx context.Context, q *db.Queries, e db.MonitorEndpoint, from, to, message string) error
}

// Service runs monitoring.
type Service struct {
	st       *store.Store
	exec     Executor
	resolve  services.TargetResolver
	notifier Notifier
	now      func() time.Time

	statusCache cache[PublicStatus]
	appsCache   cache[PublicApps]
	pageCache   pages[PublicService]

	// defaults are the Monitoring settings (09 §2): new endpoints and checks start with them; retention follows them.
	defaults atomic.Pointer[settings.Monitoring]
	// session gives the monitor's edge session (06 §7); set once the sign-in flow exists, maybe after the jobs start.
	session atomic.Pointer[func() string]
}

// UseDefaults sets the monitoring settings; they apply to endpoints and checks created from now on.
func (s *Service) UseDefaults(m settings.Monitoring) { s.defaults.Store(&m) }

func (s *Service) cfg() settings.Monitoring {
	if m := s.defaults.Load(); m != nil {
		return *m
	}
	return settings.DefaultOf[settings.Monitoring]()
}

// New returns the service. self answers Hashi's own endpoint.
func New(st *store.Store, self func(context.Context) error, resolve services.TargetResolver, n Notifier) *Service {
	s := &Service{st: st, resolve: resolve, notifier: n, now: time.Now}
	s.exec = Executor{Self: self, Names: NewNames(), PublicNames: NewPublicNames(),
		Agent: func(ctx context.Context, id string) error { return agentFresh(ctx, st, time.Now(), id) },
		Session: func() string {
			if f := s.session.Load(); f != nil {
				return (*f)()
			}
			return ""
		}}
	return s
}

// UseSession sets the monitor's edge session the public checks send (06 §7).
func (s *Service) UseSession(f func() string) { s.session.Store(&f) }

// hostChecks checks a host where Hashi reaches it: its literal address, or with an address set each of those too, any one
// of them answering being enough (08 §5).
func (s *Service) hostChecks(ctx context.Context, consumer string, set sql.NullString, literal, port string) []CheckSpec {
	lit := CheckSpec{Type: TypeTCP, Target: net.JoinHostPort(literal, port), Required: true}
	if !set.Valid || s.resolve == nil {
		return []CheckSpec{lit}
	}
	t, err := s.resolve(ctx, consumer, set.String)
	if err != nil || len(t.Addresses) == 0 {
		return []CheckSpec{lit}
	}
	lit.Required = false
	out := []CheckSpec{lit}
	for _, a := range t.Addresses {
		if target := net.JoinHostPort(a.String(), port); target != lit.Target {
			out = append(out, CheckSpec{Type: TypeTCP, Target: target})
		}
	}
	return out
}

// MarkPendingDNS flags endpoints following a changed set until their next good check (08 §4 step 6).
func (s *Service) MarkPendingDNS(ctx context.Context, changed []string) error {
	svcs, err := services.List(ctx, s.st.R)
	if err != nil {
		return err
	}
	for _, id := range changed {
		for _, v := range services.Uses(svcs, id) {
			if err := s.st.Q.MarkMonitorPendingDNS(ctx, db.MarkMonitorPendingDNSParams{SourceType: SourceService, SourceID: v.ID}); err != nil {
				return err
			}
		}
		recs, err := s.st.R.ListDNSRecordsBySet(ctx, sql.NullString{String: id, Valid: true})
		if err != nil {
			return err
		}
		for _, r := range recs {
			if err := s.st.Q.MarkMonitorPendingDNS(ctx, db.MarkMonitorPendingDNSParams{SourceType: SourceDNS, SourceID: r.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// agentFresh fails when an agent stopped sending heartbeats (08 §2).
func agentFresh(ctx context.Context, st *store.Store, now time.Time, id string) error {
	r, err := st.R.GetPulseAgent(ctx, id)
	if err != nil {
		return fmt.Errorf("Pulse agent: %w", err) //nolint:staticcheck // a name
	}
	c, err := settings.Get[settings.Pulse](ctx, st.R)
	if err != nil {
		return err
	}
	if pulse.Status(r, now, c.StaleFactor) != "fresh" {
		return errors.New("no recent heartbeat")
	}
	return nil
}

// CheckSpec is what a source wants checked.
type CheckSpec struct {
	Type, Role, Target string
	Required           bool
	SkipVerify         bool
	Probe, Expect      string
	CodeMin, CodeMax   int64
}

// Desired is an endpoint a source wants.
type Desired struct {
	SourceType, SourceID, Name, Group string
	Checks                            []CheckSpec
	// Keep leaves an existing endpoint untouched: its source could not be read this time.
	Keep bool
}

// Sources derives the endpoints from what Hashi manages (07 §1).
func (s *Service) Sources(ctx context.Context) ([]Desired, error) {
	out := []Desired{{SourceType: SourceHashi, Name: "Hashi", Group: "Hashi", Checks: []CheckSpec{{Type: TypeSelf, Target: "self", Required: true}}}}
	svcs, err := services.List(ctx, s.st.R)
	if err != nil {
		return nil, err
	}
	for _, v := range svcs {
		if !v.Renderable() || !v.MonitoringVisible {
			continue
		}
		if s.resolve != nil {
			// One service's address set failing must not stop the others' checks: its endpoint stays as it is.
			one, err := services.Resolve(ctx, []services.Service{v}, s.resolve)
			if err != nil {
				out = append(out, Desired{SourceType: SourceService, SourceID: v.ID, Name: v.Name, Keep: true})
				continue
			}
			if v = one[0]; !v.Renderable() {
				continue
			}
		}
		out = append(out, Desired{SourceType: SourceService, SourceID: v.ID, Name: v.Name, Group: "Services", Checks: ServiceChecks(v)})
	}
	recs, err := s.st.R.ListMonitoredDNSRecords(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range recs {
		host := r.ZoneName
		if r.Name != "@" {
			host = r.Name + "." + r.ZoneName
		}
		name := r.DisplayName
		if name == "" {
			name = host
		}
		out = append(out, Desired{SourceType: SourceDNS, SourceID: r.ID, Name: name, Group: "DNS entries", Checks: []CheckSpec{
			{Type: TypeHTTPS, Role: "public", Target: "https://" + host + "/", Required: true},
			{Type: TypeTLS, Target: net.JoinHostPort(host, "443"), Required: true},
		}})
	}
	hosts, err := s.st.R.ListFirewallHosts(ctx)
	if err != nil {
		return nil, err
	}
	for _, h := range hosts {
		// A host behind a router has no SSH address: no check rather than one that dials ":22" and stays Down
		// (bug 103). Without checks Sync removes an endpoint left from before.
		if h.SshHost == "" && !h.SshTargetSetID.Valid {
			continue
		}
		out = append(out, Desired{SourceType: SourceFirewall, SourceID: h.ID, Name: h.Name, Group: "Firewall hosts",
			Checks: s.hostChecks(ctx, "firewall_ssh:"+h.ID, h.SshTargetSetID, h.SshHost, strconv.FormatInt(h.SshPort, 10))})
	}
	guards, err := s.st.R.ListAdGuardConnections(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range guards {
		if g.Mode == adguard.ModeDisabled || s.resolve == nil {
			continue
		}
		t, err := s.resolve(ctx, "adguard:"+g.ID, g.TargetSetID)
		if err != nil || len(t.Addresses) == 0 {
			out = append(out, Desired{SourceType: SourceAdGuard, SourceID: g.ID, Name: g.Name, Keep: true})
			continue
		}
		// A connection tries every address, so one answering is enough: the addresses are one set (07 §2).
		var checks []CheckSpec
		for _, a := range t.Addresses {
			checks = append(checks, CheckSpec{Type: TypeTCP, Target: net.JoinHostPort(a.String(), strconv.FormatInt(g.Port, 10))})
		}
		out = append(out, Desired{SourceType: SourceAdGuard, SourceID: g.ID, Name: g.Name, Group: "AdGuard", Checks: checks})
	}
	agents, err := s.st.R.ListPulseAgents(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range agents {
		if a.RevokedAt.Valid || !a.LastSeenAt.Valid {
			continue // revoked on purpose, or not installed yet: neither is an outage
		}
		out = append(out, Desired{SourceType: SourcePulse, SourceID: a.ID, Name: a.Name, Group: "Pulse agents", Checks: []CheckSpec{
			{Type: TypeSelf, Target: PulseTargetPrefix + a.ID, Required: true},
		}})
	}
	conns, err := s.st.R.ListTraefikConnections(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range conns {
		if !c.OwnershipConfirmedAt.Valid {
			continue // a connection still in setup, or one that was given up on
		}
		out = append(out, Desired{SourceType: SourceTraefik, SourceID: c.ID, Name: c.Name, Group: "Traefik hosts",
			Checks: s.hostChecks(ctx, "traefik_ssh:"+c.ID, c.SshTargetSetID, c.SshHost, "443")})
	}
	return out, nil
}

// ServiceChecks gives a service's checks by its protocol (07 §2): the HTTP family checks the internal upstream and,
// with a name, the public URL and its certificate. Every check is required (07 §3): which one fails tells "service
// down" from "edge down". A TCP stream connects to its upstream. A UDP stream has no check until the admin configures a
// probe (a silent port is never healthy).
func ServiceChecks(v services.Service) []CheckSpec {
	var out []CheckSpec
	first := v.Target
	if len(v.Targets) > 0 {
		first = v.Targets[0]
	}
	hostport := net.JoinHostPort(first.Address, strconv.Itoa(first.Port))
	switch v.Kind {
	case services.KindTCP:
		return []CheckSpec{{Type: TypeTCP, Role: "internal", Target: hostport, Required: true}}
	case services.KindUDP:
		return nil
	case services.KindHTTPS:
		out = append(out, CheckSpec{Type: TypeHTTPS, Role: "internal", Target: "https://" + hostport + "/", SkipVerify: v.TLSSkipVerify, Required: true})
	case services.KindH2C:
		out = append(out, CheckSpec{Type: TypeH2C, Role: "internal", Target: "http://" + hostport + "/", Required: true})
	default:
		out = append(out, CheckSpec{Type: TypeHTTP, Role: "internal", Target: "http://" + hostport + "/", Required: true})
	}
	if v.HostName != "" {
		out = append(out,
			CheckSpec{Type: TypeHTTPS, Role: "public", Target: "https://" + strings.TrimSuffix(v.HostName, ".") + "/", Required: true},
			CheckSpec{Type: TypeTLS, Target: net.JoinHostPort(strings.TrimSuffix(v.HostName, "."), "443"), Required: true})
	}
	return out
}

func checkKey(c CheckSpec) string { return c.Type + "|" + c.Role + "|" + c.Target }

// Sync makes the sourced endpoints match their sources: new ones appear, gone ones leave with their history, renamed
// ones keep theirs, and the admin's settings stay. A source with no checks (a UDP stream) has no endpoint yet.
func (s *Service) Sync(ctx context.Context) error {
	want, err := s.Sources(ctx)
	if err != nil {
		return err
	}
	now := s.now().UnixMilli()
	return s.st.Tx(ctx, func(q *db.Queries) error {
		rows, err := q.ListMonitorEndpoints(ctx)
		if err != nil {
			return err
		}
		have := map[string]db.MonitorEndpoint{}
		for _, r := range rows {
			if r.SourceType != SourceUser {
				have[r.SourceType+"|"+r.SourceID] = r
			}
		}
		for _, d := range want {
			key := d.SourceType + "|" + d.SourceID
			if d.Keep {
				delete(have, key)
				continue
			}
			if len(d.Checks) == 0 {
				continue
			}
			row, ok := have[key]
			delete(have, key)
			if !ok {
				row = db.MonitorEndpoint{ID: ulid.Make().String()}
				m := s.cfg()
				if err := q.InsertMonitorEndpoint(ctx, db.InsertMonitorEndpointParams{ID: row.ID, SourceType: d.SourceType, SourceID: d.SourceID,
					Name: d.Name, GroupName: d.Group, IntervalSeconds: int64(m.IntervalSeconds), TimeoutSeconds: int64(m.TimeoutSeconds),
					DegradedMs: int64(m.DegradedMs), StateSince: now, CreatedAt: now, UpdatedAt: now}); err != nil {
					return err
				}
			} else if row.Name != d.Name {
				if err := q.RenameMonitorEndpoint(ctx, db.RenameMonitorEndpointParams{Name: d.Name, UpdatedAt: now, ID: row.ID}); err != nil {
					return err
				}
			}
			if err := syncChecks(ctx, q, row.ID, d.Checks, s.cfg()); err != nil {
				return err
			}
		}
		for _, gone := range have {
			if err := q.DeleteMonitorEndpoint(ctx, gone.ID); err != nil {
				return err
			}
		}
		return syncLayout(ctx, q, now) // the public layout follows its subjects (07 §7)
	})
}

// syncChecks replaces the checks only when they differ, so check IDs (and the samples under them) stay stable.
func syncChecks(ctx context.Context, q *db.Queries, id string, want []CheckSpec, m settings.Monitoring) error {
	cur, err := q.ListMonitorChecks(ctx, id)
	if err != nil {
		return err
	}
	same := len(cur) == len(want)
	if same {
		keys := map[string]db.MonitorCheck{}
		for _, c := range cur {
			keys[c.Type+"|"+c.Role+"|"+c.Target] = c
		}
		for _, w := range want {
			c, ok := keys[checkKey(w)]
			if !ok || (c.Required == 1) != w.Required || (c.SkipVerify == 1) != w.SkipVerify {
				same = false
				break
			}
		}
	}
	if same {
		return nil
	}
	if err := q.DeleteMonitorChecks(ctx, id); err != nil {
		return err
	}
	return insertChecks(ctx, q, id, want, m)
}

func insertChecks(ctx context.Context, q *db.Queries, id string, want []CheckSpec, m settings.Monitoring) error {
	for _, w := range want {
		lo, hi := w.CodeMin, w.CodeMax
		if lo == 0 && hi == 0 { // the healthy range from the settings (09 §2)
			lo, hi = int64(m.CodeMin), int64(m.CodeMax)
		}
		if err := q.InsertMonitorCheck(ctx, db.InsertMonitorCheckParams{ID: ulid.Make().String(), EndpointID: id, Type: w.Type, Role: w.Role, Target: w.Target,
			Required: flag(w.Required), CodeMin: lo, CodeMax: hi, SkipVerify: flag(w.SkipVerify), Probe: w.Probe, Expect: w.Expect}); err != nil {
			return err
		}
	}
	return nil
}

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// RunChecks is the check job: sync the endpoints, then run every due one, at most parallelMax at a time.
func (s *Service) RunChecks(ctx context.Context) (string, error) {
	// A failed sync is reported, but the endpoints that exist are still checked: monitoring outlives what it watches.
	syncErr := s.Sync(ctx)
	if syncErr != nil {
		syncErr = fmt.Errorf("sync endpoints: %w", syncErr)
	}
	rows, err := s.st.R.ListMonitorEndpoints(ctx)
	if err != nil {
		return "", err
	}
	now := s.now().UnixMilli()
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallelMax)
	var mu sync.Mutex
	var firstErr error
	n := 0
	for _, e := range rows {
		if e.Paused == 1 || (e.LastCheckAt.Valid && e.LastCheckAt.Int64+e.IntervalSeconds*1000 > now+500) {
			continue
		}
		n++
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			if err := s.runEndpoint(ctx, e); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", e.Name, err)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return words.Count(n, "endpoint", "endpoints") + " checked", errors.Join(syncErr, firstErr)
}

// runEndpoint does one round. A round cut short by shutdown records nothing: it says nothing about the endpoint.
func (s *Service) runEndpoint(ctx context.Context, e db.MonitorEndpoint) error {
	checks, err := s.st.R.ListMonitorChecks(ctx, e.ID)
	if err != nil {
		return err
	}
	results := s.runAll(ctx, e, checks, StoredSettings(e))
	if ctx.Err() != nil {
		return nil
	}
	round := make([]RoundCheck, len(checks))
	var latency int64
	for i, c := range checks {
		round[i] = RoundCheck{Required: c.Required == 1, Result: results[i]}
		if c.Type != TypeTLS && results[i].OK { // a dead address beside a live one says nothing about speed
			latency = max(latency, results[i].Latency.Milliseconds())
		}
	}
	verdict := Verdict(round, e.DegradedMs, latency)
	nowT := s.now()
	now := nowT.UnixMilli()
	return s.st.Tx(ctx, func(q *db.Queries) error {
		for i, c := range checks {
			if err := q.InsertMonitorSample(ctx, db.InsertMonitorSampleParams{EndpointID: e.ID, CheckID: c.ID, At: now, Verdict: resultVerdict(results[i]),
				Ok: flag(results[i].OK), LatencyMs: results[i].Latency.Milliseconds(), Detail: results[i].Detail}); err != nil {
				return err
			}
		}
		if err := q.InsertMonitorSample(ctx, db.InsertMonitorSampleParams{EndpointID: e.ID, CheckID: "", At: now, Verdict: verdict, Ok: flag(verdict != StateDown), LatencyMs: latency}); err != nil {
			return err
		}
		m := Machine{State: e.State, Good: e.GoodRounds, Bad: e.BadRounds}.Next(verdict)
		since := e.StateSince
		if m.State != e.State {
			since = now
			msg := transitionMessage(checks, results, e.State, m.State, nowT.Sub(time.UnixMilli(e.StateSince)))
			if err := q.InsertMonitorEvent(ctx, db.InsertMonitorEventParams{ID: ulid.Make().String(), EndpointID: e.ID, At: now, FromState: e.State, ToState: m.State, Message: msg}); err != nil {
				return err
			}
			if s.notifier != nil {
				if err := s.notifier.StateChanged(ctx, q, e, e.State, m.State, msg); err != nil {
					return err
				}
			}
		}
		if verdict == StateUp { // this round passed; state alone stays up through the first failures
			if err := q.ClearMonitorPendingDNS(ctx, e.ID); err != nil {
				return err
			}
		}
		return q.SetMonitorEndpointResult(ctx, db.SetMonitorEndpointResultParams{State: m.State, StateSince: since, GoodRounds: m.Good, BadRounds: m.Bad,
			LastCheckAt: sql.NullInt64{Int64: now, Valid: true}, LastLatencyMs: sql.NullInt64{Int64: latency, Valid: true}, ID: e.ID})
	})
}

// CheckSettings are an endpoint's check settings (07 §2); empty values are the defaults.
type CheckSettings struct {
	Method, Path, Codes, Contains, Family string
	SkipVerify                            bool
}

// StoredSettings reads an endpoint's check settings.
func StoredSettings(e db.MonitorEndpoint) CheckSettings {
	return CheckSettings{Method: e.CheckMethod, Path: e.CheckPath, Codes: e.CheckCodes, Contains: e.CheckContains, Family: e.CheckFamily,
		SkipVerify: e.CheckSkipVerify == 1}
}

// Validate checks the settings as the endpoint page sends them.
func (v *CheckSettings) Validate() error {
	v.Path, v.Codes = strings.TrimSpace(v.Path), strings.TrimSpace(v.Codes)
	switch v.Method {
	case "", "GET", "HEAD", "POST":
	default:
		return errInvalid("the method must be GET, HEAD or POST")
	}
	switch v.Family {
	case "", "4", "6":
	default:
		return errInvalid("the addresses must be IPv4, IPv6 or both")
	}
	if v.Path != "" {
		if _, err := withPath("http://x/", v.Path); err != nil {
			return errInvalid(err.Error())
		}
	}
	if _, err := ParseCodes(v.Codes); err != nil {
		return errInvalid(err.Error())
	}
	if len(v.Contains) > 200 {
		return errInvalid("the text to look for can have at most 200 characters")
	}
	return nil
}

// checkFor is one stored check as it runs with the endpoint's settings: the HTTP family takes the request settings, every
// check the address family, the internal check the certificate choice. The public check and the certificate of a
// service's or DNS entry's name take the visitors' path (07 §2).
func checkFor(e db.MonitorEndpoint, c db.MonitorCheck, v CheckSettings) Check {
	out := Check{Type: c.Type, Target: c.Target, CodeMin: int(c.CodeMin), CodeMax: int(c.CodeMax), SkipVerify: c.SkipVerify == 1,
		Probe: c.Probe, Expect: c.Expect, Family: v.Family,
		Public:      c.Role == "public" || (c.Type == TypeTLS && (e.SourceType == SourceService || e.SourceType == SourceDNS)),
		PostQuantum: c.Type == TypeTLS && e.SourceType == SourceService}
	switch c.Type {
	case TypeHTTP, TypeHTTPS, TypeH2C:
		out.Method, out.Path, out.Contains = v.Method, v.Path, v.Contains
		out.Codes, _ = ParseCodes(v.Codes) // validated when saved
		if c.Role == "internal" && v.SkipVerify {
			out.SkipVerify = true
		}
	}
	return out
}

// runAll runs an endpoint's checks at once with the given settings.
func (s *Service) runAll(ctx context.Context, e db.MonitorEndpoint, checks []db.MonitorCheck, v CheckSettings) []Result {
	timeout := time.Duration(e.TimeoutSeconds) * time.Second
	results := make([]Result, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = s.exec.Run(ctx, checkFor(e, c, v), timeout)
		}()
	}
	wg.Wait()
	return results
}

// TestResult is one check of a test run.
type TestResult struct {
	Check  db.MonitorCheck
	Result Result
}

// Test runs an endpoint's checks once with the given settings and stores nothing (07 §2, Test now).
func (s *Service) Test(ctx context.Context, id string, v CheckSettings) ([]TestResult, error) {
	if err := v.Validate(); err != nil {
		return nil, err
	}
	e, err := s.st.R.GetMonitorEndpoint(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	checks, err := s.st.R.ListMonitorChecks(ctx, id)
	if err != nil {
		return nil, err
	}
	results := s.runAll(ctx, e, checks, v)
	out := make([]TestResult, len(checks))
	for i, c := range checks {
		out[i] = TestResult{Check: c, Result: results[i]}
	}
	return out, nil
}

func resultVerdict(r Result) string {
	switch {
	case !r.OK:
		return StateDown
	case r.Degraded:
		return StateDegraded
	}
	return StateUp
}

// transitionMessage says what changed in words, naming the failed path. It may hold internal addresses: it stays in
// the admin UI and notifications, never on public pages.
func transitionMessage(checks []db.MonitorCheck, results []Result, from, to string, lasted time.Duration) string {
	var failing []string
	for i, c := range checks {
		if !results[i].OK || results[i].Degraded {
			name := c.Type
			if c.Role != "" {
				name = c.Role + " path"
			}
			failing = append(failing, name+": "+results[i].Detail)
		}
	}
	switch {
	case to == StateUp && from == StateUnknown:
		return "First checks passed"
	case to == StateUp:
		return "Recovered after " + lasted.Round(time.Second).String()
	case len(failing) > 0:
		return strings.Join(failing, "; ")
	}
	return "Over the latency threshold"
}

// Rollup is the rollup job.
func (s *Service) Rollup(ctx context.Context) (string, error) {
	n, err := s.rollup(ctx)
	return words.Count(n, "bucket", "buckets") + " written", err
}

// Retain is the retention job.
func (s *Service) Retain(ctx context.Context) (string, error) {
	n, err := s.retain(ctx)
	return words.Count(int(n), "row", "rows") + " removed", err
}
