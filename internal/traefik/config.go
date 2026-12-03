package traefik

// Traefik configuration as Go structs (CLAUDE.md: renderers marshal structs, never template YAML). Field names follow
// the captured v3.7.16 files in testdata/contracts/traefik/. Maps marshal with sorted keys, so output is deterministic.

type staticConfig struct {
	Global      global                `yaml:"global"`
	EntryPoints map[string]entryPoint `yaml:"entryPoints"`
	API         api                   `yaml:"api"`
	Ping        ping                  `yaml:"ping"`
	Providers   providers             `yaml:"providers"`
	Log         logConfig             `yaml:"log"`
	AccessLog   accessLog             `yaml:"accessLog"`
}

// global turns off the update check and usage reporting: edges make no outbound calls of their own.
type global struct {
	CheckNewVersion    bool `yaml:"checkNewVersion"`
	SendAnonymousUsage bool `yaml:"sendAnonymousUsage"`
}

type entryPoint struct {
	Address          string            `yaml:"address"`
	HTTP             *entryPointHTTP   `yaml:"http,omitempty"`
	ForwardedHeaders *forwardedHeaders `yaml:"forwardedHeaders,omitempty"`
}

type entryPointHTTP struct {
	Redirections *redirections `yaml:"redirections,omitempty"`
}

type redirections struct {
	EntryPoint redirectEntryPoint `yaml:"entryPoint"`
}

type redirectEntryPoint struct {
	To     string `yaml:"to"`
	Scheme string `yaml:"scheme"`
}

type forwardedHeaders struct {
	TrustedIPs []string `yaml:"trustedIPs"`
}

type api struct {
	Insecure  bool `yaml:"insecure"`
	Dashboard bool `yaml:"dashboard"`
}

type ping struct {
	EntryPoint string `yaml:"entryPoint"`
}

type providers struct {
	File fileProvider `yaml:"file"`
}

type fileProvider struct {
	Directory string `yaml:"directory"`
	Watch     bool   `yaml:"watch"`
}

type logConfig struct {
	Format   string `yaml:"format"`
	Level    string `yaml:"level"`
	FilePath string `yaml:"filePath"`
}

type accessLog struct {
	Format   string `yaml:"format"`
	FilePath string `yaml:"filePath"`
}

type dynamicConfig struct {
	HTTP *httpConfig `yaml:"http,omitempty"`
	TCP  *tcpConfig  `yaml:"tcp,omitempty"`
	UDP  *udpConfig  `yaml:"udp,omitempty"`
	TLS  *tlsConfig  `yaml:"tls,omitempty"`
}

// TCP and UDP routers and services in the shape Traefik v3.7.16 accepted (testdata/contracts/traefik/streams).
type tcpConfig struct {
	Routers  map[string]tcpRouter  `yaml:"routers,omitempty"`
	Services map[string]tcpService `yaml:"services,omitempty"`
}

type tcpRouter struct {
	EntryPoints []string `yaml:"entryPoints"`
	Rule        string   `yaml:"rule"`
	Service     string   `yaml:"service"`
}

type tcpService struct {
	LoadBalancer *tcpLoadBalancer `yaml:"loadBalancer"`
}

type tcpLoadBalancer struct {
	ProxyProtocol *proxyProtocol `yaml:"proxyProtocol,omitempty"`
	Servers       []streamServer `yaml:"servers"`
}

type proxyProtocol struct {
	Version int `yaml:"version"`
}

type streamServer struct {
	Address string `yaml:"address"`
}

type udpConfig struct {
	Routers  map[string]udpRouter  `yaml:"routers,omitempty"`
	Services map[string]udpService `yaml:"services,omitempty"`
}

type udpRouter struct {
	EntryPoints []string `yaml:"entryPoints"`
	Service     string   `yaml:"service"`
}

type udpService struct {
	LoadBalancer *udpLoadBalancer `yaml:"loadBalancer"`
}

type udpLoadBalancer struct {
	Servers []streamServer `yaml:"servers"`
}

type httpConfig struct {
	Routers           map[string]router           `yaml:"routers,omitempty"`
	Middlewares       map[string]middleware       `yaml:"middlewares,omitempty"`
	Services          map[string]service          `yaml:"services,omitempty"`
	ServersTransports map[string]serversTransport `yaml:"serversTransports,omitempty"`
}

// serversTransport is how Traefik talks TLS to an https upstream (04 §1 kind semantics).
type serversTransport struct {
	ServerName         string              `yaml:"serverName,omitempty"`
	InsecureSkipVerify bool                `yaml:"insecureSkipVerify,omitempty"`
	ForwardingTimeouts *forwardingTimeouts `yaml:"forwardingTimeouts,omitempty"`
}

