package handler

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/views/account"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/web"
)

// AccountHandler translates AccountController ("/account" pages).
type AccountHandler struct {
	*Deps
}

// accountScope is the flash I18n scope of AccountController.
const accountScope = "account"

var (
	reTrailingS  = regexp.MustCompile(`s\.?$`)
	reDigits     = regexp.MustCompile(`^\d+$`)
	reRange      = regexp.MustCompile(`^(\d*)-(\d+|\*|\$)?$`)
	reLeadingInt = regexp.MustCompile(`^\s*\d+`)
)

// errAccessDenied is CanCan::AccessDenied.
type errAccessDenied struct{ msg string }

func (e errAccessDenied) Error() string { return e.msg }

// errSubmit is Record::SubmitError (from invalid_attr / raise_failure).
type errSubmit struct{ msg string }

func (e errSubmit) Error() string { return e.msg }

func randomHex() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

// Routes registers the AccountController routes (config/routes.rb).
func (h *AccountHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("index")).Get("/users", h.Index)
	r.With(page("index")).Get("/account", h.Index)
	r.With(page("index")).Get("/account/index", h.Index)
	r.With(page("list_all")).Get("/account/list_all", h.ListAll)
	r.With(page("list_org")).Get("/account/list_org", h.ListOrg)
	r.With(page("show_current")).Get("/account/show_current", h.ShowCurrent)
	r.With(page("show_select")).Get("/account/show_select", h.MenuSelect("show"))
	r.With(page("show")).Get("/account/show", h.Show)
	r.With(page("show")).Get("/account/show/{id}", h.Show)
	r.With(page("new")).Get("/account/new", h.New)
	for _, m := range []string{http.MethodPut, http.MethodPatch, http.MethodPost} {
		r.With(page("create")).Method(m, "/account/create", http.HandlerFunc(h.Create))
	}
	r.With(page("edit_current")).Get("/account/edit_current", h.EditCurrent)
	r.With(page("edit_select")).Get("/account/edit_select", h.MenuSelect("edit"))
	r.With(page("edit")).Get("/account/edit", h.Edit)
	r.With(page("edit")).Get("/account/edit/{id}", h.Edit)
	for _, m := range []string{http.MethodPut, http.MethodPatch} {
		r.With(page("update")).Method(m, "/account/update/{id}", http.HandlerFunc(h.Update))
	}
	r.With(page("delete_select")).Get("/account/delete_select", h.MenuSelect("delete"))
	r.With(page("delete")).Get("/account/delete", h.Delete)
	r.With(page("delete")).Get("/account/delete/{id}", h.Delete)
	r.With(page("destroy")).Delete("/account/destroy/{id}", h.Destroy)
}

// prepare runs the AccountController callbacks: authenticate_user! and
// `authorize_resource class: User` for the action. It returns nil when a
// response has been sent.
func (h *AccountHandler) prepare(w http.ResponseWriter, r *http.Request) *auth.Identity {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return nil
	}
	action := web.RouteOf(r).Action
	if !id.Can(action, account.ModelSubject()) {
		h.accessDenied(w, r, authz.UnauthorizedMessage(h.Store, action, authz.User))
		return nil
	}
	return id
}

// unauthorized is ModelConcern#unauthorized for a record.
func (h *AccountHandler) unauthorized(r *http.Request, u *data.User) error {
	action := web.RouteOf(r).Action
	msg := authz.UnauthorizedMessage(h.Store, action, authz.User)
	if u != nil {
		if m := reTrailingS.FindStringIndex(msg); m != nil {
			msg = msg[:m[0]] + " " + u.Email
		}
	}
	return errAccessDenied{msg: msg}
}

