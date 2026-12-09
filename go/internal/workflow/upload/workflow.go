package upload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	recingest "github.com/idsproject/emma/internal/records/ingest"
	recupload "github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/services/ingest"
	"github.com/idsproject/emma/internal/storage"
)

// Options are the UploadWorkflow::Properties values (URL parameters over
// the configured defaults).
type Options struct {
	TitlePrefix     string
	ForceDelete     bool
	EmergencyDelete bool
	TruncateDelete  bool
	RepoRemove      bool
	BatchSize       int
}

// Deps are the services the workflow uses.
type Deps struct {
	Uploads data.UploadModel
	Storage *storage.Storage
	Ingest  *ingest.Client
	Store   *i18n.Store
	Logger  *slog.Logger
	// Formats are the DublinCoreFormat values.
	Formats []string
	// Deployed selects the default workflow role (system_wf deployed,
	// developer_wf otherwise) when there is no user.
	Deployed bool
	// MinSize and Strict are the file validation settings.
	MinSize int64
	Strict  bool
	// MissingTitle is Ingest MISSING_TITLE.
	MissingTitle string
}

// User is the workflow user.
type User struct {
	ID        int64
	Email     string
	Developer bool
}

// UploadResult is the outcome of storing an uploaded file in the cache
// (FileUploader.upload_response).
type UploadResult struct {
	// Status is the HTTP status of the upload endpoint response.
	Status int
	File   *storage.FileData
	// EmmaData is the metadata extracted from the file.
	EmmaData map[string]any
	// Message is the error message for a failed upload.
	Message string
}

// Uploader stores the request's file in the cache storage; it is called
// when the upload event enters :validating / :replacing.
type Uploader func(ctx context.Context) UploadResult

// Workflow is one UploadWorkflow::Single instance.
type Workflow struct {
	d       *Deps
	variant Variant
	role    Role
	user    *User
	opt     Options
	baseURL string

	record   *data.Upload
	existing *bool
	// state holds the workflow state until a record exists.
	state     State
	prevState State

	// Succeeded, Failures and Results are the workflow status
	// (Workflow::Base::Data).
	Succeeded []any
	Failures  []string
	Results   any

	// depth guards against runaway event recursion.
	depth int
}

// ErrNoTransition is Workflow::NoTransitionAllowed.
type ErrNoTransition struct {
	Event Event
	State State
}

func (e ErrNoTransition) Error() string {
	msg := fmt.Sprintf("There is no event %s defined for the %s state", e.Event, e.State)
	if e.Event == EvEdit {
		msg += ". (This may be open for editing already.)"
	}
	return msg
}

// Generate is UploadWorkflow::Single.generate: the variant comes from the
// requested variant, else the record's phase, else edit for a completed
// record and create otherwise (remove without a record).
func Generate(ctx context.Context, d *Deps, rec *data.Upload, variant Variant, user *User, opt Options, baseURL string, start State) *Workflow {
	if variant == "" {
		switch {
		case rec == nil:
			variant = Remove
		case rec.Phase != nil && *rec.Phase != "":
			variant = Variant(*rec.Phase)
		case rec.State != nil && *rec.State == string(Completed):
			variant = Edit
		default:
			variant = Create
		}
	}
	switch variant {
	case Create, Edit, Remove:
	default:
		variant = Create
	}
	w := &Workflow{d: d, variant: variant, user: user, opt: opt, baseURL: baseURL}
	w.role = w.wfRole()
	if rec != nil {
		w.setRecord(ctx, rec)
		if start == "" {
			if s := w.loadState(); s != "" {
				start = s
			} else {
				start = Starting
			}
		}
	}
	if start != "" && start != Starting {
		w.persistState(ctx, start)
	}
	return w
}

// wfRole is Workflow::Base::Roles#set_wf_role.
func (w *Workflow) wfRole() Role {
	switch {
	case w.user == nil && w.d.Deployed:
		return SystemRole
	case w.user == nil:
		return DeveloperRole
	case w.user.Developer:
		return DeveloperRole
	}
	return UserRole
}

// Variant returns the workflow variant.
func (w *Workflow) Variant() Variant { return w.variant }

// Record returns the workflow's record.
func (w *Workflow) Record() *data.Upload { return w.record }

