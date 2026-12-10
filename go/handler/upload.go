package handler

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/paths"
	rec "github.com/idsproject/emma/internal/records/search"
	recupload "github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/services/awss3"
	"github.com/idsproject/emma/internal/storage"
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/views/search"
	uploadview "github.com/idsproject/emma/internal/views/upload"
	"github.com/idsproject/emma/internal/web"
	wf "github.com/idsproject/emma/internal/workflow/upload"
)

// UploadDeps are the Uploads slice dependencies of the handlers.
type UploadDeps struct {
	// Views renders the upload pages; Pages supplies the page controls
	// and action links of the "upload" controller configuration.
	Views *uploadview.Builder
	Pages *model.Builder
	// Workflow holds the upload workflow services (records, storage,
	// ingest).
	Workflow *wf.Deps
	// AWS lists the S3 buckets for the admin page (nil without S3).
	AWS *awss3.Service
	// Test is EMMA_TEST_SIGN_IN (pagination test markers).
	Test bool
}

// UploadHandler translates UploadController with UploadConcern.
type UploadHandler struct {
	crud
	u *UploadDeps
}

// NewUploadHandler returns the UploadController handler.
func NewUploadHandler(d *Deps) *UploadHandler {
	return &UploadHandler{crud: crud{Deps: d, scope: "upload", builder: d.Uploads.Pages, fallback: paths.UploadIndex()}, u: d.Uploads}
}

// Routes registers the UploadController routes of slice 5
// (config/routes.rb; bulk_* routes are slice 6, retrieval slice 7 and
// api_migrate is not translated).
func (h *UploadHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("index")).Get("/upload", h.Index)
	r.With(page("index")).Get("/upload/index", h.Index)
	r.With(page("list_all")).Get("/upload/list_all", h.List)
	r.With(page("list_org")).Get("/upload/list_org", h.List)
	r.With(page("list_own")).Get("/upload/list_own", h.List)
	for _, a := range []string{"show", "edit", "delete"} {
		r.With(page(a+"_select")).Get("/upload/"+a+"_select", h.MenuSelect)
	}
	r.With(page("show")).Get("/upload/show", h.Show)
	r.With(page("show")).Get("/upload/show/{id}", h.Show)
	r.With(page("new")).Get("/upload/new", h.New)
	for _, m := range []string{http.MethodPut, http.MethodPatch, http.MethodPost} {
		r.With(page("create")).Method(m, "/upload/create", http.HandlerFunc(h.Create))
	}
	r.With(page("edit")).Get("/upload/edit", h.Edit)
	r.With(page("edit")).Get("/upload/edit/{id}", h.Edit)
	for _, m := range []string{http.MethodPut, http.MethodPatch} {
		r.With(page("update")).Method(m, "/upload/update/{id}", http.HandlerFunc(h.Update))
	}
	r.With(page("delete")).Get("/upload/delete", h.Delete)
	r.With(page("delete")).Get("/upload/delete/{id}", h.Delete)
	r.With(page("destroy")).Delete("/upload/destroy/{id}", h.Destroy)
	r.With(page("bulk_reindex")).Get("/upload/bulk_reindex", h.BulkReindex)
	r.With(page("renew")).Post("/upload/renew", h.Renew)
	r.With(page("reedit")).Post("/upload/reedit", h.Reedit)
	for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch} {
		r.With(page("cancel")).Method(m, "/upload/cancel", http.HandlerFunc(h.Cancel))
	}
	r.With(page("check")).Get("/upload/check/{id}", h.Check)
	r.With(page("upload")).Post("/upload/upload", h.Upload)
	r.With(page("admin")).Get("/upload/admin", h.Admin)
	r.With(page("records")).Get("/upload/records", h.Records)
	r.With(page("download")).Get("/download/{id}", h.Download)
}

func (h *UploadHandler) model() data.UploadModel { return h.u.Workflow.Uploads }

// prepare is authenticate_user! with authorize_resource (Upload).
func (h *UploadHandler) prepare(w http.ResponseWriter, r *http.Request) *auth.Identity {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return nil
	}
	if !h.authorize(w, r, id) {
		return nil
	}
	return id
}

