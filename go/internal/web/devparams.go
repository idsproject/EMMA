package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/alexedwards/scs/v2"

	"github.com/idsproject/emma/internal/session"
)

// DevParams handles the developer URL parameters of ParamsConcern
// (#set_debug, #set_dev_controls) for controllers that include it:
//
//   - "dev_controls" / "app.dev_controls": false hides the developer
//     controls (session "app.dev_controls" = false); true restores them.
//   - "app.debug", "debug", "app.<controller>.debug": turn session debugging
//     on, off, or "reset" it (deployed instances delete the setting rather
//     than store false).
//
// When any of them is present the parameters are removed from the URL by a
// redirect (`will_redirect`).
func DevParams(sm *scs.SessionManager, deployed bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || sm == nil {
				next.ServeHTTP(w, r)
				return
			}
			q := r.URL.Query()
			changed := false
			for _, k := range []string{"dev_controls", "app.dev_controls"} {
				if !q.Has(k) {
					continue
				}
				switch v := strings.ToLower(q.Get(k)); v {
				case "true", "yes", "on":
					sm.Remove(r.Context(), session.KeyDevControls)
				case "false", "no", "off":
					sm.Put(r.Context(), session.KeyDevControls, false)
				}
				q.Del(k)
				changed = true
			}
			ctrl := RouteOf(r).Controller
			for k := range q {
				key := ""
				switch {
				case k == "app.debug":
					key = session.KeyDebug
				case k == "debug" && ctrl == "search":
					key = "app.search.debug"
				case strings.HasPrefix(k, "app.") && strings.HasSuffix(k, ".debug"):
					key = k
				default:
					continue
				}
				switch v := strings.ToLower(q.Get(k)); {
				case v == "true" || v == "yes" || v == "on":
					sm.Put(r.Context(), key, true)
				case v == "reset" || v == "false" || v == "no" || v == "off":
					if deployed {
						sm.Remove(r.Context(), key)
					} else {
						sm.Put(r.Context(), key, false)
					}
				}
				q.Del(k)
				changed = true
			}
			if !changed {
				next.ServeHTTP(w, r)
				return
			}
			target := (&url.URL{Path: r.URL.Path, RawQuery: q.Encode()}).String()
			Redirector{Sessions: sm}.Redirect(w, r, target, http.StatusFound)
		})
	}
}
