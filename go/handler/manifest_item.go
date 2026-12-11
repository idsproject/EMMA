package handler

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/paths"
	recmanifest "github.com/idsproject/emma/internal/records/manifest"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/web"
)

type pgUUID = pgtype.UUID

// ManifestItemHandler translates ManifestItemController with
// ManifestItemConcern.
type ManifestItemHandler struct {
	crud
	m  *ManifestDeps
	mh *ManifestHandler
	up *UploadHandler
}

// NewManifestItemHandler returns the ManifestItemController handler.
func NewManifestItemHandler(d *Deps) *ManifestItemHandler {
	h := &ManifestItemHandler{crud: crud{Deps: d, scope: "manifest_item", builder: d.Manifests.ItemPages, fallback: paths.ManifestIndex()}, m: d.Manifests}
	h.mh = NewManifestHandler(d)
	if d.Uploads != nil {
		h.up = NewUploadHandler(d)
	}
	return h
}

// Routes registers the ManifestItemController routes. The bulk update
// endpoint also accepts POST (the Rails route did not, though the client
// may send it).
func (h *ManifestItemHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("new")).Get("/manifest_item/new/{manifest}", h.New)
	for _, m := range viaCreate {
		r.With(page("create")).Method(m, "/manifest_item/create/{manifest}", http.HandlerFunc(h.Create))
		r.With(page("bulk_create")).Method(m, "/manifest_item/bulk/create/{manifest}", http.HandlerFunc(h.BulkCreate))
		r.With(page("bulk_update")).Method(m, "/manifest_item/bulk/update/{manifest}", http.HandlerFunc(h.BulkUpdate))
	}
	for _, m := range []string{http.MethodPut, http.MethodPatch} {
		r.With(page("bulk_fields")).Method(m, "/manifest_item/bulk/fields/{manifest}", http.HandlerFunc(h.BulkFields))
	}
	r.With(page("edit")).Get("/manifest_item/edit/{manifest}/{id}", h.NoPage)
	for _, m := range []string{http.MethodPut, http.MethodPatch} {
		r.With(page("update")).Method(m, "/manifest_item/update/{manifest}/{id}", http.HandlerFunc(h.Update))
	}
	r.With(page("delete")).Get("/manifest_item/delete/{manifest}/{id}", h.NoPage)
	r.With(page("destroy")).Delete("/manifest_item/destroy/{manifest}/{id}", h.Destroy)
	r.With(page("bulk_new")).Get("/manifest_item/bulk/new/{manifest}", h.NoPage)
	r.With(page("bulk_edit")).Get("/manifest_item/bulk/edit/{manifest}", h.NoPage)
	r.With(page("bulk_delete")).Get("/manifest_item/bulk/delete/{manifest}", h.NoPage)
	r.With(page("bulk_destroy")).Delete("/manifest_item/bulk/destroy/{manifest}", h.BulkDestroy)
	r.With(page("start_edit")).Post("/manifest_item/start_edit/{id}", h.StartEdit)
	r.With(page("finish_edit")).Post("/manifest_item/finish_edit/{id}", h.FinishEdit)
	r.With(page("row_update")).Post("/manifest_item/row_update/{id}", h.RowUpdate)
	r.With(page("upload")).Post("/manifest_item/upload", h.Upload)
	r.With(page("show")).Get("/manifest_item/show/{manifest}/{id}", h.Show)
	r.With(page("show")).Get("/manifest_item/{manifest}/{id}", h.Show)
	r.With(page("index")).Get("/manifest_item/{manifest}", h.Index)
}

func (h *ManifestItemHandler) items() *data.ManifestItemModel { return h.Models.ManifestItems }

// prepare is authenticate_user! with authorize_resource (ManifestItem).
func (h *ManifestItemHandler) prepare(w http.ResponseWriter, r *http.Request) *auth.Identity {
	id := h.Guards.AuthenticateUser(w, r)
	if id == nil {
		return nil
	}
	action := web.RouteOf(r).Action
	if !id.Can(action, authz.ModelSubject(authz.ManifestItem)) {
		h.accessDenied(w, r, authz.UnauthorizedMessage(h.Store, action, authz.ManifestItem))
		return nil
	}
	return id
}

// manifest is the {manifest} route parameter's manifest (accessible to
// the viewer).
func (h *ManifestItemHandler) manifest(r *http.Request, id *auth.Identity) (*data.Manifest, error) {
	return h.mh.find(r.Context(), id, chi.URLParam(r, "manifest"))
}