func (h *UploadHandler) authorize(w http.ResponseWriter, r *http.Request, id *auth.Identity) bool {
	action := web.RouteOf(r).Action
	if !id.Can(action, authz.ModelSubject(authz.Upload)) {
		h.accessDenied(w, r, authz.UnauthorizedMessage(h.Store, action, authz.Upload))
		return false
	}
	return true
}

// uploadFormat answers 406 unless the request format is HTML, JSON or XML.
func uploadFormat(w http.ResponseWriter, r *http.Request) (string, bool) {
	return requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
}

var reDigitsOnly = regexp.MustCompile(`^\d+$`)

// dbID is UploadConcern#db_id: a numeric :id parameter.
func dbID(r *http.Request) string {
	v := strings.TrimSpace(r.URL.Query().Get("id"))
	if reDigitsOnly.MatchString(v) {
		return v
	}
	return ""
}

// uploadIdent is ModelConcern#identifier (:selected, :upload_id, :id).
func uploadIdent(r *http.Request) string { return rawIdentifier(r, "upload") }

// wfUser is the workflow user for the identity.
func wfUser(id *auth.Identity) *wf.User {
	if id == nil {
		return nil
	}
	return &wf.User{ID: id.ID(), Email: id.Account(), Developer: id.Developer()}
}

// wfOptions are the UploadWorkflow options (configured defaults).
func (h *UploadHandler) wfOptions() wf.Options {
	u := h.Config.Upload
	return wf.Options{
		TitlePrefix: u.TitlePrefix(h.Config.Deployed), ForceDelete: u.ForceDelete,
		EmergencyDelete: u.EmergencyDelete, TruncateDelete: u.TruncateDelete, RepoRemove: u.RepoRemove,
		BatchSize: u.BatchSize,
	}
}

// workflowParameters is UploadConcern#workflow_parameters: the record id
// and user with the request's model parameters (blank values dropped;
// "name[]" parameters as lists; upload[revert_data] as :revert).
func (h *UploadHandler) workflowParameters(r *http.Request, id *auth.Identity) *recupload.Meta {
	m := recupload.NewMeta()
	if v := dbID(r); v != "" {
		m.Set("id", v)
	}
	if id != nil {
		m.Set("user_id", strconv.FormatInt(id.ID(), 10))
	}
	// The "(unset)" menu entry has an empty value; a page rendered while
	// that option lacked its value attribute submitted the label instead,
	// which is left out like any blank value.
	unset := h.Store.ConfigTerm(nil, "_common", "form", "unset")
	p := params(r, "upload")
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := p[k]
		if slices.Contains(systemParams, k) || k == "selected" || k == "file" {
			continue
		}
		if name, ok := strings.CutSuffix(k, "[]"); ok {
			var list []string
			for _, s := range v {
				if s = strings.TrimSpace(s); s != "" {
					list = append(list, s)
				}
			}
			if len(list) > 0 {
				m.Set(name, list)
			}
			continue
		}
		val := strings.TrimSpace(v[len(v)-1])
		if val == "" || (unset != "" && val == unset) {
			continue
		}
		if k == "revert_data" {
			k = "revert"
		}
		if k == "id" && m.Has("id") {
			continue
		}
		m.Set(k, val)
	}
	return m
}

// find is Upload.instance_for (nil when not found).
func (h *UploadHandler) find(ctx context.Context, ident string) (*data.Upload, error) {
	u, err := h.model().Find(ctx, ident)
	if errors.Is(err, data.ErrRecordNotFound) {
		return nil, nil
	}
	return u, err
}

// subject is the authorization subject of a record.
func (h *UploadHandler) subject(ctx context.Context, u *data.Upload) authz.Subject {
	return authz.RecordSubject(authz.UploadRecord{ID: u.ID, UserID: u.UserID, OrgID: h.model().OrgID(ctx, u)})
}

// authorizedSelfOrOrgManager is ModelConcern#authorized_self_or_org_manager.
func (h *UploadHandler) authorizedSelfOrOrgManager(ctx context.Context, id *auth.Identity, u *data.Upload) bool {
	if id.Administrator() {
		return true
	}
	if u == nil {
		return false
	}
	if u.UserID != nil && *u.UserID == id.ID() {
		return true
	}
	if id.Manager() && id.Org != nil {
		if org := h.model().OrgID(ctx, u); org != nil && *org == id.Org.ID {
			return true
		}
	}
	return false
}

