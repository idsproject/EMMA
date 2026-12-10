package web

import (
	"context"
	"net/http"
	"strings"
)

// MethodOverrideParam is the form field rails-ujs and Rails forms use.
const MethodOverrideParam = "_method"

// MethodOverrideHeader is accepted as well (Rack::MethodOverride).
const MethodOverrideHeader = "X-Http-Method-Override"

// overridableMethods are the methods Rack::MethodOverride allows.
var overridableMethods = map[string]bool{
	http.MethodGet: true, http.MethodHead: true, http.MethodPut: true,
	http.MethodPost: true, http.MethodDelete: true, http.MethodOptions: true,
	http.MethodPatch: true, "LINK": true, "UNLINK": true,
}

// maxOverrideFormMemory bounds in-memory multipart parsing when looking for
// the _method field.
const maxOverrideFormMemory = 32 << 20

// streamingPaths are the file upload endpoints whose multipart bodies are
// streamed by their handler (with the UPLOAD_MAX_SIZE limit) instead of
// being parsed by the middleware; their requests carry the CSRF token in
// the X-CSRF-Token header (Uppy XHRUpload) and never use `_method`.
var streamingPaths = []string{"/upload/upload"}

// StreamingPath reports a file upload endpoint (see streamingPaths).
func StreamingPath(path string) bool {
	for _, p := range streamingPaths {
		if path == p || strings.HasPrefix(path, p+".") {
			return true
		}
	}
	return false
}

// MethodOverride reproduces Rack::MethodOverride: a POST whose form carries
// `_method` (or which sends X-HTTP-Method-Override) is routed as that method.
// This is how rails-ujs `data-method` links and Rails forms issue PATCH, PUT
// and DELETE.
func MethodOverride(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			method := ""
			ct := r.Header.Get("Content-Type")
			switch {
			case strings.HasPrefix(ct, "application/x-www-form-urlencoded"):
				r.Body = http.MaxBytesReader(w, r.Body, maxOverrideFormMemory)
				if err := r.ParseForm(); err == nil { //nolint:gosec // body bounded above
					method = r.PostForm.Get(MethodOverrideParam)
				}
			case strings.HasPrefix(ct, "multipart/form-data") && StreamingPath(r.URL.Path):
			case strings.HasPrefix(ct, "multipart/form-data"):
				if err := r.ParseMultipartForm(maxOverrideFormMemory); err == nil && r.MultipartForm != nil {
					if v := r.MultipartForm.Value[MethodOverrideParam]; len(v) > 0 {
						method = v[0]
					}
				}
			}
			if method == "" {
				method = r.Header.Get(MethodOverrideHeader)
			}
			if m := strings.ToUpper(strings.TrimSpace(method)); overridableMethods[m] {
				ctx := context.WithValue(r.Context(), originalMethodKey, r.Method)
				r = r.WithContext(ctx)
				r.Method = m
			}
		}
		next.ServeHTTP(w, r)
	})
}

// OriginalMethod returns the method before any override.
func OriginalMethod(r *http.Request) string {
	if m, ok := r.Context().Value(originalMethodKey).(string); ok {
		return m
	}
	return r.Method
}
