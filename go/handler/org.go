package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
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
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/views/org"
	"github.com/idsproject/emma/internal/web"
)

// OrgHandler translates OrgController ("/org" pages) with OrgConcern.
type OrgHandler struct {
	crud
}

// NewOrgHandler returns the OrgController handler.
func NewOrgHandler(d *Deps) *OrgHandler {
	return &OrgHandler{crud{Deps: d, scope: org.Controller, builder: d.Orgs, fallback: paths.OrgIndex()}}
}

// Routes registers the OrgController routes (config/routes.rb).
func (h *OrgHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("index")).Get("/org", h.Index)
	r.With(page("index")).Get("/org/index", h.Index)
	r.With(page("list_all")).Get("/org/list_all", h.ListAll)
	r.With(page("show_current")).Get("/org/show_current", h.ShowCurrent)
	r.With(page("show_select")).Get("/org/show_select", h.MenuSelect("show"))
	r.With(page("show")).Get("/org/show", h.Show)
	r.With(page("show")).Get("/org/show/{id}", h.Show)
	r.With(page("new")).Get("/org/new", h.New)
	for _, m := range []string{http.MethodPut, http.MethodPatch, http.MethodPost} {
		r.With(page("create")).Method(m, "/org/create", http.HandlerFunc(h.Create))
	}
	r.With(page("edit_current")).Get("/org/edit_current", h.EditCurrent)
	r.With(page("edit_select")).Get("/org/edit_select", h.MenuSelect("edit"))
	r.With(page("edit")).Get("/org/edit", h.Edit)
	r.With(page("edit")).Get("/org/edit/{id}", h.Edit)
	for _, m := range []string{http.MethodPut, http.MethodPatch} {
		r.With(page("update")).Method(m, "/org/update/{id}", http.HandlerFunc(h.Update))
	}
	r.With(page("delete_select")).Get("/org/delete_select", h.MenuSelect("delete"))
	r.With(page("delete")).Get("/org/delete", h.Delete)
	r.With(page("delete")).Get("/org/delete/{id}", h.Delete)
	r.With(page("destroy")).Delete("/org/destroy/{id}", h.Destroy)
	r.With(page("edit")).Get("/org/{id}", h.Edit)
}

// prepare runs the OrgController callbacks: authenticate_user! and
// `authorize_resource` (Org) for the action. It returns nil when a
// response has been sent.
func (h *OrgHandler) prepare(w http.ResponseWriter, r *http.Request) *auth.Identity {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return nil
	}
	action := web.RouteOf(r).Action
	if !id.Can(action, authz.ModelSubject(authz.Org)) {
		h.accessDenied(w, r, authz.UnauthorizedMessage(h.Store, action, authz.Org))
		return nil
	}
	return id
}

// currentOrgID is OrgConcern#current_id (0 for none).
func currentOrgID(id *auth.Identity) int64 {
	if id == nil || id.Org == nil {
		return 0
	}
	return id.Org.ID
}

// orgIdentifier is ModelConcern#identifier with OrgConcern#current_get_params
// / #current_post_params: the first of :selected, :org_id, :id (CURRENT
// meaning the current organization), defaulting to the current
// organization.
func (h *OrgHandler) orgIdentifier(r *http.Request, id *auth.Identity) string {
	cur := currentOrgID(id)
	p := params(r, "org")
	vals := []string{first(p["selected"]), first(p["org_id"]), chi.URLParam(r, "id"), first(p["id"])}
	for _, v := range vals {
		if ids := identifierList(v, cur); len(ids) > 0 {
			return ids[0]
		}
	}
	if cur != 0 {
		return strconv.FormatInt(cur, 10)
	}
	return ""
}

