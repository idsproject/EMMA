package handler

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/views/account"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/views/user"
	"github.com/idsproject/emma/internal/web"
)

// UserSessionsHandler translates User::SessionsController.
type UserSessionsHandler struct {
	*Deps
}

// Routes registers the session routes (devise_for :users sessions and the
// devise_scope sign_in_local / sign_in_as routes).
func (h *UserSessionsHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("new")).Get(paths.NewUserSession(), h.New)
	r.With(page("create")).Post(paths.UserSession(), h.Create)
	r.With(page("destroy")).Delete(paths.DestroyUserSession(), h.Destroy)
	r.With(page("sign_in_local")).Get(paths.SignInLocal(), h.SignInLocal)
	if h.Config.EmmaTestSignIn {
		r.With(page("sign_in_as")).Get("/users/sign_in_as", h.SignInAs)
	}
}

// pageText is config_page(:user_sessions, ...) as a string.
func (d *Deps) pageText(args map[string]any, path ...string) string {
	return d.Store.ConfigPageString(args, path...)
}

// statusMessage is SessionConcern#status_message.
func (d *Deps) statusMessage(ctrl, action, status, account string) string {
	if account == "" {
		account = d.Store.ConfigTerm(nil, "session", "unknown_user")
	}
	return d.pageText(map[string]any{"user": account}, ctrl, "action", action, status)
}

// setFlashNotice is SessionConcern#set_flash_notice (replacing any notice).
func setFlashNotice(r *http.Request, msg string) {
	web.FlashOf(r).Set(web.FlashNotice, web.FlashLines(msg))
}

// authFailureRedirect is SessionConcern#auth_failure_redirect: sign out
// what remains of the session, set the alert and go to the welcome page.
func (d *Deps) authFailureRedirect(w http.ResponseWriter, r *http.Request, msg, path string) {
	d.logger(r).Info("auth_failure_redirect", "message", msg)
	d.Auth.LocalSignOut(w, r)
	if msg != "" {
		web.FlashOf(r).Set(web.FlashAlert, web.FlashLines(msg))
	}
	if path == "" {
		path = auth.AfterSignOutPath()
	}
	d.Redirector.Redirect(w, r, path, http.StatusFound)
}

func (h *UserSessionsHandler) heading(title, help string) account.Heading {
	hd := account.Heading{Title: title}
	if help != "" {
		hd.Help = h.Layout.HelpPopup(help, "")
	}
	return hd
}

// localForm builds user/sessions/_local.
func (h *UserSessionsHandler) localForm(r *http.Request, inline bool) user.LocalForm {
	return user.LocalForm{
		Inline:     inline,
		CSRFToken:  h.Layout.CSRF.Token(r),
		FormLabel:  h.pageText(nil, "user_sessions", "action", "sign_in", "label"),
		Username:   h.pageText(nil, "user_sessions", "action", "sign_in", "username"),
		Password:   h.pageText(nil, "user_sessions", "action", "sign_in", "password"),
		Submit:     h.pageText(nil, "user_sessions", "action", "sign_in", "submit"),
		Cancel:     h.pageText(nil, "user_sessions", "action", "sign_in", "cancel"),
		ResetLabel: h.pageText(nil, "user_passwords", "action", "new", "label"),
		ResetTip:   h.pageText(nil, "user_passwords", "action", "new", "tooltip"),
		Remember:   true,
	}
}

// resetForm builds user/passwords/_reset.
func (d *Deps) resetForm(r *http.Request, inline bool) user.LocalForm {
	return user.LocalForm{
		Inline:    inline,
		Reset:     true,
		CSRFToken: d.Layout.CSRF.Token(r),
		FormLabel: d.pageText(nil, "user_passwords", "action", "new", "label"),
		Username:  d.pageText(nil, "user_passwords", "action", "new", "username"),
		Submit:    d.pageText(nil, "user_passwords", "action", "new", "submit"),
		Cancel:    d.pageText(nil, "user_passwords", "action", "new", "cancel"),
	}
}