// item is the {id} route parameter's item; its manifest must be accessible.
func (h *ManifestItemHandler) item(r *http.Request, id *auth.Identity) (*data.ManifestItem, error) {
	ident := chi.URLParam(r, "id")
	n, err := strconv.ParseInt(ident, 10, 64)
	if err != nil {
		return nil, msgError("Manifest item " + strconv.Quote(ident) + " not found")
	}
	ctx := r.Context()
	it, err := h.items().Get(ctx, n)
	if err != nil {
		return nil, msgError("Manifest item " + strconv.Quote(ident) + " not found")
	}
	if _, err := h.mh.find(ctx, id, data.UUIDString(it.ManifestID)); err != nil {
		return nil, msgError("Manifest item " + strconv.Quote(ident) + " not found")
	}
	return it, nil
}

// NoPage answers the item edit/delete and bulk new/edit/delete pages: the
// Rails application had no working templates for them (404 or 500); the
// grid editor is the editor.
func (h *ManifestItemHandler) NoPage(w http.ResponseWriter, r *http.Request) {
	if id := h.prepare(w, r); id == nil {
		return
	}
	h.missingTemplate(w, r, "manifest_item/"+web.RouteOf(r).Action)
}

// Index is ManifestItemController#index (GET /manifest_item/:manifest).
func (h *ManifestItemHandler) Index(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	format, ok := manifestFormat(w, r)
	if !ok {
		return
	}
	mf, err := h.manifest(r, id)
	if err != nil {
		h.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	ctx := r.Context()
	q := data.ItemQuery{Manifest: mf.ID}
	total, err := h.items().Count(ctx, q)
	if err != nil {
		h.errorResponse(w, r, err, paths.ManifestIndex())
		return
	}
	size := h.mh.itemPageSize()
	pageNum, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if pageNum < 1 {
		pageNum = 1
	}
	if format == web.FormatHTML || format == web.FormatAny {
		q.Limit, q.Offset = size, (pageNum-1)*size
	}
	items, err := h.items().List(ctx, q)
	if err != nil {
		h.errorResponse(w, r, err, paths.ManifestIndex())
		return
	}
	switch format {
	case web.FormatJSON, web.FormatXML:
		list := make([]any, 0, len(items))
		for i := range items {
			v := data.ItemShowValues(&items[i])
			if format == web.FormatXML {
				list = append(list, xmlItem(v))
			} else {
				list = append(list, v)
			}
		}
		body := itemsBody(list, total)
		if format == web.FormatXML {
			_ = web.XML(w, http.StatusOK, []byte(xmlDoc(body)))
			return
		}
		_ = web.JSON(w, http.StatusOK, body)
	default:
		name := data.ManifestLabel(mf)
		body := h.m.Views.ItemList(itemListInput(name, items, listPager(r, pageNum, size, len(items), total), h.mh.actions(id, "index")))
		h.mh.page(w, r, http.StatusOK, id, h.m.Views.Title("manifest_item", "index", map[string]any{"name": name}), body, "")
	}
}

// Show is ManifestItemController#show.
func (h *ManifestItemHandler) Show(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	format, ok := manifestFormat(w, r)
	if !ok {
		return
	}
	it, err := h.item(r, id)
	if err != nil {
		h.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	v := data.ItemShowValues(it)
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, rec.NewMap().Set("response", v))
	case web.FormatXML:
		_ = web.XML(w, http.StatusOK, []byte(xmlDoc(rec.NewMap().Set("response", xmlItem(v)))))
	default:
		h.mh.page(w, r, http.StatusOK, id, h.m.Views.Title("manifest_item", "show", nil), h.m.Views.ItemShow(it, h.mh.actions(id, "show")), "")
	}
}

// New is ManifestItemController#new (HTML only).
func (h *ManifestItemHandler) New(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "manifest_item/new")
		return
	}
	mf, err := h.manifest(r, id)
	if err != nil {
		h.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	title := h.m.Views.Title("manifest_item", "new", map[string]any{"name": data.ManifestLabel(mf)})
	h.mh.page(w, r, http.StatusOK, id, title, h.m.Views.ItemNew(mf, h.mh.actions(id, "new")), "")
}

