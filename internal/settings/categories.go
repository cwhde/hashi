package settings

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"git.juzo.io/juzo/hashi/internal/clientip"
)

// General: base settings from setup step 2 (02-setup-auth.md §1.2) plus trusted proxies (01-platform.md §8).
type General struct {
	RootDomain          string   `json:"root_domain"`
	AdminDomain         string   `json:"admin_domain"`
	InternalURL         string   `json:"internal_url"`
	TimeDisplay         string   `json:"time_display"` // local or utc
	SyncIntervalSeconds int      `json:"sync_interval_seconds"`
	TrustedProxies      []string `json:"trusted_proxies"`
}

// Security: admin session limits and bootstrap network restriction.
type Security struct {
	AdminIdleTimeoutMinutes int      `json:"admin_idle_timeout_minutes"`
	BootstrapAllowedCIDRs   []string `json:"bootstrap_allowed_cidrs"`
}

// Appearance: theme and public page toggles chosen at setup step 2, the custom theme and comfort options (10-ui §2).
type Appearance struct {
	Theme                  string       `json:"theme"`
	CustomTheme            *CustomTheme `json:"custom_theme,omitempty"`
	ReduceTransparency     bool         `json:"reduce_transparency"`
	PublicDashboardEnabled bool         `json:"public_dashboard_enabled"`
	PublicStatusEnabled    bool         `json:"public_status_enabled"`
	// OverviewWidgets is the start page's widget order and which show (10-ui §3); empty means the default order.
	OverviewWidgets []Widget `json:"overview_widgets,omitempty"`
}

// Widget is one overview widget in the admin's order.
type Widget struct {
	ID      string `json:"id"`
	Visible bool   `json:"visible"`
}

// OverviewWidgetIDs are the overview's widgets in their default order (10-ui §3).
var OverviewWidgetIDs = []string{"changes", "attention", "health", "edge", "security", "certificates", "activity"}

// Time display preferences (09 §2 General).
const (
	TimeLocal = "local"
	TimeUTC   = "utc"
)

// Monitoring: defaults for new endpoints and checks, and how long raw samples stay (07, 09 §2).
type Monitoring struct {
	IntervalSeconds int `json:"interval_seconds"`
	TimeoutSeconds  int `json:"timeout_seconds"`
	CodeMin         int `json:"code_min"`
	CodeMax         int `json:"code_max"`
	DegradedMs      int `json:"degraded_ms"` // 0: no latency threshold
	RetentionDays   int `json:"retention_days"`
}

// Dashboard sort orders of the public app dashboard (07 §8).
const (
	SortName   = "name"
	SortGroup  = "group"
	SortStatus = "status"
)

// Dashboard: the public app dashboard's default order and whether new services show on it (07 §8, 09 §2).
type Dashboard struct {
	DefaultSort        string `json:"default_sort"`
	NewServicesVisible bool   `json:"new_services_visible"`
	// StatusRanges are the ranges the public status page offers, shortest first; StatusDefault the one it opens with
	// (07 §7.1, bug 201).
	StatusRanges  []string `json:"status_ranges"`
	StatusDefault string   `json:"status_default_range"`
}

// StatusRanges is every status page range, shortest first.
var StatusRanges = []string{"hour", "day", "month", "90d"}

// Ranges returns the offered ranges in the page's order, shortest first, whatever order they were saved in.
func (d Dashboard) Ranges() []string {
	var out []string
	for _, r := range StatusRanges {
		if slices.Contains(d.StatusRanges, r) {
			out = append(out, r)
		}
	}
	return out
}

// PublicAssets: the public pages' icon, logos and background (07 §9). Source is the owner's asset folder (empty: none);
// Slots says what each slot holds, its file lives in <data>/assets. Background shows only when switched on.
type PublicAssets struct {
	Title      string               `json:"title"` // both pages' title; empty: the root domain (07 §8.1)
	Source     string               `json:"source"`
	Background bool                 `json:"background"`
	Slots      map[string]AssetSlot `json:"slots"`
}

