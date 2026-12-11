package app_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/app"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/locales"
)

const goldenDir = "../testdata/golden/1/"

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// newApp builds the application for env, with a database pool only when
// withDB is set (and DB_URL is available).
func newApp(t *testing.T, env []string, withDB bool) *app.Application {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(store, env, "unknown")
	if err != nil {
		t.Fatal(err)
	}
	var pool *pgxpool.Pool
	if withDB {
		dbURL := os.Getenv("DB_URL")
		if dbURL == "" {
			t.Skip("DB_URL not set")
		}
		pool, err = pgxpool.New(context.Background(), dbURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
	}
	a, err := app.New(quietLogger(), cfg, store, pool)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func localApp(t *testing.T) *app.Application {
	return newApp(t, []string{"DEPLOYMENT=local"}, false)
}

func do(t *testing.T, h http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var reTiming = regexp.MustCompile(`-?\d+\.\d (μsec|msec|sec|min|hr)`)

// normalize replaces timing messages (and ids) so responses can be compared
// byte for byte.
func normalize(s string) string {
	return reTiming.ReplaceAllString(s, "<elapsed>")
}

func golden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(goldenDir + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestGoldenResponses compares JSON/XML responses with those recorded from
// the Rails application (HealthControllerTest, MetricsControllerTest).
func TestGoldenResponses(t *testing.T) {
	h := localApp(t).Handler()
	tests := []struct {
		path, golden, ctype string
	}{
		{"/version", "version.json", "application/json"},
		{"/health/version", "health_version.json", "application/json"},
		{"/version.json", "version.json", "application/json"},
		{"/health/check/storage", "health_check_storage.json", "application/json"},
		{"/health/check/bogus", "health_check_bogus.json", "application/json"},
		{"/health/run_state.json", "run_state.json", "application/json"},
		{"/health/run_state?format=json", "run_state.json", "application/json"},
		{"/health/run_state.xml", "run_state.xml", "application/xml"},
		{"/system_unavailable.json", "system_unavailable.json", "application/json"},
		{"/metrics/test", "metrics_test.json", "application/json"},
		{"/metrics/test.json", "metrics_test.json", "application/json"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := do(t, h, http.MethodGet, tt.path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, tt.ctype) {
				t.Errorf("content-type %q", ct)
			}
			if got, want := normalize(rec.Body.String()), normalize(golden(t, tt.golden)); got != want {
				t.Errorf("body\n got %s\nwant %s", got, want)
			}
		})
	}
}

func TestGoldenDatabaseCheck(t *testing.T) {
	h := newApp(t, []string{"DEPLOYMENT=local"}, true).Handler()
	rec := do(t, h, http.MethodGet, "/health/check/database,storage", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if got, want := normalize(rec.Body.String()), normalize(golden(t, "health_check_database_storage.json")); got != want {
		t.Errorf("body\n got %s\nwant %s", got, want)
	}
}

// TestHealthCheck translates HealthControllerTest#healthcheck and the
// all-subsystems check: every subsystem is reported, in order, and the
// response is 200 unless every subsystem failed.
func TestHealthCheck(t *testing.T) {
	h := localApp(t).Handler()
	for _, path := range []string{"/healthcheck", "/health/check", "/health/check?logging=true"} {
		rec := do(t, h, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", path, rec.Code)
		}
		body := rec.Body.String()
		last := -1
		for _, s := range []string{`"database"`, `"redis"`, `"storage"`, `"search"`, `"ingest"`} {
			i := strings.Index(body, s)
			if i <= last {
				t.Errorf("%s: subsystem %s missing or out of order in %s", path, s, body)
			}
			last = i
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s: Cache-Control %q", path, cc)
		}
	}
	// Without a database the database subsystem fails (restart: true), so
	// it alone is a complete failure: 500.
	rec := do(t, h, http.MethodGet, "/health/check/database", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("database only: status %d, body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"healthy":false`) {
		t.Errorf("database only: %s", rec.Body.String())
	}
}

// TestRunStateFormats translates HealthControllerTest#health_run_state: every
// format (html, json, xml) succeeds.
func TestRunStateFormats(t *testing.T) {
	h := localApp(t).Handler()
	tests := []struct {
		path   string
		accept string
		status int
		ctype  string
	}{
		{"/health/run_state", "", 200, "text/html"},
		{"/health/run_state.html", "", 200, "text/html"},
		{"/health/run_state", "application/json", 200, "application/json"},
		{"/health/run_state", "application/xml", 200, "application/xml"},
		{"/system_unavailable", "text/html,application/xhtml+xml,*/*;q=0.8", 200, "text/html"},
		{"/health/run_state.csv", "", 406, ""},
	}
	for _, tt := range tests {
		hdr := map[string]string{}
		if tt.accept != "" {
			hdr["Accept"] = tt.accept
		}
		rec := do(t, h, http.MethodGet, tt.path, hdr)
		if rec.Code != tt.status {
			t.Errorf("%s (%s): status %d", tt.path, tt.accept, rec.Code)
		}
		if tt.ctype != "" && !strings.HasPrefix(rec.Header().Get("Content-Type"), tt.ctype) {
			t.Errorf("%s: content-type %q", tt.path, rec.Header().Get("Content-Type"))
		}
	}
}

func TestSetRunState(t *testing.T) {
	a := newApp(t, []string{"DEPLOYMENT=local", "SERVICE_UNAVAILABLE=true"}, false)
	h := a.Handler()
	rec := do(t, h, http.MethodGet, "/health/run_state.json", nil)
	if !strings.Contains(rec.Body.String(), `"state":"unavailable","code":503`) {
		t.Fatalf("initial state: %s", rec.Body.String())
	}
	if rec := do(t, h, http.MethodGet, "/health/run_state", nil); !strings.Contains(rec.Body.String(), "SYSTEM UNAVAILABLE") ||
		!strings.Contains(rec.Body.String(), `class="flash alert" role="alert"`) {
		t.Errorf("unavailable page lacks heading or run-state alert")
	}
	// PUT /health/run_state with no CSRF token resets the session (as
	// Rails' ResetSession strategy does) and still runs the action.
	rec = do(t, h, http.MethodPut, "/health/run_state", nil)
	if rec.Code != http.StatusFound || !strings.HasSuffix(rec.Header().Get("Location"), "/health/run_state") {
		t.Fatalf("PUT: status %d location %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = do(t, h, http.MethodGet, "/health/run_state.json", nil)
	if !strings.Contains(rec.Body.String(), `"state":"available"`) {
		t.Errorf("after clear: %s", rec.Body.String())
	}
}

func TestMetricsExport(t *testing.T) {
	h := localApp(t).Handler()
	do(t, h, http.MethodGet, "/metrics/test", nil)
	do(t, h, http.MethodGet, "/version", nil)
	rec := do(t, h, http.MethodGet, "/metrics", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	// MetricsTest#test_metrics_-_index_-_visit_metrics
	if !strings.Contains(body, "TYPE http_server_requests_total counter") {
		t.Error("missing http_server_requests_total")
	}
	for _, line := range strings.Split(strings.TrimSpace(golden(t, "metrics_types.txt")), "\n") {
		if strings.Contains(line, "http_server_exceptions_total") {
			continue // client_golang omits families without samples
		}
		if !strings.Contains(body, line) {
			t.Errorf("missing %q", line)
		}
	}
	if !strings.Contains(body, `http_server_requests_total{code="200",method="get",path="/version"}`) {
		t.Errorf("request counter labels: %s", body)
	}
}

func TestReturnToSender(t *testing.T) {
	h := localApp(t).Handler()
	for _, p := range []string{"/artifact", "/artifact/x/y", "/bs_api/v2", "/periodical", "/title/1", "/v2/anything"} {
		rec := do(t, h, http.MethodGet, p, nil)
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://192.0.2.1" {
			t.Errorf("%s: %d %q", p, rec.Code, rec.Header().Get("Location"))
		}
	}
}

func TestStaticFiles(t *testing.T) {
	a := localApp(t)
	h := a.Handler()
	for _, p := range []string{"/robots.txt", "/favicon.ico", "/assets/application.css", a.Assets.Path("application.js"), a.Assets.Path("EMMA-logo-UVAbg.png")} {
		if rec := do(t, h, http.MethodGet, p, nil); rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", p, rec.Code)
		}
	}
	if rec := do(t, h, http.MethodGet, "/assets/nope.css", nil); rec.Code != http.StatusNotFound {
		t.Errorf("missing asset: %d", rec.Code)
	}
}

// TestNoDroppedRoutes checks exit criterion 6.
func TestNoDroppedRoutes(t *testing.T) {
	h := localApp(t).Handler()
	for _, p := range []string{"/sys/analytics", "/sys/database", "/sys/environment", "/sys/headers", "/sys/var", "/users/auth/shibboleth", "/users/auth/shibboleth/callback",
		// UploadController's experimental bulk operations (slice 6: dropped;
		// manifests are the bulk submission path).
		"/upload/bulk", "/upload/bulk_new", "/upload/bulk_edit", "/upload/bulk_delete"} {
		if rec := do(t, h, http.MethodGet, p, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", p, rec.Code)
		}
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if rec := do(t, h, m, "/upload/bulk", nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s /upload/bulk: status %d", m, rec.Code)
		}
	}
}

// TestUpdateRoutesNoRawPost checks that the org and enrollment update routes
// use VIA_UPDATE (PUT, PATCH): a raw POST without `_method` has no route,
// as in Rails (ActionController::RoutingError).
func TestUpdateRoutesNoRawPost(t *testing.T) {
	h := localApp(t).Handler()
	for _, p := range []string{"/org/update/1", "/enrollment/update/1", "/manifest/update/1", "/manifest_item/bulk/fields/1"} {
		if rec := do(t, h, http.MethodPost, p, nil); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s: status %d, want 404", p, rec.Code)
		}
	}
}
