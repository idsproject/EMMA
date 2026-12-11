package handler

import (
	"context"
	"errors"
	"html/template"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/fileformat"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/paths"
	recingest "github.com/idsproject/emma/internal/records/ingest"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/storage"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/layout"
	manifestview "github.com/idsproject/emma/internal/views/manifest"
	uploadview "github.com/idsproject/emma/internal/views/upload"
	"github.com/idsproject/emma/internal/web"
	wf "github.com/idsproject/emma/internal/workflow/upload"
)

func secondsDuration(n int) time.Duration {
	if n <= 0 {
		n = 3600
	}
	return time.Duration(n) * time.Second
}

// workflow is UploadConcern#wf_single: the workflow for the record (or for
// no record), fired with event; failures become a SubmitError named after
// the controller method.
func (h *UploadHandler) workflow(r *http.Request, id *auth.Identity, u *data.Upload, variant wf.Variant, start wf.State, ev wf.Event, arg any) (*wf.Workflow, error) {
	w := wf.Generate(r.Context(), h.u.Workflow, u, variant, wfUser(id), h.wfOptions(), gateway.BaseURL(r), start)
	w.Fire(r.Context(), ev, arg)
	if w.HasFailures() {
		return w, errSubmit{msg: strings.Join(w.Failures, "; ")}
	}
	return w, nil
}

// recordFor finds the record named by db_id or the identifier ("" means
// none; a missing record is an error).
func (h *UploadHandler) recordFor(r *http.Request) (*data.Upload, error) {
	ident := dbID(r)
	if ident == "" {
		ident = uploadIdent(r)
	}
	if ident == "" {
		return nil, nil
	}
	u, err := h.find(r.Context(), ident)
	if err == nil && u == nil {
		err = msgError(h.Store.ConfigTerm(map[string]any{"id": ident}, "upload", "record", "not_found"))
	}
	return u, err
}

// authorizeItem is UploadConcern#authorize_item.
func (h *UploadHandler) authorizeItem(r *http.Request, id *auth.Identity, u *data.Upload) error {
	if id.Administrator() || h.authorizedSelfOrOrgManager(r.Context(), id, u) {
		return nil
	}
	return h.unauthorizedItem(r)
}

// formPage renders the new or edit form.
func (h *UploadHandler) formPage(w http.ResponseWriter, r *http.Request, id *auth.Identity, u *data.Upload, edit bool) {
	ctx := r.Context()
	m := h.model()
	row := h.row(ctx, id, u)
	row.Meta = m.ActiveEmmaMetadata(u)
	sid := strconv.FormatInt(u.ID, 10)
	in := uploadview.FormInput{
		Row: row, Edit: edit, CSRF: h.Layout.CSRF.Token(r), CancelURL: "javascript:history.back();",
		Redirect: redirectParam(r),
	}
	if in.Redirect == "" {
		in.Redirect = paths.Welcome()
	}
	if edit {
		in.URL = paths.UpdateUpload(sid)
	} else {
		in.URL = paths.CreateUpload() + "?id=" + sid
	}
	if id.Manager() || id.Administrator() {
		in.Submitters = h.submitters(ctx, id, u)
	}
	action := "new"
	var args map[string]any
	if edit {
		action = "edit"
		args = map[string]any{"name": `"` + uploadview.Filename(row) + `"`}
	}
	title := h.u.Views.Title(action, args)
	if h.Manifests != nil && h.Manifests.Views.Lookup {
		// The Lookup button and its modal (LookupModal) only when a lookup
		// service is enabled.
		in.Lookup = manifestview.LookupButton()
		opt := layout.Options{Title: title, PageControls: h.builder.PageControls(id, web.RouteOf(r).Action),
			Scripts: []string{"/assets/upload-status.js", manifestA11yScript}, Modals: h.Manifests.Views.LookupModal()}
		h.renderPage(w, r, http.StatusOK, opt, templ.Raw(string(h.u.Views.FormPage(id, in))))
		return
	}
	h.page(w, r, http.StatusOK, id, title, string(h.u.Views.FormPage(id, in)), "/assets/upload-status.js")
}