// oidcProviderName names the campus sign-in provider for the sign-in link.
func (h *UserSessionsHandler) oidcProviderName() string {
	u, err := url.Parse(h.Config.OIDCIssuerURL)
	if err != nil || u.Host == "" {
		return "OIDC"
	}
	if strings.Contains(u.Host, "cilogon") {
		return "CILogon"
	}
	return u.Host
}

// renderSignIn renders user/sessions/new with status.
func (h *UserSessionsHandler) renderSignIn(w http.ResponseWriter, r *http.Request, status int) {
	title := h.pageText(nil, "user_sessions", "action", "new", "title")
	p := &user.SignInPage{
		Heading: h.heading(title, "sign_in"),
		Local:   h.localForm(r, true),
	}
	reset := h.resetForm(r, true)
	p.Reset = &reset
	if h.OIDC != nil {
		p.OIDC = &user.SignInLink{
			Label: h.pageText(map[string]any{"provider": h.oidcProviderName()}, "user_omniauth_callbacks", "action", "new", "label"),
			Href:  paths.UserOIDCAuthorize(),
		}
	}
	if h.Config.EmmaTestSignIn {
		users, err := h.Models.Users.TestUsers(r.Context())
		if err != nil {
			h.logger(r).Error("test users", "err", err)
		}
		label := strings.TrimSuffix(h.pageText(map[string]any{"user": ""}, "user_sessions", "action", "sign_in_as", "label"), " ")
		for _, u := range users {
			p.Test = append(p.Test, user.SignInLink{
				Label:   label + " ",
				Account: u.Email,
				Href:    "/users/sign_in_as?" + url.Values{"fast": {"true"}, "id": {u.Email}}.Encode(),
			})
		}
	}
	h.renderPage(w, r, status, layout.Options{Title: title}, user.SignIn(p))
}

// New is User::SessionsController#new (GET /users/sign_in).
func (h *UserSessionsHandler) New(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	q := r.URL.Query()
	if q.Get("mode") == "local" {
		q.Del("mode")
		target := paths.SignInLocal()
		if enc := q.Encode(); enc != "" {
			target += "?" + enc
		}
		h.Redirector.Redirect(w, r, target, http.StatusFound)
		return
	}
	h.renderSignIn(w, r, http.StatusOK)
}

// SignInLocal is User::SessionsController#sign_in_local.
func (h *UserSessionsHandler) SignInLocal(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	title := h.pageText(nil, "user_sessions", "action", "sign_in", "title")
	p := &user.SignInLocalPage{Heading: h.heading(title, ""), Local: h.localForm(r, false)}
	h.renderPage(w, r, http.StatusOK, layout.Options{Title: title}, user.SignInLocal(p))
}

func limitKeys(r *http.Request, email string) []string {
	return []string{"ip:" + gateway.ClientOf(r).IP, "acct:" + data.NormalizeEmail(email)}
}

// recordFailure counts a failed sign-in (or a reset request) for the rate
// limit.
func (d *Deps) recordFailure(r *http.Request, email string) {
	if d.SignInLimiter != nil {
		d.SignInLimiter.Allow(limitKeys(r, email)...)
	}
}

// throttled applies the sign-in rate limit (an addition beyond the Rails
// application): after too many failed attempts from a client IP or for an
// account it answers 429 (with Retry-After) and returns true. Accounts are
// never locked.
func (d *Deps) throttled(w http.ResponseWriter, r *http.Request, email string, render func(int)) bool {
	if d.SignInLimiter == nil {
		return false
	}
	blocked, retry := d.SignInLimiter.Blocked(limitKeys(r, email)...)
	if !blocked {
		return false
	}
	d.logger(r).Warn("sign-in rate limit exceeded", "path", r.URL.Path)
	secs := int(retry.Seconds()) + 1
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	web.FlashOf(r).Now(web.FlashAlert, web.FlashText("Too many attempts. Please wait and try again later."))
	render(http.StatusTooManyRequests)
	return true
}

