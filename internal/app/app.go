// Package app wires Hashi together: config, logging, store, jobs and the three listeners.
// It is the only package allowed to hold process-wide state.
package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"git.juzo.io/juzo/hashi/internal/appicons"
	"git.juzo.io/juzo/hashi/internal/assets"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"

	"git.juzo.io/juzo/hashi/internal/adguard"
	"git.juzo.io/juzo/hashi/internal/audit"
	"git.juzo.io/juzo/hashi/internal/auth"
	"git.juzo.io/juzo/hashi/internal/certs"
	"git.juzo.io/juzo/hashi/internal/clientip"
	"git.juzo.io/juzo/hashi/internal/dns"
	"git.juzo.io/juzo/hashi/internal/dns/hetzner"
	"git.juzo.io/juzo/hashi/internal/edge"
	"git.juzo.io/juzo/hashi/internal/feeds"
	"git.juzo.io/juzo/hashi/internal/firewall"
	"git.juzo.io/juzo/hashi/internal/geoip"
	"git.juzo.io/juzo/hashi/internal/httpapi"
	"git.juzo.io/juzo/hashi/internal/httpapi/gen"
	"git.juzo.io/juzo/hashi/internal/ipsets"
	"git.juzo.io/juzo/hashi/internal/jobs"
	"git.juzo.io/juzo/hashi/internal/logring"
	"git.juzo.io/juzo/hashi/internal/monitor"
	"git.juzo.io/juzo/hashi/internal/notify"
	"git.juzo.io/juzo/hashi/internal/pq"
	"git.juzo.io/juzo/hashi/internal/pulse"
	"git.juzo.io/juzo/hashi/internal/rules"
	"git.juzo.io/juzo/hashi/internal/scripts"
	"git.juzo.io/juzo/hashi/internal/secrets"
	"git.juzo.io/juzo/hashi/internal/security"
	"git.juzo.io/juzo/hashi/internal/services"
	"git.juzo.io/juzo/hashi/internal/settings"
	"git.juzo.io/juzo/hashi/internal/setup"
	"git.juzo.io/juzo/hashi/internal/sshx"
	"git.juzo.io/juzo/hashi/internal/store"
	"git.juzo.io/juzo/hashi/internal/store/db"
	hsync "git.juzo.io/juzo/hashi/internal/sync"
	"git.juzo.io/juzo/hashi/internal/traefik"
	"git.juzo.io/juzo/hashi/internal/vault"
	"git.juzo.io/juzo/hashi/internal/waf"
	"git.juzo.io/juzo/hashi/internal/web"
	"git.juzo.io/juzo/hashi/internal/words"
)

// Build information, set with -ldflags "-X git.juzo.io/juzo/hashi/internal/app.Version=…".
var (
	Version = "dev"
	Commit  = "unknown"
)

const shutdownGrace = 15 * time.Second

// NewLogger returns the JSON logger every component uses, wrapped by the redacting handler.
func NewLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(secrets.NewRedactingHandler(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				a.Value = slog.TimeValue(a.Value.Time().UTC()) // invariant 6
			}
			return a
		},
	})))
}