// rawIdentifier is the identifier as given (no default).
func rawIdentifier(r *http.Request, model string) string {
	p := params(r, model)
	for _, v := range []string{first(p["selected"]), first(p[model+"_id"]), chi.URLParam(r, "id"), first(p["id"])} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

// isCurrentOrg is OrgConcern#current_id?.
func isCurrentOrg(ident string, id *auth.Identity) bool {
	cur := currentOrgID(id)
	return strings.EqualFold(ident, currentID) || (cur != 0 && ident == strconv.FormatInt(cur, 10))
}

// unauthorized is ModelConcern#unauthorized for an org (the record's
// label replaces the trailing plural of the message).
func (h *OrgHandler) unauthorized(r *http.Request, o *data.Org) error {
	action := web.RouteOf(r).Action
	msg := authz.UnauthorizedMessage(h.Store, action, authz.Org)
	if o != nil {
		if m := reTrailingS.FindStringIndex(msg); m != nil {
			msg = msg[:m[0]] + " " + data.OrgLabel(o)
		}
	}
	return errAccessDenied{msg: msg}
}

// notFound is config_term(:org, :not_found, id:).
func (h *OrgHandler) notFound(ident string) error {
	return msgError(h.Store.ConfigTerm(map[string]any{"id": ident}, "org", "not_found"))
}

// authorizedOrgManager is ModelConcern#authorized_org_manager for an org.
func authorizedOrgManager(id *auth.Identity, o *data.Org) bool {
	return id.Administrator() || (id.Manager() && id.Org != nil && id.Org.ID == o.ID)
}

// findRecord is OrgConcern#find_record (also #edit_record): administrators
// and managers only; managers only for their own organization.
func (h *OrgHandler) findRecord(r *http.Request, id *auth.Identity, ident string) (*data.Org, error) {
	if !id.Administrator() && !id.Manager() {
		return nil, h.unauthorized(r, nil)
	}
	o, err := h.Models.Orgs.InstanceFor(r.Context(), ident)
	if errors.Is(err, data.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !authorizedOrgManager(id, o) {
		return nil, h.unauthorized(r, o)
	}
	return o, nil
}

// record loads the display values of an organization.
func (h *OrgHandler) record(ctx context.Context, o *data.Org) org.Record {
	rec := org.Record{Org: o, Store: h.Store}
	if o.ID != 0 {
		rec.Contacts, _ = h.Models.Orgs.Contacts(ctx, o)
		rec.UploadCount, _ = h.Models.Orgs.UploadCount(ctx, o.ID)
		rec.ManifestCount, _ = h.Models.Orgs.ManifestCount(ctx, o.ID)
	}
	return rec
}

// orgsFormat answers 406 unless the request format is HTML, JSON or XML.
func orgsFormat(w http.ResponseWriter, r *http.Request) (string, bool) {
	return requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
}

// Index is OrgController#index (GET /org): a search when there are search
// parameters, otherwise a redirect to list_all or to the current org.
func (h *OrgHandler) Index(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	format, ok := orgsFormat(w, r)
	if !ok {
		return
	}
	ident := h.orgIdentifier(r, id)
	prm := initialParameters(r)
	if ident == "" {
		for k := range prm {
			if !slices.Contains(nonSearchKeys, k) {
				h.listItems(w, r, id, format)
				return
			}
		}
	}
	target := paths.ListAllOrg()
	if ident != "" {
		target = paths.ShowOrg(ident)
		prm.Del("id")
	}
	if format == web.FormatJSON || format == web.FormatXML {
		target += "." + format
	}
	prm.Del("format")
	if enc := prm.Encode(); enc != "" {
		target += "?" + enc
	}
	h.Redirector.Redirect(w, r, target, http.StatusFound)
}

// ListAll is OrgController#list_all.
func (h *OrgHandler) ListAll(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if format, ok := orgsFormat(w, r); ok {
		h.listItems(w, r, id, format)
	}
}

// listItems is OrgController#list_items with the index templates.
func (h *OrgHandler) listItems(w http.ResponseWriter, r *http.Request, id *auth.Identity, format string) {
	ctx := r.Context()
	orgs, err := h.Models.Orgs.ListByName(ctx)
	if err != nil {
		h.errorResponse(w, r, err, paths.Root())
		return
	}
	recs := make([]org.Record, 0, len(orgs))
	for i := range orgs {
		recs = append(recs, h.record(ctx, &orgs[i]))
	}
	switch format {
	case web.FormatJSON:
		list := make([]any, 0, len(recs))
		for _, rec := range recs {
			list = append(list, org.JSON(rec, gateway.BaseURL(r)))
		}
		_ = web.JSON(w, http.StatusOK, list)
	case web.FormatXML:
		b := web.NewXMLBuilder()
		b.Open("orgs")
		b.Tag("timestamp", time.Now().Format(time.RFC3339))
		b.Tag("count", len(recs))
		for _, rec := range recs {
			org.XML(b, rec.Org)
		}
		b.Close("orgs")
		_ = web.XML(w, http.StatusOK, b.Bytes())
	default:
		action := web.RouteOf(r).Action
		title := h.builder.Config.PageTitle(action, "")
		total := len(recs)
		mrecs := make([]model.Record, 0, len(recs))
		for _, rec := range recs {
			mrecs = append(mrecs, rec)
		}
		heading := h.heading(action, title, &total)
		if searchQuery(r) {
			heading.Unit = "matches"
		}
		page := &model.IndexPage{
			Heading: heading,
			Texts:   h.builder.Texts(action, nil, "description", "directions"),
			Table:   h.builder.NewTable(id, mrecs, paths.OrgIndex(), title),
			Notes:   h.builder.Texts(action, nil, "notes"),
			Actions: h.builder.ActionLinks(id, action),
		}
		h.render(w, r, http.StatusOK, id, title, model.Index(page))
	}
}

// searchQuery reports search terms in the request (parameters other than
// SearchTermsHelper::NON_SEARCH_PARAMS), which make the heading count
// "matches" instead of "total".
func searchQuery(r *http.Request) bool {
	for k := range initialParameters(r) {
		if !slices.Contains(nonSearchKeys, k) {
			return true
		}
	}
	return false
}

// renderShow renders app/views/org/show (HTML, JSON or XML).
func (h *OrgHandler) renderShow(w http.ResponseWriter, r *http.Request, id *auth.Identity, o *data.Org) {
	format, ok := orgsFormat(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec := h.record(ctx, o)
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, org.JSON(rec, gateway.BaseURL(r)))
	case web.FormatXML:
		b := web.NewXMLBuilder()
		b.Open("orgs")
		b.Tag("timestamp", time.Now().Format(time.RFC3339))
		org.XML(b, o)
		b.Close("orgs")
		_ = web.XML(w, http.StatusOK, b.Bytes())
	default:
		action := web.RouteOf(r).Action
		title := h.builder.Config.PageTitle("show", model.Quoted(o.LongName))
		users := h.orgUsers(r, id, o)
		page := &model.ShowPage{
			Model:   org.Controller,
			Heading: h.heading(action, title, nil),
			Texts:   h.builder.Texts("show", nil, "description", "directions"),
			Pairs:   h.builder.NewPairs(id, rec, "show", 0),
			After: templ.Join(org.UsersSection(users),
				h.uploadsSection(r, id, "org", data.UploadQuery{OrgID: &o.ID}, paths.ListOrgUpload()),
				h.manifestsSection(r, "org", data.ManifestQuery{OrgID: &o.ID}, paths.ListOrgManifest())),
			Notes:   h.builder.Texts("show", nil, "notes"),
			Actions: h.builder.ActionLinks(id, action),
		}
		h.render(w, r, http.StatusOK, id, title, model.Show(page))
	}
}

// orgUsers is app/views/org/_users: the organization's users as an account
// table.
func (h *OrgHandler) orgUsers(r *http.Request, id *auth.Identity, o *data.Org) account.Table {
	ctx := r.Context()
	oid := o.ID
	users, _ := h.Models.Users.List(ctx, data.UserQuery{OrgID: &oid, Sort: []data.SortKey{{Column: "id"}}})
	rows := make([]account.Row, 0, len(users))
	for i := range users {
		row := account.Row{User: &users[i], Org: o}
		row.UploadCount, _ = h.Models.Users.UploadCount(ctx, users[i].ID)
		row.ManifestCount, _ = h.Models.Users.ManifestCount(ctx, users[i].ID)
		rows = append(rows, row)
	}
	t := h.Accounts.NewTable(id, rows, paths.Users())
	t.Caption = h.Store.ConfigPageString(nil, "account", "label")
	return t
}

// Show is OrgController#show (GET /org/show/(:id)).
func (h *OrgHandler) Show(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ident := h.orgIdentifier(r, id)
	switch {
	case ident == "":
		h.Redirector.Redirect(w, r, paths.ShowSelectOrg(), http.StatusFound)
		return
	case isCurrentOrg(ident, id):
		h.Redirector.Redirect(w, r, withoutFormatID(r, paths.ShowCurrentOrg()), http.StatusFound)
		return
	}
	o, err := h.findRecord(r, id, ident)
	var denied errAccessDenied
	switch {
	case errors.As(err, &denied):
		h.errorResponse(w, r, err, "")
	case err != nil:
		h.errorResponse(w, r, err, paths.ShowSelectOrg())
	case o == nil:
		h.errorResponse(w, r, h.notFound(ident), paths.ShowSelectOrg())
	default:
		h.renderShow(w, r, id, o)
	}
}

// ShowCurrent is OrgController#show_current.
func (h *OrgHandler) ShowCurrent(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if id.Org == nil {
		err := msgError(h.notFound(currentID).Error())
		if htmlFormat(r) {
			h.errorResponse(w, r, err, paths.OrgIndex())
		} else {
			h.failurePage(w, r, err, http.StatusBadRequest)
		}
		return
	}
	h.renderShow(w, r, id, id.Org)
}

// MenuSelect is OrgController#show_select / #edit_select / #delete_select:
// a menu of the organizations the viewer may select (sorted by name;
// non-administrators see only their own organization).
func (h *OrgHandler) MenuSelect(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := h.prepare(w, r)
		if id == nil {
			return
		}
		if !htmlFormat(r) {
			h.missingTemplate(w, r, "org/"+target+"_select")
			return
		}
		orgs, err := h.Models.Orgs.ListByName(r.Context())
		if err != nil {
			h.fallbackError(w, r, err)
			return
		}
		var opts []model.Option
		for i := range orgs {
			o := &orgs[i]
			if !id.Administrator() && (id.Org == nil || id.Org.ID != o.ID) {
				continue
			}
			opts = append(opts, model.Option{Value: strconv.FormatInt(o.ID, 10), Label: data.OrgLabel(o)})
		}
		action := web.RouteOf(r).Action
		title := h.builder.Config.PageTitle(action, "")
		page := &model.MenuPage{
			Heading: h.heading(action, title, nil),
			Texts:   h.builder.Texts(action, nil),
			Action:  "/org/" + target,
			MenuID:  "id-" + randomHex(),
			Prompt:  h.Store.ConfigTerm(nil, "org", "select"),
			Options: opts,
			Actions: h.builder.ActionLinks(id, action),
		}
		h.render(w, r, http.StatusOK, id, title, model.Menu(page))
	}
}

