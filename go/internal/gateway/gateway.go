// Package gateway implements the IDS gateway (Tyk) conventions of
// transformation-definition section 4b: the X-Gateway-Auth shared-secret
// check, trusted forwarding headers, request ids, and the keyed-API caller
// headers.
package gateway

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net"
	"net/http"
	"strings"
)

// Header names used by the gateway.
const (
	HeaderGatewayAuth    = "X-Gateway-Auth"
	HeaderForwardedFor   = "X-Forwarded-For"
	HeaderForwardedProto = "X-Forwarded-Proto"
	HeaderForwardedHost  = "X-Forwarded-Host"
	HeaderRealIP         = "X-Real-Ip"
	HeaderSchoolID       = "X-School-Id"
	HeaderLibraryID      = "X-Library-Id"
	HeaderScopeLevel     = "X-Scope-Level"
)

// HealthzPath is exempt from the gateway check: the container health check
// calls it directly.
const HealthzPath = "/healthz"

// untrustedHeaders are removed from requests that did not pass the gateway
// check, so nothing downstream can act on them.
var untrustedHeaders = []string{
	HeaderForwardedFor, HeaderForwardedProto, HeaderForwardedHost, HeaderRealIP,
	"Forwarded", HeaderSchoolID, HeaderLibraryID, HeaderScopeLevel,
}

type ctxKey int

const (
	trustedKey ctxKey = iota
	clientKey
	callerKey
)

// Client describes the requester as seen through the gateway.
type Client struct {
	IP     string
	Scheme string
	Host   string
}

// Gateway checks requests against the shared secret.
type Gateway struct {
	secret []byte
	logger *slog.Logger
}

// New returns a Gateway for secret. An empty secret disables the check (only
// permitted with DEPLOYMENT=local; see config.Validate) and gateway headers
// are then never trusted.
func New(secret string, logger *slog.Logger) *Gateway {
	if secret == "" {
		logger.Warn("GATEWAY_SHARED_SECRET is empty: X-Gateway-Auth check disabled; " +
			"X-Forwarded-*, X-School-Id, X-Library-Id and X-Scope-Level are not trusted (DEPLOYMENT=local)")
	}
	return &Gateway{secret: []byte(secret), logger: logger}
}

// Enabled reports whether the shared-secret check is active.
func (g *Gateway) Enabled() bool {
	return len(g.secret) > 0
}

// Middleware rejects, with 403 before routing, every request that does not
// carry X-Gateway-Auth equal to the shared secret (compared in constant
// time), except [HealthzPath]. It also records the client address and scheme:
// from X-Forwarded-For / X-Forwarded-Proto for requests that passed the check,
// otherwise from the TCP peer and the request itself.
func (g *Gateway) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == HealthzPath {
			next.ServeHTTP(w, r)
			return
		}
		trusted := false
		if g.Enabled() {
			got := r.Header.Get(HeaderGatewayAuth)
			if subtle.ConstantTimeCompare([]byte(got), g.secret) != 1 {
				g.logger.Warn("rejected request without valid gateway auth",
					"path", r.URL.Path, "remote", r.RemoteAddr)
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
				return
			}
			trusted = true
		}
		r.Header.Del(HeaderGatewayAuth)
		if !trusted {
			for _, h := range untrustedHeaders {
				r.Header.Del(h)
			}
		}
		client := clientFor(r, trusted)
		ctx := context.WithValue(r.Context(), trustedKey, trusted)
		ctx = context.WithValue(ctx, clientKey, client)
		r = r.WithContext(ctx)
		r.RemoteAddr = net.JoinHostPort(client.IP, peerPort(r.RemoteAddr))
		next.ServeHTTP(w, r)
	})
}

func clientFor(r *http.Request, trusted bool) Client {
	c := Client{IP: peerIP(r.RemoteAddr), Scheme: "http", Host: r.Host}
	if r.TLS != nil {
		c.Scheme = "https"
	}
	if !trusted {
		return c
	}
	if xff := r.Header.Get(HeaderForwardedFor); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
			c.IP = ip.String()
		}
	}
	switch strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderForwardedProto))) {
	case "https":
		c.Scheme = "https"
	case "http":
		c.Scheme = "http"
	}
	if host := strings.TrimSpace(r.Header.Get(HeaderForwardedHost)); host != "" {
		c.Host, _, _ = strings.Cut(host, ",")
	}
	return c
}

func peerIP(remote string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return remote
	}
	return host
}

func peerPort(remote string) string {
	_, port, err := net.SplitHostPort(remote)
	if err != nil {
		return "0"
	}
	return port
}

// Trusted reports whether the request passed the gateway check (and so its
// forwarding headers may be believed).
func Trusted(ctx context.Context) bool {
	t, _ := ctx.Value(trustedKey).(bool)
	return t
}

// ClientOf returns the requester address, scheme and host. Outside the
// middleware (e.g. in tests) it falls back to the request itself.
func ClientOf(r *http.Request) Client {
	if c, ok := r.Context().Value(clientKey).(Client); ok {
		return c
	}
	return clientFor(r, false)
}

// BaseURL returns "<scheme>://<host>" for absolute URLs.
func BaseURL(r *http.Request) string {
	c := ClientOf(r)
	return c.Scheme + "://" + c.Host
}
