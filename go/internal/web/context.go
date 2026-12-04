// Package web reproduces the Rails request conventions that the unmodified
// EMMA browser JavaScript depends on (transformation-definition section 4):
// format negotiation, rails-ujs method override, CSRF tokens, flash
// messages, Turbolinks redirects, Rails-style nested parameters and response
// helpers.
package web

import (
	"context"
	"net/http"
)

type ctxKey int

const (
	routeKey ctxKey = iota
	formatKey
	originalMethodKey
	flashKey
	csrfFailedKey
)

// Route names the Rails controller and action that a handler translates.
// It drives page classes, run-state exemptions and per-action behavior.
type Route struct {
	Controller string
	Action     string
}

// WithRoute returns middleware recording the controller/action of the
// handler it wraps.
func WithRoute(controller, action string) func(http.Handler) http.Handler {
	rt := Route{Controller: controller, Action: action}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), routeKey, rt)))
		})
	}
}

// RouteOf returns the controller/action recorded by [WithRoute].
func RouteOf(r *http.Request) Route {
	rt, _ := r.Context().Value(routeKey).(Route)
	return rt
}

// IsXHR reports whether the request was made by XMLHttpRequest
// (ActionDispatch::Request#xhr?).
func IsXHR(r *http.Request) bool {
	return r.Header.Get("X-Requested-With") == "XMLHttpRequest"
}