// Run starts Hashi and blocks until ctx is cancelled or a listener fails.
// ready, when non-nil, receives the bound admin address once all listeners accept connections.
func Run(ctx context.Context, cfg Config, log *slog.Logger, ready func(adminAddr string)) error {
	log.Info("starting", "version", Version, "commit", Commit, "db_path", cfg.DBPath())
	if cfg.Stdout == nil {
		cfg.Stdout = os.Stdout
	}
	if cfg.Logs == nil {
		cfg.Logs = logring.New(1)
	}

	unlock, err := store.Lock(cfg.DataDir)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := store.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	if err := st.Migrate(ctx, log.With("component", "store")); err != nil {
		return err
	}

	v, err := openVault(ctx, st, cfg, log)
	if err != nil {
		return err
	}

	al := audit.New(v.Operational("audit-correlation"))
	ip := clientip.New(nil)
	sessions := auth.NewManager(st, al, v.Operational("csrf"))
	cfgSettings := settings.New(st)
	cfgSettings.Subscribe(func(c settings.Category) {
		switch c := c.(type) {
		case settings.General:
			p, err := clientip.ParsePrefixes(c.TrustedProxies)
			if err == nil { // stored values were validated; a parse error here keeps the previous list
				ip.SetTrusted(p)
			}
		case settings.Security:
			sessions.SetIdle(c.AdminIdle())
		}
	})
	public := newPublicToggles()
	cfgSettings.Subscribe(public.update)
	if err := cfgSettings.Load(ctx); err != nil {
		return err
	}
	passkeys := auth.NewPasskeys(st, relyingParty(st, cfg))
	setupSvc := setup.New(st, v, al)
	setupSvc.SkipUnbuilt = devBuild
	rp := relyingParty(st, cfg)
	setupSvc.RPID = func(ctx context.Context) (string, error) {
		r, err := rp(ctx)
		return r.ID, err
	}
	sessions.OnRevoke(passkeys.DropSession)
	sessions.OnRevoke(setupSvc.DropSession)

	if err := ensureBootstrap(ctx, st, setupSvc, al, cfg.Stdout, log); err != nil {
		return err
	}

	openDNS := cfg.dnsProviders
	if openDNS == nil {
		if openDNS, err = devDNSProviders(cfg); err != nil {
			return err
		}
	}
	// Outbound connections to systems Hashi doesn't run record their key exchange (invariant 23); Connections shows it.
	seenPQ := pq.NewSeen()
	if openDNS == nil {
		openDNS = openDNSProvider(seenPQ)
	}
	dnsSvc := dns.NewService(st, v, al, openDNS)

	runner := jobs.New(st.Q, log)
	runner.PauseWhile(v.Locked) // strict mode: jobs that need secrets wait for the unlock (02 §5.5)
	if err := runner.Register(ctx, jobs.Job{Kind: "session_cleanup", Interval: time.Hour, RunsLocked: true, Run: sessions.Cleanup}); err != nil {
		return err
	}
	// Nightly copy of the database at 03:30 UTC, 14 kept (11-delivery.md §8); the host's own backup takes /data off-host.
	if err := runner.Register(ctx, jobs.Job{Kind: "backup.nightly", Interval: 24 * time.Hour, At: jobs.Daily(3, 30), RunsLocked: true, Run: func(ctx context.Context) (string, error) {
		path, err := st.NightlyBackup(ctx, time.Now(), 14)
		if err != nil {
			return "", err
		}
		fi, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("wrote %s (%.1f MB), newest 14 kept", filepath.Base(path), float64(fi.Size())/1e6), nil
	}}); err != nil {
		return err
	}
	// The observed snapshot follows the sync interval from the base settings (read at start; a change applies after a restart).
	general, err := settings.Get[settings.General](ctx, st.R)
	if err != nil {
		return err
	}
	// Traefik hosts over SSH (04) and Hashi-issued certificates (03 §5.3); both write only through their sync plans.
	downloads := &http.Client{Timeout: 5 * time.Minute}
	traefikMgr := traefik.NewManager(st, v, al,
		func(ctx context.Context, c sshx.Config) (traefik.Conn, error) { return sshx.Dial(ctx, c) },
		func(ctx context.Context, arch string) ([]byte, error) {
			return traefik.Download(ctx, downloads, "", arch)
		})
	certMgr := certs.NewManager(st, v, al, certs.DNSSolver(st, dnsSvc), &http.Client{Timeout: time.Minute}, log)
	if err := devEdge(cfg, traefikMgr, certMgr); err != nil {
		return err
	}
	// IP sets (05a) and firewall hosts (05): host items resolve through the firewall manager.
	ipSets := ipsets.NewService(st, al, log.With("component", "ipsets"), nil)
	fwMgr := firewall.NewManager(st, v, al, ipSets,
		func(ctx context.Context, c sshx.Config) (firewall.Conn, error) { return sshx.Dial(ctx, c) })
	// Address sets in target positions (05a §5.2): upstreams, DNS values; generated host and service records (03 §5).
	ipSets.AddConsumers(services.Consumers)
	ipSets.AddConsumers(dns.Consumers)
	ipSets.AddConsumers(traefik.SSHConsumers)
	ipSets.AddConsumers(rules.Consumers) // bug 57
	traefikMgr.UseTargets(ipSets.ResolveTarget)
	fwMgr.UseSSHTargets(ipSets.ResolveTarget)
	dnsSvc.UseTargets(ipSets.ResolveTarget)
	dnsSvc.UseGenerator(fwMgr.Records(ipSets.ResolveTarget))
	if err := devFirewall(cfg, fwMgr); err != nil {
		return err
	}
	subs := append(dnsSvc.Subsystems(), traefikMgr.Subsystems()...)
	subs = append(subs, fwMgr.Subsystems()...)
	// Scripts on firewall hosts (09 §1) use the firewall's SSH credential and pinned host key.
	scriptSvc := scripts.New(st, v, al, log, func(ctx context.Context, id string) (scripts.Host, error) { return fwMgr.Dial(ctx, id) })
	subs = append(subs, scriptSvc.Subsystems()...)
	pulseSvc := pulse.New(st, v, al)
	ipSets.SetPulse(func(ctx context.Context, id, scope, selector string) ([]netip.Addr, error) {
		return pulseSvc.Addrs(ctx, st.R, id, scope, selector)
	}, func(ctx context.Context, q *db.Queries, id string) error {
		_, err := q.GetPulseAgent(ctx, id)
		return err
	})
	pulseSvc.OnChange(func(ctx context.Context) {
		// Hosts behind a router that follow an agent take its new addresses first (bug 23).
		if err := fwMgr.FollowAgents(ctx); err != nil {
			log.Warn("firewall hosts after a Pulse address change", "err", err)
		}
		changed, err := ipSets.Recompile(ctx)
		if err != nil {
			log.Warn("IP sets after a Pulse address change", "err", err)
			return
		}
		// Activity says what the change reached (08 §4).
		sets, consumers := ipSets.Impact(ctx, changed)
		if err := al.Record(ctx, st.Q, audit.Event{Actor: audit.System, Action: "pulse.dependency_impact", Target: "ip_sets", Outcome: audit.Success,
			Detail: map[string]any{"sets": sets, "consumers": consumers}}); err != nil {
			log.Warn("Pulse dependency impact", "err", err)
		}
	})
	serviceRewrites := fwMgr.Rewrites(ipSets.ResolveTarget)
	adguardSvc := adguard.New(st, v, ipSets.ResolveTarget, func(ctx context.Context) ([]adguard.Desired, error) {
		out, err := serviceRewrites(ctx)
		if err != nil {
			return nil, err
		}
		agents, err := pulseSvc.Rewrites(ctx)
		return append(out, agents...), err
	})
	adguardSvc.UseOriginGone(pulseSvc.OriginGone)
	adguardSvc.RecordKeyExchange(seenPQ)
	ipSets.AddConsumers(adguard.Consumers)
	subs = append(subs, adguardSvc.Subsystems()...)
	syncEngine := hsync.New(st, al, append(subs, certMgr.Subsystems()...)...)
	if err := syncEngine.Start(ctx); err != nil {
		return err
	}
	// A saved script plans its hosts; the plans are high risk and wait for approval (09 §1).
	scriptSvc.OnSave(func(ctx context.Context, hostIDs []string, actor string) {
		for _, h := range hostIDs {
			if _, err := syncEngine.Propose(ctx, scripts.Subsystem, h, hsync.TriggerSave, actor); err != nil {
				log.Warn("scripts plan after a save", "host", h, "err", err)
			}
		}
	})
	if err := scriptSvc.Interrupted(ctx); err != nil {
		return err
	}
	if err := runner.Register(ctx, jobs.Job{Kind: scripts.CollectJobKind, Interval: scripts.CollectInterval, Run: scriptSvc.Collect}); err != nil {
		return err
	}
	// Each run reads the zone fresh and reconciles Hashi's entries (01 §5.4 periodic reconcile).
	if err := runner.Register(ctx, dnsRefreshJob(general, dnsSvc.Reconcile(syncEngine))); err != nil {
		return err
	}

	if err := runner.Register(ctx, jobs.Job{Kind: pulse.ReachJobKind, Interval: pulse.ReachInterval, Run: pulseSvc.CheckReach}); err != nil {
		return err
	}
	if err := runner.Register(ctx, jobs.Job{Kind: adguard.JobKind, Interval: adguard.JobInterval, Run: adguardSvc.Reconcile(syncEngine)}); err != nil {
		return err
	}

	// Monitoring (07): checks, closed-bucket rollups, retention and notification delivery all run without a browser.
	notifier := notify.New(st, v)
	monitorSvc := monitor.New(st, st.Ready, ipSets.ResolveTarget, notifier)
	// Monitoring settings (09 §2): defaults for new endpoints and checks, sample retention.
	if m, err := settings.Get[settings.Monitoring](ctx, st.R); err == nil {
		monitorSvc.UseDefaults(m)
	} else {
		return err
	}
	cfgSettings.Subscribe(func(c settings.Category) {
		if m, ok := c.(settings.Monitoring); ok {
			monitorSvc.UseDefaults(m)
		}
	})
	for _, j := range []jobs.Job{
		{Kind: monitor.JobChecks, Interval: monitor.CheckTick, RunsLocked: true, Run: monitorSvc.RunChecks},
		{Kind: monitor.JobRollup, Interval: monitor.RollupTick, RunsLocked: true, Run: monitorSvc.Rollup},
		{Kind: monitor.JobRetain, Interval: monitor.RetainTick, RunsLocked: true, Run: monitorSvc.Retain},
		{Kind: notify.JobKind, Interval: notify.JobInterval, Run: notifier.Deliver},
	} {
		if err := runner.Register(ctx, j); err != nil {
			return err
		}
	}

	// dns answers refresh and expired elements drop out every minute; a changed compiled set re-plans every managed
	// firewall host (low-risk element changes apply, the rest waits for approval, 05 §4.4).
	if err := runner.Register(ctx, jobs.Job{Kind: ipsets.JobKind, Interval: ipsets.JobInterval, Run: ipSets.Refresh}); err != nil {
		return err
	}
	// Hourly: every managed firewall host is read and planned again; a lost table (a reboot without the boot unit, a
	// flush by hand) comes back through a plan (invariants 15, 16).
	if err := runner.Register(ctx, jobs.Job{Kind: "firewall.reconcile", Interval: time.Hour, Run: func(ctx context.Context) (string, error) {
		plans, err := fwMgr.PlanAll(ctx, syncEngine, audit.System)
		return words.Count(len(plans), "firewall plan", "firewall plans"), err
	}}); err != nil {
		return err
	}
	consumers := setConsumers{
		firewall: func(ctx context.Context) error { _, err := fwMgr.PlanAll(ctx, syncEngine, audit.System); return err },
		traefik:  func(ctx context.Context) error { return traefikMgr.PlanAll(ctx, syncEngine, audit.System) },
		dns:      func(ctx context.Context) error { _, err := dnsSvc.Reconcile(syncEngine)(ctx); return err },
		adguard:  func(ctx context.Context) error { _, err := adguardSvc.Reconcile(syncEngine)(ctx); return err },
		reconnect: func(ctx context.Context, changed []string) {
			adguardSvc.ReconnectUsing(ctx, changed)
			fwMgr.ReconnectUsing(ctx, changed)
			traefikMgr.ReconnectUsing(ctx, changed)
		},
		pendingDNS: monitorSvc.MarkPendingDNS,
		used:       func(ctx context.Context, sets []string) (bool, error) { return targetsUse(ctx, st.R, sets) },
		log:        log,
	}
	ipSets.Subscribe(consumers.changed)

	// Hourly: issue what is missing, renew 30 days ahead (a failure waits certs.RetryAfter), then bring every Traefik
	// host's certificate files up to date.
	if err := runner.Register(ctx, jobs.Job{Kind: certs.JobKind, Interval: certs.JobInterval,
		Run: certMgr.Renew(syncEngine, traefikMgr.Distribute(syncEngine))}); err != nil {
		return err
	}

	// Requests through Hashi-managed Traefik carry the edge token; the resolver trusts their forwarding headers (01 §8).
	edgeToken, err := traefik.EnsureEdgeToken(ctx, st, v)
	if err != nil {
		return fmt.Errorf("edge token: %w", err)
	}
	ip.SetEdgeToken(edgeToken.Reveal())
	if t := devEdgeToken(cfg); t != "" {
		ip.SetEdgeToken(t)
	}

	// Forward auth (06 §2): rules and sets in memory, refreshed on changes and every 30 s. Every service has its root.
	if err := st.Tx(ctx, func(q *db.Queries) error { return rules.EnsureRoots(ctx, q, time.Now()) }); err != nil {
		return fmt.Errorf("rule sets: %w", err)
	}
	geoSvc := geoip.New(filepath.Join(cfg.DataDir, "geoip"), pq.Wrap(&http.Client{Timeout: 5 * time.Minute}, seenPQ, pq.Fixed(pq.KeyGeoIP)), time.Now)
	ipSets.UseGeo(geoSvc.Prefixes)
	edgeEngine := edge.NewEngine(st, ipSets, log.With("component", "edge"))
	edgeEngine.UseGeo(geoSvc.Lookup)
	edgeEngine.UsePartition(func(ctx context.Context) ([]netip.Prefix, []netip.Prefix, error) {
		f, _, _, err := fwMgr.Folded(ctx, st.R)
		if err != nil {
			return nil, nil, err
		}
		// The admin's own addresses count as allowed for the abuse engine too (06 §3).
		own, err := fwMgr.OwnAddresses(ctx, st.R)
		return append(append(f.Allow4, f.Allow6...), own...), append(f.Block4, f.Block6...), err
	})
	// Lockdown's own addresses (06 §19.2): every firewall host's addresses (hashi-hosts) and their host-access sets.
	edgeEngine.UseOwn(func(ctx context.Context) ([]netip.Prefix, error) {
		own, err := fwMgr.OwnAddresses(ctx, st.R)
		if err != nil {
			return nil, err
		}
		hh, err := st.R.GetIPSetBySystemKey(ctx, sql.NullString{String: ipsets.SystemHashiHosts, Valid: true})
		if errors.Is(err, sql.ErrNoRows) {
			return own, nil
		}
		if err != nil {
			return nil, err
		}
		res, err := ipSets.Compile(ctx, st.R, hh.ID)
		return append(own, res.Leaves...), err
	})
	if err := edgeEngine.Rebuild(ctx); err != nil {
		return fmt.Errorf("forward auth: %w", err)
	}

	// Stage A (06 §3): the dynamic sets in memory, persisted on change.
	abuseNow := cfg.abuseNow
	if abuseNow == nil {
		abuseNow = time.Now
	}
	abuse := security.NewEngine(st, log.With("component", "abuse"), abuseNow)
	if c, err := settings.Get[settings.Engine](ctx, st.R); err == nil {
		abuse.UseSettings(c)
	} else {
		return err
	}
	cfgSettings.Subscribe(func(c settings.Category) {
		if c, ok := c.(settings.Engine); ok {
			abuse.UseSettings(c)
		}
	})
	abuse.UseAllowed(edgeEngine.Allowed)
	abuse.UseGeo(func(a netip.Addr) (string, uint, bool) {
		country, _, asn, ok := geoSvc.Lookup(a)
		return country, asn, ok
	})
	// Host links (05 §6): bans reach every managed host's kernel without a plan (invariant 7's exception).
	link := firewall.NewLink(fwMgr, abuse, log.With("component", "hostlink"))
	abuse.OnChange(func() {
		ipSets.Changed(ctx)
		link.Wake()
	})
	if err := abuse.Load(ctx); err != nil {
		return fmt.Errorf("abuse engine: %w", err)
	}
	if n, err := abuse.LiftAllowed(ctx); err != nil {
		log.Warn("abuse engine: lift allowed addresses", "err", err)
	} else if n > 0 {
		log.Info("abuse engine: lifted entries of allowed addresses", "count", n)
	}
	go abuse.Run(ctx)
	if !devBuild {
		go link.Run(ctx)
		// Access-log tail per installed Traefik (06 §6.2).
		go traefik.NewTailer(traefikMgr, log.With("component", "logtail"), accessSink(st, abuse, log.With("component", "logtail"))).Run(ctx)
	}
	cfgSettings.Subscribe(func(c settings.Category) {
		switch c.(type) { // meter thresholds and the MSS clamp re-render the tables through a plan (05 §3.3, 09 §2)
		case settings.Engine, settings.FirewallDefaults:
			if err := runner.Soon(ctx, "firewall.reconcile"); err != nil {
				log.Warn("firewall plan after engine settings", "err", err)
			}
		}
	})
	if err := runner.Register(ctx, jobs.Job{Kind: security.SweepJobKind, Interval: security.SweepJobInterval, RunsLocked: true, Run: abuse.Sweep}); err != nil {
		return err
	}
	// Hourly rollup and retention of the security tables (01 §4.3, bug 99).
	telemetry := security.NewTelemetry(st, time.Now)
	if err := runner.Register(ctx, jobs.Job{Kind: security.TelemetryJobKind, Interval: security.TelemetryJobInterval, RunsLocked: true, Run: telemetry.Run}); err != nil {
		return err
	}
	// Feeds (06 §8): each one refreshed on the engine's interval, emptied when stale.
	fetcher := feeds.NewFetcher(Version)
	fetcher.AllowInternal = devBuild // the dev build's stand-in feeds run on loopback
	feedSvc := feeds.NewService(st, al, ipSets, fetcher, log.With("component", "feeds"), time.Now)
	if err := runner.Register(ctx, jobs.Job{Kind: feeds.JobKind, Interval: feeds.JobInterval, Run: func(ctx context.Context) (string, error) {
		refresh, stale := feedTimes(abuse.Settings())
		return feedSvc.RunDue(ctx, refresh, stale)
	}}); err != nil {
		return err
	}
	ipSets.Subscribe(func(ctx context.Context, _ []string) {
		if err := edgeEngine.Rebuild(ctx); err != nil {
			log.Warn("forward auth after an IP set change", "err", err)
		}
	})
	sso := edge.NewSSO(st, v, pq.Wrap(&http.Client{Timeout: 10 * time.Second}, seenPQ, pq.ByHost(pq.KeySignInHost)), time.Now)
	monitorSvc.UseSession(sso.MonitorCookie) // the public checks pass sign-in rules as a visitor would (06 §7)
	for _, j := range []jobs.Job{
		{Kind: edge.JobKind, Interval: edge.JobInterval, RunsLocked: true, Run: func(ctx context.Context) (string, error) {
			if err := sso.Cleanup(ctx); err != nil {
				log.Warn("edge sessions cleanup", "err", err)
			}
			// The admin service appears through its own workflow (02 §1.6) and gets its root here.
			if err := st.Tx(ctx, func(q *db.Queries) error { return rules.EnsureRoots(ctx, q, time.Now()) }); err != nil {
				return "", err
			}
			return edgeEngine.Refresh(ctx)
		}},
		{Kind: geoip.JobKind, Interval: geoip.JobInterval, Run: func(ctx context.Context) (string, error) {
			src, err := httpapi.GeoSource(ctx, st.R, v)
			if err != nil {
				return "", err
			}
			changed, err := geoSvc.Update(ctx, src, false)
			if changed {
				ipSets.Changed(ctx)
				return "updated", err
			}
			return "", err
		}},
	} {
		if err := runner.Register(ctx, j); err != nil {
			return err
		}
	}

	health := httpapi.NewHealth(map[string]httpapi.Check{"database": st.Ready})
	capCache := &httpapi.CaptchaCache{}
	if c, err := settings.Get[settings.Captcha](ctx, st.R); err == nil {
		capCache.Set(c)
	} else {
		return err
	}
	lockCache := &httpapi.LockdownCache{}
	if l, err := settings.Get[settings.Lockdown](ctx, st.R); err == nil {
		lockCache.Set(l)
	} else {
		return err
	}
	cfgSettings.Subscribe(func(c settings.Category) {
		if l, ok := c.(settings.Lockdown); ok {
			lockCache.Set(l)
		}
	})
	// The WAF runs in forward auth (06 §9); the default configuration is built now, not on the first request.
	wafs := waf.New()
	if err := wafs.Warm(waf.Config{}); err != nil {
		return fmt.Errorf("WAF: %w", err)
	}
	assetStore, err := assets.NewStore(filepath.Join(cfg.DataDir, "assets"))
	if err != nil {
		return err
	}
	if err := refitLogos(ctx, st, assetStore, cfgSettings, log.With("component", "assets")); err != nil {
		log.Warn("public page logos kept as they were", "err", err) // they still serve, only larger
	}
	iconSvc, err := appicons.New(st, filepath.Join(cfg.DataDir, "assets", "apps"), appicons.NewFinder(),
		appicons.NewLibrary(appicons.LibraryBase, &http.Client{Timeout: 30 * time.Second}), log.With("component", "app-icons"))
	if err != nil {
		return err
	}
	api := &httpapi.Server{PQ: seenPQ, Assets: assetStore, AppIcons: iconSvc, AssetSource: assets.Source{Client: &http.Client{Timeout: 30 * time.Second}}, WAF: wafs, Captcha: capCache, Lockdown: lockCache, Feeds: feedSvc, CapEnvFile: cfg.CapEnvFile, CapPort: cfg.CapPort,
		Health: health, Version: gen.Version{Version: Version, Commit: Commit}, Store: st, Sessions: sessions,
		Passkeys: passkeys, Setup: setupSvc, Settings: cfgSettings, DNS: dnsSvc, Traefik: traefikMgr, Certs: certMgr, IPSets: ipSets, AdGuard: adguardSvc, Pulse: pulseSvc, Monitor: monitorSvc, Notify: notifier, Firewall: fwMgr, Scripts: scriptSvc, Edge: edgeEngine, SSO: sso, Security: abuse, GeoIP: geoSvc, Sync: syncEngine, Vault: v, MasterKeyFile: cfg.MasterKeyFile, Audit: al, IP: ip, Logs: cfg.Logs,
		CertsSoon: func(ctx context.Context) error { return runner.Soon(ctx, certs.JobKind) },
		Log:       log.With("component", "api"),
	}
	servers := []*server{{name: "admin", addr: cfg.AdminAddr, handler: adminMux(api)}}
	if cfg.PublicAppsAddr != "" {
		servers = append(servers, &server{name: "public-apps", addr: cfg.PublicAppsAddr, handler: publicMux(api, "apps", &public.apps)})
	}
	if cfg.PublicStatusAddr != "" {
		servers = append(servers, &server{name: "public-status", addr: cfg.PublicStatusAddr, handler: publicMux(api, "status", &public.status)})
	}
	for _, s := range servers {
		if err := s.listen(ctx); err != nil {
			return err
		}
		log.Info("listening", "listener", s.name, "addr", s.ln.Addr().String())
	}
	if ready != nil {
		ready(servers[0].ln.Addr().String())
	}

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return runner.Run(gctx) })
	g.Go(func() error { return iconSvc.Run(gctx) })
	for _, s := range servers {
		g.Go(func() error { return s.serve(log) })
	}
	g.Go(func() error {
		<-gctx.Done()
		health.Drain()
		log.Info("shutting down")
		sctx, cancel := context.WithTimeout(context.WithoutCancel(gctx), shutdownGrace)
		defer cancel()
		var errs []error
		for _, s := range servers {
			errs = append(errs, s.srv.Shutdown(sctx))
		}
		return errors.Join(errs...)
	})
	return g.Wait()
}