func (h *UploadHandler) unauthorizedItem(r *http.Request) error {
	return errAccessDenied{msg: authz.UnauthorizedMessage(h.Store, web.RouteOf(r).Action, authz.Upload)}
}

// row builds the view data of a record.
func (h *UploadHandler) row(ctx context.Context, id *auth.Identity, u *data.Upload) *uploadview.Row {
	m := h.model()
	r := &uploadview.Row{
		U: u, Meta: m.EmmaMetadata(u), UserEmail: m.UserEmail(ctx, u),
		Group: m.StateGroup(u), Label: data.MenuLabel(u, ""),
	}
	if id != nil {
		sub := h.subject(ctx, u)
		r.CanEdit = id.Can("edit", sub)
		r.CanDelete = id.Can("delete", sub)
	}
	return r
}

// render renders a page in the layout with the upload page controls.
func (h *UploadHandler) page(w http.ResponseWriter, r *http.Request, status int, id *auth.Identity, title string, body string, scripts ...string) {
	h.render(w, r, status, id, title, templ.Raw(body), scripts...)
}

// actions is the page action list.
func (h *UploadHandler) actions(id *auth.Identity, action string) string {
	return string(renderComponent(model.ActionsView(h.u.Pages.ActionLinks(id, action))))
}

func renderComponent(c templ.Component) []byte {
	var b strings.Builder
	_ = c.Render(context.Background(), &b)
	return []byte(b.String())
}

// ===========================================================================
// Lists
// ===========================================================================

// Index is UploadController#index: without search terms, a redirect to
// list_own (keeping the format).
func (h *UploadHandler) Index(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	format, ok := uploadFormat(w, r)
	if !ok {
		return
	}
	prm := initialParameters(r)
	for k := range prm {
		if !slices.Contains(nonSearchKeys, k) {
			h.listItems(w, r, id, format, "index")
			return
		}
	}
	target := paths.ListOwnUpload()
	if format == web.FormatJSON || format == web.FormatXML {
		target += "." + format
	}
	prm.Del("format")
	if enc := prm.Encode(); enc != "" {
		target += "?" + enc
	}
	h.Redirector.Redirect(w, r, target, http.StatusFound)
}

// List is UploadController#list_all, #list_org and #list_own.
func (h *UploadHandler) List(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if format, ok := uploadFormat(w, r); ok {
		h.listItems(w, r, id, format, web.RouteOf(r).Action)
	}
}

// pageSize is page.upload.pagination.page_size.
func (h *UploadHandler) pageSize() int {
	if v, ok := h.Store.ConfigPageSection("upload", "pagination")["page_size"]; ok {
		switch n := v.(type) {
		case int:
			return n
		case float64:
			return int(n)
		}
	}
	return 25
}

// listQuery is UploadController#list_items with find_or_match_records.
func (h *UploadHandler) listQuery(r *http.Request, id *auth.Identity, action string) data.UploadQuery {
	q := data.UploadQuery{}
	switch action {
	case "list_own":
		uid := id.ID()
		q.User = &uid
	case "list_org":
		if id.Org != nil {
			oid := id.Org.ID
			q.OrgID = &oid
		} else {
			none := int64(-1)
			q.OrgID = &none
		}
	}
	p := r.URL.Query()
	if s := strings.TrimSpace(p.Get("state")); s != "" {
		q.States = strings.Split(s, ",")
	}
	if s := strings.TrimSpace(p.Get("edit_state")); s != "" {
		q.EditStates = strings.Split(s, ",")
	}
	if g := strings.TrimSpace(p.Get("group")); g != "" && g != "all" {
		states := h.model().Groups.States(strings.Split(g, ",")...)
		q.States = append(q.States, states...)
		q.EditStates = append(q.EditStates, states...)
	}
	q.After, q.Before = p.Get("after"), p.Get("before")
	q.StartDate, q.EndDate = p.Get("start_date"), p.Get("end_date")
	if repo := p.Get("repository"); repo != "" {
		q.Repository = repo
	}
	return q
}