// row loads the display values of a user.
func (h *AccountHandler) row(r *http.Request, u *data.User, orgs map[int64]*data.Org) account.Row {
	ctx := r.Context()
	row := account.Row{User: u}
	if u.OrgID != nil {
		if orgs != nil {
			row.Org = orgs[*u.OrgID]
		} else if o, err := h.Models.Orgs.Get(ctx, *u.OrgID); err == nil {
			row.Org = o
		}
	}
	if u.ID != 0 {
		row.UploadCount, _ = h.Models.Users.UploadCount(ctx, u.ID)
		row.ManifestCount, _ = h.Models.Users.ManifestCount(ctx, u.ID)
	}
	return row
}

func (h *AccountHandler) orgMap(r *http.Request) map[int64]*data.Org {
	out := map[int64]*data.Org{}
	list, err := h.Models.Orgs.List(r.Context())
	if err != nil {
		return out
	}
	for i := range list {
		out[list[i].ID] = &list[i]
	}
	return out
}

func (h *AccountHandler) heading(action, title string, count *int) account.Heading {
	return account.Heading{Title: title, Count: count, Unit: "total", Help: h.Layout.HelpPopup("account", action)}
}

func (h *AccountHandler) render(w http.ResponseWriter, r *http.Request, status int, id *auth.Identity, title string, c templ.Component) {
	action := web.RouteOf(r).Action
	h.renderPage(w, r, status, layout.Options{Title: title, PageControls: h.Accounts.PageControls(id, action)}, c)
}

// identifier is ModelConcern#identifier: the first of :selected, :user_id,
// :id with CURRENT replaced by the current user's id.
func identifier(r *http.Request, current int64) string {
	q := r.URL.Query()
	for _, v := range []string{q.Get("selected"), q.Get("user_id"), chi.URLParam(r, "id"), q.Get("id")} {
		if ids := identifierList(v, current); len(ids) > 0 {
			return ids[0]
		}
	}
	return ""
}

// isCurrent is AccountConcern#current_id?.
func isCurrent(id string, current int64) bool {
	return strings.EqualFold(id, currentID) || id == strconv.FormatInt(current, 10)
}

// withoutID is ParamsHelper#without_id: the query parameters minus :id.
func withoutID(r *http.Request, path string) string {
	q := r.URL.Query()
	q.Del("id")
	if f := web.Format(r); f == web.FormatJSON || f == web.FormatXML {
		path += "." + f
		q.Del("format")
	}
	if enc := q.Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}

// nonSearchKeys are Paginator::NON_SEARCH_KEYS plus the keys removed by
// the paginator's initial parameters.
var nonSearchKeys = []string{
	"api_key", "format", "modal", "limit", "prev_id", "prev_value", "page", "start", "offset",
	"selected", "field-group", "cancel", "sort",
}

// initialParameters is Paginator#initial_parameters (User::Paginator is
// disabled, so page/offset/limit are dropped).
func initialParameters(r *http.Request) url.Values {
	q := url.Values{}
	for k, v := range r.URL.Query() {
		if slices.Contains(systemParams, k) && k != "start" {
			continue
		}
		q[k] = v
	}
	return q
}

// Index is AccountController#index (GET /account, /users).
func (h *AccountHandler) Index(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	format, ok := requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
	if !ok {
		return
	}
	prm := initialParameters(r)
	for k := range prm {
		if !slices.Contains(nonSearchKeys, k) {
			h.listItems(w, r, id, format, false)
			return
		}
	}
	action := paths.ListAllAccount()
	if id.Org != nil {
		action = paths.ListOrgAccount()
	}
	if format == web.FormatJSON || format == web.FormatXML {
		action += "." + format
	}
	prm.Del("format")
	if enc := prm.Encode(); enc != "" {
		action += "?" + enc
	}
	h.Redirector.Redirect(w, r, action, http.StatusFound)
}

// ListAll is AccountController#list_all.
func (h *AccountHandler) ListAll(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if format, ok := requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML); ok {
		h.listItems(w, r, id, format, false)
	}
}

// ListOrg is AccountController#list_org.
func (h *AccountHandler) ListOrg(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if format, ok := requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML); ok {
		h.listItems(w, r, id, format, true)
	}
}