// itemAttrs are the item parameters (manifest_item[...] or top level),
// without system keys; "name[]" lists are kept as lists.
func itemAttrs(r *http.Request) *recmanifest.Values {
	p := params(r, "manifest_item")
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := recmanifest.NewValues()
	for _, k := range keys {
		v := p[k]
		if slices.Contains(systemParams, k) || k == "id" || k == "authenticity_token" || len(v) == 0 {
			continue
		}
		if name, ok := strings.CutSuffix(k, "[]"); ok {
			out.Set(name, v)
			continue
		}
		out.Set(k, v[len(v)-1])
	}
	return out
}

func intAttr(attr *recmanifest.Values, key string) (int32, bool) {
	v, ok := attr.Get(key)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(asString(v)))
	if err != nil {
		return 0, false
	}
	return int32(n), true //nolint:gosec // row numbers
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []string:
		if len(x) > 0 {
			return x[len(x)-1]
		}
	}
	return ""
}

// Create is ManifestItemController#create (create_record): a new item
// (statuses evaluated) after the last row unless row is given.
func (h *ManifestItemHandler) Create(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	mf, err := h.manifest(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	ctx := r.Context()
	attr := itemAttrs(r)
	it := &data.ManifestItem{ManifestID: mf.ID}
	if row, ok := intAttr(attr, "row"); ok {
		it.Row = &row
	} else {
		last, _ := h.items().LastRow(ctx, mf.ID)
		row := last + 1
		it.Row = &row
	}
	delta, _ := intAttr(attr, "delta")
	it.Delta = &delta
	if err := h.items().Assign(it, attr, data.AssignOptions{Revalidate: true, Status: recmanifest.AllStatus}); err != nil {
		h.postError(w, r, err, "")
		return
	}
	if err := h.items().Insert(ctx, it); err != nil {
		h.postError(w, r, err, "")
		return
	}
	if web.IsXHR(r) || !htmlFormat(r) {
		_ = web.JSON(w, http.StatusCreated, data.ItemFields(it))
		return
	}
	h.postSuccess(w, r, http.StatusCreated, h.postRedirect(r, paths.ManifestItemIndex(data.ManifestID(mf))), strconv.FormatInt(it.ID, 10))
}

// updateRecord is ManifestItemConcern#update_record: the attributes
// normalized and assigned (revalidated), with updated_at kept when no
// edited field changed.
func (h *ManifestItemHandler) updateRecord(ctx context.Context, it *data.ManifestItem, attr *recmanifest.Values, st *recmanifest.StatusOptions, extra func(*data.ManifestItem)) error {
	before := *it
	opt := data.AssignOptions{}
	if st != nil {
		opt = data.AssignOptions{Revalidate: true, Status: *st}
	}
	if err := h.items().Assign(it, attr, opt); err != nil {
		return err
	}
	if extra != nil {
		extra(it)
	}
	keep := true
	for _, k := range attr.Keys() {
		if slices.Contains(data.ItemNonEditCols, k) || k == "field_error" {
			continue
		}
		ok, _ := data.ItemColumnInfo.Column(k)
		if !ok {
			continue
		}
		if !sameValue(data.ItemValue(&before, k), data.ItemValue(it, k)) {
			keep = false
			break
		}
	}
	if keep {
		it.UpdatedAt = before.UpdatedAt
	} else {
		it.UpdatedAt = time.Now().UTC()
	}
	return h.items().Write(ctx, it)
}

func sameValue(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

// Update is ManifestItemController#update.
func (h *ManifestItemHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	it, err := h.item(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	if err := h.updateRecord(r.Context(), it, itemAttrs(r), &recmanifest.AllStatus, nil); err != nil {
		h.postError(w, r, err, "")
		return
	}
	h.postSuccess(w, r, http.StatusOK, h.postRedirect(r, paths.ManifestItemIndex(data.UUIDString(it.ManifestID))), strconv.FormatInt(it.ID, 10))
}

// Destroy is ManifestItemController#destroy (the Rails action failed with
// an error).
func (h *ManifestItemHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	it, err := h.item(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	if err := h.items().Delete(r.Context(), it.ID); err != nil {
		h.postError(w, r, err, "")
		return
	}
	h.postSuccess(w, r, http.StatusOK, h.postRedirect(r, paths.ManifestItemIndex(data.UUIDString(it.ManifestID))), strconv.FormatInt(it.ID, 10))
}

// StartEdit is ManifestItemController#start_edit (XHR): the item is marked
// as being edited with a backup of its values (an unknown item is created).
func (h *ManifestItemHandler) StartEdit(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	attr := itemAttrs(r)
	it, err := h.item(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	edit := func(it *data.ManifestItem) {
		t := true
		it.Editing = &t
		if it.Backup == nil {
			it.Backup = data.ItemGetBackup(it)
		}
	}
	if err := h.updateRecord(r.Context(), it, attr, nil, edit); err != nil {
		h.postError(w, r, err, "")
		return
	}
	w.WriteHeader(http.StatusOK)
}

// editFlags are the status options of editing_update: the file status when
// file data is given, the data status when any data field is given.
func editFlags(attr *recmanifest.Values) recmanifest.StatusOptions {
	st := recmanifest.StatusOptions{Overwrite: true}
	for _, k := range attr.Keys() {
		switch {
		case k == "file_status" || k == "file_data":
			st.File = true
		case k == "data_status" || !slices.Contains(data.ItemRecordKeys, k):
			st.Data = true
		}
		if k == "ready_status" {
			st.Ready = true
		}
	}
	if st.File || st.Data {
		st.Ready = true
	}
	return st
}

// editResponse is the finish_edit / row_update body.
func editResponse(it *data.ManifestItem) *rec.Map {
	fields := data.ItemFields(it, "editing", "deleting", "last_lookup", "last_submit", "backup")
	items := rec.NewMap().Set(strconv.FormatInt(it.ID, 10), fields)
	// Manifest#pending_items_hash always answered an empty hash (it looked
	// the manifest up with Manifest.instance_for, which gives nil for a
	// record); the client relies on the other fields.
	return rec.NewMap().Set("response", rec.NewMap().Set("items", items).Set("pending", rec.NewMap()).Set("problems", rec.NewMap()))
}

// FinishEdit is ManifestItemController#finish_edit (XHR).
func (h *ManifestItemHandler) FinishEdit(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	attr := itemAttrs(r)
	it, err := h.item(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	st := editFlags(attr)
	done := func(it *data.ManifestItem) {
		f := false
		it.Editing = &f
	}
	if err := h.updateRecord(r.Context(), it, attr, &st, done); err != nil {
		h.postError(w, r, err, "")
		return
	}
	_ = web.JSON(w, http.StatusOK, editResponse(it))
}

// RowUpdate is ManifestItemController#row_update (XHR, the lookup modal's
// new values).
func (h *ManifestItemHandler) RowUpdate(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	attr := itemAttrs(r)
	it, err := h.item(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	st := editFlags(attr)
	if err := h.updateRecord(r.Context(), it, attr, &st, nil); err != nil {
		h.postError(w, r, err, "")
		return
	}
	_ = web.JSON(w, http.StatusOK, editResponse(it))
}

// ===========================================================================
// Bulk operations
// ===========================================================================

// errImportTooLarge / errImportRows are the import limit failures.
var (
	errImportTooLarge = msgError("The import data is too large")
	errImportFormat   = msgError("The import data could not be read")
)

// bulkParams reads the bulk request parameters. manifest-edit.js sends a
// form-encoded body with the header "Content-Type: multipart/form-data"
// (no boundary); such a body is read as a form. The body size is limited
// by MANIFEST_IMPORT_MAX_SIZE.
func (h *ManifestItemHandler) bulkParams(w http.ResponseWriter, r *http.Request) (url.Values, error) {
	limit := h.m.ImportMaxSize
	if limit <= 0 {
		limit = 10 << 20
	}
	out := url.Values{}
	for k, v := range r.URL.Query() {
		out[k] = v
	}
	body := http.MaxBytesReader(w, r.Body, limit+64<<10)
	ct, prm, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct == "multipart/form-data" && prm["boundary"] != "" {
		r.Body = body
		if err := r.ParseMultipartForm(8 << 20); err != nil { //nolint:gosec // G120: body bounded by MaxBytesReader above
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return nil, errImportTooLarge
			}
			return nil, errImportFormat
		}
		for k, v := range r.MultipartForm.Value {
			out[k] = v
		}
		for k, files := range r.MultipartForm.File {
			for _, fh := range files {
				f, err := fh.Open()
				if err != nil {
					return nil, errImportFormat
				}
				b, err := io.ReadAll(io.LimitReader(f, limit+1))
				_ = f.Close()
				if err != nil {
					return nil, errImportFormat
				}
				out[k] = append(out[k], string(b))
			}
		}
	} else {
		b, err := io.ReadAll(body)
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return nil, errImportTooLarge
			}
			return nil, errImportFormat
		}
		vals, err := url.ParseQuery(string(b))
		if err != nil {
			return nil, errImportFormat
		}
		for k, v := range vals {
			out[k] = v
		}
	}
	if d := first(out["data"]); int64(len(d)) > limit {
		return nil, errImportTooLarge
	}
	return out, nil
}

// rowError is a per-row import failure ("Row N: ...").
type rowError struct {
	row int
	msg string
}

func (e rowError) Error() string { return "Row " + strconv.Itoa(e.row) + ": " + e.msg }

// importRows parses CSV or JSON import data into attribute rows (the
// client sends the file contents; nothing is read from a URL or a server
// path).
func importRows(raw, typ string, maxRows int) ([]*recmanifest.Values, error) {
	raw = strings.TrimPrefix(raw, "\ufeff")
	if typ == "" {
		if t := strings.TrimSpace(raw); strings.HasPrefix(t, "[") || strings.HasPrefix(t, "{") {
			typ = "json"
		} else {
			typ = "csv"
		}
	}
	var rows []*recmanifest.Values
	switch typ {
	case "json":
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		var list []json.RawMessage
		if err := dec.Decode(&list); err != nil {
			var one json.RawMessage
			if json.Unmarshal([]byte(raw), &one) != nil {
				return nil, errImportFormat
			}
			list = []json.RawMessage{one}
		}
		for i, item := range list {
			if len(rows) >= maxRows {
				return nil, errImportRows(maxRows)
			}
			v, err := orderedObject(item)
			if err != nil {
				return nil, rowError{i + 1, "not an object"}
			}
			rows = append(rows, v)
		}
	default:
		cr := csv.NewReader(strings.NewReader(raw))
		cr.FieldsPerRecord = -1
		cr.LazyQuotes = true
		header, err := cr.Read()
		if err != nil {
			return nil, errImportFormat
		}
		for n := 1; ; n++ {
			rec, err := cr.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, rowError{n, "malformed CSV"}
			}
			if len(rows) >= maxRows {
				return nil, errImportRows(maxRows)
			}
			v := recmanifest.NewValues()
			for i, h := range header {
				if i < len(rec) {
					v.Set(strings.TrimSpace(h), rec[i])
				}
			}
			rows = append(rows, v)
		}
	}
	return rows, nil
}

type errRows int

func (e errRows) Error() string {
	return "The import data has more than " + strconv.Itoa(int(e)) + " rows"
}

func errImportRows(n int) error { return errRows(n) }

// orderedObject decodes a JSON object keeping its key order.
func orderedObject(raw json.RawMessage) (*recmanifest.Values, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, errImportFormat
	}
	v := recmanifest.NewValues()
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, errImportFormat
		}
		k, _ := kt.(string)
		var val any
		if err := dec.Decode(&val); err != nil {
			return nil, errImportFormat
		}
		if n, ok := val.(json.Number); ok {
			val = n.String()
		}
		v.Set(k, val)
	}
	return v, nil
}

