package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/views/health"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/web"
)

// HealthSubsystems lists the monitored subsystems in the order of
// config/locales/health.en.yml (HealthConcern::HEALTH_CHECK keys).
var HealthSubsystems = []string{"database", "redis", "storage", "search", "ingest"}

// errIndexNotConfigured is reported by the search/ingest checks when
// EMMA_INDEX_URL is unset.
var errIndexNotConfigured = errors.New("EMMA_INDEX_URL is not configured")

// errIndexStatus is reported when emma-index answers with a failure status.
var errIndexStatus = errors.New("unexpected emma-index status")

// healthCheckTimeout bounds each subsystem check.
const healthCheckTimeout = 5 * time.Second

// HealthEntry holds subsystem health check properties
// (HealthConcern::HealthEntry).
type HealthEntry struct {
	// Check is the health check method; nil means "always healthy unless
	// the system is unavailable"; Invalid entries always fail.
	Check    func(ctx context.Context) (bool, string, error)
	Invalid  bool
	Restart  bool
	Healthy  string
	Degraded string
	Failed   string
}

// HealthStatus is the basic health status report object
// (HealthConcern::HealthStatus).
type HealthStatus struct {
	Healthy  bool   `json:"healthy"`
	Degraded bool   `json:"degraded"`
	Message  string `json:"message"`
}

// HealthHandler translates HealthController.
type HealthHandler struct {
	*Deps
	entries map[string]HealthEntry
	invalid HealthEntry
}

// NewHealthHandler builds the HEALTH_CHECK table from
// en.emma.health.subsystems.
func NewHealthHandler(d *Deps) *HealthHandler {
	h := &HealthHandler{Deps: d, entries: map[string]HealthEntry{}}
	section := d.Store.ConfigSection("health", "subsystems")
	defaultFailed, _ := sectionString(section, "default", "failed")
	entry := func(name string) HealthEntry {
		e := HealthEntry{}
		m, _ := section[name].(map[string]any)
		e.Restart, _ = m["restart"].(bool)
		e.Healthy, _ = m["healthy"].(string)
		e.Degraded, _ = m["degraded"].(string)
		e.Failed, _ = m["failed"].(string)
		if e.Failed == "" {
			e.Failed = defaultFailed
		}
		if method, ok := m["method"].(bool); ok && !method {
			e.Invalid = true
		}
		return e
	}
	checks := map[string]func(context.Context) (bool, string, error){
		"database": h.databaseStatus,
		"redis":    alwaysHealthy,
		"storage":  alwaysHealthy,
		"search":   h.indexStatus,
		"ingest":   h.indexStatus,
	}
	for _, name := range HealthSubsystems {
		e := entry(name)
		e.Check = checks[name]
		h.entries[name] = e
	}
	h.invalid = entry("invalid")
	h.invalid.Failed, _ = sectionString(section, "invalid", "failed")
	return h
}

func sectionString(section map[string]any, key, item string) (string, bool) {
	m, _ := section[key].(map[string]any)
	s, ok := m[item].(string)
	return s, ok
}

// Routes registers the HealthController routes.
func (h *HealthHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("version")).Get(paths.Version(), h.Version)
	r.With(page("version")).Get(paths.VersionHealth(), h.Version)
	r.With(page("check")).Get(paths.Healthcheck(), h.Check)
	r.With(page("check")).Get(paths.CheckHealth(), h.Check)
	r.With(page("check")).Get("/health/check/{subsystem}", h.Check)
	r.With(page("run_state")).Get(paths.RunStateHealth(), h.RunState)
	r.With(page("run_state")).Get(paths.SystemUnavailable(), h.RunState)
	r.With(page("set_run_state")).Put(paths.SetRunStateHealth(), h.SetRunState)
}

// Version handles GET /version and GET /health/version: acquire the build
// version and render as JSON.
func (h *HealthHandler) Version(w http.ResponseWriter, r *http.Request) {
	resp := web.NewOrderedMap().Set("version", h.Config.BuildVersion)
	if err := web.JSON(w, http.StatusOK, resp); err != nil {
		h.logger(r).Error("Version/web/JSON", "err", err)
	}
}

// Check handles GET /healthcheck, GET /health/check and
// GET /health/check/:subsystem[?logging=true]: acquire health status and
// render as JSON; 500 only if every reported subsystem failed.
//
// The "logging" parameter silenced Rails request logging for routine
// checks; request logging here is already limited to warnings and errors.
func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	subsystems := Subsystems(chi.URLParam(r, "subsystem"))
	resp := web.NewOrderedMap()
	allFailed := true
	list := subsystems
	if len(list) == 0 {
		list = HealthSubsystems
	}
	for _, name := range list {
		st := h.statusReport(r.Context(), name)
		resp.Set(name, st)
		if st.Healthy {
			allFailed = false
		}
	}
	status := http.StatusOK
	if resp.Len() > 0 && allFailed {
		status = http.StatusInternalServerError
	}
	if err := web.JSON(w, status, resp); err != nil {
		h.logger(r).Error("Check/web/JSON", "err", err)
	}
}

