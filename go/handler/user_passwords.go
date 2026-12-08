package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/mail"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/views/account"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/views/user"
	"github.com/idsproject/emma/internal/web"
)

// errNoMailer is returned when no mail sender is configured.
var errNoMailer = errors.New("no mailer configured")

// UserPasswordsHandler translates User::PasswordsController (Devise
// recoverable).
type UserPasswordsHandler struct {
	*Deps
}

// Routes registers the password routes.
func (h *UserPasswordsHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("new")).Get(paths.NewUserPassword(), h.New)
	r.With(page("edit")).Get("/users/password/edit", h.Edit)
	r.With(page("create")).Post(paths.UserPassword(), h.Create)
	r.With(page("update")).Put(paths.UserPassword(), h.Update)
	r.With(page("update")).Patch(paths.UserPassword(), h.Update)
}

func (h *UserPasswordsHandler) renderNew(w http.ResponseWriter, r *http.Request, status int) {
	title := h.pageText(nil, "user_passwords", "action", "new", "title")
	p := &user.PasswordNewPage{
		Heading: account.Heading{Title: title},
		Texts:   []account.Text{{Class: "description", Text: h.pageText(nil, "user_passwords", "action", "new", "description")}},
		Reset:   h.resetForm(r, false),
	}
	h.renderPage(w, r, status, layout.Options{Title: title}, user.PasswordNew(p))
}

// New is Devise::PasswordsController#new (GET /users/password/new).
func (h *UserPasswordsHandler) New(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	h.renderNew(w, r, http.StatusOK)
}

// Create is Devise::PasswordsController#create (POST /users/password):
// send reset instructions if the account exists, answering the same way in
// either case (config.paranoid).
func (h *UserPasswordsHandler) Create(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	email := data.NormalizeEmail(params(r, "user").Get("email"))
	if h.throttled(w, r, email, func(status int) { h.renderNew(w, r, status) }) {
		return
	}
	h.recordFailure(r, email)
	if email != "" {
		if u, err := h.Models.Users.FindByEmail(r.Context(), email); err == nil {
			if err := h.sendResetInstructions(r, u); err != nil {
				h.logger(r).Error("send reset password instructions", "err", err)
			}
		}
	}
	web.FlashOf(r).Set(web.FlashNotice, web.FlashText(h.Store.T("devise.passwords.send_paranoid_instructions", nil)))
	h.Redirector.Redirect(w, r, paths.NewUserSession(), http.StatusFound)
}

// sendResetInstructions is Recoverable#send_reset_password_instructions.
func (h *UserPasswordsHandler) sendResetInstructions(r *http.Request, u *data.User) error {
	raw, digest, err := h.Auth.Keys.NewResetToken()
	if err != nil {
		return err
	}
	if err := h.Models.Users.SetResetPasswordToken(r.Context(), u.ID, digest); err != nil {
		return err
	}
	link := gateway.BaseURL(r) + paths.EditUserPassword(raw)
	subject := h.Store.T("devise.mailer.reset_password_instructions.subject", nil)
	msg, err := mail.ResetPasswordInstructions(u.Email, subject, link)
	if err != nil {
		return err
	}
	if h.Mailer == nil {
		return errNoMailer
	}
	return h.Mailer.Send(r.Context(), msg)
}

