package app_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/idsproject/emma/app"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/locales"
)

const secret = "test-gateway-secret"

// deployedSettings are the other settings a deployed instance must have
// (slice 3: contact addresses and reCAPTCHA keys; PRODUCTION_URL).
var deployedSettings = []string{
	"CONTACT_EMAIL=contact@example.org", "ENROLL_EMAIL=enroll@example.org",
	"PRODUCTION_URL=https://emma.example.org",
	"RECAPTCHA_SITE_KEY=site", "RECAPTCHA_SECRET_KEY=secret",
	"AWS_BUCKET=emma-test-bucket", "AWS_REGION=us-east-1",
}

func gatewayApp(t *testing.T) http.Handler {
	return newApp(t, append([]string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=" + secret}, deployedSettings...), false).Handler()
}

// TestGatewaySecret covers section 4b.1/4b.2.
func TestGatewaySecret(t *testing.T) {
	h := gatewayApp(t)
	tests := []struct {
		name   string
		path   string
		auth   string
		status int
	}{
		{"healthz without secret", "/healthz", "", 200},
		{"healthz with wrong secret", "/healthz", "nope", 200},
		{"no secret", "/version", "", 403},
		{"wrong secret", "/version", "nope", 403},
		{"prefix of secret", "/version", secret[:5], 403},
		{"right secret", "/version", secret, 200},
		{"unknown route rejected before routing", "/no/such/route", "", 403},
		{"unknown route with secret", "/no/such/route", secret, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hdr := map[string]string{}
			if tt.auth != "" {
				hdr[gateway.HeaderGatewayAuth] = tt.auth
			}
			if rec := do(t, h, http.MethodGet, tt.path, hdr); rec.Code != tt.status {
				t.Errorf("status %d, want %d", rec.Code, tt.status)
			}
		})
	}
}

// TestRefuseToStart covers exit criterion 14: with DEPLOYMENT other than
// local and an empty GATEWAY_SHARED_SECRET the server refuses to start.
func TestRefuseToStart(t *testing.T) {
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range [][]string{
		{"DEPLOYMENT=production"},
		{"DEPLOYMENT=staging"},
		{},
		{"DEPLOYMENT=local", "EMMA_TEST_SIGN_IN=true", "GATEWAY_SHARED_SECRET="},
	} {
		cfg, err := config.Load(store, env, "")
		if err != nil {
			t.Fatal(err)
		}
		_, err = app.New(quietLogger(), cfg, store, nil)
		want := env == nil || len(env) == 0 || env[0] != "DEPLOYMENT=local"
		if want && !errors.Is(err, config.ErrNoGatewaySecret) {
			t.Errorf("%v: app.New = %v, want ErrNoGatewaySecret", env, err)
		}
		if !want && err != nil {
			t.Errorf("%v: app.New = %v", env, err)
		}
	}
}

// TestForwardedHeaders covers section 4b.4: X-Forwarded-* are used only for
// requests that passed the gateway check.
func TestForwardedHeaders(t *testing.T) {
	fwd := map[string]string{"X-Forwarded-For": "203.0.113.9, 10.0.0.1", "X-Forwarded-Proto": "https"}

	// Local mode without a secret: not trusted; the TCP peer is used.
	rec := do(t, localApp(t).Handler(), http.MethodGet, "/artifact", fwd)
	if loc := rec.Header().Get("Location"); loc != "https://192.0.2.1" {
		t.Errorf("local: Location %q", loc)
	}

	// Through the gateway: the client address comes from X-Forwarded-For.
	fwd[gateway.HeaderGatewayAuth] = secret
	rec = do(t, gatewayApp(t), http.MethodGet, "/artifact", fwd)
	if loc := rec.Header().Get("Location"); loc != "https://203.0.113.9" {
		t.Errorf("gateway: Location %q", loc)
	}
	rec = do(t, gatewayApp(t), http.MethodPut, "/health/run_state", fwd)
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "https://") {
		t.Errorf("gateway redirect scheme: %q", loc)
	}
}

// TestRequestID covers section 4b.3.
func TestRequestID(t *testing.T) {
	h := gatewayApp(t)
	rec := do(t, h, http.MethodGet, "/version", map[string]string{
		gateway.HeaderGatewayAuth: secret, "X-Request-Id": "tyk-req-123",
	})
	if got := rec.Header().Get("X-Request-Id"); got != "tyk-req-123" {
		t.Errorf("X-Request-Id %q", got)
	}
	rec = do(t, h, http.MethodGet, "/version", map[string]string{gateway.HeaderGatewayAuth: secret})
	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("no generated request id")
	}
}