func (h *UploadHandler) listItems(w http.ResponseWriter, r *http.Request, id *auth.Identity, format, action string) {
	ctx := r.Context()
	m := h.model()
	q := h.listQuery(r, id, action)
	total, err := m.Count(ctx, q)
	if err != nil {
		h.errorResponse(w, r, err, paths.Root())
		return
	}
	groupQ := q
	groupQ.States, groupQ.EditStates = nil, nil
	counts, err := m.GroupCounts(ctx, groupQ)
	if err != nil {
		h.errorResponse(w, r, err, paths.Root())
		return
	}
	size := h.pageSize()
	pageNum, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if pageNum < 1 {
		pageNum = 1
	}
	q.Limit, q.Offset = size, (pageNum-1)*size
	if format != web.FormatHTML && format != web.FormatAny {
		q.Limit, q.Offset = 0, 0
	}
	list, err := m.List(ctx, q)
	if err != nil {
		h.errorResponse(w, r, err, paths.Root())
		return
	}
	users := h.usersByID(ctx, list)
	switch format {
	case web.FormatJSON:
		entries := make([]*rec.Map, 0, len(list))
		for i := range list {
			entries = append(entries, uploadview.RecordJSON(&list[i], users[userKey(&list[i])]))
		}
		_ = web.JSON(w, http.StatusOK, uploadview.ListJSON(entries, total))
	case web.FormatXML:
		entries := make([]*rec.Map, 0, len(list))
		for i := range list {
			entries = append(entries, uploadview.RecordXML(&list[i], users[userKey(&list[i])]))
		}
		_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+uploadview.ListXML(entries, total)+"\n"))
	default:
		rows := make([]*uploadview.Row, 0, len(list))
		for i := range list {
			rows = append(rows, h.row(ctx, id, &list[i]))
		}
		pager := h.pager(r, pageNum, size, len(list), total)
		in := uploadview.ListInput{
			Action: action, Rows: rows, Total: total, Counts: counts, Group: r.URL.Query().Get("group"),
			Path: r.URL.Path, Params: web.ParseParams(r.URL.RawQuery), Pager: pager, Test: h.u.Test,
			Actions: templHTML(h.actions(id, action)),
		}
		if action == "list_org" {
			in.TitleArgs = map[string]any{"name": data.OrgLabel(id.Org)}
		}
		h.page(w, r, http.StatusOK, id, h.u.Views.Title(action, in.TitleArgs), string(h.u.Views.List(id, in)))
	}
}

// pager is the Paginator of a list page.
func (h *UploadHandler) pager(r *http.Request, page, size, count, total int) *search.Paginator {
	p := &search.Paginator{Path: r.URL.Path, PageNumber: page, PageSize: size, DefaultSize: size,
		PageOffset: (page - 1) * size, TotalItems: total, PageCount: count}
	link := func(n int) string {
		prm := web.ParseParams(r.URL.RawQuery).Delete("page")
		if n > 1 {
			prm.Set("page", strconv.Itoa(n))
		}
		return web.MakePath(r.URL.Path, prm)
	}
	if page > 1 {
		p.FirstPage, p.PrevPage = link(1), link(page-1)
	}
	if page*size < total {
		p.NextPage = link(page + 1)
	}
	return p
}

func userKey(u *data.Upload) int64 {
	if u.UserID == nil {
		return 0
	}
	return *u.UserID
}

// usersByID loads the users of the records.
func (h *UploadHandler) usersByID(ctx context.Context, list []data.Upload) map[int64]*data.User {
	out := map[int64]*data.User{}
	for i := range list {
		k := userKey(&list[i])
		if _, ok := out[k]; ok || k == 0 {
			continue
		}
		if u, err := h.Models.Users.Get(ctx, k); err == nil {
			out[k] = u
		} else {
			out[k] = nil
		}
	}
	return out
}

func (h *UploadHandler) userOf(ctx context.Context, u *data.Upload) *data.User {
	if u.UserID == nil {
		return nil
	}
	usr, err := h.Models.Users.Get(ctx, *u.UserID)
	if err != nil {
		return nil
	}
	return usr
}

// ===========================================================================
// Menus and details
// ===========================================================================

// menuItems are the entries of a select menu, by submission id descending.
func (h *UploadHandler) menuItems(ctx context.Context, q data.UploadQuery) [][2]string {
	q.Sort = []data.SortKey{{Column: "submission_id", Desc: true}}
	list, err := h.model().List(ctx, q)
	if err != nil {
		return nil
	}
	out := make([][2]string, 0, len(list))
	for i := range list {
		out = append(out, [2]string{strconv.FormatInt(list[i].ID, 10), data.MenuLabel(&list[i], strconv.FormatInt(list[i].ID, 10))})
	}
	return out
}