// listItems is AccountController#list_items with AccountConcern#get_accounts
// and the index template.
func (h *AccountHandler) listItems(w http.ResponseWriter, r *http.Request, id *auth.Identity, format string, forOrg bool) {
	prm := initialParameters(r)
	query := data.UserQuery{}
	if s := prm.Get("sort"); s != "" {
		keys, err := data.ParseSort(s)
		if err != nil {
			h.fallbackError(w, r, err)
			return
		}
		query.Sort = keys
	}
	query.Like = prm["like"]
	if forOrg {
		if id.Org == nil {
			h.fallbackError(w, r, fmt.Errorf("%w for %s", auth.ErrNoOrg, id.Account()))
			return
		}
		prm.Set("org_id", strconv.FormatInt(id.Org.ID, 10))
	}
	for k, v := range prm {
		if k == "like" || slices.Contains(nonSearchKeys, k) || len(v) == 0 {
			continue
		}
		col := k
		if col == "org" {
			col = "org_id"
		}
		if !slices.Contains(data.UserColumns, col) {
			continue
		}
		val := v[len(v)-1]
		if col == "org_id" && strings.EqualFold(val, currentID) && id.Org != nil {
			val = strconv.FormatInt(id.Org.ID, 10)
		}
		query.Fields = append(query.Fields, data.FieldTerm{Column: col, Value: val})
	}
	slices.SortFunc(query.Fields, func(a, b data.FieldTerm) int { return strings.Compare(a.Column, b.Column) })
	if len(query.Like) == 0 && len(query.Fields) == 0 && !id.Administrator() {
		if id.Org != nil {
			oid := id.Org.ID
			query.OrgID = &oid
		} else {
			uid := id.ID()
			query.ID = &uid
		}
	}
	users, err := h.Models.Users.List(r.Context(), query)
	if err != nil {
		h.fallbackError(w, r, err)
		return
	}
	orgs := h.orgMap(r)
	rows := make([]account.Row, 0, len(users))
	for i := range users {
		rows = append(rows, h.row(r, &users[i], orgs))
	}
	switch format {
	case web.FormatJSON:
		list := make([]any, 0, len(rows))
		for _, row := range rows {
			list = append(list, account.UserJSON(row, gateway.BaseURL(r)))
		}
		_ = web.JSON(w, http.StatusOK, list)
	case web.FormatXML:
		b := web.NewXMLBuilder()
		b.Open("users")
		b.Tag("timestamp", time.Now().Format(time.RFC3339))
		b.Tag("count", len(rows))
		for _, row := range rows {
			account.WriteUserXML(b, row.User)
		}
		b.Close("users")
		_ = web.XML(w, http.StatusOK, b.Bytes())
	default:
		action := web.RouteOf(r).Action
		name := ""
		if forOrg {
			name = data.OrgLabel(id.Org)
		}
		title := h.Accounts.Config.PageTitle(action, name)
		total := len(rows)
		page := &account.IndexPage{
			Heading: h.heading(action, title, &total),
			Texts:   h.Accounts.Texts(action),
			Table:   h.Accounts.NewTable(id, rows, paths.Users()),
			Actions: h.Accounts.ActionLinks(id, action),
		}
		page.Table.Caption = title
		h.render(w, r, http.StatusOK, id, title, account.Index(page))
	}
}

// fallbackError is SessionConcern#fallback_error_handler.
func (h *AccountHandler) fallbackError(w http.ResponseWriter, r *http.Request, err error) {
	h.logger(r).Warn("account request failed", "err", err)
	msg := err.Error()
	switch {
	case web.Format(r) == web.FormatJSON || web.Format(r) == web.FormatXML:
		errorBody(w, r, http.StatusNotFound, "ERROR", msg)
	case r.Method != http.MethodGet:
		web.FlashOf(r).Set(web.FlashAlert, web.FlashText(msg))
		h.redirectBack(w, r, paths.Root(), http.StatusFound)
	default:
		web.FlashOf(r).Now(web.FlashAlert, web.FlashLines(msg))
		h.renderPage(w, r, http.StatusNotFound, layout.Options{Title: msg}, account.TextsView(nil))
	}
}

