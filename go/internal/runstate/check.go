package runstate

import (
	"net/http"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/web"
)

// Exemptions lists controllers, and per-controller actions, whose endpoints
// are exempt from redirection when the system is unavailable
// (RunStateConcern::NO_RUN_STATE_REDIRECT, from
// en.emma.page.health.action.run_state.exempt).
type Exemptions struct {
	controllers map[string]bool
	actions     map[string]map[string]bool
}

// LoadExemptions reads the exemption list from configuration.
func LoadExemptions(store *i18n.Store) Exemptions {
	ex := Exemptions{controllers: map[string]bool{}, actions: map[string]map[string]bool{}}
	list, _ := store.ConfigPage(nil, "health", "run_state", "exempt").([]any)
	for _, item := range list {
		switch v := item.(type) {
		case string:
			ex.controllers[v] = true
		case map[string]any:
			for ctrl, acts := range v {
				set := ex.actions[ctrl]
				if set == nil {
					set = map[string]bool{}
					ex.actions[ctrl] = set
				}
				switch a := acts.(type) {
				case string:
					set[a] = true
				case []any:
					for _, x := range a {
						if s, ok := x.(string); ok {
							set[s] = true
						}
					}
				}
			}
		}
	}
	return ex
}

// Redirect indicates whether controller/action is not exempt
// (RunStateConcern#run_state_redirect?).
func (ex Exemptions) Redirect(controller, action string) bool {
	return !ex.controllers[controller] && !ex.actions[controller][action]
}

// ExemptController reports whether a whole controller is exempt.
func (ex Exemptions) ExemptController(controller string) bool {
	return ex.controllers[controller]
}

// CheckAvailability is the RunStateConcern callback `check_system_availability`
// for controllers that include RunStateConcern: when the system is
// unavailable and the route (see web.WithRoute) is not exempt, redirect to
// systemUnavailablePath.
func CheckAvailability(h *Holder, ex Exemptions, rd web.Redirector, systemUnavailablePath string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rt := web.RouteOf(r)
			if h.Unavailable() && ex.Redirect(rt.Controller, rt.Action) {
				rd.Redirect(w, r, systemUnavailablePath, http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
