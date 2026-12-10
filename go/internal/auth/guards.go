package auth

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/session"
	"github.com/idsproject/emma/internal/web"
)

// Guards are the authentication callbacks shared by the controllers
// (Devise helpers, Devise::FailureApp and UserConcern).
type Guards struct {
	Auth       *Authenticator
	Store      *i18n.Store
	Redirector web.Redirector
}

// navigational reports Devise's is_navigational_format?
// (navigational_formats ["*/*", :html, :turbo_stream]).
func navigational(r *http.Request) bool {
	f := web.Format(r)
	return f == web.FormatHTML || f == web.FormatAny || f == "turbo_stream"
}

// Failure is Devise::FailureApp for a failed authentication with message
// msg: navigational requests are redirected to the sign-in page with the
// message as the flash alert (GET requests also record the attempted path);
// XHR and API requests get 401 with the message in the requested format.
func (g Guards) Failure(w http.ResponseWriter, r *http.Request, msg string) {
	if msg == "" {
		msg = g.Store.T("devise.failure.unauthenticated", nil)
	}
	if !navigational(r) || web.IsXHR(r) {
		g.httpAuth(w, r, msg)
		return
	}
	if r.Method == http.MethodGet {
		g.Auth.Sessions.Put(r.Context(), session.KeyUserReturnTo, r.URL.RequestURI())
	}
	web.FlashOf(r).Set(web.FlashAlert, web.FlashText(msg))
	g.Redirector.Redirect(w, r, paths.NewUserSession(), http.StatusFound)
}

// httpAuth is Devise::FailureApp#http_auth: 401 with the message as
// {"error": msg} (JSON), <errors><error>msg</error></errors> (XML) or text.
func (g Guards) httpAuth(w http.ResponseWriter, r *http.Request, msg string) {
	switch web.Format(r) {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusUnauthorized, map[string]string{"error": msg})
	case web.FormatXML:
		b := web.NewXMLBuilder()
		b.Open("errors")
		b.Tag("error", msg)
		b.Close("errors")
		_ = web.XML(w, http.StatusUnauthorized, b.Bytes())
	default:
		w.Header().Set("Content-Type", web.ContentType(web.Format(r)))
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(msg))
	}
}

// AuthenticateUser is UserConcern#authenticate_user!: it answers with
// [Guards.Failure] and returns nil unless a user is signed in, and signs out
// an inactive user (#check_inactive).
func (g Guards) AuthenticateUser(w http.ResponseWriter, r *http.Request) *Identity {
	id := IdentityOf(r)
	if id == nil {
		g.Failure(w, r, "")
		return nil
	}
	if msg := g.inactiveMessage(r, id); msg != "" {
		g.Auth.SignOut(w, r)
		g.authenticationFailure(w, r, msg, "")
		return nil
	}
	return id
}

// AuthenticateAdmin is UserConcern#authenticate_admin!: authenticate_user!
// then, for a user without the administrator role, an authentication
// failure (UserConcern#role_failure) that returns to the dashboard after
// sign-in. It returns nil when a response has been sent.
func (g Guards) AuthenticateAdmin(w http.ResponseWriter, r *http.Request, action string) *Identity {
	id := g.AuthenticateUser(w, r)
	if id == nil || id.Administrator() {
		return id
	}
	msg := g.Store.ConfigTerm(map[string]any{"role": authz.RoleAdministrator, "Role": "Administrator"}, "user", "privileged")
	if msg == "" {
		msg = g.Store.ConfigTerm(nil, "user", "role_failure")
	} else {
		msg = strings.ToUpper(msg[:1]) + strings.ToLower(msg[1:])
	}
	if action != "" {
		msg = action + ": " + msg
	}
	g.authenticationFailure(w, r, msg, paths.Dashboard())
	return nil
}

// AuthenticateDownload is UserConcern#authenticate_download!:
// authenticate_user! then, for an upload-only user, a role failure.
func (g Guards) AuthenticateDownload(w http.ResponseWriter, r *http.Request) *Identity {
	id := g.AuthenticateUser(w, r)
	if id == nil || id.Role() != authz.RoleUploadOnly {
		return id
	}
	g.authenticationFailure(w, r, g.Store.ConfigTerm(nil, "user", "role_failure"), "")
	return nil
}

