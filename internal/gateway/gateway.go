// Package gateway is the single entry point of the API. It checks tokens, limits
// requests and passes them on to the service that handles them.
package gateway

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/httpapi"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/ims-erp/system/pkg/logger"
)

const prefix = "/api/v1/"

// Service is a service behind the gateway.
type Service struct {
	Name       string
	EnvKey     string // environment variable with its address
	DefaultURL string
	Modules    []string // first part of the paths it serves
}

// Services lists all services. Reading and changing clients are separate services.
var Services = []Service{
	{"auth", "ERP_GATEWAY_AUTH_URL", "http://localhost:8081", []string{"auth"}},
	{"users", "ERP_GATEWAY_USERS_URL", "http://localhost:8081", []string{"users", "roles"}},
	{"clients", "ERP_GATEWAY_CLIENTS_URL", "http://localhost:8082", []string{"clients"}},
	{clientCommands, "ERP_GATEWAY_CLIENT_COMMANDS_URL", "http://localhost:8083", nil},
	{"inventory", "ERP_GATEWAY_INVENTORY_URL", "http://localhost:8084", []string{"inventory"}},
	{"products", "ERP_GATEWAY_PRODUCTS_URL", "http://localhost:8085", []string{"products", "pricing"}},
	{"orders", "ERP_GATEWAY_ORDERS_URL", "http://localhost:8086", []string{"orders"}},
	{"warehouses", "ERP_GATEWAY_WAREHOUSES_URL", "http://localhost:8087", []string{"warehouses", "warehouse"}},
	{"payments", "ERP_GATEWAY_PAYMENTS_URL", "http://localhost:8088", []string{"payments", "pay", "bank"}},
	{"invoices", "ERP_GATEWAY_INVOICES_URL", "http://localhost:8089", []string{"invoices", "suppliers", "bills", "time"}},
	{"analytics", "ERP_GATEWAY_ANALYTICS_URL", "http://localhost:8090", []string{"analytics", "activity", "search", "notifications"}},
	{"documents", "ERP_GATEWAY_DOCUMENTS_URL", "http://localhost:8091", []string{"documents"}},
}

const clientCommands = "client-commands"

// Options configures the gateway.
type Options struct {
	Env           func(string) string // reads service addresses, e.g. os.Getenv
	Origins       []string            // allowed browser origins
	Requests      int                 // allowed requests per client address and window
	Window        time.Duration
	ServiceHealth *http.Client
}

type target struct {
	name  string
	url   *url.URL
	proxy *httputil.ReverseProxy
}

// Gateway passes requests on to the services.
type Gateway struct {
	tokens   *auth.JWTService
	log      *logger.Logger
	targets  []target
	byModule map[string]target
	commands target
	limits   limiter
	client   *http.Client
}

// New returns the gateway with its CORS and rate limits.
func New(tokens *auth.JWTService, log *logger.Logger, options Options) (http.Handler, error) {
	g := &Gateway{tokens: tokens, log: log, byModule: map[string]target{}, client: options.ServiceHealth,
		limits: limiter{limit: options.Requests, window: options.Window, counts: map[string]int{}}}
	if g.client == nil {
		g.client = &http.Client{Timeout: 3 * time.Second}
	}
	for _, service := range Services {
		address := strings.TrimSpace(options.Env(service.EnvKey))
		if address == "" {
			address = service.DefaultURL
		}
		parsed, err := url.Parse(address)
		if err != nil || parsed.Host == "" {
			return nil, fmt.Errorf("%s is not a valid address: %s", service.EnvKey, address)
		}
		t := target{service.Name, parsed, g.proxy(service.Name, parsed)}
		g.targets = append(g.targets, t)
		for _, module := range service.Modules {
			g.byModule[module] = t
		}
		if service.Name == clientCommands {
			g.commands = t
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /live", func(w http.ResponseWriter, _ *http.Request) {
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"status": "alive"})
	})
	mux.HandleFunc("GET /health", g.health)
	mux.HandleFunc("GET /ready", g.health)
	mux.HandleFunc(prefix, g.forward)
	return httpapi.CORS(options.Origins, mux), nil
}