// orgParams returns the org attributes of the request (current_params
// without system keys and blank values; "org[field]" flattened).
func orgParams(r *http.Request) data.OrgAttr {
	attr := data.OrgAttr{}
	for k, v := range modelParams(r, "org") {
		attr[k] = v
	}
	return attr
}

// mailHidden is OrgDecorator#form_hidden: the "welcome" URL parameter is
// passed on as a hidden form field.
func mailHidden(r *http.Request, name string) []model.Hidden {
	if v := r.URL.Query()[name]; len(v) > 0 {
		return []model.Hidden{{Name: name, Value: v[len(v)-1]}}
	}
	return nil
}

// formRedirect is BaseDecorator::Form#form_hidden's redirect value: the
// last operation path (or referrer), else the welcome page.
func formRedirect(r *http.Request) string {
	redir := auth.PreviousOperationPath(r)
	if redir == "" {
		redir = auth.LocalPath(r, r.Referer())
	}
	if redir == "" || strings.Contains(redir, "/sign_in") {
		return gateway.BaseURL(r) + paths.Welcome()
	}
	if strings.HasPrefix(redir, "/") {
		return gateway.BaseURL(r) + redir
	}
	return redir
}

// contactOptions are the contact menu entries: every account for an
// administrator; the organization's own accounts otherwise (the Rails menu
// listed every account to managers as well).
func (h *OrgHandler) contactOptions(ctx context.Context, id *auth.Identity, o *data.Org) []model.Option {
	query := data.UserQuery{Sort: []data.SortKey{{Column: "id"}}}
	if !id.Administrator() {
		oid := o.ID
		query.OrgID = &oid
	}
	users, err := h.Models.Users.List(ctx, query)
	if err != nil {
		return nil
	}
	opts := make([]model.Option, 0, len(users))
	for _, u := range users {
		opts = append(opts, model.Option{Value: strconv.FormatInt(u.ID, 10), Label: u.Email})
	}
	return opts
}