// openDNSProvider opens the adapter for a provider type (03 §1: adding a provider is a new module plus a case here).
func openDNSProvider(seen *pq.Seen) dns.Factory {
	return func(typ string, token secrets.Value) (dns.Provider, error) {
		switch typ {
		case "hetzner":
			return hetzner.New(token, hetzner.WithHTTPClient(pq.Wrap(&http.Client{Timeout: 30 * time.Second}, seen, pq.Fixed(pq.KeyDNS)))), nil
		}
		return nil, fmt.Errorf("no adapter for DNS provider type %q", typ)
	}
}

// relyingParty resolves where passkeys are bound: the base settings, or a localhost origin in dev builds.
func relyingParty(st *store.Store, cfg Config) func(context.Context) (auth.RelyingParty, error) {
	return func(ctx context.Context) (auth.RelyingParty, error) {
		if devBuild && cfg.DevWebAuthnOrigin != "" {
			return auth.RelyingParty{ID: "localhost", Origin: cfg.DevWebAuthnOrigin}, nil
		}
		g, err := settings.Get[settings.General](ctx, st.R) // read pool: this runs inside ceremony transactions
		if err != nil || !g.Configured() {
			return auth.RelyingParty{}, err
		}
		return auth.RPFromDomains(g.RootDomain, g.AdminDomain), nil
	}
}