// submitters are the users a manager (or administrator) may name as the
// submitter: the organization's users (every user for administrators).
func (h *UploadHandler) submitters(ctx context.Context, id *auth.Identity, u *data.Upload) [][2]string {
	q := data.UserQuery{}
	if !id.Administrator() && id.Org != nil {
		oid := id.Org.ID
		q.OrgID = &oid
	}
	users, err := h.Models.Users.List(ctx, q)
	if err != nil {
		return nil
	}
	out := make([][2]string, 0, len(users))
	for i := range users {
		out = append(out, [2]string{strconv.FormatInt(users[i].ID, 10), users[i].Email})
	}
	return out
}

// New is UploadController#new.
func (h *UploadHandler) New(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "upload/new")
		return
	}
	var u *data.Upload
	if v := dbID(r); v != "" {
		var err error
		if u, err = h.find(r.Context(), v); err != nil {
			h.failurePage(w, r, err, http.StatusNotFound)
			return
		}
	}
	wkf, err := h.workflow(r, id, u, wf.Create, "", wf.EvCreate, h.workflowParameters(r, id))
	if err != nil || wkf.ResultRecord() == nil {
		if err == nil {
			err = msgError(h.Store.ConfigTerm(nil, "upload", "record", "not_created"))
		}
		h.failurePage(w, r, err, http.StatusBadRequest)
		return
	}
	h.formPage(w, r, id, wkf.ResultRecord(), false)
}

// Create is UploadController#create.
func (h *UploadHandler) Create(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	redir := h.postRedirect(r, "")
	u, err := h.recordFor(r)
	if err != nil {
		h.createError(w, r, nil, err, redir)
		return
	}
	if u != nil {
		if err := h.authorizeItem(r, id, u); err != nil {
			h.postError(w, r, err, redir)
			return
		}
	}
	wkf, err := h.workflow(r, id, u, "", "", wf.EvSubmit, h.workflowParameters(r, id))
	if err != nil {
		h.createError(w, r, wkf, err, redir)
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, data.MenuLabel(wkf.ResultRecord(), ""))
}

// submissionID is the submission id of a failed request: the workflow
// record's, else the submission_id parameter.
func (h *UploadHandler) submissionID(r *http.Request, wkf *wf.Workflow) string {
	if wkf != nil {
		if rec := wkf.Record(); rec != nil && rec.SubmissionID != nil {
			return *rec.SubmissionID
		}
	}
	return first(params(r, "upload")["submission_id"])
}

// logFailure logs a failed submission with the error text (emma-index's
// messages when indexing failed) and the submission id.
func (h *UploadHandler) logFailure(r *http.Request, wkf *wf.Workflow, err error) {
	h.logger(r).Warn("upload "+web.RouteOf(r).Action+" failed",
		"err", errorMessage(err), "submission_id", h.submissionID(r, wkf), "db_id", dbID(r))
}

// createError answers a failed create. HTML form submissions go back to
// the new-entry form with the failure flash, as a failed update returns
// to the edit form (the draft was removed if indexing failed, so the form
// starts a new one); other requests get post_response for the failure.
func (h *UploadHandler) createError(w http.ResponseWriter, r *http.Request, wkf *wf.Workflow, err error, redir string) {
	h.logFailure(r, wkf, err)
	if web.IsXHR(r) || !htmlFormat(r) {
		h.postError(w, r, err, redir)
		return
	}
	h.flashFailure(r, h.scope, web.RouteOf(r).Action, errorMessage(err))
	h.Redirector.Redirect(w, r, paths.NewUpload(), redirectStatus(r))
}

// Edit is UploadController#edit.
func (h *UploadHandler) Edit(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	if uploadIdent(r) == "" {
		h.Redirector.Redirect(w, r, paths.EditSelectUpload(), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "upload/edit")
		return
	}
	u, err := h.recordFor(r)
	if err == nil {
		err = h.authorizeItem(r, id, u)
	}
	if err != nil {
		h.errorResponse(w, r, err, "")
		return
	}
	wkf, err := h.workflow(r, id, u, wf.Edit, "", wf.EvEdit, h.workflowParameters(r, id))
	if err != nil {
		h.errorResponse(w, r, err, "")
		return
	}
	h.formPage(w, r, id, wkf.ResultRecord(), true)
}