// MenuSelect is UploadController#show_select, #edit_select and
// #delete_select (HTML only).
func (h *UploadHandler) MenuSelect(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	action := web.RouteOf(r).Action
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "upload/"+action)
		return
	}
	ctx := r.Context()
	uid := id.ID()
	own := h.menuItems(ctx, data.UploadQuery{User: &uid})
	allQ := data.UploadQuery{}
	allKey := "all_items"
	if !id.Administrator() {
		allKey = "org_items"
		if id.Org != nil {
			oid := id.Org.ID
			allQ.OrgID = &oid
		} else {
			allQ.User = &uid
		}
	}
	items := h.u.Views.Items()
	in := uploadview.MenuInput{
		Action: action, Own: own, All: h.menuItems(ctx, allQ),
		MyTitle:  h.Store.ConfigTerm(map[string]any{"items": items}, "layout", "menu", "my_items"),
		AllTitle: h.Store.ConfigTerm(map[string]any{"items": items}, "layout", "menu", allKey),
		Actions:  templHTML(h.actions(id, action)),
	}
	h.page(w, r, http.StatusOK, id, h.u.Views.Title(action, nil), string(h.u.Views.Menu(in)))
}

var reNonAlnum = regexp.MustCompile(`[^[:alnum:]]`)

// Show is UploadController#show (no sign-in required).
func (h *UploadHandler) Show(w http.ResponseWriter, r *http.Request) {
	ident := uploadIdent(r)
	if ident == "" {
		h.Redirector.Redirect(w, r, paths.ShowSelectUpload(), http.StatusFound)
		return
	}
	if reNonAlnum.MatchString(ident) {
		// index_redirect
		h.Redirector.Redirect(w, r, paths.UploadIndex()+"?selected="+ident, http.StatusFound)
		return
	}
	format, ok := uploadFormat(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	u, err := h.find(ctx, ident)
	if err == nil && u == nil {
		err = msgError(h.Store.ConfigTerm(map[string]any{"id": ident}, "upload", "record", "not_found"))
	}
	if err != nil {
		h.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	id := auth.IdentityOf(r)
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, rec.NewMap().Set("response", uploadview.RecordJSON(u, h.userOf(ctx, u))))
	case web.FormatXML:
		doc := rec.MakeXML(rec.NewMap().Set("response", uploadview.RecordXML(u, h.userOf(ctx, u))))
		_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+doc+"\n"))
	default:
		row := h.row(ctx, id, u)
		in := uploadview.ShowInput{Row: row, Actions: templHTML(h.actions(id, "show"))}
		title := h.u.Views.Title("show", map[string]any{"name": `"` + uploadview.Filename(row) + `"`})
		h.page(w, r, http.StatusOK, id, title, string(h.u.Views.Show(id, in)))
	}
}

// Check is UploadController#check (the status check modal).
func (h *UploadHandler) Check(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	format, ok := uploadFormat(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	u, err := h.find(ctx, uploadIdent(r))
	if err == nil && u == nil {
		err = msgError(h.Store.ConfigTerm(map[string]any{"id": uploadIdent(r)}, "upload", "record", "not_found"))
	}
	if err != nil {
		h.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	msgs := []string{h.checkStatus(ctx, u)}
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, map[string]any{"messages": msgs})
	case web.FormatXML:
		doc := rec.MakeXML(rec.NewMap().Set("messages", msgs))
		_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+doc+"\n"))
	default:
		h.page(w, r, http.StatusOK, id, h.u.Views.Title("check", nil), string(h.u.Views.Check(msgs)))
	}
}