// formPage renders app/views/org/{new,edit}.
func (h *OrgHandler) formPage(w http.ResponseWriter, r *http.Request, status int, id *auth.Identity, o *data.Org, edit bool) {
	ctx := r.Context()
	action := "new"
	target := paths.CreateOrg()
	title := h.builder.Config.PageTitle("new", "")
	if edit {
		action = "edit"
		target = paths.UpdateOrg(strconv.FormatInt(o.ID, 10))
		title = h.builder.Config.PageTitle("edit", model.Quoted(o.LongName))
	}
	rec := h.record(ctx, o)
	form := h.builder.NewForm(id, model.FormInput{
		Record: rec,
		Edit:   edit,
		URL:    target,
		CSRF:   h.Layout.CSRF.Token(r),
		Hidden: append([]model.Hidden{{Name: "redirect", Value: formRedirect(r)}}, mailHidden(r, "welcome")...),
		Options: func(f model.Field) []model.Option {
			switch f.Name {
			case "contact":
				return h.contactOptions(ctx, id, o)
			case "status":
				var out []model.Option
				for _, v := range model.EnumValues(h.Store, "MemberStatus") {
					out = append(out, model.Option{Value: v, Label: model.EnumLabel(h.Store, "MemberStatus", v)})
				}
				return out
			}
			return nil
		},
	}, nil)
	page := &model.FormPage{
		Heading: h.heading(web.RouteOf(r).Action, title, nil),
		Texts:   h.builder.Texts(action, nil, "description", "directions"),
		Form:    form,
	}
	if !edit {
		page.After = h.builder.Texts(action, nil, "notes")
	}
	h.render(w, r, status, id, title, model.FormView(page))
}