// Update is UploadController#update.
func (h *UploadHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	redir := h.postRedirect(r, paths.EditSelectUpload())
	u, err := h.recordFor(r)
	if err == nil {
		err = h.authorizeItem(r, id, u)
	}
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	wkf, err := h.workflow(r, id, u, "", "", wf.EvSubmit, h.workflowParameters(r, id))
	if err != nil {
		h.logFailure(r, wkf, err)
		h.postError(w, r, err, "")
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, data.MenuLabel(wkf.ResultRecord(), ""))
}

// identifiers are the comma-separated record identifiers of the request.
func identifiers(r *http.Request) []string {
	var out []string
	for v := range strings.SplitSeq(uploadIdent(r), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Delete is UploadController#delete.
func (h *UploadHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	ids := identifiers(r)
	if len(ids) == 0 {
		h.Redirector.Redirect(w, r, paths.DeleteSelectUpload(), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "upload/delete")
		return
	}
	wkf, err := h.workflow(r, id, nil, wf.Remove, "", wf.EvRemove, ids)
	if err != nil {
		h.errorResponse(w, r, err, "")
		return
	}
	ctx := r.Context()
	var rows []*uploadview.Row
	var keys []string
	for _, it := range wkf.ResultList() {
		if u, ok := it.(*data.Upload); ok {
			rows = append(rows, h.row(ctx, id, u))
			keys = append(keys, strconv.FormatInt(u.ID, 10))
		}
	}
	in := uploadview.DeleteInput{
		Rows: rows, Action: paths.DestroyUpload(strings.Join(keys, ",")), CSRF: h.Layout.CSRF.Token(r),
		CancelURL: "javascript:history.back();",
		Notes:     map[string]any{"emma_administrator": h.Store.ConfigTerm(nil, "emma_administrator")},
	}
	name := ""
	if len(rows) == 1 {
		name = `"` + uploadview.Filename(rows[0]) + `"`
	}
	h.page(w, r, http.StatusOK, id, h.u.Views.Title("delete", map[string]any{"name": name}), string(h.u.Views.Delete(id, in)))
}

// Destroy is UploadController#destroy. Each existing record is checked
// with authorized_self_or_org_manager before anything is removed (the
// Rails application removed the records first and checked afterwards).
func (h *UploadHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	redir := h.postRedirect(r, paths.DeleteSelectUpload())
	ids := identifiers(r)
	ctx := r.Context()
	for _, ident := range ids {
		if u, _ := h.find(ctx, ident); u != nil && !h.authorizedSelfOrOrgManager(ctx, id, u) {
			h.postError(w, r, h.unauthorizedItem(r), "")
			return
		}
	}
	wkf, err := h.workflow(r, id, nil, wf.Remove, wf.Removing, wf.EvSubmit, ids)
	if err != nil {
		h.postError(w, r, err, redir)
		return
	}
	var names []string
	for _, it := range wkf.ResultList() {
		if u, ok := it.(*data.Upload); ok {
			names = append(names, data.MenuLabel(u, ""))
		}
	}
	if len(names) == 0 {
		h.postError(w, r, errSubmit{msg: h.Store.ConfigTerm(nil, "upload", "record", "not_found")}, redir)
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, names...)
}

// recordResponse renders a record as JSON or XML (renew, reedit).
func (h *UploadHandler) recordResponse(w http.ResponseWriter, r *http.Request, u *data.Upload) {
	if web.Format(r) == web.FormatXML {
		doc := rec.MakeXML(rec.NewMap().Set("upload", uploadview.RecordXML(u, nil)))
		_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+doc+"\n"))
		return
	}
	_ = web.JSON(w, http.StatusOK, uploadview.RecordJSON(u, nil))
}

