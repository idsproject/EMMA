package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/index/app"
	"github.com/idsproject/emma/internal/index/config"
	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/internal/index/search"
	"github.com/idsproject/emma/locales"
)

type stubBackend struct{ upserted int }

func (s *stubBackend) Search(context.Context, *search.Query) ([]schema.Record, error) {
	return []schema.Record{}, nil
}

func (s *stubBackend) Upsert(_ context.Context, r []schema.Record) error {
	s.upserted += len(r)
	return nil
}

func (s *stubBackend) Delete(_ context.Context, ids []schema.Identifier) ([]bool, error) {
	return make([]bool, len(ids)), nil
}

func (s *stubBackend) Get(context.Context, []schema.Identifier) ([]schema.Record, error) {
	return []schema.Record{}, nil
}

func (s *stubBackend) Ping(context.Context) error { return nil }

func newApp(t *testing.T, env ...string) (*app.Application, error) {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(env)
	if err != nil {
		t.Fatal(err)
	}
	return app.New(slog.New(slog.NewTextHandler(io.Discard, nil)), cfg, store, &stubBackend{})
}

// TestRefuseToStart covers exit criterion 14 for emma-index.
func TestRefuseToStart(t *testing.T) {
	for _, env := range [][]string{
		{"INGEST_API_KEY=k"},
		{"DEPLOYMENT=staging", "INGEST_API_KEY=k"},
		{"DEPLOYMENT=production", "INGEST_API_KEY=k", "GATEWAY_SHARED_SECRET="},
	} {
		if _, err := newApp(t, env...); !errors.Is(err, config.ErrNoGatewaySecret) {
			t.Errorf("%v: err = %v", env, err)
		}
	}
	if _, err := newApp(t, "DEPLOYMENT=local"); !errors.Is(err, config.ErrNoIngestKey) {
		t.Errorf("no key: err = %v", err)
	}
}

const doc = `[{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_title":"T","dc_format":"pdf"}]`

func request(t *testing.T, h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestLocalMode covers exit criterion 15 for emma-index: without a gateway
// secret (DEPLOYMENT=local) the Search and Ingest API still accept requests,
// authenticated with a valid X-API-Key.
func TestLocalMode(t *testing.T) {
	a, err := newApp(t, "DEPLOYMENT=local", "INGEST_API_KEY=k")
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler()
	tests := []struct {
		name    string
		method  string
		target  string
		body    string
		headers map[string]string
		want    int
	}{
		{"healthz", http.MethodGet, "/healthz", "", nil, http.StatusOK},
		{"search", http.MethodGet, "/search?q=x", "", nil, http.StatusOK},
		{"search bad param", http.MethodGet, "/search", "", nil, http.StatusBadRequest},
		{"put with key", http.MethodPut, "/records", doc, map[string]string{"X-API-Key": "k"}, http.StatusAccepted},
		{"put without key", http.MethodPut, "/records", doc, nil, http.StatusUnauthorized},
		{"put with wrong key", http.MethodPut, "/records", doc, map[string]string{"X-API-Key": "x"}, http.StatusUnauthorized},
		{"gets with key", http.MethodPost, "/recordGets", `[{"emma_recordId":"emma-u1-pdf"}]`, map[string]string{"X-API-Key": "k"}, http.StatusOK},
		{"deletes with key", http.MethodPost, "/recordDeletes", `[{"emma_recordId":"emma-u1-pdf"}]`, map[string]string{"X-API-Key": "k"}, http.StatusMultiStatus},
		{"unknown route", http.MethodGet, "/records", "", nil, http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := request(t, h, tt.method, tt.target, tt.body, tt.headers)
			if rec.Code != tt.want {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
			if rec.Header().Get("X-Request-ID") == "" {
				t.Fatal("no X-Request-Id")
			}
		})
	}
}

// TestGateway checks the X-Gateway-Auth shared-secret check (section 4b.1).
func TestGateway(t *testing.T) {
	a, err := newApp(t, "DEPLOYMENT=production", "INGEST_API_KEY=k", "GATEWAY_SHARED_SECRET=gw")
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler()
	tests := []struct {
		name    string
		method  string
		target  string
		body    string
		headers map[string]string
		want    int
	}{
		{"healthz without secret", http.MethodGet, "/healthz", "", nil, http.StatusOK},
		{"search without secret", http.MethodGet, "/search?q=x", "", nil, http.StatusForbidden},
		{"search wrong secret", http.MethodGet, "/search?q=x", "", map[string]string{"X-Gateway-Auth": "no"}, http.StatusForbidden},
		{"search with secret", http.MethodGet, "/search?q=x", "", map[string]string{"X-Gateway-Auth": "gw"}, http.StatusOK},
		{"put key without secret", http.MethodPut, "/records", doc, map[string]string{"X-API-Key": "k"}, http.StatusForbidden},
		{"put secret without key", http.MethodPut, "/records", doc, map[string]string{"X-Gateway-Auth": "gw"}, http.StatusUnauthorized},
		{"put secret and key", http.MethodPut, "/records", doc, map[string]string{"X-Gateway-Auth": "gw", "X-API-Key": "k"}, http.StatusAccepted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := request(t, h, tt.method, tt.target, tt.body, tt.headers)
			if rec.Code != tt.want {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