func (h *UserPasswordsHandler) renderEdit(w http.ResponseWriter, r *http.Request, token string, errs []string) {
	title := h.pageText(nil, "user_passwords", "action", "edit", "title")
	p := &user.PasswordEditPage{
		Heading:   account.Heading{Title: title},
		Texts:     []account.Text{{Class: "description", Text: h.pageText(nil, "user_passwords", "action", "edit", "description")}},
		CSRFToken: h.Layout.CSRF.Token(r),
		Token:     token,
		Password:  h.pageText(nil, "user_passwords", "action", "edit", "password"),
		Confirm:   h.pageText(nil, "user_passwords", "action", "edit", "confirm"),
		Submit:    h.pageText(nil, "user_passwords", "action", "edit", "submit"),
		Cancel:    h.pageText(nil, "user_passwords", "action", "edit", "cancel"),
		MinLength: h.Accounts.MinPassword,
		MaxLength: h.Accounts.MaxPassword,
	}
	if p.MinLength > 0 {
		p.MinNote = "(" + h.Store.ConfigTerm(map[string]any{"min": p.MinLength}, "_common", "password", "length") + ")"
	}
	if len(errs) > 0 {
		p.Errors = h.errorMessages(errs)
	}
	h.renderPage(w, r, http.StatusOK, layout.Options{Title: title}, user.PasswordEdit(p))
}

// errorMessages is devise/shared/_error_messages.
func (d *Deps) errorMessages(errs []string) *user.ErrorMessages {
	key := "errors.messages.not_saved.other"
	if len(errs) == 1 {
		key = "errors.messages.not_saved.one"
	}
	return &user.ErrorMessages{
		Title:    d.Store.T(key, map[string]any{"count": len(errs), "resource": "user"}),
		Messages: errs,
	}
}

// Edit is Devise::PasswordsController#edit (GET
// /users/password/edit?reset_password_token=).
func (h *UserPasswordsHandler) Edit(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	token := r.URL.Query().Get("reset_password_token")
	if token == "" {
		web.FlashOf(r).Set(web.FlashAlert, web.FlashText(h.Store.T("devise.passwords.no_token", nil)))
		h.Redirector.Redirect(w, r, paths.NewUserSession(), http.StatusFound)
		return
	}
	h.renderEdit(w, r, token, nil)
}

// Update is Devise::PasswordsController#update (PUT /users/password):
// Recoverable.reset_password_by_token, then sign in.
func (h *UserPasswordsHandler) Update(w http.ResponseWriter, r *http.Request) {
	if !h.Guards.RequireNoAuthentication(w, r) {
		return
	}
	prm := params(r, "user")
	token := prm.Get("reset_password_token")
	password := prm.Get("password")
	if web.CSRFFailed(r) {
		// A reset without a valid authenticity token never signs in.
		h.renderEdit(w, r, token, []string{h.Store.ConfigTerm(nil, "session", "expired")})
		return
	}
	var errs []string
	var u *data.User
	if token != "" {
		u, _ = h.Models.Users.FindByResetPasswordToken(r.Context(), h.Auth.Keys.ResetTokenDigest(token))
	}
	var hash string
	switch {
	case u == nil:
		// ActiveModel default "is invalid".
		errs = append(errs, "Reset password token is invalid")
	case !auth.ResetPeriodValid(u.ResetPasswordSentAt, h.now()):
		errs = append(errs, "Reset password token "+h.Store.T("errors.messages.expired", nil))
	case strings.TrimSpace(password) == "":
		// ActiveModel default "can't be blank".
		errs = append(errs, "Password can't be blank")
	default:
		var err error
		if hash, err = auth.HashPassword(password, h.Auth.Cost); err != nil {
			errs = append(errs, "Password "+err.Error())
		}
	}
	if len(errs) == 0 {
		if err := h.Models.Users.ResetPassword(r.Context(), u.ID, hash); err != nil {
			errs = append(errs, err.Error())
		} else {
			u.EncryptedPassword = hash
		}
	}
	if len(errs) > 0 {
		h.renderEdit(w, r, token, errs)
		return
	}
	if err := h.Auth.SignIn(w, r, u, false); err != nil {
		h.authFailureRedirect(w, r, err.Error(), "")
		return
	}
	web.FlashOf(r).Set(web.FlashNotice, web.FlashText(h.Store.T("devise.passwords.updated", nil)))
	h.Redirector.Redirect(w, r, paths.Dashboard(), http.StatusFound)
}