// Renew is UploadController#renew: a new record for the form (JSON).
func (h *UploadHandler) Renew(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	wkf, err := h.workflow(r, id, nil, wf.Create, "", wf.EvCreate, h.workflowParameters(r, id))
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	h.recordResponse(w, r, wkf.ResultRecord())
}

// Reedit is UploadController#reedit: the record re-opened for editing.
func (h *UploadHandler) Reedit(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	u, err := h.recordFor(r)
	if err == nil && u == nil {
		err = msgError(h.Store.ConfigTerm(nil, "upload", "record", "not_found"))
	}
	if err == nil {
		err = h.authorizeItem(r, id, u)
	}
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	wkf, err := h.workflow(r, id, u, wf.Edit, "", wf.EvEdit, h.workflowParameters(r, id))
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	h.recordResponse(w, r, wkf.ResultRecord())
}

// Cancel is UploadController#cancel: GET redirects to params[:redirect]
// (or the index); other methods answer 200.
func (h *UploadHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id := h.prepare(w, r)
	if id == nil {
		return
	}
	get := r.Method == http.MethodGet
	u, err := h.recordFor(r)
	if err == nil && u != nil {
		err = h.authorizeItem(r, id, u)
	}
	if err == nil {
		_, err = h.workflow(r, id, u, "", "", wf.EvCancel, h.workflowParameters(r, id))
	}
	if err != nil {
		if get {
			h.failurePage(w, r, err, http.StatusNotFound)
		} else {
			h.postError(w, r, err, "")
		}
		return
	}
	if get {
		target := redirectParam(r)
		if target == "" {
			target = paths.UploadIndex()
		}
		h.Redirector.Redirect(w, r, target, http.StatusFound)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// ===========================================================================
// Uppy upload endpoint
// ===========================================================================

// multipartOverhead allows for the multipart framing beyond the file.
const multipartOverhead = 1 << 20

// Messages of the upload endpoint failures shown by the uploader.
const (
	msgFormExpired  = "This form has expired. Please reload the page."
	msgSessionEnded = "Your session has ended. Please sign in again, then reload the page."
)

// uploadError is the endpoint error body.
func uploadError(status int, msg string) wf.UploadResult {
	return wf.UploadResult{Status: status, Message: msg}
}

// receiveFile streams the "file" part of the request into cache storage
// (Shrine upload_endpoint): the part is spooled to a temporary file with
// the UPLOAD_MAX_SIZE limit (413 beyond it), its MIME type is taken from
// the file extension or the part header, and the EMMA metadata is
// extracted. The client file name is kept only as metadata.filename.
func (h *UploadHandler) receiveFile(w http.ResponseWriter, r *http.Request) wf.Uploader {
	return func(ctx context.Context) wf.UploadResult {
		limit := h.Config.Upload.MaxSize
		r.Body = http.MaxBytesReader(w, r.Body, limit+multipartOverhead)
		mr, err := r.MultipartReader()
		if err != nil {
			return uploadError(http.StatusBadRequest, "Upload Not Found")
		}
		for {
			part, err := mr.NextPart()
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return uploadError(http.StatusRequestEntityTooLarge, "Upload Too Large")
			}
			if err != nil {
				return uploadError(http.StatusBadRequest, "Upload Not Found")
			}
			if part.FormName() != "file" {
				_ = part.Close()
				continue
			}
			res := h.storePart(ctx, part, limit)
			_ = part.Close()
			return res
		}
	}
}

func (h *UploadHandler) storePart(ctx context.Context, part *multipart.Part, limit int64) wf.UploadResult {
	return h.storeReader(ctx, part, part.FileName(), part.Header.Get("Content-Type"), limit)
}

// storeReader stores an uploaded file (its client file name and content
// type) in the cache after the size and format checks.
func (h *UploadHandler) storeReader(ctx context.Context, part io.Reader, filename, contentType string, limit int64) wf.UploadResult {
	name := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	if name == "." || name == "/" {
		name = ""
	}
	ctype := ""
	if v := contentType; v != "" {
		ctype, _, _ = mime.ParseMediaType(v)
	}
	tmp, err := os.CreateTemp("", "emma-upload-*")
	if err != nil {
		return uploadError(http.StatusInternalServerError, "Upload Failed")
	}
	defer func() { _ = tmp.Close(); _ = os.Remove(tmp.Name()) }()
	n, err := io.Copy(tmp, io.LimitReader(part, limit+1))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig) || n > limit:
		return uploadError(http.StatusRequestEntityTooLarge, "Upload Too Large")
	case err != nil:
		return uploadError(http.StatusBadRequest, "Upload Failed")
	}
	naming := h.model().Naming
	ext := fileformat.Extension(name)
	if ctype == "" || ctype == "application/octet-stream" {
		buf := make([]byte, 512)
		k, _ := tmp.ReadAt(buf, 0)
		ctype, _, _ = mime.ParseMediaType(http.DetectContentType(buf[:k]))
	}
	mt := naming.MimeType(ext, ctype)
	emma, err := naming.EmmaMetadata(ext, mt, tmp, n, h.Config.Upload.StrictFormats)
	if err != nil {
		return uploadError(http.StatusBadRequest, err.Error())
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return uploadError(http.StatusInternalServerError, "Upload Failed")
	}
	fd, err := h.u.Workflow.Storage.Upload(ctx, tmp, storage.Metadata{Filename: name, Size: n, MimeType: mt})
	if err != nil {
		h.Logger.Error("upload storage", "err", err)
		return uploadError(http.StatusInternalServerError, "Upload Failed")
	}
	return wf.UploadResult{Status: http.StatusOK, File: &fd, EmmaData: emma}
}

