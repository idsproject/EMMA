// Package metrics provides the Prometheus metrics of the Rails application:
// the HTTP request metrics of Prometheus::Middleware::Collector (config.ru)
// and the test metrics of MetricsConcern, exported at GET /metrics in the
// format of Prometheus::Middleware::Exporter.
package metrics

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics owns the registry and every metric (MetricsConcern::REGISTRY).
type Metrics struct {
	Registry *prometheus.Registry

	requests   *prometheus.CounterVec
	durations  *prometheus.HistogramVec
	exceptions *prometheus.CounterVec

	// MetricsConcern test metrics.
	testRecv      *prometheus.CounterVec
	testSend      *prometheus.CounterVec
	testGauge     *prometheus.GaugeVec
	testGauge2    *prometheus.GaugeVec
	testHistogram prometheus.Histogram
	testSummary   prometheus.Summary

	gauge3Once sync.Once
	testGauge3 prometheus.Gauge
}

// New registers all metrics on a new registry.
func New() *Metrics {
	m := &Metrics{
		Registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_server_requests_total",
			Help: "The total number of HTTP requests handled by the Rack application.",
		}, []string{"code", "method", "path"}),
		durations: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_server_request_duration_seconds",
			Help:    "The HTTP response duration of the Rack application.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "path"}),
		exceptions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_server_exceptions_total",
			Help: "The total number of exceptions raised by the Rack application.",
		}, []string{"exception"}),
		testRecv: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "test_recv", Help: "Data acquisition requests",
		}, []string{"service"}),
		testSend: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "test_send", Help: "Data modification requests",
		}, []string{"service"}),
		testGauge: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "test_gauge", Help: "A simple gauge that rands between 1 and 100 inclusive",
		}, []string{"route"}),
		testGauge2: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "test_gauge2", Help: "A second gauge",
		}, []string{"route"}),
		testHistogram: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "test_histogram", Help: "A histogram example", Buckets: prometheus.DefBuckets,
		}),
		testSummary: prometheus.NewSummary(prometheus.SummaryOpts{
			Name: "test_summary", Help: "A summary example",
		}),
	}
	m.Registry.MustRegister(m.requests, m.durations, m.exceptions,
		m.testRecv, m.testSend, m.testGauge, m.testGauge2, m.testHistogram, m.testSummary)
	return m
}

// Handler serves the registry in the Prometheus text format
// (Prometheus::Middleware::Exporter at GET /metrics).
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}

var (
	reUUID = regexp.MustCompile(`/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}(/|$)`)
	reID   = regexp.MustCompile(`/\d+(/|$)`)
)

// StripIDs replaces UUID and numeric path segments with ":uuid" and ":id"
// (Collector#strip_ids_from_path).
func StripIDs(path string) string {
	path = replaceAllRepeated(reUUID, path, "/:uuid$1")
	return replaceAllRepeated(reID, path, "/:id$1")
}

// replaceAllRepeated handles adjacent matches that share a "/" (Ruby's
// lookahead does not consume it).
func replaceAllRepeated(re *regexp.Regexp, s, repl string) string {
	for {
		out := re.ReplaceAllString(s, repl)
		if out == s {
			return out
		}
		s = out
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	if err != nil {
		return n, fmt.Errorf("write response: %w", err)
	}
	return n, nil
}

func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Collector records http_server_requests_total and
// http_server_request_duration_seconds for every request, and
// http_server_exceptions_total for panics (re-raised for the recoverer),
// like Prometheus::Middleware::Collector.
func (m *Metrics) Collector(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		path := StripIDs(r.URL.Path)
		method := lower(r.Method)
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				m.exceptions.WithLabelValues(fmt.Sprintf("%T", v)).Inc()
				panic(v)
			}
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			m.requests.WithLabelValues(strconv.Itoa(status), method, path).Inc()
			m.durations.WithLabelValues(method, path).Observe(time.Since(start).Seconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// RecordTest updates the test metrics as MetricsController#test does, with a
// random value in 0..100.
func (m *Metrics) RecordTest() {
	m.recordTest(rand.IntN(101)) //nolint:gosec // test data, not security relevant
}

func (m *Metrics) recordTest(value int) {
	m.testRecv.WithLabelValues("GET").Add(float64(3 * value))
	m.testSend.WithLabelValues("POST").Add(float64(2 * value))

	m.testGauge.WithLabelValues("gauge").Set(float64(value))
	m.testGauge2.WithLabelValues("gauge").Set(float64(value))
	m.gauge3Once.Do(func() {
		m.testGauge3 = prometheus.NewGauge(prometheus.GaugeOpts{Name: "test_gauge3", Help: "A third gauge"})
		m.Registry.MustRegister(m.testGauge3)
	})
	m.testGauge3.Set(18)

	for _, v := range []int{value / 16, value / 4, value, value * 4, value * 16} {
		m.testHistogram.Observe(float64(v))
	}
	m.testSummary.Observe(float64(value))
}