// ensureBootstrap creates and prints bootstrap credentials once, on the first start before setup completes
// (02 §1.1). Later starts keep the stored hash and print nothing.
func ensureBootstrap(ctx context.Context, st *store.Store, s *setup.Service, al *audit.Log, out io.Writer, log *slog.Logger) error {
	done, err := s.Completed(ctx)
	if err != nil || done {
		return err
	}
	if _, err := st.Q.GetBootstrapCredentials(ctx); err == nil {
		log.Info("setup not complete; bootstrap credentials were printed on first start (hashi bootstrap reset prints new ones)")
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var c auth.BootstrapCredentials
	err = st.Tx(ctx, func(q *db.Queries) error {
		var err error
		if c, err = auth.NewBootstrapCredentials(ctx, q, time.Now()); err != nil {
			return err
		}
		return al.Record(ctx, q, audit.Event{Actor: audit.System, Action: "setup.bootstrap_credentials.created"})
	})
	if err != nil {
		return err
	}
	auth.PrintBootstrap(out, c)
	return nil
}

type server struct {
	name    string
	addr    string
	handler http.Handler
	ln      net.Listener
	srv     *http.Server
}

func (s *server) listen(ctx context.Context) error {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("%s listener on %s: %w", s.name, s.addr, err)
	}
	s.ln = ln
	s.srv = &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	return nil
}