// failureStatus is ResponseConcern#failure_status for an action other than
// index (404): JSON/XML bodies, or a flash.now message on HTML pages
// (it returns false when the caller must render the page).
func (h *AccountHandler) failureStatus(w http.ResponseWriter, r *http.Request, err error) bool {
	msg := err.Error()
	switch {
	case web.Format(r) == web.FormatJSON || web.Format(r) == web.FormatXML:
		errorBody(w, r, http.StatusNotFound, "error", msg)
		return true
	case web.IsXHR(r):
		w.Header().Set("X-Flash-Message", msg)
		w.WriteHeader(http.StatusNotFound)
		return true
	}
	h.flashNowFailure(r, accountScope, web.RouteOf(r).Action, msg)
	return false
}

// missingTemplate answers a format the action has no template for
// (ActionView::MissingTemplate rescued by failure_status: 404).
func (h *AccountHandler) missingTemplate(w http.ResponseWriter, r *http.Request, msg string) {
	if !h.failureStatus(w, r, msgError(msg)) {
		w.WriteHeader(http.StatusNotFound)
	}
}

// errorResponse is AccountConcern#error_response.
func (h *AccountHandler) errorResponse(w http.ResponseWriter, r *http.Request, err error, redirect string) {
	if isModal(r) || !htmlFormat(r) || web.IsXHR(r) {
		if !h.failureStatus(w, r, err) {
			h.renderPage(w, r, http.StatusNotFound, layout.Options{Title: err.Error()}, account.TextsView(nil))
		}
		return
	}
	h.flashFailure(r, accountScope, web.RouteOf(r).Action, err.Error())
	var denied errAccessDenied
	if errors.As(err, &denied) {
		if redirect == "" {
			redirect = paths.Welcome()
		}
		h.Redirector.Redirect(w, r, redirect, http.StatusFound)
		return
	}
	if redirect == "" {
		switch web.RouteOf(r).Action {
		case "new", "create":
			redirect = paths.NewAccount()
		case "edit", "update":
			redirect = paths.EditAccount("")
		default:
			redirect = paths.AccountIndex()
		}
	}
	h.redirectBack(w, r, redirect, http.StatusFound)
}

// notFound is config_term(:account, :not_found, id:).
func (h *AccountHandler) notFound(id string) error {
	return msgError(h.Store.ConfigTerm(map[string]any{"id": id}, "account", "not_found"))
}