// HasFailures is Workflow::Base::Data#failures?.
func (w *Workflow) HasFailures() bool { return len(w.Failures) > 0 }

// ready is Workflow::Base::Data#ready?.
func (w *Workflow) ready() bool { return len(w.Succeeded) > 0 && !w.HasFailures() }

func (w *Workflow) resetStatus() {
	w.Succeeded, w.Failures, w.Results = nil, nil, nil
}

// loadState is load_workflow_state: the record's state column, else the
// held state.
func (w *Workflow) loadState() State {
	if w.record != nil {
		col := w.variant.Column()
		if col == "state" {
			return State(strOf(w.record.State))
		}
		return State(strOf(w.record.EditState))
	}
	return w.state
}

// Current is the current state (the initial state when none is set).
func (w *Workflow) Current() State {
	s := w.loadState()
	if _, ok := TableFor(w.variant)[s]; !ok || s == "" {
		return Starting
	}
	return s
}

func strOf(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// persistState is persist_workflow_state: written directly to the record
// (update_column) or held until a record exists.
func (w *Workflow) persistState(ctx context.Context, s State) {
	if w.record != nil {
		w.setColumn(ctx, w.variant.Column(), string(s))
		return
	}
	w.state = s
}

func (w *Workflow) setColumn(ctx context.Context, col, v string) {
	var val any
	if v != "" {
		val = v
	}
	if err := w.d.Uploads.SetColumns(ctx, w.record, map[string]any{col: val}); err != nil {
		w.Failures = append(w.Failures, err.Error())
	}
}

// setPhase is set_workflow_phase.
func (w *Workflow) setPhase(ctx context.Context, phase string) {
	if w.record == nil || strOf(w.record.Phase) == phase {
		return
	}
	w.setColumn(ctx, "phase", phase)
}

// setRecord is the record part of Single::Data#set_data: the record's phase
// is set to the variant, and a held state is written to it.
func (w *Workflow) setRecord(ctx context.Context, rec *data.Upload) {
	w.record = rec
	existing := rec.ID != 0
	w.existing = &existing
	w.setPhase(ctx, string(w.variant))
	if w.state != "" {
		if w.loadState() != w.state {
			w.setColumn(ctx, w.variant.Column(), string(w.state))
		}
		w.state = ""
	}
}

// guard evaluates an event condition.
func (w *Workflow) guard(g Guard) bool {
	switch g {
	case Always:
		return true
	case Submitter:
		return HasRole(w.role, SubmitterRole)
	case Reviewer:
		return HasRole(w.role, ReviewerRole)
	case Admin:
		return HasRole(w.role, AdminRole)
	case Dev:
		return HasRole(w.role, DeveloperRole)
	case SysDebug, DevDebug:
		return false // DEBUG_WORKFLOW is off.
	case Complete:
		return HasRole(w.role, UserRole) && w.complete()
	}
	return false
}

// complete is Single::Data#complete?: a file is attached and the record is
// valid.
func (w *Workflow) complete() bool {
	if w.record == nil || data.FileData(w.record) == nil {
		return false
	}
	return len(w.d.Uploads.Validate(w.record, w.d.MinSize, w.d.Strict)) == 0
}

// Fire triggers an event (the "<event>!" methods): the first applicable
// transition of the current state is taken, the exit and entry actions are
// run, and failures are recorded instead of raised.
func (w *Workflow) Fire(ctx context.Context, ev Event, arg any) {
	w.depth++
	defer func() { w.depth-- }()
	if w.depth > 32 {
		w.Failures = append(w.Failures, "workflow recursion limit")
		return
	}
	from := w.Current()
	var tr *Transition
	for _, t := range TableFor(w.variant)[from] {
		if t.Event == ev && w.guard(t.Guard) {
			tr = &t
			break
		}
	}
	if tr == nil {
		if !w.HasFailures() {
			w.Failures = append(w.Failures, ErrNoTransition{Event: ev, State: from}.Error())
		}
		return
	}
	w.onExit(ctx, from, ev)
	w.persistState(ctx, tr.To)
	w.onEntry(ctx, tr.To, ev, arg)
}

// onExit is the on_<state>_exit methods.
func (w *Workflow) onExit(ctx context.Context, s State, ev Event) {
	if s == Starting && ev != EvStart {
		w.setPhase(ctx, string(w.variant))
	}
	if !hiddenStates[s] {
		w.prevState = s
	}
}

// onEntry is the on_<state>_entry methods.
func (w *Workflow) onEntry(ctx context.Context, s State, ev Event, arg any) {
	switch s {
	case Creating, Editing:
		if ev == EvReject {
			return
		}
		w.startSubmission(ctx, arg)
	case Validating, Replacing:
		w.uploadFile(ctx, arg)
		if !w.ready() {
			w.Fire(ctx, EvReject, nil)
		}
	case Submitting, Modifying:
		w.validateSubmission(ctx, arg)
		if w.ready() {
			w.Fire(ctx, EvAdvance, arg)
		} else {
			w.Fire(ctx, EvReject, nil)
		}
	case Submitted, Modified:
		// review_required? is always false.
		w.Fire(ctx, EvAdvance, arg)
	case Removing:
		w.validateRemoval(ctx, arg)
	case Removed:
		w.removeItems(ctx, arg, true)
		if w.ready() {
			w.Fire(ctx, EvAdvance, arg)
		} else {
			w.Fire(ctx, EvFail, arg)
		}
	case Scheduling:
		w.Fire(ctx, EvAdvance, arg) // auto_reviewable? is always false.
	case Assigning:
		w.Fire(ctx, EvAdvance, arg)
	case Approved:
		w.Fire(ctx, EvAdvance, arg)
	case Staging:
		w.finalizeSubmission(ctx)
		w.Fire(ctx, EvIndex, arg) // every submission is EMMA-native
	case Retrieved:
		w.Fire(ctx, EvAdvance, arg)
	case Indexing:
		w.indexUpdate(ctx)
		if w.ready() {
			w.Fire(ctx, EvAdvance, arg)
		} else {
			w.Fire(ctx, EvFail, arg)
		}
	case Indexed:
		w.Fire(ctx, EvAdvance, arg)
	case Canceled:
		w.cancelSubmission(ctx, arg)
	case Resuming:
		w.persistState(ctx, w.prevState)
	case Purged:
		w.setPhase(ctx, "purge")
	}
}

// ===========================================================================
// Results
// ===========================================================================

// ResultRecord is Single::Data#results for most states: the record.
func (w *Workflow) ResultRecord() *data.Upload {
	if r, ok := w.Results.(*data.Upload); ok {
		return r
	}
	return w.record
}

// ResultList returns the results as a list (removal states).
func (w *Workflow) ResultList() []any {
	if l, ok := w.Results.([]any); ok {
		return l
	}
	return nil
}

// ===========================================================================
// Record helpers
// ===========================================================================

// Params are workflow data: record fields and EMMA metadata from the
// request (UploadConcern#workflow_parameters).
type Params = recupload.Meta

func (w *Workflow) save(ctx context.Context) error {
	m := w.d.Uploads
	// before_save :promote_cached_file
	if w.d.Storage != nil {
		col := "file_data"
		f := data.FileData(w.record)
		if data.EditPhase(w.record) {
			if ef := data.EditFileData(w.record); ef != nil {
				col, f = "edit_file_data", ef
			}
		}
		if f != nil && f.Storage == storage.Cache {
			stored, err := w.d.Storage.Promote(ctx, *f)
			if err != nil {
				return err
			}
			s := stored.JSON()
			if col == "file_data" {
				w.record.FileData = &s
			} else {
				w.record.EditFileData = &s
			}
		}
	}
	var out *data.Upload
	var err error
	if w.record.ID == 0 {
		out, err = m.Insert(ctx, w.record)
	} else {
		out, err = m.Save(ctx, w.record)
	}
	if err != nil {
		return err
	}
	*w.record = *out
	return nil
}

// update is ActiveRecord#update with assign_attributes: validation
// failures are returned as messages and the record is not saved.
func (w *Workflow) update(ctx context.Context, fields *Params, mode data.AssignMode) []string {
	w.d.Uploads.Assign(ctx, w.record, fields, mode, w.baseURL)
	if errs := w.d.Uploads.Validate(w.record, w.d.MinSize, w.d.Strict); len(errs) > 0 {
		return errs
	}
	if err := w.save(ctx); err != nil {
		return []string{err.Error()}
	}
	return nil
}

// recordData is Single::Data#record_data: the workflow columns removed and
// the repository defaulting to EMMA (Upload::SELECT_REPO is false).
func recordData(p *Params) *Params {
	out := p.Clone()
	for _, k := range []string{"phase", "state", "edit_state"} {
		out.Delete(k)
	}
	if strings.TrimSpace(out.Str("repository")) == "" {
		out.Set("repository", data.DefaultRepository)
	}
	return out
}

func (w *Workflow) term(args map[string]any, path ...string) string {
	return w.d.Store.ConfigTerm(args, append([]string{"upload", "record"}, path...)...)
}

// setData is Single::Data#set_data for a hash (create or update).
func (w *Workflow) setData(ctx context.Context, p *Params) {
	w.resetStatus()
	if p == nil {
		p = recupload.NewMeta()
	}
	if w.record != nil {
		if errs := w.update(ctx, recordData(p), data.AssignUpdate); len(errs) > 0 {
			w.Failures = append(w.Failures, errs...)
		}
		return
	}
	opt := recordData(p)
	rec, failed := w.uploadEdit(ctx, opt)
	if rec == nil {
		rec, failed = w.uploadCreate(ctx, opt)
	}
	w.Failures = append(w.Failures, failed...)
	if rec != nil {
		w.setRecord(ctx, rec)
	}
}

// uploadEdit is UploadWorkflow::External#upload_edit (without indexing).
func (w *Workflow) uploadEdit(ctx context.Context, p *Params) (*data.Upload, []string) {
	id := p.Str("id")
	if id == "" {
		sid := p.Str("submission_id")
		if sid == "" {
			return nil, []string{w.term(nil, "not_created")}
		}
		if !recupload.ValidSID(sid) {
			return nil, []string{w.term(map[string]any{"sid": sid}, "invalid_sid")}
		}
		id = sid
	}
	rec, err := w.d.Uploads.Find(ctx, id)
	if err != nil {
		return nil, []string{w.term(map[string]any{"id": id}, "not_found")}
	}
	fields := p.Clone()
	fields.Delete("id")
	fields.Delete("submission_id")
	w.record = rec
	if errs := w.update(ctx, fields, data.AssignUpdate); len(errs) > 0 {
		return rec, errs
	}
	return rec, nil
}

// uploadCreate is UploadWorkflow::External#upload_create (db_insert of a
// new record with the title prefix).
func (w *Workflow) uploadCreate(ctx context.Context, p *Params) (*data.Upload, []string) {
	rec := &data.Upload{}
	fields := p.Clone()
	fields.Delete("id")
	w.d.Uploads.Assign(ctx, rec, fields, data.AssignInitializing, w.baseURL)
	if w.opt.TitlePrefix != "" {
		addTitlePrefix(w.d.Uploads, rec, w.opt.TitlePrefix)
	}
	w.record = rec
	if errs := w.d.Uploads.Validate(rec, w.d.MinSize, w.d.Strict); len(errs) > 0 {
		w.record = nil
		return nil, errs
	}
	if err := w.save(ctx); err != nil {
		w.record = nil
		return nil, []string{w.term(nil, "not_created")}
	}
	return rec, nil
}

var rePunctEnd = regexp.MustCompile(`[[:punct:]]\s*$`)

// addTitlePrefix is UploadWorkflow#add_title_prefix.
func addTitlePrefix(m data.UploadModel, rec *data.Upload, prefix string) {
	title := m.ActiveEmmaMetadata(rec).Str("dc_title")
	if title == "" {
		return
	}
	if !rePunctEnd.MatchString(prefix) {
		prefix += " - "
	}
	if !strings.HasSuffix(prefix, " ") {
		prefix += " "
	}
	if strings.HasPrefix(title, prefix) {
		return
	}
	upd := recupload.NewMeta()
	upd.Set("dc_title", prefix+title)
	m.ModifyActiveEmmaData(rec, upd)
}

// ===========================================================================
// Actions (UploadWorkflow::Single::Actions and the variants)
// ===========================================================================

// startSubmission is wf_start_submission (Edit: followed by begin_editing).
func (w *Workflow) startSubmission(ctx context.Context, arg any) {
	p, _ := arg.(*Params)
	if p == nil {
		p = recupload.NewMeta()
	}
	switch {
	case w.existing != nil && !*w.existing:
		w.setData(ctx, p)
	case w.existing != nil && *w.existing:
		w.resetRecord(ctx, p)
	default:
		w.setData(ctx, p)
	}
	if w.variant == Edit && w.record != nil {
		// Upload#begin_editing
		cols := map[string]any{"edit_file_data": nil}
		if w.record.EmmaData != nil {
			cols["edit_emma_data"] = *w.record.EmmaData
		} else {
			cols["edit_emma_data"] = nil
		}
		if err := w.d.Uploads.SetColumns(ctx, w.record, cols); err != nil {
			w.Failures = append(w.Failures, err.Error())
		}
	}
	w.Results = w.record
}

// resetRecord is Single::Data#reset_record.
func (w *Workflow) resetRecord(ctx context.Context, p *Params) {
	w.resetStatus()
	if w.record == nil {
		return
	}
	fields := p.Clone()
	for _, k := range []string{"id", "submission_id"} {
		fields.Delete(k)
	}
	w.d.Uploads.Assign(ctx, w.record, fields, data.AssignReset, w.baseURL)
	if err := w.save(ctx); err != nil {
		w.Failures = append(w.Failures, err.Error())
	}
}

// uploadFile is wf_upload_file: the upload result becomes the workflow
// results; the record's file data column is updated right away so that a
// canceled submission can remove the stored file.
func (w *Workflow) uploadFile(ctx context.Context, arg any) {
	up, _ := arg.(Uploader)
	var res UploadResult
	if up == nil {
		w.Failures = append(w.Failures, "missing env data")
		return
	}
	res = up(ctx)
	w.Results = res
	switch {
	case res.Status == 0:
		w.Failures = append(w.Failures, "missing env data")
	case res.Status != 200:
		w.Failures = append(w.Failures, "invalid file")
	case w.record == nil:
		w.Succeeded = append(w.Succeeded, "no record")
	case res.File == nil:
		w.Failures = append(w.Failures, "invalid file_data")
	default:
		w.Succeeded = append(w.Succeeded, w.record.ID)
		col := "file_data"
		if data.EditPhase(w.record) {
			col = "edit_file_data"
		}
		if err := w.d.Uploads.SetColumns(ctx, w.record, map[string]any{col: res.File.JSON()}); err != nil {
			w.Failures = append(w.Failures, err.Error())
		}
	}
}

// validateSubmission is wf_validate_submission (with submission_data).
func (w *Workflow) validateSubmission(ctx context.Context, arg any) {
	p, _ := arg.(*Params)
	if p == nil {
		p = recupload.NewMeta()
	}
	w.setData(ctx, p)
	if !w.HasFailures() && w.record != nil {
		w.Succeeded = append(w.Succeeded, w.record.ID)
	}
	w.Results = w.record
}

// finalizeSubmission is wf_finalize_submission (Edit: finish_editing).
func (w *Workflow) finalizeSubmission(ctx context.Context) {
	if w.variant == Remove {
		return
	}
	if w.record == nil {
		w.Failures = append(w.Failures, "NO RECORD - INTERNAL WORKFLOW ERROR")
		return
	}
	if w.variant == Edit {
		w.finishEditing(ctx)
	}
	w.Succeeded = []any{w.record}
}

// finishEditing is Upload#finish_editing.
func (w *Workflow) finishEditing(ctx context.Context) {
	rec := w.record
	upd := recupload.NewMeta()
	if rec.EditFileData != nil && *rec.EditFileData != "" && strOf(rec.EditFileData) != strOf(rec.FileData) {
		upd.Set("file_data", *rec.EditFileData)
	}
	if rec.EditEmmaData != nil && *rec.EditEmmaData != "" && strOf(rec.EditEmmaData) != strOf(rec.EmmaData) {
		upd.Set("emma_data", *rec.EditEmmaData)
	}
	if upd.Len() == 0 {
		return
	}
	if errs := w.update(ctx, upd, data.AssignFinishingEdit); len(errs) > 0 {
		w.Failures = append(w.Failures, errs...)
	}
}

// ingestSource returns the IngestionRecord source of a record.
func (w *Workflow) ingestSource(rec *data.Upload) recingest.Source {
	return recingest.Source{
		Meta:         w.d.Uploads.EmmaMetadata(rec),
		Repository:   strOf(rec.Repository),
		SubmissionID: strOf(rec.SubmissionID),
		Fmt:          strOf(rec.Fmt),
		UpdatedAt:    rec.UpdatedAt.UTC().Format("2006-01-02"),
	}
}

func (w *Workflow) ingestOptions() recingest.Options {
	return recingest.Options{
		MissingTitle:  w.d.MissingTitle,
		MetadataFmt:   w.d.Uploads.Naming.MetadataFmt,
		RetrievalLink: func(rid string) string { return w.d.Uploads.RetrievalLink(rid, "") },
	}
}

// indexUpdate is wf_index_update: add_to_index (create) or
// update_in_index (edit); removals were indexed already.
func (w *Workflow) indexUpdate(ctx context.Context) {
	if w.variant == Remove {
		return
	}
	if w.record == nil {
		w.Failures = append(w.Failures, "NO RECORD - INTERNAL WORKFLOW ERROR")
		return
	}
	err := w.d.Ingest.PutRecords(ctx, []*recingest.Record{recingest.New(w.ingestSource(w.record), w.ingestOptions())})
	if err == nil {
		w.Succeeded = []any{w.record}
		return
	}
	w.Succeeded = nil
	w.Failures = append(w.Failures, ingestFailures(err, w.record)...)
	if w.variant == Create {
		// add_to_index: a submission that could not be indexed is removed
		// (with its file); it has to be re-submitted.
		rec := w.record
		w.d.Uploads.DeleteStoredFiles(ctx, rec)
		if _, derr := w.d.Uploads.Delete(ctx, rec.ID); derr != nil {
			w.Failures = append(w.Failures, derr.Error())
		}
	}
}

// ingestFailures are process_ingest_errors messages (FlashPart lines).
func ingestFailures(err error, rec *data.Upload) []string {
	var ie *ingest.Error
	if errors.As(err, &ie) && len(ie.ByIndex) > 0 {
		var out []string
		for _, n := range sortedKeys(ie.ByIndex) {
			label := strOf(rec.SubmissionID)
			out = append(out, label+": "+ie.ByIndex[n])
		}
		return out
	}
	return []string{err.Error()}
}

func sortedKeys(m map[int]string) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// cancelSubmission is wf_cancel_submission: a new submission is removed
// (no index update); an edit is reset and its revert data restored.
func (w *Workflow) cancelSubmission(ctx context.Context, arg any) {
	p, _ := arg.(*Params)
	switch w.variant {
	case Create:
		if w.record == nil {
			return
		}
		w.removeItems(ctx, []string{strconv.FormatInt(w.record.ID, 10)}, false)
	case Edit:
		if p == nil {
			p = recupload.NewMeta()
		}
		w.resetRecord(ctx, p)
		if rev := recupload.DecodeMeta(p.Str("revert")); rev != nil {
			phase, state := rev.Str("phase"), rev.Str("state")
			if phase != "" {
				w.setPhase(ctx, phase)
			}
			if state != "" {
				w.persistState(ctx, State(state))
			}
			if phase != w.variant.Column() {
				w.setColumn(ctx, w.variant.Column(), "")
			}
		}
	}
}

// ===========================================================================
// Removal
// ===========================================================================

// Items converts the removal argument to identifiers.
func items(arg any) []string {
	switch x := arg.(type) {
	case []string:
		return x
	case string:
		return strings.Split(x, ",")
	}
	return nil
}

// validateRemoval is Remove#wf_validate_submission (wf_list_items): the
// records to remove; the first one gets the remove phase.
func (w *Workflow) validateRemoval(ctx context.Context, arg any) {
	w.resetStatus()
	ids, _ := w.d.expand(ctx, items(arg))
	fatal := !w.opt.ForceDelete || len(ids) <= 1
	for _, id := range ids {
		rec, err := w.d.Uploads.Find(ctx, id)
		switch {
		case err == nil:
			w.Succeeded = append(w.Succeeded, rec)
		case fatal:
			w.Failures = append(w.Failures, w.d.Store.ConfigTerm(map[string]any{"id": id}, "upload", "record", "not_found"))
		default:
			w.Failures = append(w.Failures, id)
		}
	}
	w.Results = w.Succeeded
	for _, s := range w.Succeeded {
		if rec, ok := s.(*data.Upload); ok {
			w.setRecord(ctx, rec)
			break
		}
	}
}

// removeItems is wf_remove_items (batch_upload_remove / upload_remove):
// the records are deleted with their files and, when index is set,
// removed from the index.
func (w *Workflow) removeItems(ctx context.Context, arg any, index bool) {
	ids, _ := w.d.expand(ctx, items(arg))
	var recs []*data.Upload
	var missing []string
	for _, id := range ids {
		rec, err := w.d.Uploads.Find(ctx, id)
		if err != nil {
			missing = append(missing, id)
			continue
		}
		recs = append(recs, rec)
	}
	var failed []string
	if !w.opt.ForceDelete {
		for _, id := range missing {
			failed = append(failed, w.d.Store.ConfigTerm(map[string]any{"id": id}, "upload", "record", "not_found"))
		}
		if len(failed) > 0 {
			w.Succeeded = nil
			w.Failures = append(w.Failures, failed...)
			w.Results = []any{}
			return
		}
	}
	var removed []*data.Upload
	for _, rec := range recs {
		ok, err := w.d.Uploads.Delete(ctx, rec.ID)
		if err != nil || !ok {
			w.Failures = append(w.Failures, data.MenuLabel(rec, "")+": "+w.d.Store.ConfigTerm(nil, "upload", "record", "not_removed"))
			continue
		}
		w.d.Uploads.DeleteStoredFiles(ctx, rec)
		removed = append(removed, rec)
	}
	var succeeded []any
	if index && len(removed) > 0 {
		var idents []recingest.Identifier
		for _, rec := range removed {
			idents = append(idents, recingest.IdentifiersFor(w.ingestSource(rec), w.d.Formats)...)
		}
		if err := w.d.Ingest.DeleteRecords(ctx, idents); err != nil {
			w.Failures = append(w.Failures, err.Error())
		} else {
			for _, rec := range removed {
				succeeded = append(succeeded, rec)
			}
		}
	} else {
		for _, rec := range removed {
			succeeded = append(succeeded, rec)
		}
	}
	if index && len(removed) == 0 && len(missing) > 0 {
		// Forced removal of identifiers without a database record: the
		// Rails application sent an empty request to the Ingest API.
		w.Failures = append(w.Failures, ingest.ErrNoInput.Error())
	}
	if w.HasFailures() {
		succeeded = nil
	}
	if w.opt.TruncateDelete && len(ids) > 0 && strings.Join(items(arg), ",") == "*" && !w.HasFailures() {
		_ = w.d.Uploads.Truncate(ctx)
	}
	w.Succeeded = succeeded
	w.Results = succeeded
}

// expand is Upload.expand_ids: comma lists, ranges ("3-7", "-3", "3-",
// "*", "$") and submission ids.
func (d *Deps) expand(ctx context.Context, list []string) ([]string, error) {
	var out []string
	var highest int64 = -1
	maxID := func() int64 {
		if highest < 0 {
			highest, _ = d.Uploads.MaxID(ctx)
		}
		return highest
	}
	add := func(lo, hi int64) {
		for i := max(lo, 1); i <= hi && len(out) < 100000; i++ {
			out = append(out, strconv.FormatInt(i, 10))
		}
	}
	for _, it := range list {
		it = strings.TrimSpace(it)
		switch {
		case it == "":
		case it == "*":
			add(1, maxID())
		case it == "$":
			out = append(out, strconv.FormatInt(maxID(), 10))
		case recupload.ValidSID(it):
			out = append(out, it)
		case isDigits(it):
			out = append(out, it)
		case strings.Contains(it, "-"):
			lo, hi, _ := strings.Cut(it, "-")
			l, h := int64(1), maxID()
			if lo != "" {
				l, _ = strconv.ParseInt(lo, 10, 64)
			}
			if hi != "" && hi != "*" && hi != "$" {
				h, _ = strconv.ParseInt(hi, 10, 64)
			}
			add(l, h)
		default:
			out = append(out, it)
		}
	}
	return out, nil
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
