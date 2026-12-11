package handler

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/url"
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
	"github.com/idsproject/emma/internal/jobs"
	"github.com/idsproject/emma/internal/paths"
	recmanifest "github.com/idsproject/emma/internal/records/manifest"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/views/layout"
	manifestview "github.com/idsproject/emma/internal/views/manifest"
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/views/search"
	"github.com/idsproject/emma/internal/web"
)

// ManifestDeps are the slice 6 (manifests and bulk submission) handler
// dependencies.
type ManifestDeps struct {
	// Views renders the manifest and manifest item pages; Pages and
	// ItemPages supply the page controls and action links of the
	// "manifest" and "manifest_item" controller configurations.
	Views     *manifestview.Builder
	Pages     *model.Builder
	ItemPages *model.Builder
	// Norm is the ManifestItem attribute normalizer.
	Norm *recmanifest.Normalizer
	// Bulk holds the lookup and submission job queue (nil without a
	// database).
	Bulk *jobs.BulkDeps
	// Cable is the /cable endpoint.
	Cable http.Handler
	// ImportMaxSize / ImportMaxRows are the import limits.
	ImportMaxSize int64
	ImportMaxRows int
	// Test is EMMA_TEST_SIGN_IN (pagination test markers).
	Test bool
}

// ManifestHandler translates ManifestController with ManifestConcern.
type ManifestHandler struct {
	crud
	m *ManifestDeps
}

// NewManifestHandler returns the ManifestController handler.
func NewManifestHandler(d *Deps) *ManifestHandler {
	return &ManifestHandler{crud: crud{Deps: d, scope: "manifest", builder: d.Manifests.Pages, fallback: paths.ManifestIndex()}, m: d.Manifests}
}

// manifestA11yScript is the Go-only accessibility support of the manifest
// pages (static/extra/manifest-a11y.js).
const manifestA11yScript = "/assets/manifest-a11y.js"

var viaCreate = []string{http.MethodPut, http.MethodPatch, http.MethodPost}

// Routes registers the ManifestController routes (config/routes.rb; the
// start/stop/pause/resume routes are commented out there).
func (h *ManifestHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("index")).Get("/manifest", h.Index)
	r.With(page("index")).Get("/manifest/index", h.Index)
	r.With(page("list_all")).Get("/manifest/list_all", h.List)
	r.With(page("list_org")).Get("/manifest/list_org", h.List)
	r.With(page("list_own")).Get("/manifest/list_own", h.List)
	for _, a := range []string{"show", "edit", "delete", "remit"} {
		r.With(page(a+"_select")).Get("/manifest/"+a+"_select", h.MenuSelect)
	}
	r.With(page("show")).Get("/manifest/show", h.Show)
	r.With(page("show")).Get("/manifest/show/{id}", h.Show)
	r.With(page("new")).Get("/manifest/new", h.New)
	for _, m := range viaCreate {
		r.With(page("create")).Method(m, "/manifest/create", http.HandlerFunc(h.Create))
	}
	r.With(page("edit")).Get("/manifest/edit", h.Edit)
	r.With(page("edit")).Get("/manifest/edit/{id}", h.Edit)
	for _, m := range []string{http.MethodPut, http.MethodPatch} {
		r.With(page("update")).Method(m, "/manifest/update/{id}", http.HandlerFunc(h.Update))
	}
	r.With(page("delete")).Get("/manifest/delete", h.Delete)
	r.With(page("delete")).Get("/manifest/delete/{id}", h.Delete)
	r.With(page("destroy")).Delete("/manifest/destroy/{id}", h.Destroy)
	for _, m := range viaCreate {
		r.With(page("save")).Method(m, "/manifest/save/{id}", http.HandlerFunc(h.Save))
		r.With(page("cancel")).Method(m, "/manifest/cancel/{id}", http.HandlerFunc(h.Cancel))
	}
	r.With(page("remit")).Get("/manifest/remit", h.Remit)
	r.With(page("remit")).Get("/manifest/remit/{id}", h.Remit)
	r.With(page("get_job_result")).Get("/manifest/get_job_result/{job_id}", h.GetJobResult)
	r.With(page("get_job_result")).Get("/manifest/get_job_result/{job_id}/*", h.GetJobResult)
	r.With(page("show")).Get("/manifest/{id}", h.ShowRedirect)
}

