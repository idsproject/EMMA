// Package handler holds the HTTP handlers, grouped by the Rails controller
// they translate.
package handler

import (
	"bytes"
	"log/slog"
	"net/http"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/metrics"
	"github.com/idsproject/emma/internal/runstate"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/web"
)

// Deps are the dependencies shared by the handlers (no global state).
type Deps struct {
	Logger     *slog.Logger
	Config     *config.Config
	Store      *i18n.Store
	Models     data.Models
	RunState   *runstate.Holder
	Layout     *layout.Builder
	Metrics    *metrics.Metrics
	Redirector web.Redirector
	HTTPClient *http.Client
	*AuthDeps
	*OrgDeps
	Search *SearchDeps
	// Uploads are the Uploads slice dependencies.
	Uploads *UploadDeps
	// Manifests are the manifests and bulk submission (slice 6)
	// dependencies.
	Manifests *ManifestDeps
}

// logger returns the request-scoped logger.
func (d *Deps) logger(r *http.Request) *slog.Logger {
	return gateway.Logger(r.Context(), d.Logger)
}

// isModal is ApplicationController#modal?: rendering within a modal dialog
// (`?modal=true`).
func isModal(r *http.Request) bool {
	return config.IsTrue(r.URL.Query().Get("modal"))
}

// renderPage renders content within the layout chosen as
// ApplicationController#current_layout does: none for XHR requests, the
// modal layout for `modal=true`, otherwise the application layout.
func (d *Deps) renderPage(w http.ResponseWriter, r *http.Request, status int, opt layout.Options, content templ.Component) {
	w.Header().Set("Content-Type", web.ContentType(web.FormatHTML))
	var page templ.Component
	switch {
	case web.IsXHR(r):
		page = content
	case isModal(r):
		opt.Modal = true
		page = layout.Modal(d.Layout.Build(r, opt, content))
	default:
		page = layout.Application(d.Layout.Build(r, opt, content))
	}
	var buf bytes.Buffer
	if err := page.Render(r.Context(), &buf); err != nil {
		d.logger(r).Error("render page", "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	if _, err := w.Write(buf.Bytes()); err != nil {
		d.logger(r).Error("write page", "err", err)
	}
}