func (s *server) serve(log *slog.Logger) error {
	s.srv.ErrorLog = slog.NewLogLogger(log.With("listener", s.name).Handler(), slog.LevelWarn)
	if err := s.srv.Serve(s.ln); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("%s listener: %w", s.name, err)
	}
	return nil
}

func adminMux(api *httpapi.Server) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", web.Handler())
	mux.HandleFunc("GET /assets/{slot}", api.ServeAsset)
	mux.HandleFunc("GET /assets/apps/{name}", api.ServeAppIcon)
	// The install script (08 §1). No session: nothing in it is secret, and the token comes from the admin. The WAF
	// refuses .sh paths (bug 197), so the command names /api/pulse/install; install.sh stays for direct calls.
	script := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/x-shellscript")
		_, _ = w.Write(pulse.Script())
	}
	mux.HandleFunc("GET /api/pulse/install", script)
	mux.HandleFunc("GET /api/pulse/install.sh", script)
	return api.Handler(mux)
}

// publicToggles mirrors the Appearance settings that switch the public pages on and off.
type publicToggles struct {
	apps, status atomic.Bool
}

func newPublicToggles() *publicToggles {
	p := &publicToggles{}
	p.apps.Store(true)
	p.status.Store(true)
	return p
}

func (p *publicToggles) update(c settings.Category) {
	if a, ok := c.(settings.Appearance); ok {
		p.apps.Store(a.PublicDashboardEnabled)
		p.status.Store(a.PublicStatusEnabled)
	}
}