// forwardingTimeouts are Go durations (testdata/contracts/traefik/traffic/dynamic_capture.yml).
type forwardingTimeouts struct {
	DialTimeout           string `yaml:"dialTimeout,omitempty"`
	ResponseHeaderTimeout string `yaml:"responseHeaderTimeout,omitempty"`
	IdleConnTimeout       string `yaml:"idleConnTimeout,omitempty"`
}

type router struct {
	Rule        string     `yaml:"rule"`
	EntryPoints []string   `yaml:"entryPoints"`
	Middlewares []string   `yaml:"middlewares,omitempty"`
	Service     string     `yaml:"service"`
	Priority    int        `yaml:"priority,omitempty"`
	TLS         *routerTLS `yaml:"tls,omitempty"`
}

// routerTLS marshals as {} when no options are named: certificates come from the file provider's store.
type routerTLS struct {
	Options string `yaml:"options,omitempty"`
}

// compress is Traefik's compress middleware (schema_v3_file_provider.json).
type compress struct {
	ExcludedContentTypes []string `yaml:"excludedContentTypes,omitempty"`
}

type middleware struct {
	Headers          *headers          `yaml:"headers,omitempty"`
	Compress         *compress         `yaml:"compress,omitempty"`
	ForwardAuth      *forwardAuth      `yaml:"forwardAuth,omitempty"`
	StripPrefix      *stripPrefix      `yaml:"stripPrefix,omitempty"`
	ReplacePath      *replacePath      `yaml:"replacePath,omitempty"`
	ReplacePathRegex *replacePathRegex `yaml:"replacePathRegex,omitempty"`
}

type stripPrefix struct {
	Prefixes []string `yaml:"prefixes"`
}

type replacePath struct {
	Path string `yaml:"path"`
}

type replacePathRegex struct {
	Regex       string `yaml:"regex"`
	Replacement string `yaml:"replacement"`
}

type headers struct {
	// An empty value removes the header (testdata/contracts/traefik/traffic/ finding 3).
	CustomRequestHeaders  map[string]string `yaml:"customRequestHeaders,omitempty"`
	CustomResponseHeaders map[string]string `yaml:"customResponseHeaders,omitempty"`
	STSSeconds            int               `yaml:"stsSeconds,omitempty"`
	STSIncludeSubdomains  bool              `yaml:"stsIncludeSubdomains,omitempty"`
	ContentTypeNosniff    bool              `yaml:"contentTypeNosniff,omitempty"`
	ReferrerPolicy        string            `yaml:"referrerPolicy,omitempty"`
}

type forwardAuth struct {
	AuthResponseHeaders []string `yaml:"authResponseHeaders,omitempty"`
	Address             string   `yaml:"address"`
	TrustForwardHeader  bool     `yaml:"trustForwardHeader"`
}

type service struct {
	LoadBalancer *loadBalancer `yaml:"loadBalancer,omitempty"`
	Failover     *failover     `yaml:"failover,omitempty"`
}

type loadBalancer struct {
	// PassHostHeader false sends the server URL's host instead of the public name (traffic/ finding 1).
	PassHostHeader   *bool        `yaml:"passHostHeader,omitempty"`
	Servers          []server     `yaml:"servers"`
	HealthCheck      *healthCheck `yaml:"healthCheck,omitempty"`
	ServersTransport string       `yaml:"serversTransport,omitempty"`
}

type server struct {
	URL    string `yaml:"url"`
	Weight *int   `yaml:"weight,omitempty"`
}

type healthCheck struct {
	Path     string `yaml:"path"`
	Interval string `yaml:"interval"`
	Timeout  string `yaml:"timeout"`
}

type failover struct {
	Service  string `yaml:"service"`
	Fallback string `yaml:"fallback"`
}

type tlsConfig struct {
	Certificates []certFile           `yaml:"certificates,omitempty"`
	Options      map[string]tlsOption `yaml:"options,omitempty"`
}

type tlsOption struct {
	MinVersion       string   `yaml:"minVersion"`
	CurvePreferences []string `yaml:"curvePreferences,omitempty"`
}

// TLSOptionDefault is Traefik's name for the TLS option every router uses unless it names another.
const TLSOptionDefault = "default"

// PostQuantumTLS is the only TLS Hashi's Traefik serves (invariant 23): TLS 1.3 and the hybrid ML-KEM key exchange, so a
// client without post-quantum support is refused at the handshake.
var PostQuantumTLS = tlsOption{MinVersion: "VersionTLS13", CurvePreferences: []string{"X25519MLKEM768"}}

type certFile struct {
	CertFile string `yaml:"certFile"`
	KeyFile  string `yaml:"keyFile"`
}

// userFile is 30-user-middlewares.yml: the user's middlewares as parsed by usermw, marshalled back (04 §4).
type userFile struct {
	HTTP struct {
		Middlewares map[string]any `yaml:"middlewares"`
	} `yaml:"http"`
}