// ToolRoutes registers ToolController#get_job_result (the lookup results
// too large for a cable message); the other ToolController routes are
// slice 7.
func (h *ManifestHandler) ToolRoutes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("get_job_result")).Get("/tool/get_job_result/{job_id}", h.GetJobResult)
	r.With(page("get_job_result")).Get("/tool/get_job_result/{job_id}/*", h.GetJobResult)
}

func (h *ManifestHandler) model() data.ManifestModel { return h.Models.Manifests }

// prepare is authenticate_user! with authorize_resource (Manifest).
func (h *ManifestHandler) prepare(w http.ResponseWriter, r *http.Request) *auth.Identity {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return nil
	}
	action := web.RouteOf(r).Action
	if !id.Can(action, authz.ModelSubject(authz.Manifest)) {
		h.accessDenied(w, r, authz.UnauthorizedMessage(h.Store, action, authz.Manifest))
		return nil
	}
	return id
}

func manifestFormat(w http.ResponseWriter, r *http.Request) (string, bool) {
	return requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
}

// manifestIdent is ModelConcern#identifier for manifests.
func manifestIdent(r *http.Request) string { return rawIdentifier(r, "manifest") }

// ownerOrg returns the organization of a manifest's owner.
func (d *Deps) manifestOwnerOrg(ctx context.Context, mf *data.Manifest) *int64 {
	if mf.UserID == nil {
		return nil
	}
	u, err := d.Models.Users.Get(ctx, *mf.UserID)
	if err != nil {
		return nil
	}
	return u.OrgID
}

// manifestAccess reports whether the viewer may see and change a manifest
// (the owner, a member of the owner's organization, or an administrator;
// with manager, only an organization manager): the record-level rule that
// ManifestConcern applied inconsistently, applied to every record action.
func (d *Deps) manifestAccess(ctx context.Context, id *auth.Identity, mf *data.Manifest, manager bool) bool {
	if id == nil || mf == nil {
		return false
	}
	if id.Administrator() {
		return true
	}
	if mf.UserID != nil && *mf.UserID == id.ID() {
		return true
	}
	if id.Org == nil || (manager && !id.Manager()) {
		return false
	}
	org := d.manifestOwnerOrg(ctx, mf)
	return org != nil && *org == id.Org.ID
}

// find is Manifest.find_record: the manifest if it exists and the viewer
// may access it (an inaccessible manifest is reported as not found).
func (h *ManifestHandler) find(ctx context.Context, id *auth.Identity, ident string) (*data.Manifest, error) {
	mf, err := h.model().Get(ctx, ident)
	if err == nil && !h.manifestAccess(ctx, id, mf, false) {
		err = data.ErrRecordNotFound
	}
	if err != nil {
		if errors.Is(err, data.ErrRecordNotFound) {
			return nil, msgError("Manifest " + strconv.Quote(ident) + " not found")
		}
		return nil, err
	}
	return mf, nil
}

func (h *ManifestHandler) row(ctx context.Context, id *auth.Identity, mf *data.Manifest) *manifestview.Row {
	r := &manifestview.Row{M: mf}
	if u, err := h.model().OwnerOf(ctx, h.Models.Users, mf); err == nil && u != nil {
		r.Owner = emailAddress(u)
	}
	r.Counts, _ = h.model().Counts(ctx, mf)
	if id != nil {
		r.CanEdit = h.manifestAccess(ctx, id, mf, false)
		r.CanDelete = h.manifestAccess(ctx, id, mf, true)
	}
	return r
}

func (h *ManifestHandler) actions(id *auth.Identity, action string) template.HTML {
	return templHTML(string(renderComponent(model.ActionsView(h.m.Pages.ActionLinks(id, action)))))
}

// page renders a page in the layout with the manifest page controls.
func (h *ManifestHandler) page(w http.ResponseWriter, r *http.Request, status int, id *auth.Identity, title string, body template.HTML, modals template.HTML) {
	action := web.RouteOf(r).Action
	opt := layout.Options{Title: title, PageControls: h.builder.PageControls(id, action), Modals: modals, Scripts: []string{manifestA11yScript}}
	h.renderPage(w, r, status, opt, templ.Raw(string(body)))
}

// ===========================================================================
// Lists
// ===========================================================================