// authenticationFailure is UserConcern#authentication_failure.
func (g Guards) authenticationFailure(w http.ResponseWriter, r *http.Request, msg, path string) {
	if path == "" {
		path = paths.Root()
	}
	g.Auth.Sessions.Put(r.Context(), KeyDeviseFailure, msg)
	g.Auth.Sessions.Put(r.Context(), KeyDeviseRedirect, path)
	g.Failure(w, r, msg)
}

// inactiveMessage is UserConcern#check_inactive's message for an inactive
// account ("" when the account is not inactive).
func (g Guards) inactiveMessage(r *http.Request, id *Identity) string {
	if id.User.Status == nil || *id.User.Status != "inactive" {
		return ""
	}
	cause := "inactive_user"
	if data.OrgStatus(id.Org) == "inactive" {
		cause = "inactive_org"
	}
	if id.Manager() && cause == "inactive_org" {
		cause = "inactive_manager"
	}
	mail := ""
	if cause != "inactive_manager" && id.Org != nil {
		mans, err := g.Auth.Users.OrgManagers(r.Context(), id.Org.ID)
		if err == nil && len(mans) > 0 {
			quoted := make([]string, len(mans))
			for i, m := range mans {
				quoted[i] = `"` + m.Email + `"`
			}
			last := quoted[len(quoted)-1]
			mail = strings.Join(quoted[:len(quoted)-1], ", ") + " or " + last
		}
	}
	if mail == "" {
		help, _ := g.Store.ConfigItem(nil, "contact", "email").(string)
		mail = `"` + help + `"`
	}
	msg := g.Store.ConfigTerm(nil, "user", cause)
	return reTrailingPunct.ReplaceAllString(msg, " at: "+mail+".")
}

var reTrailingPunct = regexp.MustCompile(`[[:punct:]]* *$`)

// RequireNoAuthentication is DeviseController#require_no_authentication
// with the SessionConcern override: a signed-in user is redirected to the
// after-sign-in path with "already authenticated" (it returns false); then
// any pending authentication failure message becomes the flash alert.
func (g Guards) RequireNoAuthentication(w http.ResponseWriter, r *http.Request) bool {
	ok := true
	if navigational(r) {
		if IdentityOf(r) != nil {
			web.FlashOf(r).Set(web.FlashAlert, web.FlashText(g.Store.T("devise.failure.already_authenticated", nil)))
			g.Redirector.Redirect(w, r, g.AfterSignInPath(r), http.StatusFound)
			ok = false
		}
	}
	if msg := g.Auth.Sessions.PopString(r.Context(), KeyDeviseFailure); msg != "" {
		web.FlashOf(r).Set(web.FlashAlert, web.FlashLines(msg))
	}
	return ok
}

// AfterSignInPath is AuthConcern#after_sign_in_path_for: the failure
// redirect, else the "redirect" parameter, else the current path of the
// session (unless it is the sign-out landing page), else the dashboard.
func (g Guards) AfterSignInPath(r *http.Request) string {
	ctx := r.Context()
	path := g.Auth.Sessions.PopString(ctx, KeyDeviseRedirect)
	if path == "" {
		path = r.URL.Query().Get("redirect")
		if path == "" && r.Method != http.MethodGet {
			path = r.PostFormValue("redirect")
		}
	}
	if path == "" {
		path = g.Auth.Sessions.GetString(ctx, session.KeyCurrentPath)
	}
	path = LocalPath(r, path)
	if path == paths.Welcome() {
		path = ""
	}
	if path == "" {
		return paths.Dashboard()
	}
	return path
}

// AfterSignOutPath is AuthConcern#after_sign_out_path_for (the welcome page).
func AfterSignOutPath() string { return paths.Welcome() }

// LocalPath returns path when it refers to this site (a path, or an
// absolute URL with the request's host), else "". Rails raises on open
// redirects (raise_on_open_redirects); the Go service ignores them.
func LocalPath(r *http.Request, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	u, err := url.Parse(path)
	if err != nil {
		return ""
	}
	if u.Scheme == "" && u.Host == "" {
		if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(path, "//") || strings.HasPrefix(path, `/\`) {
			return ""
		}
		return path
	}
	base, err := url.Parse(web.AbsoluteURL(r, "/"))
	if err != nil || !strings.EqualFold(u.Host, base.Host) {
		return ""
	}
	return u.RequestURI()
}