// Create is User::SessionsController#create (POST /users/sign_in):
// Devise database_authenticatable sign-in.
func (h *UserSessionsHandler) Create(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	prm := params(r, "user")
	email := data.NormalizeEmail(prm.Get("email"))
	password := prm.Get("password")
	if h.throttled(w, r, email, func(status int) { h.renderSignIn(w, r, status) }) {
		return
	}
	if web.CSRFFailed(r) {
		// Unlike Rails (where the reset session still let the credentials
		// sign in), a request without a valid authenticity token never signs
		// in, which prevents login CSRF.
		web.FlashOf(r).Now(web.FlashAlert, web.FlashText(h.Store.ConfigTerm(nil, "session", "expired")))
		h.renderSignIn(w, r, http.StatusOK)
		return
	}
	var u *data.User
	if email != "" && password != "" {
		if found, err := h.Models.Users.FindByEmail(r.Context(), email); err == nil && auth.ValidPassword(found.EncryptedPassword, password) {
			u = found
		}
	}
	if u == nil {
		h.recordFailure(r, email)
		// Devise::FailureApp#recall: re-render the sign-in page.
		msg := h.Store.T("devise.failure.invalid", map[string]any{"authentication_keys": "Email"})
		web.FlashOf(r).Now(web.FlashAlert, web.FlashText(msg))
		h.renderSignIn(w, r, http.StatusOK)
		return
	}
	target := h.Guards.AfterSignInPath(r)
	remember := prm.Get("remember_me") == "1"
	if err := h.Auth.SignIn(w, r, u, remember); err != nil {
		h.authFailureRedirect(w, r, err.Error(), "")
		return
	}
	h.logger(r).Info("LOGIN", "user", u.Email)
	setFlashNotice(r, h.statusMessage("user_sessions", "create", "success", u.Email))
	h.Redirector.Redirect(w, r, target, http.StatusFound)
}

// Destroy is User::SessionsController#destroy (DELETE /users/sign_out).
func (h *UserSessionsHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id := auth.IdentityOf(r)
	if id == nil {
		// Devise verify_signed_out_user.
		web.FlashOf(r).Set(web.FlashNotice, web.FlashText(h.Store.T("devise.sessions.already_signed_out", nil)))
		h.respondToDestroy(w, r)
		return
	}
	acct := id.Account()
	h.logger(r).Info("LOGOUT", "user", acct)
	h.Auth.LocalSignOut(w, r)
	setFlashNotice(r, h.statusMessage("user_sessions", "destroy", "success", acct))
	h.respondToDestroy(w, r)
}

// respondToDestroy is Devise::SessionsController#respond_to_on_destroy.
func (h *UserSessionsHandler) respondToDestroy(w http.ResponseWriter, r *http.Request) {
	switch web.Format(r) {
	case web.FormatHTML, web.FormatAny:
		h.Redirector.Redirect(w, r, auth.AfterSignOutPath(), http.StatusFound)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// SignInAs is User::SessionsController#sign_in_as (GET
// /users/sign_in_as?id=), routed only with EMMA_TEST_SIGN_IN=true.
func (h *UserSessionsHandler) SignInAs(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	q := r.URL.Query()
	ident := strings.TrimSpace(q.Get("uid"))
	if ident == "" {
		ident = strings.TrimSpace(q.Get("id"))
	}
	var u *data.User
	if ident != "" {
		found, err := h.Models.Users.InstanceFor(r.Context(), ident)
		if err != nil && !errors.Is(err, data.ErrRecordNotFound) {
			h.authFailureRedirect(w, r, err.Error(), "")
			return
		}
		u = found
	}
	if u == nil {
		h.authFailureRedirect(w, r, "No authentication data", "")
		return
	}
	target := h.Guards.AfterSignInPath(r)
	if err := h.Auth.SignIn(w, r, u, false); err != nil {
		h.authFailureRedirect(w, r, err.Error(), "")
		return
	}
	h.Auth.Sessions.Put(r.Context(), auth.KeyOmniauth, map[string]any{"provider": "emma", "uid": u.Email})
	h.logger(r).Info("LOGIN", "user", u.Email)
	setFlashNotice(r, h.statusMessage("user_sessions", "create", "success", u.Email))
	h.Redirector.Redirect(w, r, target, http.StatusFound)
}