// findRecord is AccountConcern#find_record: the account must be in the
// viewer's organization unless the viewer is an administrator.
func (h *AccountHandler) findRecord(r *http.Request, viewer *auth.Identity, ident string) (*data.User, error) {
	u, err := h.Models.Users.InstanceFor(r.Context(), ident)
	if errors.Is(err, data.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !h.authorizedOrgMember(viewer, u) {
		return nil, h.unauthorized(r, u)
	}
	return u, nil
}

func (h *AccountHandler) authorizedOrgMember(viewer *auth.Identity, u *data.User) bool {
	if viewer.Administrator() {
		return true
	}
	oid, err := viewer.CurrentOrgID()
	return err == nil && oid != nil && u.OrgID != nil && *u.OrgID == *oid
}

func (h *AccountHandler) authorizedManager(viewer *auth.Identity, u *data.User) bool {
	return viewer.Administrator() || (viewer.Manager() && h.authorizedOrgMember(viewer, u))
}

func (h *AccountHandler) authorizedSelfOrOrgManager(viewer *auth.Identity, u *data.User) bool {
	return viewer.Administrator() || u.ID == viewer.ID() || h.authorizedManager(viewer, u)
}

func (h *AccountHandler) renderShow(w http.ResponseWriter, r *http.Request, id *auth.Identity, u *data.User) {
	format, ok := requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
	if !ok {
		return
	}
	row := h.row(r, u, nil)
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, account.UserJSON(row, gateway.BaseURL(r)))
	case web.FormatXML:
		b := web.NewXMLBuilder()
		b.Open("users")
		b.Tag("timestamp", time.Now().Format(time.RFC3339))
		account.WriteUserXML(b, u)
		b.Close("users")
		_ = web.XML(w, http.StatusOK, b.Bytes())
	default:
		title := h.Accounts.Config.PageTitle("show", account.Quoted(account.Label(u)))
		page := &account.ShowPage{
			Heading: h.heading("show", title, nil),
			Texts:   h.Accounts.Texts("show"),
			Details: h.Store.ConfigTerm(nil, "account", "details", "title"),
			Pairs:   h.Accounts.NewPairs(id, row),
			After: templ.Join(h.uploadsSection(r, id, "account", data.UploadQuery{User: &u.ID}, paths.ListAllUpload()+"?user="+strconv.FormatInt(u.ID, 10)),
				h.manifestsSection(r, "account", data.ManifestQuery{User: &u.ID}, paths.ListOwnManifest())),
			Actions: h.Accounts.ActionLinks(id, web.RouteOf(r).Action),
		}
		h.render(w, r, http.StatusOK, id, title, account.Show(page))
	}
}

// Show is AccountController#show (GET /account/show/(:id)).
func (h *AccountHandler) Show(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ident := identifier(r, id.ID())
	switch {
	case ident == "":
		h.Redirector.Redirect(w, r, paths.ShowSelectAccount(), http.StatusFound)
		return
	case isCurrent(ident, id.ID()):
		h.Redirector.Redirect(w, r, withoutID(r, paths.ShowCurrentAccount()), http.StatusFound)
		return
	}
	u, err := h.findRecord(r, id, ident)
	var denied errAccessDenied
	switch {
	case errors.As(err, &denied):
		h.errorResponse(w, r, err, "")
	case err != nil:
		h.errorResponse(w, r, err, paths.ShowSelectAccount())
	case u == nil:
		h.errorResponse(w, r, h.notFound(ident), paths.ShowSelectAccount())
	default:
		h.renderShow(w, r, id, u)
	}
}

// ShowCurrent is AccountController#show_current.
func (h *AccountHandler) ShowCurrent(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if ident := identifier(r, 0); ident != "" {
		h.Redirector.Redirect(w, r, paths.ShowAccount(ident), http.StatusFound)
		return
	}
	h.renderShow(w, r, id, id.User)
}

// MenuSelect is AccountController#show_select / #edit_select /
// #delete_select: a menu of the accounts the viewer may select.
func (h *AccountHandler) MenuSelect(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := h.prepare(w, r)
		if id == nil {
			return
		}
		if _, ok := requireFormat(w, r, web.FormatHTML); !ok {
			return
		}
		query := data.UserQuery{Sort: []data.SortKey{{Column: "email"}, {Column: "created_at", Desc: true}}}
		if !id.Administrator() {
			if id.Org == nil {
				uid := id.ID()
				query.ID = &uid
			} else {
				oid := id.Org.ID
				query.OrgID = &oid
			}
		}
		users, err := h.Models.Users.List(r.Context(), query)
		if err != nil {
			h.fallbackError(w, r, err)
			return
		}
		action := web.RouteOf(r).Action
		title := h.Accounts.Config.PageTitle(action, "")
		page := &account.MenuPage{
			Heading: h.heading(action, title, nil),
			Texts:   h.Accounts.Texts(action),
			Action:  "/account/" + target,
			MenuID:  "id-" + randomHex(),
			Prompt:  h.Store.ConfigTerm(nil, "account", "select"),
			Options: account.MenuOptions(users),
			Actions: h.Accounts.ActionLinks(id, action),
		}
		h.render(w, r, http.StatusOK, id, title, account.Menu(page))
	}
}
