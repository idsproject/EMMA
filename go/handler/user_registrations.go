package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/views/account"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/views/user"
	"github.com/idsproject/emma/internal/web"
)

// UserRegistrationsHandler translates User::RegistrationsController (Devise
// registerable).
type UserRegistrationsHandler struct {
	*Deps
}

// Routes registers the registration routes.
func (h *UserRegistrationsHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("new")).Get(paths.NewUser(), h.New)
	r.With(page("new")).Get(paths.NewUserRegistration(), h.New)
	r.With(page("create")).Post(paths.UserRegistration(), h.Create)
	for _, m := range []string{http.MethodPut, http.MethodPatch, http.MethodPost} {
		r.With(page("create")).Method(m, paths.CreateUser(), http.HandlerFunc(h.Create))
		r.With(page("update")).Method(m, "/users/update/{id}", http.HandlerFunc(h.Update))
	}
	r.With(page("update")).Put(paths.UserRegistration(), h.Update)
	r.With(page("update")).Patch(paths.UserRegistration(), h.Update)
	r.With(page("destroy")).Delete(paths.UserRegistration(), h.Destroy)
	r.With(page("edit")).Get(paths.EditUserRegistration(), h.Edit)
	r.With(page("edit")).Get("/users/edit/{id}", h.Edit)
	r.With(page("edit_select")).Get(paths.EditSelectUser(), h.EditSelect)
	r.With(page("cancel")).Get(paths.CancelUserRegistration(), h.Cancel)
}

// registrationFields are the attributes a user may change on their own
// account through the registration form. Rails permitted every User field
// except id and email (including role and org_id); the Go service does not
// let users change their own role or organization.
var registrationFields = []string{"first_name", "last_name", "preferred_email", "phone", "address", "password", "password_confirmation"}

func (h *UserRegistrationsHandler) renderForm(w http.ResponseWriter, r *http.Request, viewer *auth.Identity, u *data.User, edit bool) {
	action := "new"
	target := paths.CreateUser()
	if edit {
		action = "edit"
		target = paths.UserRegistration()
		if viewer != nil && u.ID != viewer.ID() {
			target = paths.UpdateUser(u.ID)
		}
	}
	title := h.pageText(nil, "user", "action", action, "title")
	form := h.Accounts.NewForm(viewer, account.FormInput{
		Row:  account.Row{User: u},
		Edit: edit,
		URL:  target,
		CSRF: h.Layout.CSRF.Token(r),
	})
	form.Submit = h.pageText(nil, "user", "action", action, "submit", "label")
	form.SubmitTip = h.pageText(nil, "user", "action", action, "submit", "if_disabled", "tooltip")
	form.CancelTip = h.pageText(nil, "user", "action", action, "cancel", "if_enabled", "tooltip")
	if edit {
		form.Method = "put"
	}
	p := &user.RegistrationPage{
		Heading: account.Heading{Title: title, Help: h.Layout.HelpPopup("account", action)},
		Form:    form,
	}
	h.renderPage(w, r, http.StatusOK, layout.Options{Title: title}, user.Registration(p))
}

// New is User::RegistrationsController#new (GET /users/new, /users/sign_up).
func (h *UserRegistrationsHandler) New(w http.ResponseWriter, r *http.Request) {
	if auth.IdentityOf(r) != nil {
		h.authFailureRedirect(w, r, h.Store.ConfigTerm(nil, "account", "self_create"), "")
		return
	}
	h.renderForm(w, r, nil, &data.User{}, false)
}

// Create is User::RegistrationsController#create: it requires no signed-in
// user and also an authenticated user (before_action :authenticate_user!),
// so it always ends with one of those guards.
func (h *UserRegistrationsHandler) Create(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	h.Guards.AuthenticateUser(w, r)
}

// Edit is User::RegistrationsController#edit (GET /users/edit(/:id)).
func (h *UserRegistrationsHandler) Edit(w http.ResponseWriter, r *http.Request) {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return
	}
	item := id.User
	if raw := chi.URLParam(r, "id"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		var u *data.User
		if err == nil {
			u, _ = h.Models.Users.Get(r.Context(), n)
		}
		// Unlike Rails, another account is shown only when the user may
		// edit it.
		if u == nil || (u.ID != id.ID() && !id.Can("edit", account.RecordSubject(u))) {
			web.FlashOf(r).Now(web.FlashAlert, web.FlashLines("invalid selection "+strconv.Quote(raw)))
			h.renderPage(w, r, http.StatusNotFound, layout.Options{Title: "invalid selection"},
				user.Fallback(&user.FallbackPage{Title: "Problem", Error: "invalid selection " + strconv.Quote(raw)}))
			return
		}
		item = u
	}
	h.renderForm(w, r, id, item, true)
}

// EditSelect is the /users/edit_select route, which has no controller
// action in the Rails application (404 after authentication).
func (h *UserRegistrationsHandler) EditSelect(w http.ResponseWriter, r *http.Request) {
	if h.Guards.AuthenticateUser(w, r) == nil {
		return
	}
	http.NotFound(w, r)
}

// Update is User::RegistrationsController#update: Devise
// update_with_password for the signed-in user.
func (h *UserRegistrationsHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return
	}
	prm := modelParams(r, "user")
	current := params(r, "user").Get("current_password")
	fail := h.statusMessage("user_sessions", "update", "failure", id.Account())
	if !auth.ValidPassword(id.User.EncryptedPassword, current) {
		h.authFailureRedirect(w, r, fail, "")
		return
	}
	attr := map[string]string{}
	for _, k := range registrationFields {
		if v, ok := prm[k]; ok {
			attr[k] = v
		}
	}
	u := *id.User
	if err := h.Models.Users.Assign(&u, attr); err != nil {
		h.authFailureRedirect(w, r, fail, "")
		return
	}
	updated, err := h.Models.Users.Update(r.Context(), &u)
	if err != nil {
		h.authFailureRedirect(w, r, fail, "")
		return
	}
	if updated.EncryptedPassword != id.User.EncryptedPassword {
		// Devise bypass_sign_in keeps the session valid after a password change.
		if err := h.Auth.SignIn(w, r, updated, false); err != nil {
			h.logger(r).Error("re-sign-in after password change", "err", err)
		}
	}
	setFlashNotice(r, h.statusMessage("user", "update", "success", updated.Email))
	h.redirectBack(w, r, paths.Dashboard(), http.StatusFound)
}

// Destroy is User::RegistrationsController#destroy (DELETE /users).
func (h *UserRegistrationsHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return
	}
	acct := id.Account()
	if _, err := h.Models.Users.Delete(r.Context(), id.ID()); err != nil {
		h.authFailureRedirect(w, r, err.Error(), "")
		return
	}
	h.Auth.SignOut(w, r)
	setFlashNotice(r, h.statusMessage("user_registrations", "destroy", "success", acct))
	h.Redirector.Redirect(w, r, auth.AfterSignOutPath(), http.StatusFound)
}

// Cancel is Devise::RegistrationsController#cancel: expire the "devise.*"
// session data and start over.
func (h *UserRegistrationsHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	for _, k := range h.Auth.Sessions.Keys(ctx) {
		if strings.HasPrefix(k, "devise.") {
			h.Auth.Sessions.Remove(ctx, k)
		}
	}
	h.Redirector.Redirect(w, r, paths.NewUserRegistration(), http.StatusFound)
}
