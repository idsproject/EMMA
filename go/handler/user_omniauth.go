package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/auth/oidc"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/web"
)

// Session keys holding one OpenID Connect sign-in attempt.
const (
	keyOIDCState    = "oidc.state"
	keyOIDCNonce    = "oidc.nonce"
	keyOIDCVerifier = "oidc.verifier"
)

// oidcFailureHTML replaces devise.omniauth_callbacks.user.shibboleth_failure_html
// (which refers to the retired Shibboleth "EPPN" header) for a campus
// sign-in whose ID token lacks the eppn claim. The locale files are kept
// verbatim, so the reworded text lives here.
// TODO(Q6): move to the locale files when campus sign-in wording is settled.
const oidcFailureHTML = `<p>Could not authenticate with your institution.</p>` +
	`<p>Authentication succeeded, but your account could not be identified because your institution did not release your eduPersonPrincipalName (eppn). ` +
	`Please contact your institution's identity administrator to release eppn to EMMA in order to sign in using your institutional authentication.</p>` +
	`<p>You may use the "forgot my password" feature to sign in with a local account.</p>`

// UserOmniauthHandler translates User::OmniauthCallbacksController for the
// OpenID Connect provider (replacing the Shibboleth strategy).
type UserOmniauthHandler struct {
	*Deps
}

// Routes registers GET /users/auth/oidc and /users/auth/oidc/callback when
// campus sign-in is enabled (OIDC_ENABLED=true); otherwise neither route
// exists, as the omniauth routes did without SHIBBOLETH.
func (h *UserOmniauthHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	if h.OIDC == nil {
		return
	}
	r.With(page("passthru")).Get(paths.UserOIDCAuthorize(), h.Authorize)
	r.With(page("oidc")).Get(paths.UserOIDCCallback(), h.Callback)
}

func (h *UserOmniauthHandler) redirectURL(r *http.Request) string {
	return gateway.BaseURL(r) + paths.UserOIDCCallback()
}

// Authorize is the passthru action: start the authorization code flow.
func (h *UserOmniauthHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	start, err := h.OIDC.AuthCodeURL(r.Context(), h.redirectURL(r))
	if err != nil {
		h.logger(r).Error("oidc authorize", "err", err)
		h.authFailureRedirect(w, r, h.Store.ConfigTerm(nil, "auth", "no_data"), "")
		return
	}
	ctx := r.Context()
	h.Auth.Sessions.Put(ctx, keyOIDCState, start.State)
	h.Auth.Sessions.Put(ctx, keyOIDCNonce, start.Nonce)
	h.Auth.Sessions.Put(ctx, keyOIDCVerifier, start.Verifier)
	http.Redirect(w, r, start.URL, http.StatusFound) //nolint:gosec // G710: the configured OIDC issuer's authorization endpoint
}

// Callback finishes campus sign-in (OmniauthCallbacksController#shibboleth
// with AuthConcern#set_auth_data and User.from_omniauth).
func (h *UserOmniauthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	state := h.Auth.Sessions.PopString(ctx, keyOIDCState)
	nonce := h.Auth.Sessions.PopString(ctx, keyOIDCNonce)
	verifier := h.Auth.Sessions.PopString(ctx, keyOIDCVerifier)
	q := r.URL.Query()
	if state == "" || q.Get("state") != state || q.Get("code") == "" {
		h.authFailureRedirect(w, r, h.Store.ConfigTerm(nil, "auth", "no_data"), "")
		return
	}
	claims, err := h.OIDC.Exchange(ctx, h.redirectURL(r), q.Get("code"), verifier, nonce)
	if errors.Is(err, oidc.ErrMissingEPPN) {
		web.FlashOf(r).Set(web.FlashAlert, oidcFailureHTML)
		h.Redirector.Redirect(w, r, paths.NewUserSession(), http.StatusFound)
		return
	}
	if err != nil {
		h.logger(r).Warn("oidc callback", "err", err)
		h.authFailureRedirect(w, r, h.Store.ConfigTerm(nil, "auth", "no_data"), "")
		return
	}
	u, err := h.fromOmniauth(r, claims)
	if err != nil || u == nil {
		h.authFailureRedirect(w, r, h.Store.ConfigTerm(nil, "auth", "no_user"), "")
		return
	}
	h.Auth.Sessions.Put(ctx, auth.KeyOmniauth, map[string]any{
		"provider": oidc.Provider,
		"uid":      claims.UID(),
		"info": map[string]any{
			"email": claims.Email, "first_name": claims.GivenName, "last_name": claims.FamilyName,
		},
		"extra": map[string]any{"affiliations": claims.Affiliations()},
	})
	target := h.Guards.AfterSignInPath(r)
	if err := h.Auth.SignIn(w, r, u, false); err != nil {
		h.authFailureRedirect(w, r, err.Error(), "")
		return
	}
	h.Auth.UpdateLastOperation(r)
	host := "OIDC"
	if _, dom, ok := strings.Cut(u.Email, "@"); ok && dom != "" {
		host = dom
	}
	web.FlashOf(r).Set(web.FlashNotice, web.FlashText(
		h.Store.T("devise.omniauth_callbacks.user.success", map[string]any{"provider": host})))
	h.Redirector.Redirect(w, r, target, http.StatusFound)
}

// fromOmniauth is User.from_omniauth: the user whose email is the
// lowercased eppn (users are never created); blank names are filled from
// the claims and the provider is recorded.
func (h *UserOmniauthHandler) fromOmniauth(r *http.Request, c *oidc.Claims) (*data.User, error) {
	u, err := h.Models.Users.FindByEmail(r.Context(), c.UID())
	if err != nil {
		return nil, err
	}
	changed := false
	if (u.FirstName == nil || *u.FirstName == "") && c.GivenName != "" {
		u.FirstName, changed = &c.GivenName, true
	}
	if (u.LastName == nil || *u.LastName == "") && c.FamilyName != "" {
		u.LastName, changed = &c.FamilyName, true
	}
	if u.Provider == nil || *u.Provider != oidc.Provider {
		p := oidc.Provider
		u.Provider, changed = &p, true
	}
	if changed {
		return h.Models.Users.Update(r.Context(), u)
	}
	return u, nil
}
