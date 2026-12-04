package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStripIDs(t *testing.T) {
	tests := map[string]string{
		"/upload/show/123": "/upload/show/:id",
		"/a/1/2":           "/a/:id/:id",
		"/manifest/edit/0b2b1a4e-5f6a-4a3b-9c1d-123456789abc": "/manifest/edit/:uuid",
		"/v2x/12abc":    "/v2x/12abc",
		"/health/check": "/health/check",
	}
	for in, want := range tests {
		if got := StripIDs(in); got != want {
			t.Errorf("StripIDs(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCollectorAndTest(t *testing.T) {
	m := New()
	h := m.Collector(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/upload/update/7", nil))
	m.recordTest(32)
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{
		`http_server_requests_total{code="418",method="post",path="/upload/update/:id"} 1`,
		`http_server_request_duration_seconds_count{method="post",path="/upload/update/:id"} 1`,
		`test_recv{service="GET"} 96`,
		`test_send{service="POST"} 64`,
		`test_gauge{route="gauge"} 32`,
		`test_gauge3 18`,
		`test_histogram_count 5`,
		`test_summary_sum 32`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}