// Index is ManifestController#index: a redirect to list_own (keeping the
// format and the parameters).
func (h *ManifestHandler) Index(w http.ResponseWriter, r *http.Request) {
	if id := h.prepare(w, r); id == nil {
		return
	}
	format, ok := manifestFormat(w, r)
	if !ok {
		return
	}
	target := paths.ListOwnManifest()
	if format == web.FormatJSON || format == web.FormatXML {
		target += "." + format
	}
	prm := initialParameters(r)
	prm.Del("format")
	if enc := prm.Encode(); enc != "" {
		target += "?" + enc
	}
	h.Redirector.Redirect(w, r, target, http.StatusFound)
}

func (h *ManifestHandler) pageSize() int {
	if v, ok := h.Store.ConfigPageSection("manifest", "pagination")["page_size"]; ok {
		switch n := v.(type) {
		case int:
			return n
		case float64:
			return int(n)
		}
	}
	return 25
}

// List is ManifestController#list_all, #list_org and #list_own.
func (h *ManifestHandler) List(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	format, ok := manifestFormat(w, r)
	if !ok {
		return
	}
	action := web.RouteOf(r).Action
	ctx := r.Context()
	q := data.ManifestQuery{}
	switch action {
	case "list_own":
		uid := id.ID()
		q.User = &uid
	case "list_org":
		oid := int64(-1)
		if id.Org != nil {
			oid = id.Org.ID
		}
		q.OrgID = &oid
	}
	total, err := h.model().Count(ctx, q)
	if err != nil {
		h.errorResponse(w, r, err, paths.Root())
		return
	}
	size := h.pageSize()
	pageNum, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if pageNum < 1 {
		pageNum = 1
	}
	if format == web.FormatHTML || format == web.FormatAny {
		q.Limit, q.Offset = size, (pageNum-1)*size
	}
	list, err := h.model().List(ctx, q)
	if err != nil {
		h.errorResponse(w, r, err, paths.Root())
		return
	}
	switch format {
	case web.FormatJSON:
		out := make([]*rec.Map, 0, len(list))
		for i := range list {
			mf := &list[i]
			out = append(out, manifestview.ManifestJSON(h.row(ctx, id, mf), h.ownerUser(ctx, mf), gateway.BaseURL(r)))
		}
		_ = web.JSON(w, http.StatusOK, out)
	case web.FormatXML:
		ptrs := make([]*data.Manifest, 0, len(list))
		for i := range list {
			ptrs = append(ptrs, &list[i])
		}
		_ = web.XML(w, http.StatusOK, []byte(manifestview.ManifestsXML(ptrs, true, time.Now())))
	default:
		rows := make([]*manifestview.Row, 0, len(list))
		for i := range list {
			rows = append(rows, h.row(ctx, id, &list[i]))
		}
		in := manifestview.ListInput{Action: action, Rows: rows, Total: total, Pager: h.pager(r, pageNum, size, len(list), total), Actions: h.actions(id, action)}
		if action == "list_org" {
			in.TitleArgs = map[string]any{"name": data.OrgLabel(id.Org)}
		}
		h.page(w, r, http.StatusOK, id, h.m.Views.Title("manifest", action, in.TitleArgs), h.m.Views.List(id, in), "")
	}
}

func (h *ManifestHandler) ownerUser(ctx context.Context, mf *data.Manifest) *data.User {
	if u, err := h.model().OwnerOf(ctx, h.Models.Users, mf); err == nil {
		return u
	}
	return nil
}

func (h *ManifestHandler) pager(r *http.Request, page, size, count, total int) *search.Paginator {
	return listPager(r, page, size, count, total)
}