// publicMux serves one public page on its own listener (07 §7, §8): the page, its API and health, nothing of the admin
// API. A disabled page answers 404.
func publicMux(api *httpapi.Server, page string, enabled *atomic.Bool) http.Handler {
	mux := http.NewServeMux()
	// Anonymous visitors never see an error's text (07 §7): it is logged, and they get a plain 500.
	fail := func(w http.ResponseWriter, r *http.Request, err error) {
		if p, ok := errors.AsType[*httpapi.Problem](err); ok && p.Status == http.StatusNotFound {
			http.NotFound(w, r) // a service page that is not there (07 §7.2)
			return
		}
		api.Log.Error("public page", "err", err)
		http.Error(w, "Temporarily unavailable", http.StatusInternalServerError)
	}
	h := gen.NewStrictHandlerWithOptions(api, nil, gen.StrictHTTPServerOptions{RequestErrorHandlerFunc: fail, ResponseErrorHandlerFunc: fail})
	// The wrapper binds path and query parameters; a bad one gets a plain 400 without its text.
	wrap := &gen.ServerInterfaceWrapper{Handler: h, ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
		http.Error(w, "Bad request", http.StatusBadRequest)
	}}
	mux.HandleFunc("GET /healthz", h.GetHealthz)
	mux.HandleFunc("GET /assets/{slot}", onlyIf(enabled, api.ServeAsset))
	mux.HandleFunc("GET /assets/apps/{name}", onlyIf(enabled, api.ServeAppIcon))
	if page == "status" {
		mux.HandleFunc("GET /api/public/status", onlyIf(enabled, h.GetPublicStatus))
		mux.HandleFunc("GET /api/public/status/{slug}", onlyIf(enabled, wrap.GetPublicService))
		mux.HandleFunc("GET /badge/{slug}/{file}", onlyIf(enabled, api.ServeBadge))
	} else {
		mux.HandleFunc("GET /api/public/apps", onlyIf(enabled, h.GetPublicApps))
	}
	mux.HandleFunc("GET /", onlyIf(enabled, web.Public(page, func(r *http.Request) web.Head {
		title, missing := api.PublicTitle(r, page)
		theme, mode, canvas, text := api.PublicTheme(r)
		return web.Head{Title: title, Icon: api.PublicIconURL(r), Missing: missing, Theme: theme, Mode: mode, Canvas: canvas, Text: text}
	}).ServeHTTP))
	return mux
}

