package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/alexedwards/scs/v2"

	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/session"
)

// Session keys used by Devise, Warden, OmniAuth and the EMMA concerns.
const (
	// KeyWardenUser holds [[id], authenticatable_salt]
	// (Warden::SessionSerializer for the :user scope).
	KeyWardenUser = "warden.user.user.key"
	// KeyOmniauth holds the OmniAuth::AuthHash of a remote sign-in.
	KeyOmniauth = "omniauth.auth"
	// KeyDeviseRedirect is the after-sign-in path set by an authentication
	// failure (UserConcern#authentication_failure).
	KeyDeviseRedirect = "app.devise.redirect"
	// KeyDeviseFailure is the failure message for the sign-in page.
	KeyDeviseFailure = "app.devise.failure.message"
	// KeyLastOperation is SessionConcern#last_operation.
	KeyLastOperation = "app.last_op"
)

type ctxKey int

const (
	identityKey ctxKey = iota
	prevOpKey
)

// Identity is the signed-in user of a request with the user's organization
// and authorization rules.
type Identity struct {
	User    *data.User
	Org     *data.Org
	Ability *authz.Ability
	roles   *authz.Roles
}

// Role returns the user's role value.
func (i *Identity) Role() string {
	if i == nil || i.User.Role == nil {
		return ""
	}
	return *i.User.Role
}

// HasRole is User#has_role?.
func (i *Identity) HasRole(role string) bool {
	return i != nil && i.roles.HasRole(i.Role(), role)
}

// Developer is IdentityHelper#developer?.
func (i *Identity) Developer() bool { return i.HasRole(authz.RoleDeveloper) }

// Administrator is IdentityHelper#administrator?.
func (i *Identity) Administrator() bool { return i.HasRole(authz.RoleAdministrator) }

// Manager is IdentityHelper#manager? (true for administrators as well).
func (i *Identity) Manager() bool { return i.HasRole(authz.RoleManager) }

// Account is User#account (the email address).
func (i *Identity) Account() string {
	if i == nil {
		return ""
	}
	return i.User.Email
}

// ID returns the user id (0 when signed out).
func (i *Identity) ID() int64 {
	if i == nil {
		return 0
	}
	return i.User.ID
}

// ErrNoOrg is IdentityHelper#current_org_id's failure for a non-administrator
// without an organization.
var ErrNoOrg = errors.New("no org")

// CurrentOrgID is IdentityHelper#current_org_id: nil for no user or an
// administrator; the user's organization id otherwise.
func (i *Identity) CurrentOrgID() (*int64, error) {
	if i == nil || i.Administrator() {
		return nil, nil
	}
	if i.Org == nil {
		return nil, fmt.Errorf("%w for %s", ErrNoOrg, i.Account())
	}
	id := i.Org.ID
	return &id, nil
}

// Can is `can?(action, subject)` for the session's ability.
func (i *Identity) Can(action string, subject authz.Subject) bool {
	if i == nil || i.Ability == nil {
		return false
	}
	return i.Ability.Can(action, subject)
}

// Roles returns the role configuration.
func (i *Identity) Roles() *authz.Roles { return i.roles }

// IdentityOf returns the signed-in user of the request (nil if none).
func IdentityOf(r *http.Request) *Identity {
	id, _ := r.Context().Value(identityKey).(*Identity)
	return id
}

// WithIdentity returns r with id as its signed-in user.
func WithIdentity(r *http.Request, id *Identity) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), identityKey, id))
}

// Authenticator loads and changes the signed-in user of a session.
type Authenticator struct {
	Users    data.UserModel
	Orgs     data.OrgModel
	Sessions *scs.SessionManager
	Roles    *authz.Roles
	Keys     Keys
	Logger   *slog.Logger
	// Secure marks the remember-me cookie Secure.
	Secure bool
	// Cost is the bcrypt cost for new password hashes.
	Cost int
	// BootTime is BOOT_TIME (SessionConcern#session_check).
	BootTime time.Time
	// Now returns the current time (tests may replace it).
	Now func() time.Time
}

func (a *Authenticator) now() time.Time {
	if a.Now != nil {
		return a.Now().UTC()
	}
	return time.Now().UTC()
}

func (a *Authenticator) logger(r *http.Request) *slog.Logger {
	return gateway.Logger(r.Context(), a.Logger)
}

// Anonymous returns the ability of a signed-out session.
func (a *Authenticator) Anonymous() *authz.Ability {
	return authz.New(a.Roles, nil)
}

// AbilityFor returns the ability for a user (nil for anonymous).
func (a *Authenticator) AbilityFor(ctx context.Context, u *data.User) *authz.Ability {
	if u == nil {
		return a.Anonymous()
	}
	return authz.New(a.Roles, a.Principal(ctx, u))
}