// bulkFailure answers an import failure: 413 for an oversized body, 422
// for too many rows or a bad row, 400 otherwise (X-Flash-Message carries
// the message).
func (h *ManifestItemHandler) bulkFailure(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	var re rowError
	var rows errRows
	switch {
	case errors.Is(err, errImportTooLarge):
		status = http.StatusRequestEntityTooLarge
	case errors.As(err, &re), errors.As(err, &rows):
		status = http.StatusUnprocessableEntity
	}
	w.Header().Set("X-Flash-Message", err.Error())
	_ = web.JSON(w, status, map[string]string{"error": err.Error()})
}

// bulkImport is bulk_create / bulk_update: the imported rows inserted
// after (row, delta), or (update) merged into the items whose id is given.
func (h *ManifestItemHandler) bulkImport(w http.ResponseWriter, r *http.Request, update bool) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	mf, err := h.manifest(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	p, err := h.bulkParams(w, r)
	if err != nil {
		h.bulkFailure(w, err)
		return
	}
	maxRows := h.m.ImportMaxRows
	if maxRows <= 0 {
		maxRows = 1000
	}
	rows, err := importRows(first(p["data"]), first(p["type"]), maxRows)
	if err != nil {
		h.bulkFailure(w, err)
		return
	}
	ctx := r.Context()
	row64, _ := strconv.Atoi(first(p["row"]))
	delta64, _ := strconv.Atoi(first(p["delta"]))
	row, delta := int32(row64), int32(delta64) //nolint:gosec // row numbers
	var items []*data.ManifestItem
	now := time.Now().UTC()
	for i, attr := range rows {
		// import_transform! then bulk_item_data: the row is normalized
		// twice (the second pass sees the default repository, so an
		// imported repository value leaves no field error).
		opt := recmanifest.Options{Revalidate: true, Force: []string{"id"}}
		first := h.m.Norm.Normalize(attr, opt)
		if v, ok := first.Get("row"); ok && asString(v) != "" {
			if n, err := strconv.Atoi(asString(v)); err == nil {
				row = int32(n) //nolint:gosec // row numbers
			}
		}
		norm := h.m.Norm.Normalize(first, opt)
		it := &data.ManifestItem{ManifestID: mf.ID, CreatedAt: now, UpdatedAt: now}
		if update {
			if v, ok := norm.Get("id"); ok {
				n, _ := strconv.ParseInt(asString(v), 10, 64)
				if cur, err := h.items().Get(ctx, n); err == nil && cur.ManifestID == mf.ID {
					it = cur
					it.UpdatedAt = now
				}
			}
		}
		norm.Delete("id")
		if err := h.items().AssignNormalized(it, norm); err != nil {
			h.bulkFailure(w, rowError{i + 1, err.Error()})
			return
		}
		if it.ID == 0 {
			delta++
			r, d := row, delta
			it.Row, it.Delta = &r, &d
		}
		items = append(items, it)
	}
	if update {
		err = h.items().UpsertAll(ctx, items)
	} else {
		err = h.items().InsertAll(ctx, items)
	}
	if err != nil {
		h.bulkFailure(w, err)
		return
	}
	list := make([]any, 0, len(items))
	for _, it := range items {
		list = append(list, bulkItemFields(it))
	}
	_ = web.JSON(w, http.StatusOK, itemsBody(list, len(items)))
}