// New is OrgController#new (administrators only).
func (h *OrgHandler) New(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "org/new")
		return
	}
	if !id.Administrator() {
		h.errorResponse(w, r, h.unauthorized(r, nil), "")
		return
	}
	o := &data.Org{}
	h.Models.Orgs.Assign(r.Context(), o, orgParams(r), true, h.resolveContact)
	h.formPage(w, r, http.StatusOK, id, o, false)
}

// resolveContact is User.instance_for for a contact value.
func (h *OrgHandler) resolveContact(ctx context.Context, v string) (int64, bool) {
	u, err := h.Models.Users.InstanceFor(ctx, v)
	if err != nil {
		return 0, false
	}
	return u.ID, true
}

// Edit is OrgController#edit (GET /org/edit/(:id), GET /org/:id).
func (h *OrgHandler) Edit(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ident := h.orgIdentifier(r, id)
	switch {
	case ident == "":
		h.Redirector.Redirect(w, r, paths.EditSelectOrg(), http.StatusFound)
		return
	case isCurrentOrg(ident, id):
		h.Redirector.Redirect(w, r, withoutFormatID(r, paths.EditCurrentOrg()), http.StatusFound)
		return
	case !htmlFormat(r):
		h.missingTemplate(w, r, "org/edit")
		return
	}
	o, err := h.findRecord(r, id, ident)
	var denied errAccessDenied
	switch {
	case errors.As(err, &denied):
		h.errorResponse(w, r, err, "")
	case err != nil:
		h.errorResponse(w, r, err, paths.EditSelectOrg())
	case o == nil:
		h.errorResponse(w, r, h.notFound(ident), paths.EditSelectOrg())
	default:
		h.formPage(w, r, http.StatusOK, id, o, true)
	}
}

// EditCurrent is OrgController#edit_current.
func (h *OrgHandler) EditCurrent(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if id.Org == nil {
		h.Redirector.Redirect(w, r, paths.EditSelectOrg(), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "org/edit")
		return
	}
	h.formPage(w, r, http.StatusOK, id, id.Org, true)
}

// checkUnique is OrgConcern#check_unique: no other organization may have
// the same long_name or short_name.
func (h *OrgHandler) checkUnique(ctx context.Context, attr data.OrgAttr, current *data.Org) error {
	for _, k := range []string{"long_name", "short_name"} {
		v, ok := attr[k]
		if !ok {
			continue
		}
		if current != nil {
			cur := data.OrgLabel(current)
			if k == "short_name" {
				cur = data.OrgAbbrev(current)
			}
			if strings.EqualFold(v, cur) {
				continue
			}
		}
		taken, err := h.Models.Orgs.NameTaken(ctx, k, v)
		if err != nil {
			return err
		}
		if taken {
			return errSubmit{msg: fmt.Sprintf("There is already an organization with %s %s", k, strconv.Quote(v))}
		}
	}
	return nil
}

// submitError maps data.SubmitError to Record::SubmitError.
func submitError(err error) error {
	var s data.SubmitError
	if errors.As(err, &s) {
		return errSubmit{msg: s.Msg}
	}
	return err
}