// Principal returns the authorization view of a user.
func (a *Authenticator) Principal(ctx context.Context, u *data.User) *authz.Principal {
	p := &authz.Principal{ID: u.ID, OrgID: u.OrgID}
	if u.Role != nil {
		p.Role = *u.Role
	}
	if u.OrgID != nil && *u.OrgID != data.OrgNoneID {
		if _, err := a.Orgs.Get(ctx, *u.OrgID); err == nil {
			p.OrgExists = true
		}
	}
	return p
}

// NewIdentity builds the Identity of a user.
func (a *Authenticator) NewIdentity(ctx context.Context, u *data.User) *Identity {
	id := &Identity{User: u, roles: a.Roles}
	if u.OrgID != nil && *u.OrgID != data.OrgNoneID {
		if org, err := a.Orgs.Get(ctx, *u.OrgID); err == nil {
			id.Org = org
		}
	}
	p := &authz.Principal{ID: u.ID, OrgID: u.OrgID, OrgExists: id.Org != nil}
	if u.Role != nil {
		p.Role = *u.Role
	}
	id.Ability = authz.New(a.Roles, p)
	return id
}

// sessionUserID decodes the Warden session value [[id], salt].
func sessionUserID(v any) (int64, string, bool) {
	list, ok := v.([]any)
	if !ok || len(list) != 2 {
		return 0, "", false
	}
	ids, ok := list[0].([]any)
	if !ok || len(ids) != 1 {
		return 0, "", false
	}
	salt, _ := list[1].(string)
	var id int64
	switch n := ids[0].(type) {
	case json.Number:
		v, err := n.Int64()
		if err != nil {
			return 0, "", false
		}
		id = v
	case float64:
		id = int64(n)
	case int64:
		id = n
	case int:
		id = int64(n)
	default:
		return 0, "", false
	}
	return id, salt, true
}

// Middleware loads the signed-in user (Warden session user, else a valid
// remember-me cookie, which signs the user in again) into the request
// context. It must run inside the session middleware.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var user *data.User
		if raw := a.Sessions.Get(ctx, KeyWardenUser); raw != nil {
			if id, salt, ok := sessionUserID(raw); ok {
				if u, err := a.Users.Get(ctx, id); err == nil && AuthenticatableSalt(u.EncryptedPassword) == salt {
					user = u
				}
			}
			if user == nil {
				a.Sessions.Remove(ctx, KeyWardenUser)
			}
		}
		if user == nil {
			user = a.fromRememberCookie(w, r)
		}
		if user != nil {
			r = WithIdentity(r, a.NewIdentity(ctx, user))
		}
		next.ServeHTTP(w, r)
	})
}

