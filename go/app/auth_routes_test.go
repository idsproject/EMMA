package app_test

import (
	"net/http"
	"strings"
	"testing"
)

// TestTestSignInRoute: /users/sign_in_as and the "Sign in as" links exist
// only with EMMA_TEST_SIGN_IN=true; DEPLOYMENT=local alone never enables
// them.
func TestTestSignInRoute(t *testing.T) {
	h := localApp(t).Handler()
	if rec := do(t, h, http.MethodGet, "/users/sign_in_as?id=test_adm@virginia.edu", nil); rec.Code != http.StatusNotFound {
		t.Errorf("sign_in_as without EMMA_TEST_SIGN_IN: %d; want 404", rec.Code)
	}
	rec := do(t, h, http.MethodGet, "/users/sign_in", map[string]string{"Accept": "text/html"})
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in page: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "Sign in as") {
		t.Error("sign-in page offers test sign-in without EMMA_TEST_SIGN_IN")
	}
	if strings.Contains(rec.Body.String(), "/users/auth/") {
		t.Error("campus sign-in link shown with OIDC_ENABLED=false")
	}
	h = newApp(t, []string{"DEPLOYMENT=local", "EMMA_TEST_SIGN_IN=true"}, false).Handler()
	if rec := do(t, h, http.MethodGet, "/users/sign_in_as", nil); rec.Code == http.StatusNotFound {
		t.Error("sign_in_as must be routed with EMMA_TEST_SIGN_IN=true")
	}
}

// TestOIDCRoutes: the OpenID Connect routes exist only with
// OIDC_ENABLED=true; the Shibboleth routes never exist.
func TestOIDCRoutes(t *testing.T) {
	h := localApp(t).Handler()
	for _, p := range []string{"/users/auth/oidc", "/users/auth/oidc/callback", "/users/auth/shibboleth", "/users/auth/shibboleth/callback"} {
		if rec := do(t, h, http.MethodGet, p, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s with OIDC disabled: %d", p, rec.Code)
		}
	}
	h = newApp(t, []string{"DEPLOYMENT=local", "OIDC_ENABLED=true", "OIDC_ISSUER_URL=http://127.0.0.1:1", "OIDC_CLIENT_ID=emma"}, false).Handler()
	if rec := do(t, h, http.MethodGet, "/users/auth/oidc/callback", nil); rec.Code == http.StatusNotFound {
		t.Error("OIDC callback must be routed with OIDC_ENABLED=true")
	}
	rec := do(t, h, http.MethodGet, "/users/sign_in", map[string]string{"Accept": "text/html"})
	if !strings.Contains(rec.Body.String(), `href="/users/auth/oidc"`) {
		t.Error("campus sign-in link missing with OIDC_ENABLED=true")
	}
	if rec := do(t, h, http.MethodGet, "/users/auth/shibboleth", nil); rec.Code != http.StatusNotFound {
		t.Errorf("shibboleth route: %d", rec.Code)
	}
}

// TestAuthenticationRequired: account pages need a signed-in user (Devise
// failure app: HTML redirect, JSON/XML 401).
func TestAuthenticationRequired(t *testing.T) {
	h := localApp(t).Handler()
	rec := do(t, h, http.MethodGet, "/account/list_all", map[string]string{"Accept": "text/html"})
	if rec.Code != http.StatusFound || !strings.HasSuffix(rec.Header().Get("Location"), "/users/sign_in") {
		t.Errorf("html: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = do(t, h, http.MethodGet, "/account/list_all.json", nil)
	if rec.Code != http.StatusUnauthorized || rec.Body.String() != `{"error":"You need to sign in to proceed."}` {
		t.Errorf("json: %d %s", rec.Code, rec.Body)
	}
}
