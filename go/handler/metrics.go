package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/web"
)

// MetricsHandler translates MetricsController and the
// Prometheus::Middleware::Exporter endpoint.
type MetricsHandler struct {
	*Deps
}

// Routes registers GET /metrics and GET /metrics/test.
func (h *MetricsHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.Method(http.MethodGet, paths.Metrics(), h.Metrics.Handler())
	r.With(page("test")).Get(paths.MetricsTest(), h.Test)
}

// Test handles GET /metrics/test: a temporary endpoint to test various
// Prometheus metrics.
//
//   - A counter is a metric for a quantity that accumulates a numerical
//     value.
//   - A gauge is a metric that represents a single numerical value that can
//     go up and down arbitrarily.
//   - A histogram aggregates accumulations of values in "buckets" which
//     divide a number space into mutually exclusive regions.
//   - A summary is a metric...
//
// Rails answers with `format.any`; the JSON body is sent as
// application/json for every requested format.
func (h *MetricsHandler) Test(w http.ResponseWriter, r *http.Request) {
	h.Metrics.RecordTest()
	if err := web.JSON(w, http.StatusOK, web.NewOrderedMap().Set("message", "Success")); err != nil {
		h.logger(r).Error("Test/web/JSON", "err", err)
	}
}