// Upload is UploadController#upload (POST /upload/upload, the Uppy
// XHRUpload endpoint). TODO(Q1): gateway request size and timeout limits
// for large uploads.
func (h *UploadHandler) Upload(w http.ResponseWriter, r *http.Request) {
	// The Uppy uploader shows the "message" of a failure response
	// (shared/uploader.js _xhrBeforeRequest), so this endpoint never
	// redirects (the XHR would follow the redirect to an HTML page and
	// Uppy would report its own JSON parsing error) and every failure is
	// a plain sentence.
	w.Header().Set("Cache-Control", "no-store")
	fail := func(status int, msg string, err error) {
		h.logger(r).Warn("upload file failed", "status", status, "err", err, "db_id", dbID(r))
		_ = web.JSON(w, status, map[string]string{"message": msg})
	}
	id := auth.IdentityOf(r)
	if id == nil {
		fail(http.StatusUnauthorized, msgSessionEnded, nil)
		return
	}
	if !id.Can(web.RouteOf(r).Action, authz.ModelSubject(authz.Upload)) {
		fail(http.StatusForbidden, authz.UnauthorizedMessage(h.Store, web.RouteOf(r).Action, authz.Upload), nil)
		return
	}
	// authenticate_user! (an inactive account is signed out).
	if id = h.prepare(w, r); id == nil {
		return
	}
	u, err := h.recordFor(r)
	if err != nil {
		// The draft entry named by the form no longer exists (canceled
		// when the page was left, or removed after a failed submission).
		fail(http.StatusNotFound, msgFormExpired, err)
		return
	}
	if u != nil {
		if err := h.authorizeItem(r, id, u); err != nil {
			fail(http.StatusForbidden, err.Error(), err)
			return
		}
	}
	wkf, err := h.workflow(r, id, u, "", "", wf.EvUpload, h.receiveFile(w, r))
	res, _ := wkf.Results.(wf.UploadResult)
	if res.Status != 0 && res.Status != http.StatusOK {
		fail(res.Status, res.Message, err)
		return
	}
	if err != nil {
		if u != nil && slices.ContainsFunc(wkf.Failures, func(f string) bool { return strings.HasPrefix(f, "There is no event ") }) {
			// The draft is no longer waiting for a file (submitted or
			// canceled in another window): wf.ErrNoTransition.
			fail(http.StatusConflict, msgFormExpired, err)
			return
		}
		fail(http.StatusConflict, err.Error(), err)
		return
	}
	body := rec.NewMap()
	if res.File != nil {
		body.Set("id", res.File.ID).Set("storage", res.File.Storage).Set("metadata", rec.NewMap().
			Set("filename", res.File.Metadata.Filename).Set("size", res.File.Metadata.Size).Set("mime_type", res.File.Metadata.MimeType))
	}
	emma := rec.NewMap()
	for _, k := range []string{"dc_format"} {
		if v, ok := res.EmmaData[k]; ok {
			emma.Set(k, v)
		}
	}
	body.Set("emma_data", emma)
	_ = web.JSON(w, http.StatusOK, body)
}

