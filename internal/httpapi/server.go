// Package httpapi implements the generated OpenAPI strict server (api/openapi.yaml).
package httpapi

import (
	"context"
	"errors"
	"git.juzo.io/juzo/hashi/internal/adguard"
	"git.juzo.io/juzo/hashi/internal/appicons"
	"git.juzo.io/juzo/hashi/internal/assets"
	"git.juzo.io/juzo/hashi/internal/pulse"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"git.juzo.io/juzo/hashi/internal/audit"
	"git.juzo.io/juzo/hashi/internal/auth"
	"git.juzo.io/juzo/hashi/internal/certs"
	"git.juzo.io/juzo/hashi/internal/clientip"
	"git.juzo.io/juzo/hashi/internal/dns"
	"git.juzo.io/juzo/hashi/internal/edge"
	"git.juzo.io/juzo/hashi/internal/feeds"
	"git.juzo.io/juzo/hashi/internal/firewall"
	"git.juzo.io/juzo/hashi/internal/geoip"
	"git.juzo.io/juzo/hashi/internal/httpapi/gen"
	"git.juzo.io/juzo/hashi/internal/ipsets"
	"git.juzo.io/juzo/hashi/internal/logring"
	"git.juzo.io/juzo/hashi/internal/monitor"
	"git.juzo.io/juzo/hashi/internal/notify"
	"git.juzo.io/juzo/hashi/internal/pq"
	"git.juzo.io/juzo/hashi/internal/scripts"
	"git.juzo.io/juzo/hashi/internal/security"
	"git.juzo.io/juzo/hashi/internal/settings"
	"git.juzo.io/juzo/hashi/internal/setup"
	"git.juzo.io/juzo/hashi/internal/store"
	hsync "git.juzo.io/juzo/hashi/internal/sync"
	"git.juzo.io/juzo/hashi/internal/traefik"
	"git.juzo.io/juzo/hashi/internal/vault"
	"git.juzo.io/juzo/hashi/internal/waf"
)

// Server implements gen.StrictServerInterface. Fields are wired in internal/app.
type Server struct {
	// PQ records the key exchange of outbound connections (invariant 23); nil shows none.
	PQ       *pq.Seen
	Health   *Health
	Version  gen.Version
	Store    *store.Store
	Sessions *auth.Manager
	Passkeys *auth.Passkeys
	Setup    *setup.Service
	Settings *settings.Service
	DNS      *dns.Service
	Traefik  *traefik.Manager
	Certs    *certs.Manager
	IPSets   *ipsets.Service
	AdGuard  *adguard.Service
	Pulse    *pulse.Service
	Monitor  *monitor.Service
	Notify   *notify.Service
	Firewall *firewall.Manager
	Scripts  *scripts.Service
	Edge     *edge.Engine
	SSO      *edge.SSO
	// Security is Stage A (06 §3); nil runs Stage B only.
	Security *security.Engine
	GeoIP    *geoip.Service
	// CapEnvFile is Cap's password file when Cap runs next to Hashi (06 §11); CapPort is its host port.
	CapEnvFile string
	CapPort    int
	// WAF checks requests in forward auth (06 §9); nil checks nothing.
	WAF *waf.Engine
	// Feeds owns the feed sets (06 §8).
	Feeds *feeds.Service
	// Captcha caches the CAPTCHA settings for forward auth; nil reads them from the database.
	Captcha *CaptchaCache
	// Lockdown caches the lockdown level for forward auth; nil reads it from the database.
	Lockdown *LockdownCache
	// CertsSoon runs the certificate job now (a new service name needs a certificate); nil in tests without a runner.
	CertsSoon func(ctx context.Context) error
	Sync      *hsync.Engine
	Vault     *vault.Vault
	// MasterKeyFile is HASHI_MASTER_KEY_FILE; switching back to service mode checks it holds the master key.
	MasterKeyFile string
	Audit         *audit.Log
	IP            *clientip.Resolver
	Logs          *logring.Ring
	// Assets holds the public pages' icon, logos and background (07 §9); AssetSource reads the owner's asset folder.
	Assets      *assets.Store
	AssetSource assets.Source
	// AppIcons keeps the dashboard apps' icons (07 §9.1).
	AppIcons *appicons.Service
	Log      *slog.Logger

	// rewrites is the search's copy of the AdGuard rewrites (search_rewrites.go).
	rewrites rewriteCache
}

var _ gen.StrictServerInterface = (*Server)(nil)

// Handler returns the admin API: request context → strict handlers with the scope middleware → problem errors.
func (s *Server) Handler(mux *http.ServeMux) http.Handler {
	strict := gen.NewStrictHandlerWithOptions(s, []gen.StrictMiddlewareFunc{s.requireScopes}, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeProblem(w, badRequest(err.Error()))
		},
		ResponseErrorHandlerFunc: s.writeError,
	})
	gen.HandlerFromMux(strict, mux)
	s.edgeRoutes(mux)
	s.challengeRoutes(mux)
	return s.withRequest(limitHeartbeat(mux))
}

// maxHeartbeat bounds what an unauthenticated caller can make Hashi read: the token is checked after decoding (08 §3).
const maxHeartbeat = 64 << 10

func limitHeartbeat(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/pulse/") && strings.HasSuffix(r.URL.Path, "/heartbeat") {
			r.Body = http.MaxBytesReader(w, r.Body, maxHeartbeat)
		}
		next.ServeHTTP(w, r)
	})
}

// writeError renders handler errors: *Problem as-is, anything else as an opaque 500 (details only in the log).
func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var p *Problem
	if errors.As(err, &p) {
		writeProblem(w, p)
		return
	}
	if errors.Is(err, vault.ErrLocked) {
		writeProblem(w, vaultLocked())
		return
	}
	s.Log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeProblem(w, &Problem{Type: "/problems/internal", Title: "Internal error", Status: http.StatusInternalServerError,
		Detail: "Failed, nothing changed · see the log"})
}

func (s *Server) now() time.Time { return s.Sessions.Now() }
