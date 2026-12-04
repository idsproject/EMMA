package handler

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/views/account"
	"github.com/idsproject/emma/internal/web"
)

func (h *AccountHandler) formPage(w http.ResponseWriter, r *http.Request, status int, id *auth.Identity, u *data.User, edit bool) {
	orgs, _ := h.Models.Orgs.List(r.Context())
	action := "new"
	target := paths.CreateAccount()
	title := h.Accounts.Config.PageTitle("new", "")
	if edit {
		action = "edit"
		target = paths.UpdateAccount(strconv.FormatInt(u.ID, 10))
		title = h.Accounts.Config.PageTitle("edit", account.Quoted(account.Label(u)))
	}
	redirect := auth.PreviousOperationPath(r)
	if redirect == "" {
		redirect = gateway.BaseURL(r) + paths.Welcome()
	}
	form := h.Accounts.NewForm(id, account.FormInput{
		Row:      h.row(r, u, nil),
		Orgs:     orgs,
		Edit:     edit,
		Own:      edit && u.ID == id.ID(),
		Redirect: redirect,
		Welcome:  r.URL.Query().Get("welcome"),
		URL:      target,
		CSRF:     h.Layout.CSRF.Token(r),
	})
	page := &account.FormPage{
		Heading: h.heading(web.RouteOf(r).Action, title, nil),
		Texts:   h.Accounts.Texts(action),
		Form:    form,
	}
	h.render(w, r, status, id, title, account.FormView(page))
}

// New is AccountController#new.
func (h *AccountHandler) New(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "Missing template account/new")
		return
	}
	u := &data.User{}
	if !id.Administrator() {
		oid, err := id.CurrentOrgID()
		if err != nil {
			if !h.failureStatus(w, r, err) {
				h.formPage(w, r, http.StatusNotFound, id, u, false)
			}
			return
		}
		u.OrgID = oid
	}
	h.formPage(w, r, http.StatusOK, id, u, false)
}

// roleCheck validates :role for create/update (AccountConcern).
func (h *AccountHandler) roleCheck(role string, newAdmin bool, oid *int64) error {
	nonOrg := []string{authz.RoleDeveloper, authz.RoleAdministrator}
	var allowed []string
	var tmpl string
	if newAdmin {
		allowed = nonOrg
		tmpl = "role must be %s if no organization"
	} else {
		for _, r := range h.Roles.Order {
			if r != authz.RoleAnonymous && !slices.Contains(nonOrg, r) {
				allowed = append(allowed, r)
			}
		}
		org := ""
		if oid != nil {
			org = strconv.FormatInt(*oid, 10)
		}
		tmpl = "role must be %s for organization " + org
	}
	if slices.Contains(allowed, role) {
		return nil
	}
	labels := make([]string, 0, len(allowed))
	for _, a := range allowed {
		labels = append(labels, h.Roles.Label(a))
	}
	return invalidAttr("role", strconv.Quote(h.Roles.Label(role)), fmt.Sprintf(tmpl, strings.Join(labels, " or ")))
}

// invalidAttr is ModelConcern#invalid_attr.
func invalidAttr(key, value, reason string) error {
	msg := "cannot set " + key
	if value != "" {
		msg += " = " + value
	}
	if reason != "" {
		msg += " - " + reason
	}
	return errSubmit{msg: msg}
}

func parseOID(v string) *int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

// mailFlags are the MailConcern welcome-email conditions.
type mailFlags struct{ newUser, newMan, newOrgMan, newAdmin bool }

// Create is AccountController#create (with AccountConcern#create_record).
func (h *AccountHandler) Create(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	attr := modelParams(r, "user")
	u, flags, err := h.createRecord(r, id, attr)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	h.welcomeEmails(r, u, flags, true)
	h.postSuccess(w, r, http.StatusCreated, "", u.Email)
}

