package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5/middleware"
)

// HeaderRequestID carries the request id from the gateway
// ("$tyk_context.request_id"); the response echoes it.
const HeaderRequestID = "X-Request-Id"

const requestIDKey ctxKey = 100

const loggerKey ctxKey = 101

var reRequestID = regexp.MustCompile(`^[A-Za-z0-9._:/-]{1,128}$`)

// RequestLogger takes the request id set by chi's RequestID middleware
// (X-Request-Id from the gateway, generated only if absent), replaces it if
// malformed, echoes it in the X-Request-Id response header as Rails'
// ActionDispatch::RequestId does, and attaches a logger carrying it
// (section 4b.3). It must run after middleware.RequestID.
func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := middleware.GetReqID(r.Context())
			if !reRequestID.MatchString(id) {
				id = newRequestID()
			}
			w.Header().Set(HeaderRequestID, id)
			ctx := context.WithValue(r.Context(), middleware.RequestIDKey, id)
			ctx = context.WithValue(ctx, requestIDKey, id)
			ctx = context.WithValue(ctx, loggerKey, logger.With("request_id", id))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func newRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b[:])
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

// RequestIDOf returns the request id.
func RequestIDOf(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// Logger returns the request-scoped logger (with request_id), or fallback
// (slog.Default() when fallback is nil).
func Logger(ctx context.Context, fallback *slog.Logger) *slog.Logger {
	if l, ok := ctx.Value(loggerKey).(*slog.Logger); ok {
		return l
	}
	if fallback == nil {
		return slog.Default()
	}
	return fallback
}