// Create is OrgController#create (with OrgConcern#create_record).
func (h *OrgHandler) Create(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	redir := h.postRedirect(r, "")
	if !id.Administrator() {
		h.postError(w, r, h.unauthorized(r, nil), redir)
		return
	}
	ctx := r.Context()
	attr := orgParams(r)
	delete(attr, "id")
	if err := data.NormalizeNames(attr); err != nil {
		h.postError(w, r, submitError(err), redir)
		return
	}
	if err := h.checkUnique(ctx, attr, nil); err != nil {
		h.postError(w, r, err, redir)
		return
	}
	newOrgMan := attr["contact"] != ""
	o := &data.Org{}
	h.Models.Orgs.Assign(ctx, o, attr, true, h.resolveContact)
	created, err := h.Models.Orgs.Create(ctx, o)
	if err != nil {
		h.postError(w, r, err, redir)
		return
	}
	if newOrgMan && h.sendWelcomeEmail(r) {
		h.newOrgEmails(r, id, created)
	}
	if web.IsXHR(r) {
		_ = web.JSON(w, http.StatusOK, org.JSON(h.record(ctx, created), gateway.BaseURL(r)))
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, data.OrgLabel(created))
}

// newOrgEmails is `generate_new_org_emails(@item)` for an Org (its contacts).
func (h *OrgHandler) newOrgEmails(r *http.Request, id *auth.Identity, o *data.Org) {
	users, err := h.Models.Orgs.Contacts(r.Context(), o)
	if err != nil || len(users) == 0 {
		h.logger(r).Error("generate_new_org_emails: invalid org", "org", o.ID, "err", err)
		return
	}
	h.generateNewOrgEmails(r, id, users)
}

// Update is OrgController#update (with OrgConcern#update_record).
func (h *OrgHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	redir := h.postRedirect(r, paths.EditSelectOrg())
	if !id.Administrator() && !id.Manager() {
		h.postError(w, r, h.unauthorized(r, nil), redir)
		return
	}
	ctx := r.Context()
	attr := orgParams(r)
	ident := chi.URLParam(r, "id")
	if v := attr["id"]; v != "" {
		ident = v
	}
	if ids := identifierList(ident, currentOrgID(id)); len(ids) > 0 {
		ident = ids[0]
	}
	delete(attr, "id")
	o, err := h.findRecord(r, id, ident)
	if err == nil && o == nil {
		err = h.notFound(ident)
	}
	if err != nil {
		h.postError(w, r, err, redir)
		return
	}
	norm := false
	if v, ok := attr["long_name"]; ok && !strings.EqualFold(v, data.OrgLabel(o)) {
		norm = true
	}
	if v, ok := attr["short_name"]; ok && !strings.EqualFold(v, data.OrgAbbrev(o)) {
		norm = true
	}
	if norm {
		if _, ok := attr["long_name"]; !ok {
			attr["long_name"] = data.OrgLabel(o)
		}
		if err := data.NormalizeNames(attr); err != nil {
			h.postError(w, r, submitError(err), redir)
			return
		}
	}
	if err := h.checkUnique(ctx, attr, o); err != nil {
		h.postError(w, r, err, redir)
		return
	}
	newOrgMan := attr["contact"] != "" && len(data.OrgContactIDs(o)) == 0
	h.Models.Orgs.Assign(ctx, o, attr, id.Administrator(), h.resolveContact)
	updated, err := h.Models.Orgs.Update(ctx, o)
	if err != nil {
		h.postError(w, r, err, redir)
		return
	}
	if newOrgMan && h.sendWelcomeEmail(r) {
		h.newOrgEmails(r, id, updated)
	}
	if web.IsXHR(r) {
		_ = web.JSON(w, http.StatusOK, org.JSON(h.record(ctx, updated), gateway.BaseURL(r)))
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, data.OrgLabel(updated))
}