// AssetSlot is what one slot holds: a file copied from the source (Path names it) or uploaded.
type AssetSlot struct {
	Origin      string `json:"origin"`
	Path        string `json:"path,omitempty"`
	ContentType string `json:"content_type"`
	ETag        string `json:"etag"`
}

// Asset origins.
const (
	AssetFromSource = "source"
	AssetUploaded   = "upload"
)

// StatusPage: the old status page's categories, the endpoints' groups. Order lists category names first to last; Hidden
// ones were left out. Since 13.12 they only seed the public layout once (07 §7 Migration); the layout is the truth.
type StatusPage struct {
	Order  []string `json:"order"`
	Hidden []string `json:"hidden"`
}

// FirewallDefaults: what a new firewall host starts with, and MSS clamping on NetBird-routed traffic (05 §8, 09 §2).
type FirewallDefaults struct {
	NetBirdMode string `json:"netbird_mode"`
	MSSClamp    bool   `json:"mss_clamp"`
}

// AgentDNS: stable internal names for Pulse agents (03 §9). DNS only, never reverse proxy.
type AgentDNS struct {
	Enabled bool   `json:"enabled"`
	Domain  string `json:"domain"`
	IPMode  string `json:"ip_mode"`
	// RemoveStaleAfterHours removes a stale agent's rewrite after this long; 0 keeps it (03 §9).
	RemoveStaleAfterHours int `json:"remove_stale_after_hours"`
}

// Pulse: what agents are told and when they count as stale (09 §2, 08 §2).
type Pulse struct {
	HeartbeatIntervalSeconds int `json:"heartbeat_interval_seconds"`
	StaleFactor              int `json:"stale_factor"`
	// AutoUpdate lets agents installed on a machine update themselves to this Hashi's version (ADR 0003).
	AutoUpdate bool `json:"auto_update"`
}

// EdgeSSO: edge session limits (06 §7).
type EdgeSSO struct {
	MaxSessionHours  int `json:"max_session_hours"`
	IdleTimeoutHours int `json:"idle_timeout_hours"`
	// RememberDevice keeps the session across browser restarts.
	RememberDevice bool `json:"remember_device"`
}

// GeoIP: where the databases come from (06 §12). MaxMind with an account (licence key in the vault), or a download
// address with {edition} in it, such as a mirror of the same files. Empty means no downloads.
type GeoIP struct {
	AccountID string `json:"account_id"`
	URL       string `json:"url"`
}