func (h *AccountHandler) createRecord(r *http.Request, id *auth.Identity, attr map[string]string) (*data.User, mailFlags, error) {
	var f mailFlags
	ctx := r.Context()
	oid := parseOID(attr["org_id"])
	if id.Administrator() {
		switch {
		case oid == nil:
			attr["org_id"] = "0"
			f.newAdmin = true
		case *oid == data.OrgNoneID:
			f.newAdmin = true
		default:
			f.newUser = true
			if org, err := h.Models.Orgs.Get(ctx, *oid); err == nil {
				mans, _ := h.Models.Users.OrgManagers(ctx, org.ID)
				f.newOrgMan = len(mans) == 0
			} else {
				h.logger(r).Error("create_record: invalid org_id", "org_id", *oid)
			}
		}
		role := h.Roles.Cast(attr["role"])
		switch {
		case role == "" && f.newAdmin:
			attr["role"] = authz.RoleAdministrator
		case role == "":
			attr["role"] = authz.RoleStandard
		default:
			if err := h.roleCheck(role, f.newAdmin, oid); err != nil {
				return nil, f, err
			}
		}
	} else {
		cur, err := id.CurrentOrgID()
		if err != nil {
			return nil, f, err
		}
		switch {
		case oid == nil:
			attr["org_id"] = strconv.FormatInt(*cur, 10)
		case cur == nil || *oid != *cur:
			return nil, f, invalidAttr("org_id", strconv.FormatInt(*oid, 10), "not permitted for "+id.Account())
		}
		f.newUser = true
	}
	if acct := attr["email"]; acct != "" {
		if _, err := h.Models.Users.FindByEmail(ctx, data.NormalizeEmail(acct)); err == nil {
			return nil, f, invalidAttr("email", strconv.Quote(acct), "account already exists")
		}
	}
	if !f.newAdmin && !f.newOrgMan && attr["role"] != "" {
		f.newMan = h.Roles.Cast(attr["role"]) == authz.RoleManager
	}
	u := &data.User{}
	if err := h.Models.Users.Assign(u, attr); err != nil {
		return nil, f, err
	}
	created, err := h.Models.Users.Create(ctx, u)
	if err != nil {
		return nil, f, err
	}
	return created, f, nil
}

// welcomeEmails reports the AccountMailer welcome emails that MailConcern
// would generate. Sending them belongs to the Orgs and enrollment slice
// (mailers); this slice only logs them.
func (h *AccountHandler) welcomeEmails(r *http.Request, u *data.User, f mailFlags, create bool) {
	q := ""
	if v := params(r, "")["welcome"]; len(v) > 0 {
		q = v[len(v)-1]
	}
	send := config.IsTrue(q)
	if h.Config.IsProduction() {
		send = !config.IsFalse(q)
	}
	if !send {
		return
	}
	var mails []string
	if f.newOrgMan {
		mails = append(mails, "new_org_email")
	}
	if f.newMan {
		mails = append(mails, "new_man_email")
	}
	if create && f.newUser {
		mails = append(mails, "new_user_email")
	}
	if len(mails) > 0 {
		h.logger(r).Info("welcome email not sent (AccountMailer is translated with slice 3)", "user", u.Email, "mail", mails)
	}
}

// postRedirect is ResponseConcern#post_redirect: the redirect target for
// HTML requests ("" otherwise).
func postRedirect(r *http.Request, fallback string) string {
	if !htmlFormat(r) {
		return ""
	}
	if p := redirectParam(r); p != "" {
		return p
	}
	return fallback
}

// redirectParam is params[:redirect], restricted to this site.
func redirectParam(r *http.Request) string {
	v := params(r, "")["redirect"]
	if len(v) == 0 {
		return ""
	}
	return auth.LocalPath(r, v[len(v)-1])
}

// redirectStatus is post_response's redirect status: 302 for GET/POST, 303
// for PUT/PATCH/DELETE.
func redirectStatus(r *http.Request) int {
	if r.Method == http.MethodGet || r.Method == http.MethodPost {
		return http.StatusFound
	}
	return http.StatusSeeOther
}

