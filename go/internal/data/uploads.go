package data

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
	"github.com/idsproject/emma/internal/fileformat"
	"github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/storage"
)

// Upload is a row of the "uploads" table (app/models/upload.rb).
type Upload = dbgen.Upload

// Upload column groups (Upload::EmmaDataMethods).
var (
	// UploadDataColumns is DATA_COLUMNS.
	UploadDataColumns = []string{"file_data", "emma_data", "fmt", "ext", "user_id"}
	// UploadEditColumns is EDIT_COLUMNS.
	UploadEditColumns = []string{"edit_user", "edit_file_data", "edit_emma_data", "edited_at"}
	// UploadReviewColumns is REVIEW_COLUMNS.
	UploadReviewColumns = []string{"review_user", "review_success", "review_comment", "reviewed_at"}
	// UploadColumns are the uploads table columns in database order.
	UploadColumns = []string{
		"id", "file_data", "emma_data", "user_id", "repository", "submission_id", "fmt", "ext", "state",
		"created_at", "updated_at", "phase", "edit_state", "edit_user", "edit_file_data", "edit_emma_data",
		"edited_at", "review_user", "review_success", "review_comment", "reviewed_at",
	}
	// DefaultTimeNowFields is Record::EmmaData::DEFAULT_TIME_NOW_FIELDS.
	DefaultTimeNowFields = []string{
		"emma_lastRemediationDate", "emma_repositoryMetadataUpdateDate", "emma_repositoryUpdateDate",
		"rem_remediationDate",
	}
)

// DefaultRepository is EmmaRepository.default.
const DefaultRepository = "emma"

// UploadModel wraps the uploads table.
type UploadModel struct {
	DB *pgxpool.Pool
	// Cfg is the Upload field configuration; Groups the workflow and state
	// groups; Naming the file format tables.
	Cfg    *upload.Config
	Groups *upload.Groups
	Naming *fileformat.Naming
	// SIDs generates submission ids.
	SIDs *upload.SIDGenerator
	// Storage holds the uploaded files (Shrine); nil disables file
	// operations.
	Storage *storage.Storage
	// BaseURL is BULK_BASE_URL (PRODUCTION_URL), used for retrieval links
	// when no request base URL is given.
	BaseURL string
}

