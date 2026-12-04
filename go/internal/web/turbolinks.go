package web

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/alexedwards/scs/v2"

	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/session"
)

// Turbolinks header names (turbolinks gem 5.2.1).
const (
	HeaderTurbolinksLocation = "Turbolinks-Location"
	HeaderTurbolinksReferrer = "Turbolinks-Referrer"
	HeaderXhrRedirect        = "X-Xhr-Redirect"
)

// Turbolinks reproduces Turbolinks::Redirection's before_action
// set_turbolinks_location_header_from_session: a location stored by a
// redirect during a Turbolinks visit is returned in the Turbolinks-Location
// header of the next response. It must run inside the session middleware.
func Turbolinks(sm *scs.SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if loc := sm.PopString(r.Context(), session.KeyTurbolinksLocation); loc != "" {
				w.Header().Set(HeaderTurbolinksLocation, loc)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Redirector issues redirects the way ActionController#redirect_to does with
// the turbolinks gem loaded.
type Redirector struct {
	Sessions *scs.SessionManager
}

// Redirect sends the client to location with status (302 if zero).
//
// For a non-GET XHR request (a rails-ujs form submission under Turbolinks)
// it instead answers 200 with JavaScript that performs a Turbolinks visit,
// plus X-Xhr-Redirect. For a Turbolinks visit (Turbolinks-Referrer present)
// the location is stored in the session for the Turbolinks-Location header of
// the next response.
func (rd Redirector) Redirect(w http.ResponseWriter, r *http.Request, location string, status int) {
	if status == 0 {
		status = http.StatusFound
	}
	location = AbsoluteURL(r, location)
	if IsXHR(r) && r.Method != http.MethodGet {
		loc, _ := json.Marshal(location)
		script := "Turbolinks.clearCache()\nTurbolinks.visit(" + string(loc) + `, {"action":"replace"})`
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set(HeaderXhrRedirect, location)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(script))
		return
	}
	if r.Header.Get(HeaderTurbolinksReferrer) != "" && rd.Sessions != nil {
		rd.Sessions.Put(r.Context(), session.KeyTurbolinksLocation, location)
	}
	w.Header().Set("Location", location)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
}

// AbsoluteURL makes a path absolute using the client-facing scheme and host,
// as Rails' redirect_to does with url_for.
func AbsoluteURL(r *http.Request, location string) string {
	if strings.Contains(location, "://") || strings.HasPrefix(location, "//") {
		return location
	}
	if !strings.HasPrefix(location, "/") {
		location = "/" + location
	}
	return gateway.BaseURL(r) + location
}