// bulkItemFields are the bulk response fields (file_data last).
func bulkItemFields(it *data.ManifestItem) *rec.Map {
	m := data.ItemFields(it, "file_data")
	m.Set("file_data", data.ItemValue(it, "file_data"))
	return m
}

// BulkCreate is ManifestItemController#bulk_create.
func (h *ManifestItemHandler) BulkCreate(w http.ResponseWriter, r *http.Request) {
	h.bulkImport(w, r, false)
}

// BulkUpdate is ManifestItemController#bulk_update (failing with a
// database error in the Rails application).
func (h *ManifestItemHandler) BulkUpdate(w http.ResponseWriter, r *http.Request) {
	h.bulkImport(w, r, true)
}

// BulkFields is ManifestItemController#bulk_fields: data[<id>][<field>]
// values written to the items (file_data from the uploader).
func (h *ManifestItemHandler) BulkFields(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	mf, err := h.manifest(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	p, err := h.bulkParams(w, r)
	if err != nil {
		h.bulkFailure(w, err)
		return
	}
	type change struct {
		field string
		path  []string
		value string
	}
	byItem := map[int64][]change{}
	var order []int64
	for k, v := range p {
		rest, ok := strings.CutPrefix(k, "data[")
		if !ok {
			continue
		}
		parts := strings.Split(strings.TrimSuffix(rest, "]"), "][")
		n, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || len(parts) < 2 {
			continue
		}
		if _, seen := byItem[n]; !seen {
			order = append(order, n)
		}
		byItem[n] = append(byItem[n], change{field: parts[1], path: parts[2:], value: first(v)})
	}
	slices.Sort(order)
	ctx := r.Context()
	list := []any{}
	for _, n := range order {
		it, err := h.items().Get(ctx, n)
		if err != nil || it.ManifestID != mf.ID {
			continue
		}
		attr := recmanifest.NewValues()
		nested := map[string]map[string]any{}
		for _, c := range byItem[n] {
			if len(c.path) == 0 {
				attr.Set(c.field, c.value)
				continue
			}
			if nested[c.field] == nil {
				nested[c.field] = map[string]any{}
			}
			var v any = c.value
			if num, err := strconv.ParseInt(c.value, 10, 64); err == nil {
				v = num
			}
			nested[c.field][c.path[0]] = v
		}
		for f, m := range nested {
			attr.Set(f, m)
		}
		st := editFlags(attr)
		if err := h.updateRecord(ctx, it, attr, &st, nil); err != nil {
			h.bulkFailure(w, err)
			return
		}
		list = append(list, rec.NewMap().Set("id", it.ID))
	}
	_ = web.JSON(w, http.StatusOK, itemsBody(list, len(list)))
}

// BulkDestroy is ManifestItemController#bulk_destroy: the items are marked
// for deletion (removed at the next save), or removed with commit.
func (h *ManifestItemHandler) BulkDestroy(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	mf, err := h.manifest(r, id)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	p, err := h.bulkParams(w, r)
	if err != nil {
		h.bulkFailure(w, err)
		return
	}
	var ids []int64
	for _, k := range []string{"ids[]", "ids", "id"} {
		for _, v := range p[k] {
			for _, s := range strings.Split(v, ",") {
				if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && !slices.Contains(ids, n) {
					ids = append(ids, n)
				}
			}
		}
	}
	ctx := r.Context()
	if commit := first(p["commit"]); commit == "true" || commit == "1" {
		err = h.items().DeleteIDs(ctx, mf.ID, ids)
	} else {
		err = h.items().MarkDeleting(ctx, mf.ID, ids)
	}
	if err != nil {
		h.bulkFailure(w, err)
		return
	}
	if ids == nil {
		ids = []int64{}
	}
	_ = web.JSON(w, http.StatusOK, rec.NewMap().Set("items", rec.NewMap().Set("list", ids)))
}

// Upload is ManifestItemController#upload (the grid's Uppy endpoint): the
// file is stored in the cache and (unless X-Update-FileData-Only) checked
// against the minimum size before the item's file_data is set.
func (h *ManifestItemHandler) Upload(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if h.up == nil {
		h.bulkFailure(w, msgError("Upload Failed"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.Config.Upload.MaxSize+multipartOverhead)
	if err := r.ParseMultipartForm(1 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) { //nolint:gosec // G120: body bounded by MaxBytesReader above
		h.bulkFailure(w, msgError("Upload Not Found"))
		return
	}
	n, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	ctx := r.Context()
	it, err := h.items().Get(ctx, n)
	if err == nil {
		if _, ferr := h.mh.find(ctx, id, data.UUIDString(it.ManifestID)); ferr != nil {
			err = ferr
		}
	}
	if err != nil {
		h.bulkFailure(w, msgError("Manifest item "+strconv.Quote(r.FormValue("id"))+" not found"))
		return
	}
	fh := r.MultipartForm.File["file"]
	if len(fh) == 0 {
		h.bulkFailure(w, msgError("Upload Not Found"))
		return
	}
	res := h.up.storeHeader(ctx, fh[0])
	if res.Status != http.StatusOK || res.File == nil {
		w.Header().Set("X-Flash-Message", res.Message)
		_ = web.JSON(w, res.Status, map[string]string{"message": res.Message})
		return
	}
	fdOnly := strings.EqualFold(r.Header.Get("X-Update-Filedata-Only"), "true")
	if !fdOnly && res.File.Metadata.Size < h.Config.Upload.MinSize {
		msg := data.FileTooSmallError{}.Error()
		w.Header().Set("X-Flash-Message", msg)
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	it.FileData = []byte(res.File.JSON())
	attr := recmanifest.NewValues().Set("file_data", json.RawMessage(it.FileData))
	st := editFlags(attr)
	h.items().Revalidate(it, st)
	it.UpdatedAt = time.Now().UTC()
	if err := h.items().Write(ctx, it); err != nil {
		h.bulkFailure(w, err)
		return
	}
	body := rec.NewMap().Set("id", res.File.ID).Set("storage", res.File.Storage).Set("metadata", rec.NewMap().
		Set("filename", res.File.Metadata.Filename).Set("size", res.File.Metadata.Size).Set("mime_type", res.File.Metadata.MimeType))
	emma := rec.NewMap()
	for _, k := range []string{"dc_format"} {
		if v, ok := res.EmmaData[k]; ok {
			emma.Set(k, v)
		}
	}
	body.Set("emma_data", emma)
	_ = web.JSON(w, http.StatusOK, body)
}