func (m UploadModel) q() (*dbgen.Queries, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	return dbgen.New(m.DB), nil
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ===========================================================================
// Upload::WorkflowMethods
// ===========================================================================

// EditPhase is Upload#edit_phase.
func EditPhase(u *Upload) bool { return str(u.Phase) == "edit" }

// StateColumn is Upload#state_column.
func StateColumn(u *Upload) string {
	if EditPhase(u) {
		return "edit_state"
	}
	return "state"
}

// ActiveState is Upload#active_state.
func ActiveState(u *Upload) string {
	if EditPhase(u) {
		return str(u.EditState)
	}
	return str(u.State)
}

// WorkflowGroup is Upload#workflow_group.
func (m UploadModel) WorkflowGroup(u *Upload) string { return m.Groups.WorkflowGroup(ActiveState(u)) }

// StateGroup is Upload#state_group.
func (m UploadModel) StateGroup(u *Upload) string { return m.Groups.StateGroup(ActiveState(u)) }

// Sealed is Upload#sealed?: not in a create, edit or remove step.
func (m UploadModel) Sealed(u *Upload) bool {
	switch m.WorkflowGroup(u) {
	case "create", "edit", "remove":
		return false
	}
	return true
}

// UploadCompleted is Upload#completed?.
func UploadCompleted(u *Upload) bool { return ActiveState(u) == "completed" }

// ExistingEntry is Upload#existing_entry?.
func ExistingEntry(u *Upload) bool {
	p := str(u.Phase)
	return (p != "" && p != "create") || ActiveState(u) == "completed"
}

// InProcess is Upload#in_process?.
func (m UploadModel) InProcess(u *Upload) bool {
	g := m.WorkflowGroup(u)
	return g == "submission" || g == "finalization"
}

// TimestampColumn is Upload#timestamp_column.
func (m UploadModel) TimestampColumn(u *Upload) string {
	switch {
	case m.WorkflowGroup(u) == "review":
		return "reviewed_at"
	case EditPhase(u):
		return "edited_at"
	}
	return "updated_at"
}

// ===========================================================================
// Upload::FileMethods
// ===========================================================================

// FileData is the parsed :file_data column (nil if blank).
func FileData(u *Upload) *storage.FileData { return storage.ParseFileData(str(u.FileData)) }

// EditFileData is the parsed :edit_file_data column.
func EditFileData(u *Upload) *storage.FileData { return storage.ParseFileData(str(u.EditFileData)) }

// ActiveFileData is Upload#active_attached_file.
func ActiveFileData(u *Upload) *storage.FileData {
	if EditPhase(u) {
		if f := EditFileData(u); f != nil {
			return f
		}
	}
	return FileData(u)
}

// Filename is Upload#filename.
func Filename(u *Upload) string {
	if f := FileData(u); f != nil {
		return f.Metadata.Filename
	}
	return ""
}

// ===========================================================================
// Upload::EmmaDataMethods
// ===========================================================================

// EmmaMetadata is Upload#emma_metadata (blank fields kept).
func (m UploadModel) EmmaMetadata(u *Upload) *upload.Meta {
	return m.Cfg.ParseEmmaData(upload.DecodeMeta(str(u.EmmaData)), true)
}

// EditEmmaMetadata is Upload#edit_emma_metadata.
func (m UploadModel) EditEmmaMetadata(u *Upload) *upload.Meta {
	return m.Cfg.ParseEmmaData(upload.DecodeMeta(str(u.EditEmmaData)), true)
}

// ActiveEmmaMetadata is Upload#active_emma_metadata.
func (m UploadModel) ActiveEmmaMetadata(u *Upload) *upload.Meta {
	if EditPhase(u) {
		return m.EditEmmaMetadata(u)
	}
	return m.EmmaMetadata(u)
}

// Label is Upload#label: the filename, else the title.
func (m UploadModel) Label(u *Upload) string {
	if f := Filename(u); f != "" {
		return f
	}
	return m.EmmaMetadata(u).Str("dc_title")
}

// MenuLabel is Upload#menu_label (Upload::RenderMethods#make_label): the
// submission id with the filename, else the given default.
func MenuLabel(u *Upload, missing string) string {
	label := str(u.SubmissionID)
	if !upload.ValidSID(label) {
		label = ""
	}
	file := Filename(u)
	switch {
	case label != "" && file != "":
		return label + " (" + file + ")"
	case label != "":
		return label
	case file != "":
		return file
	}
	return missing
}

// ===========================================================================
// Queries
// ===========================================================================

// Get returns an upload by id.
func (m UploadModel) Get(ctx context.Context, id int64) (*Upload, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	u, err := q.GetUpload(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

// LatestForSID is Upload.latest_for_sid.
func (m UploadModel) LatestForSID(ctx context.Context, sid string) (*Upload, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	u, err := q.LatestUploadForSID(ctx, &sid)
	if err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

// Find is Upload.find_record / Upload.instance_for: by database id
// (digits) or submission id.
func (m UploadModel) Find(ctx context.Context, ident string) (*Upload, error) {
	ident = strings.TrimSpace(ident)
	if upload.ValidSID(ident) {
		return m.LatestForSID(ctx, ident)
	}
	if id, ok := PositiveID(ident); ok {
		return m.Get(ctx, id)
	}
	return nil, ErrRecordNotFound
}

// MaxID returns the highest upload id.
func (m UploadModel) MaxID(ctx context.Context) (int64, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	return q.MaxUploadID(ctx)
}

// Insert adds a record (ActiveRecord save of a new record).
func (m UploadModel) Insert(ctx context.Context, u *Upload) (*Upload, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if u.CreatedAt.IsZero() {
		u.CreatedAt = now
	}
	if u.UpdatedAt.IsZero() {
		u.UpdatedAt = u.CreatedAt
	}
	out, err := q.CreateUpload(ctx, dbgen.CreateUploadParams{
		FileData: u.FileData, EmmaData: u.EmmaData, UserID: u.UserID, Repository: u.Repository,
		SubmissionID: u.SubmissionID, Fmt: u.Fmt, Ext: u.Ext, State: u.State, CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt, Phase: u.Phase, EditState: u.EditState, EditUser: u.EditUser,
		EditFileData: u.EditFileData, EditEmmaData: u.EditEmmaData, EditedAt: u.EditedAt,
		ReviewUser: u.ReviewUser, ReviewSuccess: u.ReviewSuccess, ReviewComment: u.ReviewComment,
		ReviewedAt: u.ReviewedAt,
	})
	if err != nil {
		return nil, fmt.Errorf("insert upload: %w", err)
	}
	return &out, nil
}

// Save writes every column of an existing record (ActiveRecord update;
// updated_at is set to the current time).
func (m UploadModel) Save(ctx context.Context, u *Upload) (*Upload, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	u.UpdatedAt = time.Now().UTC()
	out, err := q.UpdateUpload(ctx, dbgen.UpdateUploadParams{
		ID: u.ID, FileData: u.FileData, EmmaData: u.EmmaData, UserID: u.UserID, Repository: u.Repository,
		SubmissionID: u.SubmissionID, Fmt: u.Fmt, Ext: u.Ext, State: u.State, CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt, Phase: u.Phase, EditState: u.EditState, EditUser: u.EditUser,
		EditFileData: u.EditFileData, EditEmmaData: u.EditEmmaData, EditedAt: u.EditedAt,
		ReviewUser: u.ReviewUser, ReviewSuccess: u.ReviewSuccess, ReviewComment: u.ReviewComment,
		ReviewedAt: u.ReviewedAt,
	})
	if err != nil {
		return nil, notFound(err)
	}
	return &out, nil
}

// directColumns are the columns SetColumns may write.
var directColumns = map[string]bool{
	"state": true, "edit_state": true, "phase": true, "file_data": true, "edit_file_data": true,
	"edit_emma_data": true, "emma_data": true, "edit_user": true, "edited_at": true,
}

// SetColumns is update_column / update_columns (Upload#set_field_direct):
// a direct write that skips validations and leaves updated_at alone.
// Values are *string, string or nil.
func (m UploadModel) SetColumns(ctx context.Context, u *Upload, cols map[string]any) error {
	if u.ID == 0 {
		applyColumns(u, cols)
		return nil
	}
	if m.DB == nil {
		return ErrNoDatabase
	}
	var sets []string
	var args []any
	for _, c := range UploadColumns {
		v, ok := cols[c]
		if !ok {
			continue
		}
		if !directColumns[c] {
			return fmt.Errorf("set column %q: not allowed", c)
		}
		args = append(args, v)
		sets = append(sets, c+" = $"+strconv.Itoa(len(args)))
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, u.ID)
	sql := "UPDATE uploads SET " + strings.Join(sets, ", ") + " WHERE id = $" + strconv.Itoa(len(args))
	if _, err := m.DB.Exec(ctx, sql, args...); err != nil {
		return fmt.Errorf("update columns: %w", err)
	}
	applyColumns(u, cols)
	return nil
}

func toStrPtr(v any) *string {
	switch x := v.(type) {
	case nil:
		return nil
	case *string:
		return x
	case string:
		return &x
	}
	s := fmt.Sprint(v)
	return &s
}

func applyColumns(u *Upload, cols map[string]any) {
	for c, v := range cols {
		switch c {
		case "state":
			u.State = toStrPtr(v)
		case "edit_state":
			u.EditState = toStrPtr(v)
		case "phase":
			u.Phase = toStrPtr(v)
		case "file_data":
			u.FileData = toStrPtr(v)
		case "edit_file_data":
			u.EditFileData = toStrPtr(v)
		case "emma_data":
			u.EmmaData = toStrPtr(v)
		case "edit_emma_data":
			u.EditEmmaData = toStrPtr(v)
		case "edit_user":
			u.EditUser = toStrPtr(v)
		case "edited_at":
			if t, ok := v.(*time.Time); ok {
				u.EditedAt = t
			} else {
				u.EditedAt = nil
			}
		}
	}
}

// Delete removes a record (the stored file is removed by the caller, as
// the after_destroy callback does).
func (m UploadModel) Delete(ctx context.Context, id int64) (bool, error) {
	q, err := m.q()
	if err != nil {
		return false, err
	}
	n, err := q.DeleteUpload(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delete upload: %w", err)
	}
	return n > 0, nil
}

// SetNullStates is UploadConcern#update_null_state_records.
func (m UploadModel) SetNullStates(ctx context.Context, state string) error {
	q, err := m.q()
	if err != nil {
		return err
	}
	_, err = q.SetNullUploadStates(ctx, &state)
	return err
}

// Truncate empties the uploads table and resets its id sequence
// (UPLOAD_TRUNCATE_DELETE after removing every record).
func (m UploadModel) Truncate(ctx context.Context) error {
	if m.DB == nil {
		return ErrNoDatabase
	}
	if _, err := m.DB.Exec(ctx, "TRUNCATE uploads RESTART IDENTITY"); err != nil {
		return fmt.Errorf("truncate uploads: %w", err)
	}
	return nil
}

// AccountName is User.account_name: the email of a user given by id (the
// value itself if it is not a user id).
func (m UploadModel) AccountName(ctx context.Context, v string) string {
	if id, ok := PositiveID(v); ok && m.DB != nil {
		var email string
		if err := m.DB.QueryRow(ctx, "SELECT email FROM users WHERE id = $1", id).Scan(&email); err == nil {
			return email
		}
	}
	return v
}

// UserIDValue is User.id_value: the id of a user given by id or email.
func (m UploadModel) UserIDValue(ctx context.Context, v string) *int64 {
	v = strings.TrimSpace(v)
	if id, ok := PositiveID(v); ok {
		return &id
	}
	if v == "" || m.DB == nil {
		return nil
	}
	var id int64
	if err := m.DB.QueryRow(ctx, "SELECT id FROM users WHERE lower(email) = lower($1)", v).Scan(&id); err == nil {
		return &id
	}
	return nil
}

// UserEmail returns the email of the record's user ("" if none).
func (m UploadModel) UserEmail(ctx context.Context, u *Upload) string {
	if u.UserID == nil || m.DB == nil {
		return ""
	}
	var email string
	if err := m.DB.QueryRow(ctx, "SELECT email FROM users WHERE id = $1", *u.UserID).Scan(&email); err != nil {
		return ""
	}
	return email
}

// OrgID returns the organization of the record's user (Upload#org_id).
func (m UploadModel) OrgID(ctx context.Context, u *Upload) *int64 {
	if u.UserID == nil || m.DB == nil {
		return nil
	}
	var org *int64
	if err := m.DB.QueryRow(ctx, "SELECT org_id FROM users WHERE id = $1", *u.UserID).Scan(&org); err != nil {
		return nil
	}
	return org
}

// Validate is the Upload validation (attached_file_valid? with the
// FileUploader validation): without an attached file there are no errors;
// otherwise the file must meet FILE_UPLOAD_MIN_SIZE and, with
// STRICT_FORMATS, have a known MIME type and a matching extension. Messages
// are the full messages of errors.add(:file, :invalid, message:).
func (m UploadModel) Validate(u *Upload, minSize int64, strict bool) []string {
	f := ActiveFileData(u)
	if f == nil {
		return nil
	}
	if !strict {
		if f.Metadata.Size < minSize {
			return []string{"File too small to be a valid file"}
		}
		return nil
	}
	fmtV := m.Naming.MimeToFmt(f.Metadata.MimeType)
	if fmtV == "" {
		var list []string
		for _, t := range m.Naming.Types {
			list = append(list, `"`+strings.ToUpper(t)+`"`)
		}
		return []string{"File type is not one of " + strings.Join(list, ", ")}
	}
	exts := m.Naming.Extensions[fmtV]
	ext := f.Extension()
	ok := false
	for _, e := range exts {
		if e == ext {
			ok = true
		}
	}
	if !ok {
		var list []string
		for _, e := range exts {
			list = append(list, `".`+e+`"`)
		}
		return []string{"File name should end with " + strings.Join(list, ", ")}
	}
	if f.Metadata.Size < minSize {
		return []string{"File too small to be a valid " + strings.ToUpper(fmtV) + " file"}
	}
	return nil
}
