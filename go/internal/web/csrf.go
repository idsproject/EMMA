package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/alexedwards/scs/v2"

	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/session"
)

// CSRF parameter and header names (Rails defaults; rails-ujs reads the
// meta tags emitted from these).
const (
	CSRFParam  = "authenticity_token"
	CSRFHeader = "X-Csrf-Token"
)

// csrfTokenLength is ActionController::RequestForgeryProtection
// AUTHENTICITY_TOKEN_LENGTH.
const csrfTokenLength = 32

// CSRF implements `protect_from_forgery with: :reset_session`
// (ApplicationController): non-GET/HEAD requests must carry a valid masked
// token in the X-CSRF-Token header or the authenticity_token form field and,
// when the browser sends Origin, come from this site. An unverified request
// has its session reset and then proceeds, as with Rails' ResetSession
// strategy (so it runs as a signed-out request).
type CSRF struct {
	Sessions *scs.SessionManager
}

// Middleware verifies requests; it must run inside the session middleware.
func (c CSRF) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.verified(r) {
			gateway.Logger(r.Context(), nil).Warn("Can't verify CSRF token authenticity; resetting session",
				"path", r.URL.Path, "method", r.Method)
			if err := c.Sessions.Destroy(r.Context()); err == nil {
				_ = c.Sessions.RenewToken(r.Context())
			}
			r = r.WithContext(context.WithValue(r.Context(), csrfFailedKey, true))
		}
		next.ServeHTTP(w, r)
	})
}

func (c CSRF) verified(r *http.Request) bool {
	method := OriginalMethod(r)
	if method == http.MethodGet || method == http.MethodHead {
		return true
	}
	if !validOrigin(r) {
		return false
	}
	token := c.realToken(r, false)
	if token == nil {
		return false
	}
	for _, tok := range []string{r.Header.Get(CSRFHeader), formToken(r)} {
		if tok != "" && validToken(token, tok) {
			return true
		}
	}
	return false
}

// CSRFFailed reports whether the request's authenticity token was not
// verified (the session has been reset).
func CSRFFailed(r *http.Request) bool {
	v, _ := r.Context().Value(csrfFailedKey).(bool)
	return v
}

// validOrigin is RequestForgeryProtection#valid_request_origin?.
func validOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	return origin == gateway.BaseURL(r)
}

func formToken(r *http.Request) string {
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "application/x-www-form-urlencoded"):
		r.Body = http.MaxBytesReader(nil, r.Body, maxOverrideFormMemory)
		if err := r.ParseForm(); err == nil { //nolint:gosec // body bounded above
			return r.PostForm.Get(CSRFParam)
		}
	case strings.HasPrefix(ct, "multipart/form-data") && StreamingPath(r.URL.Path):
	case strings.HasPrefix(ct, "multipart/form-data"):
		if r.MultipartForm == nil {
			_ = r.ParseMultipartForm(maxOverrideFormMemory)
		}
		if r.MultipartForm != nil {
			if v := r.MultipartForm.Value[CSRFParam]; len(v) > 0 {
				return v[0]
			}
		}
	}
	return ""
}

// realToken returns the session's raw token, creating it when create is set.
func (c CSRF) realToken(r *http.Request, create bool) []byte {
	ctx := r.Context()
	if enc := c.Sessions.GetString(ctx, session.KeyCSRFToken); enc != "" {
		if raw, err := decodeToken(enc); err == nil && len(raw) == csrfTokenLength {
			return raw
		}
	}
	if !create {
		return nil
	}
	raw := make([]byte, csrfTokenLength)
	if _, err := rand.Read(raw); err != nil {
		return nil
	}
	c.Sessions.Put(ctx, session.KeyCSRFToken, encodeToken(raw))
	return raw
}

// Token returns a per-request masked authenticity token for csrf meta tags
// and forms (RequestForgeryProtection#masked_authenticity_token).
func (c CSRF) Token(r *http.Request) string {
	raw := c.realToken(r, true)
	if raw == nil {
		return ""
	}
	pad := make([]byte, csrfTokenLength)
	if _, err := rand.Read(pad); err != nil {
		return ""
	}
	masked := make([]byte, 0, 2*csrfTokenLength)
	masked = append(masked, pad...)
	masked = append(masked, xorBytes(pad, raw)...)
	return encodeToken(masked)
}

func validToken(sessionToken []byte, encoded string) bool {
	tok, err := decodeToken(encoded)
	if err != nil {
		return false
	}
	switch len(tok) {
	case csrfTokenLength:
		return subtle.ConstantTimeCompare(tok, sessionToken) == 1
	case 2 * csrfTokenLength:
		unmasked := xorBytes(tok[:csrfTokenLength], tok[csrfTokenLength:])
		return subtle.ConstantTimeCompare(unmasked, sessionToken) == 1
	}
	return false
}

func xorBytes(a, b []byte) []byte {
	out := make([]byte, len(a))
	for i := range a {
		out[i] = a[i] ^ b[i]
	}
	return out
}

func encodeToken(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeToken(s string) ([]byte, error) {
	s = strings.TrimRight(s, "=")
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}