// Captcha connects Hashi to Cap Standalone (06 §11). The secret key is in the vault, not here.
type Captcha struct {
	Enabled bool `json:"enabled"`
	// ChallengeDomain is the challenge service's name (e.g. cap.hashi.example.com); the browser reaches Cap's public
	// paths and Hashi's challenge page there.
	ChallengeDomain string `json:"challenge_domain"`
	// CapAddress and CapPort are where edges reach Cap's public paths (the compose host port).
	CapAddress string `json:"cap_address"`
	CapPort    int    `json:"cap_port"`
	// VerifyURL is where Hashi checks tokens (over the compose network: http://cap:3000).
	VerifyURL      string `json:"verify_url"`
	SiteKey        string `json:"site_key"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	// AdminServiceID is the Cap dashboard's service, if any: pass_captcha never applies to it (06 §11).
	AdminServiceID string `json:"admin_service_id,omitempty"`
}

// Engine: the abuse engine's numbers and timers (06 §10). Rules decide who; these decide how much and how long.
type Engine struct {
	WAFDefaultMode      string `json:"waf_default_mode"`
	WAFViolations       int    `json:"waf_violations"`
	WAFWindowSeconds    int    `json:"waf_window_seconds"`
	RateRequests        int    `json:"rate_requests"`
	RateWindowSeconds   int    `json:"rate_window_seconds"`
	ErrorRequests       int    `json:"error_requests"`
	ErrorWindowSeconds  int    `json:"error_window_seconds"`
	ChallengeExpirySecs int    `json:"challenge_expiry_seconds"` // 0: a challenge never expires
	ChallengeMaxFailed  int    `json:"challenge_max_failed"`
	ClearanceHours      int    `json:"captcha_clearance_hours"`

	MetersEnabled    bool `json:"meters_enabled"`
	TCPNewPerMinute  int  `json:"tcp_new_per_minute"`
	TCPBurst         int  `json:"tcp_burst"`
	TCPMaxConcurrent int  `json:"tcp_max_concurrent"`
	UDPNewPerMinute  int  `json:"udp_new_per_minute"`
	UDPBurst         int  `json:"udp_burst"`
	UDPPerSecond     int  `json:"udp_per_second"`
	UDPPPSBurst      int  `json:"udp_pps_burst"`
	StagingSeconds   int  `json:"staging_timeout_seconds"`
	PollIntervalSecs int  `json:"poll_interval_seconds"`

	BanFunction       string  `json:"ban_function"`
	BanBaseSeconds    int     `json:"ban_base_seconds"`
	BanK              float64 `json:"ban_k"`
	BanMaxSeconds     int     `json:"ban_max_seconds"`
	BanPermanentAfter int     `json:"ban_permanent_after"` // 0: never permanent
	DecaySeconds      int     `json:"counter_decay_seconds"`

	FeedRefreshSeconds int `json:"feed_refresh_seconds"`
	FeedStaleSeconds   int `json:"feed_stale_seconds"`
}

// WAF modes and ban functions (06 §9, §5.2).
const (
	WAFEnabled     = "enabled"
	WAFHeadersOnly = "headers_only"
	WAFDisabled    = "disabled"

	BanConstant    = "constant"
	BanLinear      = "linear"
	BanExponential = "exponential"
)

// Agent DNS address modes.
const (
	AgentIPSelected = "selected"
	AgentIPPrivate  = "private"
	AgentIPPublic   = "public"
)

// Limits from the spec.
const (
	MaxAdminIdle    = 4 * time.Hour // 02 §3.2
	minSyncInterval = 60
	maxSyncInterval = 24 * 3600
)

// Themes are the built-in themes (10-ui.md §2).
var Themes = []string{"linen", "graphite", "verdant", "violet"}

func defaults(c Category) Category {
	switch c.(type) {
	case General:
		return General{SyncIntervalSeconds: 3600, TrustedProxies: []string{}, TimeDisplay: TimeLocal}
	case Monitoring:
		return Monitoring{IntervalSeconds: 60, TimeoutSeconds: 10, CodeMin: 200, CodeMax: 399, RetentionDays: 30}
	case Dashboard:
		return Dashboard{DefaultSort: SortGroup, NewServicesVisible: true, StatusRanges: slices.Clone(StatusRanges), StatusDefault: "90d"}
	case StatusPage:
		return StatusPage{Order: []string{}, Hidden: []string{}}
	case PublicAssets:
		return PublicAssets{Slots: map[string]AssetSlot{}}
	case FirewallDefaults:
		return FirewallDefaults{NetBirdMode: "peer", MSSClamp: true}
	case Security:
		return Security{
			AdminIdleTimeoutMinutes: int(MaxAdminIdle / time.Minute),
			BootstrapAllowedCIDRs: []string{
				"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "::1/128", "fc00::/7",
			},
		}
	case Pulse:
		return Pulse{HeartbeatIntervalSeconds: 60, StaleFactor: 3, AutoUpdate: true}
	case EdgeSSO:
		return EdgeSSO{MaxSessionHours: 30 * 24, IdleTimeoutHours: 7 * 24, RememberDevice: true}
	case GeoIP:
		return GeoIP{}
	case Captcha:
		return Captcha{VerifyURL: "http://cap:3000", CapPort: 3343, TimeoutSeconds: 5}
	case Engine:
		return Engine{WAFDefaultMode: WAFHeadersOnly, WAFViolations: 5, WAFWindowSeconds: 60, RateRequests: 1600,
			RateWindowSeconds: 10, ErrorRequests: 40, ErrorWindowSeconds: 10, ChallengeExpirySecs: 30 * 60, ChallengeMaxFailed: 15, ClearanceHours: 24,
			MetersEnabled: true, TCPNewPerMinute: 600, TCPBurst: 120, TCPMaxConcurrent: 1000, UDPNewPerMinute: 200,
			UDPBurst: 50, UDPPerSecond: 5000, UDPPPSBurst: 1000, StagingSeconds: 5 * 60, PollIntervalSecs: 3,
			BanFunction: BanExponential, BanBaseSeconds: 15 * 60, BanK: 2, BanMaxSeconds: 30 * 24 * 3600,
			DecaySeconds: 7 * 24 * 3600, FeedRefreshSeconds: 6 * 3600, FeedStaleSeconds: 72 * 3600}
	case AgentDNS:
		return AgentDNS{Domain: "hashi.home.arpa", IPMode: AgentIPSelected}
	case Appearance:
		return Appearance{Theme: "linen", PublicDashboardEnabled: true, PublicStatusEnabled: true}
	}
	return c
}

func (General) Key() string      { return "general" }
func (Security) Key() string     { return "security" }
func (Appearance) Key() string   { return "appearance" }
func (Monitoring) Key() string   { return "monitoring" }
func (Dashboard) Key() string    { return "dashboard" }
func (PublicAssets) Key() string { return "public_assets" }
func (StatusPage) Key() string   { return "status_page" }

func (FirewallDefaults) Key() string { return "firewall_defaults" }
func (AgentDNS) Key() string         { return "internal_agent_dns" }

func (Pulse) Key() string { return "pulse" }

func (EdgeSSO) Key() string { return "edge_sso" }
func (GeoIP) Key() string   { return "geoip" }
func (Engine) Key() string  { return "engine" }
func (Captcha) Key() string { return "captcha" }

var siteKeyRe = regexp.MustCompile(`^[0-9a-f]{10}$`)

// Validate checks Captcha. Off, only the shape of what is filled in is checked.
func (c Captcha) Validate() error {
	if c.TimeoutSeconds < 1 || c.TimeoutSeconds > 30 {
		return invalid("the verification timeout is between 1 and 30 seconds")
	}
	if c.SiteKey != "" && !siteKeyRe.MatchString(c.SiteKey) {
		return invalid("a Cap site key is 10 hexadecimal characters")
	}
	if c.VerifyURL != "" {
		if u, err := url.Parse(c.VerifyURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil {
			return invalid("the verify address is http(s)://host[:port]")
		}
	}
	if c.CapPort < 1 || c.CapPort > 65535 {
		return invalid("the Cap port is between 1 and 65535")
	}
	if !c.Enabled {
		return nil
	}
	switch {
	case c.ChallengeDomain == "" || strings.ContainsAny(c.ChallengeDomain, "/: "):
		return invalid("CAPTCHA needs a challenge domain")
	case c.CapAddress == "":
		return invalid("CAPTCHA needs the address edges reach Cap on")
	case c.SiteKey == "" || c.VerifyURL == "":
		return invalid("CAPTCHA needs a site key and the verify address")
	}
	return nil
}

// Validate checks EdgeSSO.
func (e EdgeSSO) Validate() error {
	if e.MaxSessionHours < 1 || e.MaxSessionHours > 365*24 {
		return invalid("the longest session must be between an hour and a year")
	}
	if e.IdleTimeoutHours < 1 || e.IdleTimeoutHours > e.MaxSessionHours {
		return invalid("the idle timeout must be at least an hour and no longer than the longest session")
	}
	return nil
}

// Validate checks GeoIP.
func (g GeoIP) Validate() error {
	if g.URL == "" {
		return nil
	}
	u, err := url.Parse(g.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || !strings.Contains(g.URL, "{edition}") {
		return invalid("the download address must be https and contain {edition}")
	}
	// It is shown to anyone who can read settings, so it may not hold a password or token.
	if u.User != nil || u.RawQuery != "" {
		return invalid("the download address may not contain a login or a query")
	}
	return nil
}

// Validate checks Engine. Bounds keep a typo from switching protection off or banning for decades.
func (e Engine) Validate() error {
	day := 24 * 3600
	switch {
	case e.WAFDefaultMode == WAFEnabled:
		// 06 §9: body inspection breaks request bodies above about 160 KB with the pinned plugin.
		return invalid("checking request bodies is off until the WAF plugin's upload bug is fixed; use headers_only")
	case e.WAFDefaultMode != WAFHeadersOnly && e.WAFDefaultMode != WAFDisabled:
		return invalid("the WAF mode must be headers_only or disabled")
	case e.WAFViolations < 1 || e.WAFWindowSeconds < 1 || e.WAFWindowSeconds > 3600:
		return invalid("the WAF trigger needs at least one match within a window of up to an hour")
	case e.RateRequests < 10 || e.RateWindowSeconds < 1 || e.RateWindowSeconds > 3600:
		return invalid("the rate trigger needs at least 10 requests within a window of up to an hour")
	case e.ErrorRequests < 1 || e.ErrorWindowSeconds < 1 || e.ErrorWindowSeconds > 3600:
		return invalid("the error trigger needs at least one error within a window of up to an hour")
	case e.ChallengeExpirySecs < 0 || e.ChallengeExpirySecs > 30*day:
		return invalid("a challenge lasts at most 30 days (0 means until solved)")
	case e.ChallengeMaxFailed < 1 || e.ChallengeMaxFailed > 10000:
		return invalid("unsolved requests before a ban must be between 1 and 10,000")
	case e.ClearanceHours < 1 || e.ClearanceHours > 30*24:
		return invalid("a CAPTCHA clearance lasts between an hour and 30 days")
	case e.TCPNewPerMinute < 1 || e.TCPBurst < 1 || e.TCPMaxConcurrent < 1 || e.UDPNewPerMinute < 1 || e.UDPBurst < 1 ||
		e.UDPPerSecond < 1 || e.UDPPPSBurst < 1:
		return invalid("meter limits must be positive")
	case e.StagingSeconds < 10 || e.StagingSeconds > day:
		return invalid("the staging timeout must be between 10 seconds and a day")
	case e.PollIntervalSecs < 1 || e.PollIntervalSecs > 60:
		return invalid("the host link polls every 1 to 60 seconds")
	case e.BanFunction != BanConstant && e.BanFunction != BanLinear && e.BanFunction != BanExponential:
		return invalid("the ban function must be constant, linear or exponential")
	case e.BanBaseSeconds < 60 || e.BanMaxSeconds < e.BanBaseSeconds || e.BanMaxSeconds > 3650*day:
		return invalid("a ban lasts at least a minute, and the longest ban at least as long as the first")
	case e.BanK < 1 || e.BanK > 100:
		return invalid("the ban factor must be between 1 and 100")
	case e.BanPermanentAfter < 0:
		return invalid("permanent after cannot be negative")
	case e.DecaySeconds < 3600 || e.DecaySeconds > 365*day:
		return invalid("counters drop by one per quiet period of an hour to a year")
	case e.FeedRefreshSeconds < 15*60 || e.FeedStaleSeconds < e.FeedRefreshSeconds:
		return invalid("feeds refresh at most every 15 minutes, and stay valid at least one refresh")
	}
	return nil
}

// Validate checks Pulse.
func (p Pulse) Validate() error {
	if p.HeartbeatIntervalSeconds < 10 || p.HeartbeatIntervalSeconds > 86400 {
		return invalid("heartbeat interval must be between 10 seconds and a day")
	}
	if p.StaleFactor < 2 || p.StaleFactor > 100 {
		return invalid("stale threshold must be between 2 and 100 missed heartbeats")
	}
	return nil
}

// Validate checks AgentDNS.
func (a AgentDNS) Validate() error {
	d, ok := normalizeFQDN(a.Domain)
	if !ok || d != a.Domain || !strings.Contains(d, ".") {
		return invalid("internal domain %q must be a lower-case domain name", a.Domain)
	}
	if a.IPMode != AgentIPSelected && a.IPMode != AgentIPPrivate && a.IPMode != AgentIPPublic {
		return invalid("address mode must be selected, private or public")
	}
	if a.RemoveStaleAfterHours < 0 {
		return invalid("the stale removal time cannot be negative")
	}
	return nil
}

// Configured reports whether setup step 2 has saved the base settings.
func (g General) Configured() bool { return g.RootDomain != "" }

// Validate checks General. Empty domains are allowed only before setup step 2 (all three empty together).
func (g General) Validate() error {
	if g.RootDomain == "" && g.AdminDomain == "" && g.InternalURL == "" {
		return g.validateCommon()
	}
	root, ok := normalizeFQDN(g.RootDomain)
	if !ok || !strings.Contains(root, ".") {
		return invalid("root domain %q is not a domain name", g.RootDomain)
	}
	admin, ok := normalizeFQDN(g.AdminDomain)
	if !ok || (admin != root && !strings.HasSuffix(admin, "."+root)) {
		return invalid("admin domain %q must be a domain name under %s", g.AdminDomain, root)
	}
	if root != g.RootDomain || admin != g.AdminDomain {
		return invalid("domains must be lower case without a trailing dot")
	}
	u, err := url.Parse(g.InternalURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return invalid("internal URL %q must be an absolute http(s) URL", g.InternalURL)
	}
	return g.validateCommon()
}

// ValidateNew refuses public trusted proxies on save (bug 48); see Security.ValidateNew for why reads don't.
func (g General) ValidateNew() error {
	if _, err := clientip.ParsePrivatePrefixes(g.TrustedProxies); err != nil {
		return invalid("trusted proxies: %v", err)
	}
	return nil
}

func (g General) validateCommon() error {
	if g.SyncIntervalSeconds < minSyncInterval || g.SyncIntervalSeconds > maxSyncInterval {
		return invalid("sync interval must be between 1 minute and 24 hours")
	}
	if _, err := clientip.ParsePrefixes(g.TrustedProxies); err != nil {
		return invalid("trusted proxies: %v", err)
	}
	if g.TimeDisplay != "" && g.TimeDisplay != TimeLocal && g.TimeDisplay != TimeUTC { // "" is local
		return invalid("times show in local time or UTC")
	}
	return nil
}

// Validate checks Security.
func (s Security) Validate() error {
	if s.AdminIdleTimeoutMinutes < 5 || time.Duration(s.AdminIdleTimeoutMinutes)*time.Minute > MaxAdminIdle {
		return invalid("admin idle timeout must be between 5 minutes and 4 hours")
	}
	if len(s.BootstrapAllowedCIDRs) == 0 {
		return invalid("bootstrap needs at least one allowed network")
	}
	if _, err := clientip.ParsePrefixes(s.BootstrapAllowedCIDRs); err != nil {
		return invalid("bootstrap networks: %v", err)
	}
	return nil
}

// ValidateNew refuses public bootstrap networks on save (bug 49). A stored public range still loads, so an old value
// never stops Hashi from starting; the next save has to fix it.
func (s Security) ValidateNew() error {
	if _, err := clientip.ParsePrivatePrefixes(s.BootstrapAllowedCIDRs); err != nil {
		return invalid("bootstrap networks: %v", err)
	}
	return nil
}

// AdminIdle is the configured idle lifetime.
func (s Security) AdminIdle() time.Duration {
	return time.Duration(s.AdminIdleTimeoutMinutes) * time.Minute
}

// Validate checks Appearance: a known theme, and a readable custom theme when it is chosen or stored.
func (a Appearance) Validate() error {
	if a.CustomTheme != nil {
		if err := a.CustomTheme.Validate(); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, w := range a.OverviewWidgets {
		if !slices.Contains(OverviewWidgetIDs, w.ID) {
			return invalid("unknown overview widget %q", w.ID)
		}
		if seen[w.ID] {
			return invalid("overview widget %q is listed twice", w.ID)
		}
		seen[w.ID] = true
	}
	switch {
	case a.Theme == ThemeCustom && a.CustomTheme == nil:
		return invalid("choose or save a custom theme first")
	case a.Theme != ThemeCustom && !slices.Contains(Themes, a.Theme):
		return invalid("unknown theme %q", a.Theme)
	}
	return nil
}

// repair makes stored appearance data safe to load (10-ui.md §2: invalid stored theme data falls back): a custom theme
// that no longer validates is dropped, and the theme falls back to Warm Linen, the default.
func (a Appearance) repair() Category {
	if a.CustomTheme != nil && a.CustomTheme.Validate() != nil {
		a.CustomTheme = nil
	}
	if a.Theme == ThemeCustom && a.CustomTheme == nil || a.Theme != ThemeCustom && !slices.Contains(Themes, a.Theme) {
		a.Theme = "linen"
	}
	// A widget a later version dropped is left out rather than failing the whole category.
	a.OverviewWidgets = slices.DeleteFunc(slices.Clone(a.OverviewWidgets), func(w Widget) bool {
		return !slices.Contains(OverviewWidgetIDs, w.ID)
	})
	return a
}

// Validate checks Monitoring.
func (m Monitoring) Validate() error {
	switch {
	case m.IntervalSeconds < 10 || m.IntervalSeconds > 86400:
		return invalid("check interval is 10 s to 1 day")
	case m.TimeoutSeconds < 1 || m.TimeoutSeconds > 60:
		return invalid("timeout is 1 to 60 s")
	case m.TimeoutSeconds >= m.IntervalSeconds:
		return invalid("the timeout must be shorter than the interval")
	case m.CodeMin < 100 || m.CodeMax > 599 || m.CodeMin > m.CodeMax:
		return invalid("healthy HTTP codes are a range within 100-599")
	case m.DegradedMs < 0 || m.DegradedMs > 60000:
		return invalid("the latency threshold is 0 (none) to 60000 ms")
	case m.RetentionDays < 1 || m.RetentionDays > 400:
		return invalid("raw samples are kept 1 to 400 days")
	}
	return nil
}

// Validate checks Dashboard.
func (d Dashboard) Validate() error {
	if d.DefaultSort != SortName && d.DefaultSort != SortGroup && d.DefaultSort != SortStatus {
		return invalid("sort by name, group or status")
	}
	for _, r := range d.StatusRanges {
		if !slices.Contains(StatusRanges, r) {
			return invalid("unknown status page range %q", r)
		}
	}
	if len(d.Ranges()) == 0 {
		return invalid("the status page needs at least one range")
	}
	if !slices.Contains(d.StatusRanges, d.StatusDefault) {
		return invalid("the status page opens with one of its ranges")
	}
	return nil
}

// Validate checks PublicAssets.
func (a PublicAssets) Validate() error {
	if utf8.RuneCountInString(a.Title) > 60 || strings.ContainsFunc(a.Title, unicode.IsControl) {
		return invalid("the title has at most 60 characters on one line")
	}
	if a.Source != "" {
		u, err := url.Parse(a.Source)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
			return invalid("the asset source must be an http or https address without a query")
		}
	}
	for k, v := range a.Slots {
		if k != "icon" && k != "logo_dark" && k != "logo_light" && k != "background" {
			return invalid("unknown asset slot %q", k)
		}
		if (v.Origin != AssetFromSource && v.Origin != AssetUploaded) || v.ContentType == "" || v.ETag == "" {
			return invalid("asset slot %q is incomplete", k)
		}
	}
	return nil
}

// Validate checks StatusPage.
func (p StatusPage) Validate() error {
	for _, l := range [][]string{p.Order, p.Hidden} {
		if len(l) > 500 {
			return invalid("at most 500 categories")
		}
		for _, n := range l {
			if n == "" || len(n) > 200 {
				return invalid("a category name has 1 to 200 characters")
			}
		}
	}
	return nil
}

// Validate checks FirewallDefaults.
func (f FirewallDefaults) Validate() error {
	if f.NetBirdMode != "disabled" && f.NetBirdMode != "peer" && f.NetBirdMode != "routing" {
		return invalid("NetBird mode is disabled, peer or routing")
	}
	return nil
}

// normalizeFQDN lower-cases and checks label syntax (RFC 1123 host names).
func normalizeFQDN(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
	if s == "" || len(s) > 253 {
		return "", false
	}
	for l := range strings.SplitSeq(s, ".") {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return "", false
		}
		for _, r := range l {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return "", false
			}
		}
	}
	return s, true
}