func onlyIf(enabled *atomic.Bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !enabled.Load() {
			http.NotFound(w, r)
			return
		}
		next(w, r)
	}
}

// setConsumers is what follows a changed IP set (05a §4.2, 08 §4).
type setConsumers struct {
	firewall, traefik, dns, adguard func(ctx context.Context) error
	reconnect                       func(ctx context.Context, changed []string)
	pendingDNS                      func(ctx context.Context, changed []string) error
	used                            func(ctx context.Context, sets []string) (bool, error)
	log                             *slog.Logger
}

func (c setConsumers) changed(ctx context.Context, sets []string) {
	if err := c.firewall(ctx); err != nil {
		c.log.Warn("firewall plans after an IP set change", "err", err)
	}
	c.reconnect(ctx, sets)
	// Upstreams and DNS values that follow a changed set: every Traefik host and zone is planned again. A set no target
	// uses touches neither; a plan here would apply other waiting changes unreviewed (setup step 7).
	used, err := c.used(ctx, sets)
	if err != nil {
		c.log.Warn("IP set consumers", "err", err)
		return
	}
	if !used {
		return
	}
	if err := c.pendingDNS(ctx, sets); err != nil {
		c.log.Warn("pending DNS after an IP set change", "err", err)
	}
	if err := c.traefik(ctx); err != nil {
		c.log.Warn("Traefik plans after an IP set change", "err", err)
	}
	if err := c.dns(ctx); err != nil {
		c.log.Warn("DNS plans after an IP set change", "err", err)
	}
	if err := c.adguard(ctx); err != nil {
		c.log.Warn("AdGuard plans after an IP set change", "err", err)
	}
}