func (g *Gateway) proxy(name string, address *url.URL) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(address)
			r.SetXForwarded()
			r.Out.Header.Set("X-Forwarded-For", clientAddress(r.In))
		},
		ModifyResponse: func(response *http.Response) error {
			// The gateway sets these itself; two values would make browsers refuse the response.
			for key := range response.Header {
				if strings.HasPrefix(key, "Access-Control-") || key == "X-Request-Id" {
					response.Header.Del(key)
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == nil {
				g.log.New(r.Context()).Error("Service cannot be reached", "service", name, "error", err)
			}
			httpapi.WriteError(w, apperr.ServiceUnavailable("this part of the system is not available, try again later"))
		},
	}
}

// public reports whether a path can be used without a token. The services check this
// again; document content is protected by a signed link, payment pages by their token.
func public(method, path string) bool {
	parts := strings.Split(path, "/")
	switch method {
	case http.MethodPost:
		return slices.Contains([]string{"auth/login", "auth/authy/session", "auth/refresh", "auth/forgot-password", "auth/reset-password", "payments/webhooks/stripe", "bills/incoming"}, path) ||
			len(parts) == 3 && parts[0] == "pay" && (parts[2] == "checkout" || parts[2] == "refresh")
	case http.MethodGet:
		return slices.Contains([]string{"auth/options", "auth/authy/login", "auth/authy/callback"}, path) ||
			len(parts) == 3 && (parts[0] == "documents" && parts[2] == "content" || parts[0] == "pay" && parts[2] == "pdf") ||
			len(parts) == 2 && parts[0] == "pay"
	}
	return false
}

func (g *Gateway) forward(w http.ResponseWriter, r *http.Request) {
	if !g.limits.allow(clientAddress(r), time.Now()) {
		httpapi.WriteError(w, apperr.New(apperr.CodeTooManyRequests, "too many requests, wait a moment"))
		return
	}
	path := strings.TrimPrefix(r.URL.Path, prefix)
	module, _, _ := strings.Cut(path, "/")
	to, ok := g.byModule[module]
	if !ok {
		httpapi.WriteError(w, apperr.New(apperr.CodeNotFound, "not found"))
		return
	}
	if !public(r.Method, path) {
		if _, err := httpapi.Authenticate(g.tokens, r); err != nil {
			httpapi.WriteError(w, err)
			return
		}
	}
	if module == "clients" && r.Method != http.MethodGet && r.Method != http.MethodHead {
		to = g.commands
	}
	to.proxy.ServeHTTP(w, r)
}

// health asks every service whether it works.
func (g *Gateway) health(w http.ResponseWriter, r *http.Request) {
	type result struct{ name, status string }
	results := make(chan result, len(g.targets))
	for _, t := range g.targets {
		go func() { results <- result{t.name, g.check(r.Context(), t)} }()
	}
	status, code := "healthy", http.StatusOK
	services := map[string]string{}
	for range g.targets {
		one := <-results
		services[one.name] = one.status
		if one.status != "healthy" {
			status, code = "unhealthy", http.StatusServiceUnavailable
		}
	}
	httpapi.WriteJSON(w, code, map[string]interface{}{"service": "api-gateway", "status": status, "services": services})
}

func (g *Gateway) check(ctx context.Context, t target) string {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, t.url.JoinPath("health").String(), nil)
	if err != nil {
		return "unhealthy"
	}
	response, err := g.client.Do(request)
	if err != nil {
		return "unhealthy"
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "unhealthy"
	}
	return "healthy"
}

// clientAddress returns the address of the browser. A header is only believed if the
// request comes from a proxy on the same private network.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsPrivate() || ip.IsLoopback()) {
		if real := net.ParseIP(r.Header.Get("X-Real-IP")); real != nil {
			return real.String()
		}
	}
	return host
}

// limiter counts requests per client in fixed windows.
type limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	start  time.Time
	counts map[string]int
}

func (l *limiter) allow(client string, at time.Time) bool {
	if l.limit <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if at.Sub(l.start) >= l.window {
		l.start = at
		clear(l.counts)
	}
	l.counts[client]++
	return l.counts[client] <= l.limit
}
