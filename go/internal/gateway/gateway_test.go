package gateway_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/idsproject/emma/internal/gateway"
)

func keyedHandler(secret string) http.Handler {
	g := gateway.New(secret, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := gateway.CallerOf(r.Context())
		_, _ = w.Write([]byte(c.SchoolID + "/" + c.LibraryID + "/" + c.ScopeLevel))
	})
	return g.Middleware(gateway.RequireKeyedCaller(ok))
}

// TestKeyedCaller covers section 4b.5 and exit criterion 15: keyed routes
// authorize from X-School-Id / X-Library-Id / X-Scope-Level only for requests
// that passed the gateway check; in local mode they return 403.
func TestKeyedCaller(t *testing.T) {
	ids := map[string]string{"X-School-Id": "s1", "X-Library-Id": "l1", "X-Scope-Level": "library"}
	tests := []struct {
		name    string
		secret  string
		headers map[string]string
		status  int
		body    string
	}{
		{"local mode rejects keyed route", "", ids, 403, ""},
		{"gateway with ids", "k", merge(ids, map[string]string{"X-Gateway-Auth": "k"}), 200, "s1/l1/library"},
		{"gateway without ids", "k", map[string]string{"X-Gateway-Auth": "k"}, 403, ""},
		{"no gateway secret header", "k", ids, 403, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/thing", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			keyedHandler(tt.secret).ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Errorf("status %d, want %d", rec.Code, tt.status)
			}
			if tt.body != "" && rec.Body.String() != tt.body {
				t.Errorf("body %q", rec.Body.String())
			}
		})
	}
}

// TestUntrustedHeadersStripped: in local mode the gateway headers never reach
// handlers.
func TestUntrustedHeadersStripped(t *testing.T) {
	g := gateway.New("", slog.New(slog.NewTextHandler(io.Discard, nil)))
	var seen http.Header
	h := g.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.Header.Clone() }))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	for _, k := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "X-School-Id", "X-Library-Id", "X-Scope-Level"} {
		req.Header.Set(k, "v")
	}
	h.ServeHTTP(httptest.NewRecorder(), req)
	for _, k := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "X-School-Id", "X-Library-Id", "X-Scope-Level"} {
		if seen.Get(k) != "" {
			t.Errorf("%s reached the handler", k)
		}
	}
}

func merge(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