// targetsUse reports whether a service upstream or DNS value follows one of the sets.
func targetsUse(ctx context.Context, q *db.Queries, sets []string) (bool, error) {
	for _, id := range sets {
		for _, src := range []ipsets.ConsumerSource{services.Consumers, dns.Consumers} {
			c, err := src(ctx, q, id)
			if err != nil {
				return false, err
			}
			if len(c) > 0 {
				return true, nil
			}
		}
	}
	return false, nil
}

// dnsRefreshJob reconciles the DNS zones at the General settings' sync interval (01 §5.4), as read at start.
func dnsRefreshJob(g settings.General, run jobs.Func) jobs.Job {
	return jobs.Job{Kind: "dns.refresh", Interval: time.Duration(g.SyncIntervalSeconds) * time.Second, Run: run}
}

// feedTimes are the feed refresh interval and stale time from the engine settings (06 §8, §10).
func feedTimes(e settings.Engine) (refresh, stale time.Duration) {
	return time.Duration(e.FeedRefreshSeconds) * time.Second, time.Duration(e.FeedStaleSeconds) * time.Second
}

// openVault opens the vault in the stored mode (02 §5.4). Service mode needs the master key file; strict mode ignores
// it and starts locked.
func openVault(ctx context.Context, st *store.Store, cfg Config, log *slog.Logger) (*vault.Vault, error) {
	mode, err := vault.ReadMode(ctx, st.Q)
	if err != nil {
		return nil, err
	}
	if mode == vault.ModeStrict {
		// An empty file is how a compose deployment leaves the key out; one with content is a key left on disk.
		if fi, err := os.Stat(cfg.MasterKeyFile); cfg.MasterKeyFile != "" && err == nil && fi.Size() > 0 {
			log.Warn("strict mode ignores HASHI_MASTER_KEY_FILE; empty that file so the master key is not on disk", "path", cfg.MasterKeyFile)
		}
		v, err := vault.LoadStrict(ctx, st.Q)
		if err != nil {
			return nil, err
		}
		log.Warn("vault locked (strict mode): unlock it with a passkey or the recovery key; jobs that need secrets wait")
		return v, nil
	}
	// Service mode: no master key, no start (02 §5.2).
	master, err := vault.LoadMasterKey(cfg.MasterKeyFile)
	if err != nil {
		return nil, err
	}
	return vault.Load(ctx, st.Q, master)
}