// postSuccess is post_response(status, item, redirect:) for success: the
// success flash, then a redirect (or 204 No Content without one).
func (h *AccountHandler) postSuccess(w http.ResponseWriter, r *http.Request, status int, redirect string, names ...string) {
	meth := web.RouteOf(r).Action
	if web.IsXHR(r) {
		if len(names) > 0 {
			w.Header().Set("X-Flash-Message", strings.Join(names, "\n"))
		}
		w.WriteHeader(status)
		return
	}
	if len(names) > 0 {
		h.flashSuccess(r, accountScope, meth, names...)
	}
	if redirect == "" {
		redirect = redirectParam(r)
	}
	if redirect != "" {
		h.Redirector.Redirect(w, r, redirect, redirectStatus(r))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// errorMessage returns the message of a create/update failure.
func errorMessage(err error) string {
	var invalid data.ValidationErrors
	switch {
	case errors.As(err, &invalid):
		return strings.Join(invalid.Messages(), ", ")
	case errors.Is(err, data.ErrDuplicateEmail):
		return data.ErrDuplicateEmail.Error()
	}
	return err.Error()
}

// postError is post_response for a failure.
func (h *AccountHandler) postError(w http.ResponseWriter, r *http.Request, err error, redirect string) {
	meth := web.RouteOf(r).Action
	var denied errAccessDenied
	var submit errSubmit
	msg := errorMessage(err)
	if web.IsXHR(r) {
		w.Header().Set("X-Flash-Message", msg)
		switch {
		case errors.As(err, &denied):
			w.WriteHeader(http.StatusForbidden)
		case errors.As(err, &submit):
			w.WriteHeader(http.StatusConflict)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
		return
	}
	html := htmlFormat(r)
	if errors.As(err, &denied) {
		if !html {
			errorBody(w, r, http.StatusUnauthorized, "error", msg)
			return
		}
		h.flashFailure(r, accountScope, meth, msg)
		if redirect == "" {
			redirect = paths.Welcome()
		}
		h.Redirector.Redirect(w, r, redirect, redirectStatus(r))
		return
	}
	if !html {
		if errors.As(err, &submit) {
			// ExecError escaping the action (connection_error_handler).
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		errorBody(w, r, http.StatusNotFound, "ERROR", msg)
		return
	}
	h.flashFailure(r, accountScope, meth, msg)
	if redirect == "" {
		redirect = redirectParam(r)
	}
	if redirect != "" {
		h.Redirector.Redirect(w, r, redirect, redirectStatus(r))
		return
	}
	h.redirectBack(w, r, paths.Root(), http.StatusFound)
}

func (h *AccountHandler) editRecord(r *http.Request, viewer *auth.Identity, ident string) (*data.User, error) {
	u, err := h.findRecord(r, viewer, ident)
	if err != nil || u == nil {
		return u, err
	}
	if !h.authorizedSelfOrOrgManager(viewer, u) {
		return nil, h.unauthorized(r, u)
	}
	return u, nil
}

// Edit is AccountController#edit (GET /account/edit/(:id)).
func (h *AccountHandler) Edit(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ident := identifier(r, id.ID())
	switch {
	case ident == "":
		h.Redirector.Redirect(w, r, paths.EditSelectAccount(), http.StatusFound)
		return
	case isCurrent(ident, id.ID()):
		h.Redirector.Redirect(w, r, withoutID(r, paths.EditCurrentAccount()), http.StatusFound)
		return
	case !htmlFormat(r):
		h.missingTemplate(w, r, "Missing template account/edit")
		return
	}
	u, err := h.editRecord(r, id, ident)
	var denied errAccessDenied
	switch {
	case errors.As(err, &denied):
		h.errorResponse(w, r, err, "")
	case err != nil:
		h.errorResponse(w, r, err, paths.EditSelectAccount())
	case u == nil:
		h.errorResponse(w, r, h.notFound(ident), paths.EditSelectAccount())
	default:
		h.formPage(w, r, http.StatusOK, id, u, true)
	}
}

// EditCurrent is AccountController#edit_current.
func (h *AccountHandler) EditCurrent(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if ident := identifier(r, 0); ident != "" {
		h.Redirector.Redirect(w, r, paths.EditAccount(ident), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "Missing template account/edit")
		return
	}
	h.formPage(w, r, http.StatusOK, id, id.User, true)
}

// Update is AccountController#update (with AccountConcern#update_record).
func (h *AccountHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	redir := postRedirect(r, paths.EditSelectAccount())
	attr := modelParams(r, "user")
	ident := chi.URLParam(r, "id")
	if v := attr["id"]; v != "" {
		ident = v
	}
	if ids := identifierList(ident, id.ID()); len(ids) > 0 {
		ident = ids[0]
	}
	u, err := h.editRecord(r, id, ident)
	if err == nil && u == nil {
		err = h.notFound(ident)
	}
	var flags mailFlags
	if err == nil {
		flags, err = h.updateAttributes(r, id, u, attr)
	}
	if err == nil {
		if err = h.Models.Users.Assign(u, attr); err == nil {
			u, err = h.Models.Users.Update(r.Context(), u)
		}
	}
	if err != nil {
		h.postError(w, r, err, redir)
		return
	}
	h.welcomeEmails(r, u, flags, false)
	h.postSuccess(w, r, http.StatusOK, redir, u.Email)
}

// updateAttributes is the AccountConcern#update_record block: it validates
// org_id, email and role changes and removes unchanged values from attr.
func (h *AccountHandler) updateAttributes(r *http.Request, id *auth.Identity, rec *data.User, attr map[string]string) (mailFlags, error) {
	var f mailFlags
	ctx := r.Context()
	_, hasOrg := attr["org_id"]
	oid := parseOID(attr["org_id"])
	acct := attr["email"]
	role := h.Roles.Cast(attr["role"])
	recRole := ""
	if rec.Role != nil {
		recRole = *rec.Role
	}
	var skip []string
	if id.Administrator() {
		switch {
		case oid == nil && hasOrg:
			attr["org_id"] = "0"
			f.newAdmin = true
		case oid == nil:
		case rec.OrgID != nil && *oid == *rec.OrgID:
			skip = append(skip, "org_id")
		case *oid == data.OrgNoneID:
			f.newAdmin = true
		default:
			if org, err := h.Models.Orgs.Get(ctx, *oid); err == nil {
				mans, _ := h.Models.Users.OrgManagers(ctx, org.ID)
				f.newOrgMan = len(mans) == 0
			} else {
				h.logger(r).Error("update_record: invalid org_id", "org_id", *oid)
			}
		}
		if acct != "" && data.NormalizeEmail(acct) == rec.Email {
			skip = append(skip, "email")
		}
		switch {
		case role == "":
		case role == recRole:
			skip = append(skip, "role")
		default:
			if err := h.roleCheck(role, f.newAdmin, oid); err != nil {
				return f, err
			}
		}
	} else {
		cur, err := id.CurrentOrgID()
		if err != nil {
			return f, err
		}
		switch {
		case oid == nil:
		case cur != nil && *oid == *cur:
			skip = append(skip, "org_id")
		default:
			return f, invalidAttr("org_id", strconv.FormatInt(*oid, 10), "not permitted for "+id.Account())
		}
		switch {
		case acct == "":
		case data.NormalizeEmail(acct) == rec.Email:
			skip = append(skip, "email")
		case !id.Manager():
			return f, invalidAttr("email", strconv.Quote(acct), "not permitted for "+id.Account())
		}
	}
	if acct != "" && !slices.Contains(skip, "email") {
		if _, err := h.Models.Users.FindByEmail(ctx, data.NormalizeEmail(acct)); err == nil {
			return f, invalidAttr("email", strconv.Quote(acct), "account already exists")
		}
	}
	if !f.newAdmin && !f.newOrgMan && attr["role"] != "" && recRole != authz.RoleManager {
		f.newMan = h.Roles.Cast(attr["role"]) == authz.RoleManager
	}
	for _, k := range skip {
		delete(attr, k)
	}
	return f, nil
}

// expandIDs is Record::Identification#expand_ids for "/account/delete":
// comma lists and ranges ("3-7", "-3", "3-", "*", "$"). It returns false
// for a non-numeric identifier, which imposes no id constraint.
func (h *AccountHandler) expandIDs(r *http.Request, items []string) ([]int64, bool) {
	var maxID int64 = -1
	getMax := func() int64 {
		if maxID < 0 {
			maxID = 0
			if users, err := h.Models.Users.List(r.Context(), data.UserQuery{Sort: []data.SortKey{{Column: "id", Desc: true}}}); err == nil && len(users) > 0 {
				maxID = users[0].ID
			}
		}
		return maxID
	}
	var out []int64
	addRange := func(a, b int64) {
		a = max(a, 1)
		for i := a; i <= b && len(out) < 100000; i++ {
			out = append(out, i)
		}
	}
	for _, it := range items {
		it = strings.TrimSpace(it)
		switch {
		case it == "*":
			addRange(1, getMax())
		case it == "$":
			out = append(out, getMax())
		case reDigits.MatchString(it):
			n, _ := strconv.ParseInt(it, 10, 64)
			out = append(out, n)
		case reRange.MatchString(it):
			m := reRange.FindStringSubmatch(it)
			lo, hi := int64(1), getMax()
			if m[1] != "" {
				lo, _ = strconv.ParseInt(m[1], 10, 64)
			}
			if m[2] != "" && m[2] != "*" && m[2] != "$" {
				hi, _ = strconv.ParseInt(m[2], 10, 64)
			}
			addRange(lo, hi)
		default:
			return nil, false
		}
	}
	return out, true
}

// rubyArray renders identifiers like Ruby Array#to_s ("[3, 5]").
func rubyArray(items []string) string {
	parts := make([]string, 0, len(items))
	for _, it := range items {
		if reDigits.MatchString(it) {
			parts = append(parts, it)
		} else {
			parts = append(parts, strconv.Quote(it))
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Delete is AccountController#delete (GET /account/delete/(:id)).
func (h *AccountHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	raw := chi.URLParam(r, "id")
	for _, k := range []string{"id", "selected"} {
		if raw == "" {
			raw = r.URL.Query().Get(k)
		}
	}
	ident := identifier(r, id.ID())
	switch {
	case ident == "":
		h.Redirector.Redirect(w, r, paths.DeleteSelectAccount(), http.StatusFound)
		return
	case isCurrent(ident, id.ID()):
		h.errorResponse(w, r, errors.New(h.Store.ConfigTerm(nil, "account", "self_delete")), paths.DeleteSelectAccount())
		return
	case !id.Manager():
		h.errorResponse(w, r, h.unauthorized(r, nil), "")
		return
	case !htmlFormat(r):
		h.missingTemplate(w, r, "Missing template account/delete")
		return
	}
	items := identifierList(raw, id.ID())
	query := data.UserQuery{}
	if ids, ok := h.expandIDs(r, items); ok {
		query.IDs = ids
	}
	users, err := h.Models.Users.List(r.Context(), query)
	if err != nil {
		h.errorResponse(w, r, err, paths.DeleteSelectAccount())
		return
	}
	if len(users) == 0 && !strings.Contains(auth.PreviousOperationPath(r), "/destroy") {
		h.errorResponse(w, r, errors.New(h.Store.ConfigTerm(map[string]any{"id": rubyArray(items)}, "account", "no_match")), paths.DeleteSelectAccount())
		return
	}
	name := strings.Join(items, ", ")
	if len(users) == 1 {
		name = account.Quoted(account.Label(&users[0]))
	}
	title := h.Accounts.Config.PageTitle("delete", name)
	cfg := h.Accounts.Config
	page := &account.DeletePage{
		Heading:   h.heading("delete", title, nil),
		Texts:     h.Accounts.Texts("delete"),
		CSRFToken: h.Layout.CSRF.Token(r),
		Submit:    cfg.ActionText("delete", "submit", "label"),
		SubmitTip: cfg.ActionText("delete", "submit", "if_enabled", "tooltip"),
		Cancel:    cfg.ActionText("delete", "cancel", "label"),
		CancelTip: cfg.ActionText("delete", "cancel", "if_enabled", "tooltip"),
		CancelURL: "javascript:history.back();",
	}
	if page.Cancel == "" {
		page.Cancel = "CANCEL"
	}
	orgs := h.orgMap(r)
	ids := make([]string, 0, len(users))
	for i := range users {
		u := &users[i]
		ids = append(ids, strconv.FormatInt(u.ID, 10))
		page.Items = append(page.Items, account.SelectedItem{
			Title:   h.Store.ConfigTerm(map[string]any{"item": u.ID}, "_common", "selected", "title"),
			PanelID: "selected-details-" + randomHex(),
			Row:     i + 1,
			Pairs:   h.Accounts.NewPairs(id, h.row(r, u, orgs)),
		})
	}
	page.Forbidden = len(ids) == 0
	page.Action = paths.DestroyAccount(strings.Join(ids, ","))
	h.render(w, r, http.StatusOK, id, title, account.Delete(page))
}

// Destroy is AccountController#destroy (DELETE /account/destroy/:id).
func (h *AccountHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	redir := postRedirect(r, paths.DeleteSelectAccount())
	raw := chi.URLParam(r, "id")
	ident := ""
	if ids := identifierList(raw, id.ID()); len(ids) > 0 {
		ident = ids[0]
	}
	if isCurrent(ident, id.ID()) {
		h.postError(w, r, errors.New(h.Store.ConfigTerm(nil, "account", "self_delete")), redir)
		return
	}
	if !id.Manager() {
		h.postError(w, r, h.unauthorized(r, nil), "")
		return
	}
	// `User.where(id: "3,5")` casts the parameter to its leading integer.
	var done, fails []string
	if n, ok := data.PositiveID(reLeadingInt.FindString(raw)); ok {
		u, err := h.Models.Users.Get(r.Context(), n)
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
		case err != nil:
			h.postError(w, r, err, redir)
			return
		case !h.authorizedManager(id, u):
			fails = append(fails, "no authorization to remove "+u.Email)
		default:
			if deleted, err := h.Models.Users.Delete(r.Context(), u.ID); err != nil || !deleted {
				fails = append(fails, u.Email)
			} else {
				done = append(done, u.Email)
			}
		}
	}
	if len(fails) > 0 {
		h.postError(w, r, errSubmit{msg: "destroy: " + strings.Join(fails, "; ")}, redir)
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, done...)
}
