package web

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"

	"github.com/idsproject/emma/internal/session"
)

// routeRequest is ParamsConcern#route_request?: a GET that is not XHR and
// not for a modal dialog.
func routeRequest(r *http.Request) bool {
	return r.Method == http.MethodGet && !IsXHR(r) && !strings.EqualFold(r.URL.Query().Get("modal"), "true")
}

// CurrentPath is ParamsConcern#set_current_path for route requests: the
// session remembers the page (without :id and system parameters) so that
// sign-in can return to it. Controllers under "user/" (Devise) are skipped.
func CurrentPath(sm *scs.SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if sm != nil && routeRequest(r) && !strings.HasPrefix(RouteOf(r).Controller, "user_") {
				ctx := r.Context()
				if r.URL.Path == "/" {
					sm.Remove(ctx, session.KeyCurrentPath)
				} else {
					q := url.Values{}
					for k, v := range r.URL.Query() {
						switch k {
						case "id", "controller", "action", "format", "_method", "authenticity_token",
							"commit", "g-recaptcha-response", "modal", "redirect", "utf8":
							continue
						}
						q[k] = v
					}
					path := r.URL.Path
					if enc := q.Encode(); enc != "" {
						path += "?" + enc
					}
					sm.Put(ctx, session.KeyCurrentPath, path)
				}
				sm.Put(ctx, session.KeyTime, time.Now().UTC().Format(time.RFC3339))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CleanupParameters is ParamsConcern#cleanup_parameters for route
// requests: parameters with a blank name or value (and "utf8", "commit")
// are removed by redirecting to the cleaned URL.
func CleanupParameters(rd Redirector) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !routeRequest(r) || r.URL.RawQuery == "" {
				next.ServeHTTP(w, r)
				return
			}
			q := r.URL.Query()
			changed := false
			for k, v := range q {
				blank := strings.TrimSpace(k) == "" || k == "utf8" || k == "commit"
				if !blank {
					blank = true
					for _, x := range v {
						if strings.TrimSpace(x) != "" {
							blank = false
						}
					}
				}
				if blank {
					q.Del(k)
					changed = true
				}
			}
			if !changed {
				next.ServeHTTP(w, r)
				return
			}
			target := r.URL.Path
			if f := Format(r); f != FormatHTML && f != FormatAny {
				target += "." + f
			}
			if enc := q.Encode(); enc != "" {
				target += "?" + enc
			}
			rd.Redirect(w, r, target, http.StatusFound)
		})
	}
}
