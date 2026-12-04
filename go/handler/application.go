package handler

import (
	"net"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/gateway"
)

// ApplicationHandler translates the ApplicationController actions.
type ApplicationHandler struct {
	*Deps
}

// returnToSenderPrefixes are the old routes that still get hit by robots.
var returnToSenderPrefixes = []string{"/artifact", "/bs_api", "/periodical", "/title", "/v2"}

// Routes registers `get '<prefix>(/*any)', to: 'application#return_to_sender'`.
func (h *ApplicationHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	for _, p := range returnToSenderPrefixes {
		r.With(page("return_to_sender")).Get(p, h.ReturnToSender)
		r.With(page("return_to_sender")).Get(p+"/*", h.ReturnToSender)
	}
}

// ReturnToSender is a catch-all for endpoints which are intentionally being
// rejected with extreme prejudice: redirect to "https://<requester IP>".
func (h *ApplicationHandler) ReturnToSender(w http.ResponseWriter, r *http.Request) {
	ip := gateway.ClientOf(r).IP
	host := ip
	if parsed := net.ParseIP(ip); parsed != nil && parsed.To4() == nil {
		host = "[" + ip + "]"
	}
	w.Header().Set("Location", "https://"+host)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusFound)
}