// checkStatus is UploadWorkflow::Single#wf_check_status.
func (h *UploadHandler) checkStatus(ctx context.Context, u *data.Upload) string {
	sub := "submission \"" + derefStr(u.SubmissionID) + "\""
	user := derefStr(u.EditUser)
	if !data.EditPhase(u) || user == "" {
		user = h.model().UserEmail(ctx, u)
	}
	var note string
	switch wf.State(data.ActiveState(u)) {
	case "", wf.Starting:
		note = sub + " - non-existent submission"
	case wf.Creating, wf.Validating, wf.Submitting, wf.Submitted:
		note = sub + " is being created by " + user
	case wf.Editing, wf.Replacing, wf.Modifying, wf.Modified:
		note = sub + " is being modified by " + user
	case wf.Removing, wf.Removed:
		note = sub + " is being removed"
	case wf.Scheduling, wf.Assigning, wf.Holding, wf.Assigned:
		note = sub + " is under review"
	case wf.Reviewing:
		note = sub + " is being reviewed by " + user
	case wf.Staging:
		note = sub + " is being submitted"
	case wf.Indexing, wf.Indexed:
		note = sub + " is being indexed"
	case wf.Completed:
		note = sub + " is complete"
	default:
		note = "Unexpected submission state: :" + data.ActiveState(u)
	}
	return strings.ToUpper(note[:1]) + note[1:]
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ===========================================================================
// Admin, records, download
// ===========================================================================

// Admin is UploadController#admin (the S3 bucket tables).
func (h *UploadHandler) Admin(w http.ResponseWriter, r *http.Request) {
	id := h.Guards.AuthenticateAdmin(w, r, "")
	if id == nil {
		return
	}
	format, ok := uploadFormat(w, r)
	if !ok {
		return
	}
	var table awss3.Table
	note := ""
	if h.u.AWS != nil && h.u.AWS.Client != nil {
		t, err := h.u.AWS.ObjectTable(r.Context())
		if err != nil {
			h.failurePage(w, r, err, http.StatusNotFound)
			return
		}
		table = t
	} else {
		note = "S3 storage is not in use: submissions are stored on the local file system."
	}
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, adminValues(table))
	case web.FormatXML:
		doc := rec.MakeXML(adminXML(table))
		_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+doc+"\n"))
	default:
		h.page(w, r, http.StatusOK, id, h.u.Views.Title("admin", nil), string(h.u.Views.Admin(table, note)))
	}
}

func adminValues(t awss3.Table) *rec.Map {
	m := rec.NewMap()
	for _, b := range t.Buckets {
		objs := t.Objects[b]
		if objs == nil {
			objs = []awss3.Object{}
		}
		m.Set(b, objs)
	}
	return m
}

func adminXML(t awss3.Table) *rec.Map {
	m := rec.NewMap()
	for _, b := range t.Buckets {
		var list []any
		for _, o := range t.Objects[b] {
			list = append(list, rec.NewMap().Set("object", rec.NewMap().Set("prefix", o.Prefix).Set("key", o.Key).
				Set("size", int(o.Size)).Set("last_modified", uploadview.FormatTime(o.LastModified))))
		}
		m.Set("bucket", rec.NewMap().Set("name", b).Set("objects", list))
	}
	return rec.NewMap().Set("s3_buckets", m)
}

// Records is UploadController#records: the completed EMMA-native
// submissions (for APTrust). The file_url is the checked /download/<sid>
// URL instead of the S3 public URL. TODO(Q7): confirm the APTrust consumer.
func (h *UploadHandler) Records(w http.ResponseWriter, r *http.Request) {
	format, ok := uploadFormat(w, r)
	if !ok {
		return
	}
	if format == web.FormatHTML || format == web.FormatAny {
		target := "/upload/records.json"
		if q := r.URL.RawQuery; q != "" {
			target += "?" + q
		}
		h.Redirector.Redirect(w, r, target, http.StatusFound)
		return
	}
	ctx := r.Context()
	m := h.model()
	p := r.URL.Query()
	q := data.UploadQuery{Repository: data.DefaultRepository, States: []string{"completed"}, EditStates: []string{"completed"},
		StartDate: p.Get("start_date"), EndDate: p.Get("end_date"), After: p.Get("after"), Before: p.Get("before"),
		Sort: []data.SortKey{{Column: "id"}}}
	list, err := m.List(ctx, q)
	if err != nil {
		h.errorResponse(w, r, err, paths.Root())
		return
	}
	base := gateway.BaseURL(r)
	entries := make([]*rec.Map, 0, len(list))
	for i := range list {
		u := &list[i]
		email := m.UserEmail(ctx, u)
		e := rec.NewMap().Set("submission_id", derefStr(u.SubmissionID)).
			Set("created_at", u.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z")).
			Set("updated_at", u.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z")).
			Set("user_id", userKey(u)).Set("user", email).
			Set("file_url", base+paths.FileDownload(derefStr(u.SubmissionID)))
		if fd := storage.ParseFileData(derefStr(u.FileData)); fd != nil {
			e.Set("file_data", rec.NewMap().Set("id", fd.ID).Set("storage", fd.Storage).
				Set("metadata", rec.NewMap().Set("filename", fd.Metadata.Filename).Set("size", fd.Metadata.Size).Set("mime_type", fd.Metadata.MimeType)))
		} else {
			e.Set("file_data", nil)
		}
		e.Set("emma_data", m.EmmaMetadata(u))
		entries = append(entries, e)
	}
	if format == web.FormatJSON {
		_ = web.JSON(w, http.StatusOK, uploadview.ListJSON(entries, len(entries)))
		return
	}
	for _, e := range entries {
		ed, _ := e.Get("emma_data")
		if meta, ok := ed.(*recupload.Meta); ok {
			e.Set("emma_data", meta.JSON())
		}
		if v, _ := e.Get("user_id"); v != nil {
			e.Set("user_id", int(v.(int64)))
		}
	}
	_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+uploadview.ListXML(entries, len(entries))+"\n"))
}