// listPager is the Paginator of a list page.
func listPager(r *http.Request, page, size, count, total int) *search.Paginator {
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

// menuItems are the entries of a select menu (by name).
func (h *ManifestHandler) menuItems(ctx context.Context, q data.ManifestQuery) [][2]string {
	list, err := h.model().List(ctx, q)
	if err != nil {
		return nil
	}
	out := make([][2]string, 0, len(list))
	for i := range list {
		out = append(out, [2]string{data.ManifestID(&list[i]), data.ManifestLabel(&list[i])})
	}
	slices.SortStableFunc(out, func(a, b [2]string) int { return strings.Compare(a[1], b[1]) })
	return out
}

// MenuSelect is ManifestController#show_select, #edit_select,
// #delete_select and #remit_select (HTML only).
func (h *ManifestHandler) MenuSelect(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	action := web.RouteOf(r).Action
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "manifest/"+action)
		return
	}
	ctx := r.Context()
	uid := id.ID()
	own := h.menuItems(ctx, data.ManifestQuery{User: &uid})
	allQ := data.ManifestQuery{}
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
	items := h.Store.ConfigPageString(nil, "manifest", "unit", "brief") + "s"
	in := manifestview.MenuInput{
		Action: action, Own: own, All: h.menuItems(ctx, allQ),
		MyTitle:  h.Store.ConfigTerm(map[string]any{"items": capitalize(items)}, "layout", "menu", "my_items"),
		AllTitle: h.Store.ConfigTerm(map[string]any{"items": capitalize(items)}, "layout", "menu", allKey),
		Actions:  h.actions(id, action),
	}
	// layouts/_menu_page appends the "select" page class.
	opt := layout.Options{Title: h.m.Views.Title("manifest", action, nil), PageControls: h.builder.PageControls(id, action), BodyClasses: []string{"select"}}
	h.renderPage(w, r, http.StatusOK, opt, templ.Raw(string(h.m.Views.Menu(in))))
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ShowRedirect is `get '/manifest/:id' => redirect('/manifest/edit/%{id}')`
// (301).
func (h *ManifestHandler) ShowRedirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, paths.EditManifest(url.PathEscape(chi.URLParam(r, "id"))), http.StatusMovedPermanently)
}

// Show is ManifestController#show.
func (h *ManifestHandler) Show(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ident := manifestIdent(r)
	if ident == "" {
		h.Redirector.Redirect(w, r, paths.ShowSelectManifest(), http.StatusFound)
		return
	}
	format, ok := manifestFormat(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	mf, err := h.find(ctx, id, ident)
	if err != nil {
		h.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, manifestview.ManifestJSON(h.row(ctx, id, mf), h.ownerUser(ctx, mf), gateway.BaseURL(r)))
	case web.FormatXML:
		_ = web.XML(w, http.StatusOK, []byte(manifestview.ManifestsXML([]*data.Manifest{mf}, false, time.Now())))
	default:
		row := h.row(ctx, id, mf)
		title := h.m.Views.Title("manifest", "show", map[string]any{"name": data.ManifestLabel(mf)})
		h.page(w, r, http.StatusOK, id, title, h.m.Views.Show(id, row, h.actions(id, "show")), "")
	}
}

// ===========================================================================
// Grid editor
// ===========================================================================

// gridPage renders the grid editor for a new (mf nil) or existing manifest.
func (h *ManifestHandler) gridPage(w http.ResponseWriter, r *http.Request, id *auth.Identity, action string, mf *data.Manifest) {
	ctx := r.Context()
	in := manifestview.GridInput{Action: action, Manifest: mf, CancelPath: paths.ManifestIndex(), Actions: h.actions(id, action)}
	in.Redirect = gateway.BaseURL(r) + paths.RemitSelectManifest()
	size := h.itemPageSize()
	pageNum, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if pageNum < 1 {
		pageNum = 1
	}
	in.Page = pageNum
	title := h.m.Views.Title("manifest", action, map[string]any{"name": ""})
	if mf != nil {
		in.Name = data.ManifestLabel(mf)
		in.Redirect = gateway.BaseURL(r) + paths.RemitManifest(data.ManifestID(mf))
		q := data.ItemQuery{Manifest: mf.ID, Active: true}
		total, err := h.Models.ManifestItems.Count(ctx, q)
		if err != nil {
			h.errorResponse(w, r, err, paths.EditSelectManifest())
			return
		}
		q.Limit, q.Offset = size, (pageNum-1)*size
		items, err := h.Models.ManifestItems.List(ctx, q)
		if err != nil {
			h.errorResponse(w, r, err, paths.EditSelectManifest())
			return
		}
		in.Items, in.Total = items, total
		in.Pager = listPager(r, pageNum, size, len(items), total)
		title = h.m.Views.Title("manifest", action, map[string]any{"name": `"` + in.Name + `"`})
	} else {
		in.Name = data.DefaultManifestName(time.Now())
		in.Pager = listPager(r, 1, size, 0, 0)
	}
	var modals template.HTML
	if h.m.Views.Lookup {
		modals = h.m.Views.LookupModal()
	}
	h.page(w, r, http.StatusOK, id, title, h.m.Views.Grid(in), modals)
}

func (h *ManifestHandler) itemPageSize() int {
	if v, ok := h.Store.ConfigPageSection("manifest_item", "pagination")["page_size"]; ok {
		switch n := v.(type) {
		case int:
			return n
		case float64:
			return int(n)
		}
	}
	return 100
}