// fromRememberCookie is the Devise rememberable Warden strategy.
func (a *Authenticator) fromRememberCookie(w http.ResponseWriter, r *http.Request) *data.User {
	c, err := r.Cookie(RememberCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	id, token, at, ok := a.Keys.ParseRememberCookie(c.Value)
	if !ok {
		a.clearRememberCookie(w)
		return nil
	}
	u, err := a.Users.Get(r.Context(), id)
	if err != nil || !RememberValid(u.RememberCreatedAt, AuthenticatableSalt(u.EncryptedPassword), token, at, a.now()) {
		a.clearRememberCookie(w)
		return nil
	}
	if err := a.establish(r, u); err != nil {
		a.logger(r).Error("remember-me sign-in", "err", err)
		return nil
	}
	return u
}

// establish stores u as the session user, renewing the session token
// (Warden::Proxy#set_user), and updates the trackable columns.
func (a *Authenticator) establish(r *http.Request, u *data.User) error {
	ctx := r.Context()
	if err := a.Sessions.RenewToken(ctx); err != nil {
		return fmt.Errorf("renew session: %w", err)
	}
	a.Sessions.Put(ctx, KeyWardenUser, []any{[]any{u.ID}, AuthenticatableSalt(u.EncryptedPassword)})
	// Devise clean_up_csrf_token_on_authentication.
	a.Sessions.Remove(ctx, session.KeyCSRFToken)
	if err := a.Users.RecordSignIn(ctx, u, gateway.ClientOf(r).IP); err != nil {
		return err
	}
	return nil
}

// SignIn is Devise::Controllers::SignInOut#sign_in: it makes u the session
// user; with remember set it also issues the remember-me cookie
// (Rememberable#remember_me!).
func (a *Authenticator) SignIn(w http.ResponseWriter, r *http.Request, u *data.User, remember bool) error {
	if err := a.establish(r, u); err != nil {
		return err
	}
	if !remember {
		return nil
	}
	if AuthenticatableSalt(u.EncryptedPassword) == "" {
		return nil
	}
	now := a.now()
	if u.RememberCreatedAt == nil {
		if err := a.Users.SetRememberCreatedAt(r.Context(), u.ID, &now); err != nil {
			return err
		}
		u.RememberCreatedAt = &now
	}
	val, err := a.Keys.RememberCookieValue(u.ID, AuthenticatableSalt(u.EncryptedPassword), now)
	if err != nil {
		return err
	}
	//nolint:gosec // G124: Secure is off only for DEPLOYMENT=local (plain http).
	http.SetCookie(w, &http.Cookie{
		Name:     RememberCookie,
		Value:    val,
		Path:     "/",
		Expires:  now.Add(RememberFor),
		MaxAge:   int(RememberFor / time.Second),
		HttpOnly: true,
		Secure:   a.Secure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (a *Authenticator) clearRememberCookie(w http.ResponseWriter) {
	//nolint:gosec // G124: Secure is off only for DEPLOYMENT=local (plain http).
	http.SetCookie(w, &http.Cookie{
		Name: RememberCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.Secure, SameSite: http.SameSiteLaxMode,
	})
}

// SignOut is `sign_out` for all scopes (Devise.sign_out_all_scopes): the
// remember-me data is forgotten (expire_all_remember_me_on_sign_out) and
// the session is reset. It reports whether a user was signed in.
func (a *Authenticator) SignOut(w http.ResponseWriter, r *http.Request) bool {
	ctx := r.Context()
	id := IdentityOf(r)
	if id != nil && id.User.RememberCreatedAt != nil {
		if err := a.Users.SetRememberCreatedAt(ctx, id.User.ID, nil); err != nil {
			a.logger(r).Error("forget_me!", "err", err)
		}
	}
	if _, err := r.Cookie(RememberCookie); err == nil {
		a.clearRememberCookie(w)
	}
	signedIn := id != nil || a.Sessions.Get(ctx, KeyWardenUser) != nil
	if err := a.Sessions.Destroy(ctx); err != nil {
		a.logger(r).Error("reset session", "err", err)
	}
	return signedIn
}

// LocalSignOut is AuthConcern#local_sign_out: delete the remote auth data
// and sign out.
func (a *Authenticator) LocalSignOut(w http.ResponseWriter, r *http.Request) bool {
	a.Sessions.Remove(r.Context(), KeyOmniauth)
	return a.SignOut(w, r)
}

// LastOperationTime is SessionConcern#last_operation_time.
func (a *Authenticator) LastOperationTime(ctx context.Context) int64 {
	m, ok := a.Sessions.Get(ctx, KeyLastOperation).(map[string]any)
	if !ok {
		return 0
	}
	switch t := m["time"].(type) {
	case json.Number:
		n, _ := t.Int64()
		return n
	case int64:
		return t
	case float64:
		return int64(t)
	case string:
		n, _ := strconv.ParseInt(t, 10, 64)
		return n
	}
	return 0
}

// LastOperationPath is SessionConcern#last_operation_path.
func (a *Authenticator) LastOperationPath(ctx context.Context) string {
	m, ok := a.Sessions.Get(ctx, KeyLastOperation).(map[string]any)
	if !ok {
		return ""
	}
	p, _ := m["path"].(string)
	return p
}

// UpdateLastOperation is SessionConcern#last_operation_update.
func (a *Authenticator) UpdateLastOperation(r *http.Request) {
	m := map[string]any{
		"time": a.now().Unix(),
		"path": gateway.BaseURL(r) + r.URL.Path,
	}
	a.Sessions.Put(r.Context(), KeyLastOperation, m)
}

// SessionCheck is SessionConcern#session_check (a before_action for
// non-Devise controllers): if the server restarted since the last operation
// of this session, sign out.
func (a *Authenticator) SessionCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := a.LastOperationTime(r.Context())
		if t != 0 && a.BootTime.Unix() > t {
			a.logger(r).Info("Signed out after reboot", "user", IdentityOf(r).Account())
			a.LocalSignOut(w, r)
			r = WithIdentity(r, nil)
		}
		next.ServeHTTP(w, r)
	})
}

// SessionUpdate is the SessionConcern around_action :session_update for
// non-Devise, non-XHR requests: remember the last operation. The session
// is written with the response headers, so the new value is stored before
// the action runs; the previous operation's path stays available through
// [PreviousOperationPath].
func (a *Authenticator) SessionUpdate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Requested-With") == "XMLHttpRequest" {
			next.ServeHTTP(w, r)
			return
		}
		prev := a.LastOperationPath(r.Context())
		r = r.WithContext(context.WithValue(r.Context(), prevOpKey, prev))
		a.UpdateLastOperation(r)
		next.ServeHTTP(w, r)
	})
}

// PreviousOperationPath is SessionConcern#last_operation_path as seen during
// an action: the URL of the previous operation of the session.
func PreviousOperationPath(r *http.Request) string {
	p, _ := r.Context().Value(prevOpKey).(string)
	return p
}