// Subsystems parses `params[:subsystem]`: one or more comma-separated
// subsystem names, whitespace removed.
func Subsystems(param string) []string {
	param = strings.Join(strings.Fields(param), "")
	var out []string
	for s := range strings.SplitSeq(param, ",") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// statusReport runs a health check method to report on the status of a
// subsystem (HealthConcern#status_report). If the entry does not have an
// explicit healthy message then the time taken for the check is displayed.
func (h *HealthHandler) statusReport(ctx context.Context, subsystem string) HealthStatus {
	entry, ok := h.entries[subsystem]
	if !ok {
		entry = h.invalid
	}
	lockout := h.Deps.RunState.Unavailable()
	start := time.Now()
	var healthy bool
	var message string
	switch {
	case lockout:
		healthy = false
	case entry.Invalid:
		healthy = false
	case entry.Check == nil:
		healthy = true
	default:
		cctx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
		var err error
		healthy, message, err = entry.Check(cctx)
		cancel()
		if err != nil {
			healthy = false
			message = err.Error()
			h.Logger.Warn("health check", "subsystem", subsystem, "message", message)
		}
	}
	warnOnly := !entry.Restart || lockout
	degraded := !healthy && warnOnly
	if message == "" && lockout {
		message = h.Store.ConfigTerm(nil, "health", "unavailable")
	}
	if message == "" && degraded {
		message = entry.Degraded
	}
	if message == "" {
		if healthy {
			message = entry.Healthy
		} else {
			message = entry.Failed
		}
	}
	if message == "" {
		message = TimeSpan(time.Since(start))
	}
	if warnOnly {
		healthy = true
	}
	return HealthStatus{Healthy: healthy, Degraded: degraded, Message: message}
}

// TimeSpan formats an elapsed time (Emma::TimeMethods#time_span).
func TimeSpan(d time.Duration) string {
	sign := ""
	if d < 0 {
		sign, d = "-", -d
	}
	secs := d.Seconds()
	switch {
	case d < time.Millisecond:
		return fmt.Sprintf("%s%.1f μsec", sign, secs*1e6)
	case d < time.Second:
		return fmt.Sprintf("%s%.1f msec", sign, secs*1e3)
	case d < time.Minute:
		return fmt.Sprintf("%s%.1f sec", sign, secs)
	case d < time.Hour:
		return fmt.Sprintf("%s%.1f min", sign, secs/60)
	default:
		return fmt.Sprintf("%s%.1f hr", sign, secs/3600)
	}
}

func alwaysHealthy(context.Context) (bool, string, error) {
	return true, "", nil
}

// databaseStatus is HealthConcern#database_status.
func (h *HealthHandler) databaseStatus(ctx context.Context) (bool, string, error) {
	if err := h.Models.Ping(ctx); err != nil {
		return false, "", err
	}
	return true, "", nil
}

// indexStatus checks emma-index, which replaces the UVA EMMA Unified Search
// and Ingest services (section 4g).
func (h *HealthHandler) indexStatus(ctx context.Context) (bool, string, error) {
	if h.Config.EmmaIndexURL == "" {
		return false, "", errIndexNotConfigured
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.Config.EmmaIndexURL+"/healthz", nil)
	if err != nil {
		return false, "", fmt.Errorf("emma-index request: %w", err)
	}
	resp, err := h.HTTPClient.Do(req)
	if err != nil {
		return false, "", fmt.Errorf("emma-index: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusOK {
		return false, "", fmt.Errorf("%w: %d", errIndexStatus, resp.StatusCode)
	}
	return true, "", nil
}

// RunState handles GET /health/run_state and GET /system_unavailable:
// show the current run state, with Retry-After when set
// (HealthConcern#show_run_state).
func (h *HealthHandler) RunState(w http.ResponseWriter, r *http.Request) {
	state := h.Deps.RunState.Current()
	if after := state.RetryValue(); after != "" {
		w.Header().Set("Retry-After", after)
	}
	format, ok := web.Negotiate(r, web.FormatHTML, web.FormatJSON, web.FormatXML)
	if !ok {
		web.NotAcceptable(w)
		return
	}
	switch format {
	case web.FormatJSON:
		obj := web.NewOrderedMap()
		for _, e := range state.Hash {
			obj.Set(e.Key, e.Value)
		}
		if err := web.JSON(w, http.StatusOK, web.NewOrderedMap().Set("run_state", obj)); err != nil {
			h.logger(r).Error("RunState/web/JSON", "err", err)
		}
	case web.FormatXML:
		b := web.NewXMLBuilder()
		b.Open("run_state")
		for _, e := range state.Hash {
			b.Tag(e.Key, e.Value)
		}
		b.Close("run_state")
		if err := web.XML(w, http.StatusOK, b.Bytes()); err != nil {
			h.logger(r).Error("RunState/web/XML", "err", err)
		}
	default:
		cfg := h.Store.ConfigPageSection("health", "run_state")
		title := ""
		if states, ok := cfg["state"].(map[string]any); ok {
			if st, ok := states[state.Status()].(map[string]any); ok {
				title, _ = st["title"].(string)
			}
		}
		if title == "" {
			title, _ = cfg["title"].(string)
		}
		if title == "" {
			title = "UNAVAILABLE"
			if state.IsAvailable() {
				title = "AVAILABLE"
			}
		}
		msg := templ.Raw(string(state.HTML()))
		h.renderPage(w, r, http.StatusOK, layout.Options{Title: title, Description: title},
			health.RunState(title, msg))
	}
}

// SetRunState handles PUT /health/run_state. Does nothing unless
// RunState::CLEARABLE or RunState::DYNAMIC; then redirects to the run state
// page.
func (h *HealthHandler) SetRunState(w http.ResponseWriter, r *http.Request) {
	if warning := h.Deps.RunState.Update(nil); warning != "" {
		h.logger(r).Warn("update_run_state: " + warning)
	}
	h.Redirector.Redirect(w, r, paths.RunStateHealth(), http.StatusFound)
}