// Download is UploadController#download (GET /download/:id): after the
// sign-in and authorization checks, a redirect to a presigned S3 URL
// (DOWNLOAD_EXPIRATION seconds) or the stored file from the local file
// system.
func (h *UploadHandler) Download(w http.ResponseWriter, r *http.Request) {
	id := h.Guards.AuthenticateDownload(w, r)
	if id == nil || !h.authorize(w, r, id) {
		return
	}
	format, ok := uploadFormat(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	u, err := h.find(ctx, chi.URLParam(r, "id"))
	if err == nil && u == nil {
		err = msgError(h.Store.ConfigTerm(map[string]any{"id": chi.URLParam(r, "id")}, "upload", "record", "not_found"))
	}
	var fd *storage.FileData
	if err == nil {
		if fd = data.FileData(u); fd == nil {
			err = msgError("No file for " + data.MenuLabel(u, ""))
		}
	}
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	st := h.u.Workflow.Storage
	expires := h.Config.Upload.DownloadExpiration
	link, err := st.URL(ctx, *fd, secondsDuration(expires))
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	switch format {
	case web.FormatJSON, web.FormatXML:
		if link == "" {
			link = gateway.BaseURL(r) + r.URL.Path
		}
		if format == web.FormatJSON {
			_ = web.JSON(w, http.StatusOK, map[string]string{"url": link})
		} else {
			_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+rec.MakeXML(rec.NewMap().Set("url", link))+"\n"))
		}
		return
	}
	if link != "" {
		http.Redirect(w, r, link, http.StatusFound)
		return
	}
	h.streamFile(w, r, st, *fd)
}

// ===========================================================================
// Shared helpers
// ===========================================================================

func templHTML(s string) template.HTML { return template.HTML(s) } //nolint:gosec // rendered by templ

// uploadRowLimit is the number of rows of the uploads table of the account
// and org pages (UploadsDecorator partial table).
const uploadRowLimit = 10

// uploadsSection is the "<ctrl>-section uploads-section" of the account and
// organization show pages (upload/_table): the latest records of the user
// or organization, with a link to the full list when there are more.
func (d *Deps) uploadsSection(r *http.Request, id *auth.Identity, ctrl string, q data.UploadQuery, full string) templ.Component {
	if d.Uploads == nil {
		return templ.NopComponent
	}
	ctx := r.Context()
	m := d.Uploads.Workflow.Uploads
	total, err := m.Count(ctx, q)
	if err != nil {
		return templ.NopComponent
	}
	q.Limit = uploadRowLimit
	list, err := m.List(ctx, q)
	if err != nil {
		return templ.NopComponent
	}
	rows := make([]*uploadview.Row, 0, len(list))
	for i := range list {
		rows = append(rows, &uploadview.Row{U: &list[i]})
	}
	heading := d.Uploads.Views.Title("index", nil)
	body := d.Uploads.Views.Table(id, uploadview.TableInput{Rows: rows, Total: total, Path: full, Heading: heading})
	return templ.Raw(`<div class="` + ctrl + `-section uploads-section">` + string(body) + `</div>`)
}
