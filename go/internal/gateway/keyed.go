package gateway

import (
	"context"
	"net/http"
	"strings"
)

// Caller identifies the IDS member behind a keyed (machine-to-machine) API
// request, as injected by the keyed Tyk API definition from the key's
// metadata.
type Caller struct {
	SchoolID   string
	LibraryID  string
	ScopeLevel string
}

// RequireKeyedCaller authorizes a keyed API route from the X-School-Id,
// X-Library-Id and X-Scope-Level headers instead of a user session
// (section 4b.5). It must only be applied to routes served through a keyed
// gateway definition; browser routes never read these headers.
//
// The request is rejected with 403 unless it passed the gateway check (so in
// local mode without a secret every keyed route returns 403) and carries at
// least a school or library id.
//
// TODO(Q2): confirm which EMMA routes other systems (IRIS, partner feeds)
// will call, so they get keyed gateway definitions and this middleware.
func RequireKeyedCaller(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !Trusted(r.Context()) {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		c := Caller{
			SchoolID:   strings.TrimSpace(r.Header.Get(HeaderSchoolID)),
			LibraryID:  strings.TrimSpace(r.Header.Get(HeaderLibraryID)),
			ScopeLevel: strings.TrimSpace(r.Header.Get(HeaderScopeLevel)),
		}
		if c.SchoolID == "" && c.LibraryID == "" {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey, c)))
	})
}

// CallerOf returns the keyed API caller set by [RequireKeyedCaller].
func CallerOf(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey).(Caller)
	return c, ok
}