// Delete is OrgController#delete (GET /org/delete/(:id)).
func (h *OrgHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	raw := rawIdentifier(r, "org")
	ident := h.orgIdentifier(r, id)
	switch {
	case ident == "":
		h.Redirector.Redirect(w, r, paths.DeleteSelectOrg(), http.StatusFound)
		return
	case isCurrentOrg(ident, id):
		h.errorResponse(w, r, msgError(h.Store.ConfigTerm(nil, "org", "self_delete")), paths.DeleteSelectOrg())
		return
	case !id.Administrator():
		h.errorResponse(w, r, h.unauthorized(r, nil), "")
		return
	case !htmlFormat(r):
		h.missingTemplate(w, r, "org/delete")
		return
	}
	ctx := r.Context()
	items := identifierList(raw, currentOrgID(id))
	var orgs []data.Org
	var err error
	if ids, ok := expandIDs(ctx, items, h.Models.Orgs.MaxID); ok {
		orgs, err = h.Models.Orgs.ListByIDs(ctx, ids)
	} else {
		var o *data.Org
		if o, err = h.Models.Orgs.InstanceFor(ctx, raw); err == nil {
			orgs = []data.Org{*o}
		} else if errors.Is(err, data.ErrRecordNotFound) {
			err = nil
		}
	}
	if err != nil {
		h.errorResponse(w, r, err, paths.DeleteSelectOrg())
		return
	}
	if len(orgs) == 0 && !strings.Contains(auth.PreviousOperationPath(r), "/destroy") {
		h.errorResponse(w, r, msgError(h.Store.ConfigTerm(map[string]any{"id": rubyArray(items)}, "org", "no_match")), paths.DeleteSelectOrg())
		return
	}
	name := strings.Join(items, ", ")
	if len(orgs) == 1 {
		name = model.Quoted(orgs[0].LongName)
	}
	var selected []model.SelectedItem
	ids := make([]string, 0, len(orgs))
	for i := range orgs {
		o := &orgs[i]
		ids = append(ids, strconv.FormatInt(o.ID, 10))
		selected = append(selected, model.SelectedItem{
			Title:   h.Store.ConfigTerm(map[string]any{"item": o.ID}, "org", "selected", "title"),
			PanelID: "selected-details-" + randomHex(),
			Row:     i,
			ListID:  "org-" + strconv.FormatInt(o.ID, 10),
			Pairs:   h.builder.NewPairs(id, h.record(ctx, o), "delete", i+1),
		})
	}
	h.deletePage(w, r, id, name, selected, paths.DestroyOrg(strings.Join(ids, ",")))
}

// deletePage renders app/views/<ctrl>/delete.
func (c *crud) deletePage(w http.ResponseWriter, r *http.Request, id *auth.Identity, name string, items []model.SelectedItem, action string) {
	cfg := c.builder.Config
	title := cfg.PageTitle("delete", name)
	page := &model.DeletePage{
		Model:     cfg.Controller,
		Heading:   c.heading("delete", title, nil),
		Texts:     c.builder.Texts("delete", nil, "description"),
		Items:     items,
		Notes:     c.builder.Texts("delete", nil, "directions"),
		CSRFToken: c.Layout.CSRF.Token(r),
		Submit:    cfg.ActionText("delete", "submit", "label"),
		SubmitTip: cfg.ActionText("delete", "submit", "if_enabled", "tooltip"),
		Cancel:    cfg.ActionText("delete", "cancel", "label"),
		CancelTip: cfg.ActionText("delete", "cancel", "if_enabled", "tooltip"),
		CancelURL: "javascript:history.back();",
		Action:    action,
	}
	if page.Cancel == "" {
		page.Cancel = "CANCEL"
	}
	page.Forbidden = len(page.Items) == 0
	c.render(w, r, http.StatusOK, id, title, model.Delete(page))
}

// Destroy is OrgController#destroy (DELETE /org/destroy/:id).
func (h *OrgHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	redir := h.postRedirect(r, paths.DeleteSelectOrg())
	raw := chi.URLParam(r, "id")
	if isCurrentOrg(raw, id) {
		h.postError(w, r, msgError(h.Store.ConfigTerm(nil, "org", "self_delete")), redir)
		return
	}
	if !id.Administrator() {
		h.postError(w, r, h.unauthorized(r, nil), "")
		return
	}
	ctx := r.Context()
	var done, fails []string
	for _, item := range identifierList(raw, currentOrgID(id)) {
		n, ok := data.PositiveID(reLeadingInt.FindString(item))
		if !ok {
			continue
		}
		o, err := h.Models.Orgs.Get(ctx, n)
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
		case err != nil:
			h.postError(w, r, err, redir)
			return
		default:
			if deleted, err := h.Models.Orgs.Delete(ctx, o.ID); err != nil || !deleted {
				fails = append(fails, data.OrgLabel(o))
			} else {
				done = append(done, data.OrgLabel(o))
			}
		}
	}
	if len(fails) > 0 {
		h.postError(w, r, errSubmit{msg: "destroy: " + strings.Join(fails, "; ")}, redir)
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, done...)
}