// streamFile sends a stored file (local file system storage).
func (h *UploadHandler) streamFile(w http.ResponseWriter, r *http.Request, st *storage.Storage, fd storage.FileData) {
	rc, err := st.Open(r.Context(), fd)
	if err != nil {
		h.postError(w, r, err, "")
		return
	}
	defer rc.Close()
	ct := fd.Metadata.MimeType
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	if fd.Metadata.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(fd.Metadata.Size, 10))
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fd.Metadata.Filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, rc); err != nil {
		h.logger(r).Warn("download stream", "err", err)
	}
}

// ===========================================================================
// bulk_reindex
// ===========================================================================

// BulkReindex is UploadController#bulk_reindex (administrators): the
// completed EMMA-native submissions (or those identified) are sent to the
// index again in REINDEX_BATCH_SIZE batches.
func (h *UploadHandler) BulkReindex(w http.ResponseWriter, r *http.Request) {
	id := h.Guards.AuthenticateAdmin(w, r, "")
	if id == nil {
		return
	}
	format, ok := uploadFormat(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	m := h.model()
	q := data.UploadQuery{Repository: data.DefaultRepository, States: []string{"completed"}, EditStates: []string{"completed"}, Sort: []data.SortKey{{Column: "id"}}}
	for _, ident := range identifiers(r) {
		if n, err := strconv.ParseInt(ident, 10, 64); err == nil {
			q.IDs = append(q.IDs, n)
		} else {
			q.SIDs = append(q.SIDs, ident)
		}
	}
	list, err := m.List(ctx, q)
	if err != nil {
		h.failurePage(w, r, err, http.StatusBadRequest)
		return
	}
	size := h.Config.Upload.ReindexBatchSize
	if n, err := strconv.Atoi(r.URL.Query().Get("size")); err == nil && n > 0 {
		size = n
	}
	if size <= 0 {
		size = 100
	}
	wd := h.u.Workflow
	opt := recingest.Options{MissingTitle: wd.MissingTitle, MetadataFmt: m.Naming.MetadataFmt,
		RetrievalLink: func(rid string) string { return m.RetrievalLink(rid, "") }}
	var done, failed []string
	for start := 0; start < len(list); start += size {
		end := min(start+size, len(list))
		var batch []*recingest.Record
		var sids []string
		for i := start; i < end; i++ {
			u := &list[i]
			batch = append(batch, recingest.New(recingest.Source{Meta: m.EmmaMetadata(u), Repository: derefStr(u.Repository),
				SubmissionID: derefStr(u.SubmissionID), Fmt: derefStr(u.Fmt), UpdatedAt: u.UpdatedAt.UTC().Format("2006-01-02")}, opt))
			sids = append(sids, derefStr(u.SubmissionID))
		}
		if err := wd.Ingest.PutRecords(ctx, batch); err != nil {
			failed = append(failed, err.Error())
		} else {
			done = append(done, sids...)
		}
	}
	if len(failed) > 0 {
		h.failurePage(w, r, errSubmit{msg: strings.Join(failed, "; ")}, http.StatusBadRequest)
		return
	}
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, map[string]any{"list": done})
	case web.FormatXML:
		doc := rec.MakeXML(rec.NewMap().Set("list", done))
		_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+doc+"\n"))
	default:
		title := h.u.Views.Title("bulk_reindex", nil)
		parts := []template.HTML{uploadview.PlainHeading(title)}
		for _, s := range done {
			parts = append(parts, htmlx.El("p", nil, htmlx.Text(s)))
		}
		h.page(w, r, http.StatusOK, id, title, string(htmlx.Join("\n", parts...)))
	}
}