// New is ManifestController#new (HTML only): the grid editor for a manifest
// that is created on the first change.
func (h *ManifestHandler) New(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "manifest/new")
		return
	}
	h.gridPage(w, r, id, "new", nil)
}

// Edit is ManifestController#edit (HTML only).
func (h *ManifestHandler) Edit(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ident := manifestIdent(r)
	if ident == "" {
		h.Redirector.Redirect(w, r, paths.EditSelectManifest(), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "manifest/edit")
		return
	}
	mf, err := h.find(r.Context(), id, ident)
	if err != nil {
		h.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	h.gridPage(w, r, id, "edit", mf)
}

// manifestName is the name parameter (name or manifest[name]).
func manifestName(r *http.Request) (string, bool) {
	p := params(r, "manifest")
	v, ok := p["name"]
	if !ok || len(v) == 0 {
		return "", false
	}
	return strings.TrimSpace(v[len(v)-1]), true
}

// Create is ManifestController#create.
func (h *ManifestHandler) Create(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ctx := r.Context()
	name, _ := manifestName(r)
	if name == "" {
		name = data.DefaultManifestName(time.Now())
	}
	uid := id.ID()
	mf, err := h.model().Create(ctx, name, &uid)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	if web.IsXHR(r) || web.Format(r) == web.FormatJSON {
		_ = web.JSON(w, http.StatusOK, manifestview.RecordJSON(mf))
		return
	}
	h.postSuccess(w, r, http.StatusOK, h.postRedirect(r, paths.ManifestIndex()), data.ManifestLabel(mf))
}

// Update is ManifestController#update (the HTML fallback is the manifest
// edit menu; Rails used the organization edit menu by mistake).
func (h *ManifestHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ctx := r.Context()
	mf, err := h.find(ctx, id, chi.URLParam(r, "id"))
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	if name, ok := manifestName(r); ok && name != "" {
		mf.Name = &name
	}
	if mf, err = h.model().Update(ctx, mf, true); err != nil {
		h.postError(w, r, err, "")
		return
	}
	if web.IsXHR(r) || web.Format(r) == web.FormatJSON {
		_ = web.JSON(w, http.StatusOK, manifestview.RecordJSON(mf))
		return
	}
	h.postSuccess(w, r, http.StatusOK, h.postRedirect(r, paths.EditSelectManifest()), data.ManifestLabel(mf))
}

// Delete is ManifestController#delete (HTML only).
func (h *ManifestHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ident := manifestIdent(r)
	if ident == "" {
		h.Redirector.Redirect(w, r, paths.DeleteSelectManifest(), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "manifest/delete")
		return
	}
	ctx := r.Context()
	var rows []*manifestview.Row
	for _, one := range strings.Split(ident, ",") {
		mf, err := h.find(ctx, id, strings.TrimSpace(one))
		if err != nil {
			h.failurePage(w, r, err, http.StatusNotFound)
			return
		}
		rows = append(rows, h.row(ctx, id, mf))
	}
	name := ""
	if len(rows) == 1 {
		name = `"` + data.ManifestLabel(rows[0].M) + `"`
	}
	in := manifestview.DeleteInput{Rows: rows, Action: paths.DestroyManifest(ident), CSRF: h.Layout.CSRF.Token(r)}
	h.page(w, r, http.StatusOK, id, h.m.Views.Title("manifest", "delete", map[string]any{"name": name}), h.m.Views.Delete(id, in), "")
}

// Destroy is ManifestController#destroy: each named manifest the viewer
// may remove (owner, organization manager or administrator) is deleted
// with its items.
func (h *ManifestHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ctx := r.Context()
	var names []string
	var failed []string
	for _, ident := range strings.Split(chi.URLParam(r, "id"), ",") {
		ident = strings.TrimSpace(ident)
		mf, err := h.model().Get(ctx, ident)
		if err != nil || !h.manifestAccess(ctx, id, mf, true) {
			failed = append(failed, ident)
			continue
		}
		if err := h.model().Delete(ctx, mf); err != nil {
			h.postError(w, r, err, "")
			return
		}
		names = append(names, data.ManifestLabel(mf))
	}
	redirect := h.postRedirect(r, paths.DeleteSelectManifest())
	if len(names) == 0 && len(failed) > 0 {
		err := errAccessDenied{msg: authz.UnauthorizedMessage(h.Store, "destroy", authz.Manifest)}
		if web.IsXHR(r) || !htmlFormat(r) {
			h.postError(w, r, err, "")
			return
		}
		h.flashFailure(r, h.scope, "destroy", err.Error())
		h.Redirector.Redirect(w, r, redirect, http.StatusSeeOther)
		return
	}
	h.postSuccess(w, r, http.StatusOK, redirect, names...)
}

// Save is ManifestController#save (POST /manifest/save/:id, XHR): the
// pending changes are kept.
func (h *ManifestHandler) Save(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ctx := r.Context()
	mf, err := h.find(ctx, id, chi.URLParam(r, "id"))
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	if err := h.model().SaveChanges(ctx, mf); err != nil {
		w.Header().Set("X-Flash-Message", err.Error())
		if web.IsXHR(r) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		errorBody(w, r, http.StatusBadRequest, "error", err.Error())
		return
	}
	items, err := h.Models.ManifestItems.List(ctx, data.ItemQuery{Manifest: mf.ID})
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	_ = web.JSON(w, http.StatusOK, rec.NewMap().Set("items", data.ItemsHash(items, data.ItemSaveCols)))
}

// Cancel is ManifestController#cancel: the changes since the last save are
// discarded (a manifest that was never saved is removed).
func (h *ManifestHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ctx := r.Context()
	mf, err := h.find(ctx, id, chi.URLParam(r, "id"))
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	if _, err := h.model().CancelChanges(ctx, mf); err != nil {
		h.postError(w, r, err, "")
		return
	}
	if web.IsXHR(r) || web.Format(r) == web.FormatJSON {
		_ = web.JSON(w, http.StatusOK, manifestview.RecordJSON(mf))
		return
	}
	h.Redirector.Redirect(w, r, h.postRedirect(r, paths.ManifestIndex()), http.StatusFound)
}

// Remit is ManifestController#remit (HTML only): the submission page.
func (h *ManifestHandler) Remit(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ident := manifestIdent(r)
	if ident == "" {
		h.Redirector.Redirect(w, r, paths.RemitSelectManifest(), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "manifest/remit")
		return
	}
	ctx := r.Context()
	mf, err := h.find(ctx, id, ident)
	if err != nil {
		h.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	items, err := h.Models.ManifestItems.List(ctx, data.ItemQuery{Manifest: mf.ID, Active: true})
	if err != nil {
		h.errorResponse(w, r, err, paths.RemitSelectManifest())
		return
	}
	body := h.m.Views.Remit(manifestview.RemitInput{Manifest: mf, Items: items, Actions: h.actions(id, "remit")})
	h.page(w, r, http.StatusOK, id, h.m.Views.Title("manifest", "remit", nil), body, h.m.Views.MonitorModal())
}

// GetJobResult is ManifestController#get_job_result (and
// ToolController#get_job_result): a column (output by default; error or
// diagnostic with ?column=) of a job result, optionally reduced to the
// value at the path after the job id. Only the user who started the job
// receives it.
func (h *ManifestHandler) GetJobResult(w http.ResponseWriter, r *http.Request) {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return
	}
	if !id.Can("get_job_result", authz.ModelSubject(authz.Manifest)) {
		h.accessDenied(w, r, authz.UnauthorizedMessage(h.Store, "get_job_result", authz.Manifest))
		return
	}
	jobResult(w, r, h.Deps, id)
}

func jobResult(w http.ResponseWriter, r *http.Request, d *Deps, id *auth.Identity) {
	jobID := chi.URLParam(r, "job_id")
	column := r.URL.Query().Get("column")
	if column == "" {
		column = "output"
	}
	if !slices.Contains(data.JobResultColumns, column) {
		errorBody(w, r, http.StatusBadRequest, "error", "invalid column "+strconv.Quote(column))
		return
	}
	ctx := r.Context()
	owner, ok := jobs.JobOwner(ctx, d.Models, jobID)
	if !ok || owner != id.ID() {
		errorBody(w, r, http.StatusNotFound, "error", "job result not found")
		return
	}
	raw, err := d.Models.JobResults.Column(ctx, mustUUID(jobID), column)
	if err != nil && !errors.Is(err, data.ErrRecordNotFound) {
		errorBody(w, r, http.StatusNotFound, "error", "job result not found")
		return
	}
	out := digJSON(raw, chi.URLParam(r, "*"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(out) //nolint:gosec // G705: stored JSON served as application/json
}

func mustUUID(s string) (u pgUUID) {
	u, _ = data.ParseUUID(s)
	return u
}
