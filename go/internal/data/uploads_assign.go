package data

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/storage"
)

// AssignMode is one of the mutually-exclusive modes of
// Upload#assign_attributes (ASSIGN_MODES).
type AssignMode int

// Assign modes.
const (
	AssignUpdate AssignMode = iota
	AssignInitializing
	AssignFinishingEdit
	AssignReset
)

// uploadAttrColumns are the columns assign_attributes may receive.
var uploadAttrColumns = UploadColumns

func valueString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []string:
		return strings.Join(x, ",")
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	return ""
}

func parseTime(v string) *time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05 UTC", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// RetrievalLink is Record::EmmaData#make_retrieval_link:
// "<base_url>/download/<rid>" (BULK_BASE_URL when no base URL is given).
func (m UploadModel) RetrievalLink(rid, baseURL string) string {
	if rid == "" {
		return ""
	}
	if baseURL == "" {
		baseURL = m.BaseURL
	}
	return strings.TrimSuffix(baseURL, "/") + "/download/" + rid
}

// Assign is Upload#assign_attributes: database columns are taken from
// fields subject to the columns allowed in the record's workflow group;
// the remaining fields (and a supplied :emma_data JSON value) are EMMA
// metadata merged into :emma_data (or :edit_emma_data while editing).
//
// Only configured emma_data field names are accepted as metadata (the
// Rails application stored any unknown parameter name in :emma_data).
func (m UploadModel) Assign(ctx context.Context, u *Upload, fields *upload.Meta, mode AssignMode, baseURL string) {
	if fields == nil {
		fields = upload.NewMeta()
	}
	group := m.WorkflowGroup(u)

	if mode == AssignReset {
		var reset []string
		switch {
		case group == "review":
			reset = UploadReviewColumns
		case str(u.Phase) == "edit":
			reset = UploadEditColumns
		default:
			reset = UploadDataColumns
		}
		attr := map[string]any{}
		for _, c := range reset {
			attr[c] = fields.Get(c)
		}
		m.setAttrs(ctx, u, attr)
		if group == "create" {
			u.UpdatedAt = u.CreatedAt
		}
		if group != "review" {
			m.deleteFile(ctx, u, "")
		}
		return
	}
	if fields.Len() == 0 {
		return
	}
	newRecord := group == "create" && mode == AssignInitializing

	// Database fields go into attr; the remainder is file and EMMA data.
	attr := map[string]any{}
	data := upload.NewMeta()
	for _, k := range fields.Keys() {
		if slices.Contains(uploadAttrColumns, k) {
			attr[k] = fields.Get(k)
		} else {
			data.Set(k, fields.Get(k))
		}
	}

	// Only the appropriate fields may be updated in the workflow state.
	var allowed []string
	switch {
	case group == "create":
		allowed = append(allowed, UploadDataColumns...)
		allowed = append(allowed, "repository", "submission_id", "updated_at")
	case group == "edit" || mode == AssignFinishingEdit:
		allowed = append(allowed, UploadDataColumns...)
		allowed = append(allowed, "edit_user", "edited_at")
	case group == "remove":
		allowed = append(allowed, "updated_at")
	case group == "review":
		allowed = append(allowed, UploadReviewColumns...)
		allowed = append(allowed, "user_id")
	}
	if newRecord {
		allowed = append(allowed, "created_at")
	}
	for k := range attr {
		if !slices.Contains(allowed, k) {
			delete(attr, k)
		}
	}

	// User columns.
	editPhase := EditPhase(u)
	switch {
	case group == "review":
		v := valueString(attr["review_user"])
		if v == "" {
			v = valueString(attr["user_id"])
		}
		attr["review_user"] = m.AccountName(ctx, v)
	case editPhase:
		v := valueString(attr["edit_user"])
		if v == "" {
			v = valueString(attr["user_id"])
		}
		if v == "" && u.UserID != nil {
			v = int64String(*u.UserID)
		}
		attr["edit_user"] = m.AccountName(ctx, v)
	default:
		v := valueString(attr["user_id"])
		if v == "" && u.UserID != nil {
			v = int64String(*u.UserID)
		}
		if id := m.UserIDValue(ctx, v); id != nil {
			attr["user_id"] = int64String(*id)
		} else {
			attr["user_id"] = nil
		}
	}

	// The appropriate timestamp.
	now := time.Now().UTC()
	column := m.TimestampColumn(u)
	utime := parseTime(valueString(attr[column]))
	if utime == nil {
		utime = timeColumn(u, column)
	}
	if utime == nil {
		utime = &now
	}
	attr[column] = *utime

	// New record defaults.
	if newRecord {
		ctime := parseTime(valueString(attr["created_at"]))
		if ctime == nil && !u.CreatedAt.IsZero() {
			c := u.CreatedAt
			ctime = &c
		}
		if ctime == nil {
			ctime = utime
		}
		attr["created_at"] = *ctime
		if valueString(attr["submission_id"]) == "" {
			attr["submission_id"] = m.SIDs.Next(*ctime)
		}
	}

	if !m.Sealed(u) || mode == AssignFinishingEdit {
		// Augment EMMA data fields with the contents of :emma_data.
		if ed := valueString(attr["emma_data"]); ed != "" {
			added := m.Cfg.ParseEmmaData(upload.DecodeMeta(ed), false)
			for _, k := range added.Keys() {
				if !data.Has(k) {
					data.Set(k, added.Get(k))
				}
			}
		}
		delete(attr, "emma_data")

		// :file_data as JSON.
		fd := valueString(data.Get("file"))
		data.Delete("file")
		if v := valueString(attr["file_data"]); v != "" {
			fd = v
		}
		delete(attr, "file_data")
		if strings.TrimSpace(fd) == "{}" {
			fd = ""
		}
		fdColumn := "file_data"
		if editPhase {
			fdColumn = "edit_file_data"
		}
		switch mode {
		case AssignFinishingEdit:
			if fd != "" && fd != str(u.FileData) {
				m.deleteFile(ctx, u, "file_data")
				attr["file_data"] = fd
			}
		case AssignInitializing:
			if !editPhase {
				attr[fdColumn] = nilIfEmpty(fd)
			}
		default:
			if fd != "" {
				attr[fdColumn] = fd
			}
		}

		// Keep only configured EMMA metadata fields.
		for _, k := range data.Keys() {
			if m.Cfg.EmmaField(k) == nil {
				data.Delete(k)
			}
		}

		// Repository.
		repo := valueString(attr["repository"])
		_, hasRepo := attr["repository"]
		switch {
		case hasRepo || str(u.Repository) != "":
			if repo == "" {
				repo = str(u.Repository)
			}
			data.Set("emma_repository", repo)
		case data.Str("emma_repository") != "":
			repo = data.Str("emma_repository")
			attr["repository"] = repo
		}
		if _, ok := attr["fmt"]; !ok {
			if f := data.Str("dc_format"); f != "" {
				attr["fmt"] = f
			}
		}
		for _, f := range DefaultTimeNowFields {
			if data.Has(f) && data.Str(f) == "" {
				data.Set(f, utime.Format("2006-01-02"))
			}
		}

		// EMMA metadata defaults for EMMA-native items.
		if repo == DefaultRepository {
			rid := data.Str("emma_repositoryRecordId")
			if rid == "" {
				rid = valueString(attr["submission_id"])
				if rid != "" {
					data.Set("emma_repositoryRecordId", rid)
				}
			}
			if data.Str("emma_retrievalLink") == "" {
				if rid == "" {
					rid = str(u.SubmissionID)
				}
				if link := m.RetrievalLink(rid, baseURL); link != "" {
					data.Set("emma_retrievalLink", link)
				}
			}
		}

		// Missing file information.
		fmtV, ext := valueString(attr["fmt"]), valueString(attr["ext"])
		var file *storage.FileData
		if editPhase {
			file = EditFileData(u)
		}
		if file == nil {
			file = FileData(u)
		}
		mime := ""
		if file != nil {
			mime = file.Metadata.MimeType
		}
		if fmtV == "" {
			fmtV = m.Naming.MimeToFmt(mime)
		}
		if ext == "" && file != nil {
			ext = file.Extension()
		}
		if ext == "" {
			ext = m.Naming.FmtToExt(fmtV)
		}
		if fmtV != "" {
			data.Set("dc_format", m.Naming.MetadataFmt(fmtV))
			attr["fmt"] = fmtV
		}
		if ext != "" {
			attr["ext"] = ext
		}

		// :emma_data or :edit_emma_data.
		switch mode {
		case AssignInitializing:
			m.setActiveEmmaData(u, data)
		case AssignFinishingEdit:
			m.modifyEmmaData(u, data)
		default:
			m.modifyActiveEmmaData(u, data)
		}
	} else {
		delete(attr, "emma_data")
		delete(attr, "file_data")
	}
	m.setAttrs(ctx, u, attr)
}

func int64String(n int64) string { return strconv.FormatInt(n, 10) }

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func timeColumn(u *Upload, c string) *time.Time {
	switch c {
	case "updated_at":
		if !u.UpdatedAt.IsZero() {
			t := u.UpdatedAt
			return &t
		}
	case "edited_at":
		return u.EditedAt
	case "reviewed_at":
		return u.ReviewedAt
	}
	return nil
}

// setActiveEmmaData is Upload#set_active_emma_data.
func (m UploadModel) setActiveEmmaData(u *Upload, data *upload.Meta) {
	meta := m.Cfg.ParseEmmaData(data, true)
	var v *string
	if meta.Len() > 0 {
		s := meta.JSON()
		v = &s
	}
	if EditPhase(u) {
		u.EditEmmaData = v
	} else {
		u.EmmaData = v
	}
}

// modifyEmmaData is Record::EmmaData#modify_emma_data.
func (m UploadModel) modifyEmmaData(u *Upload, data *upload.Meta) {
	if add := m.Cfg.ParseEmmaData(data, true); add.Len() > 0 {
		s := m.EmmaMetadata(u).Merge(add).JSON()
		u.EmmaData = &s
	}
}

// ModifyActiveEmmaData is Upload#modify_active_emma_data.
func (m UploadModel) ModifyActiveEmmaData(u *Upload, data *upload.Meta) {
	m.modifyActiveEmmaData(u, data)
}

// modifyActiveEmmaData is Upload#modify_active_emma_data: while editing,
// :edit_emma_data is modified and :emma_data is set to the same value.
func (m UploadModel) modifyActiveEmmaData(u *Upload, data *upload.Meta) {
	if !EditPhase(u) {
		m.modifyEmmaData(u, data)
		return
	}
	if add := m.Cfg.ParseEmmaData(data, true); add.Len() > 0 {
		s := m.EditEmmaMetadata(u).Merge(add).JSON()
		u.EditEmmaData = &s
	}
	if u.EditEmmaData != nil {
		s := *u.EditEmmaData
		u.EmmaData = &s
	}
}

// setAttrs assigns database columns.
func (m UploadModel) setAttrs(ctx context.Context, u *Upload, attr map[string]any) {
	for k, v := range attr {
		s := valueString(v)
		switch k {
		case "file_data":
			u.FileData = toStrPtr(nilIfEmpty(s))
		case "edit_file_data":
			u.EditFileData = toStrPtr(nilIfEmpty(s))
		case "emma_data":
			u.EmmaData = toStrPtr(nilIfEmpty(s))
		case "edit_emma_data":
			u.EditEmmaData = toStrPtr(nilIfEmpty(s))
		case "fmt":
			u.Fmt = ptr(s)
		case "ext":
			u.Ext = ptr(s)
		case "repository":
			u.Repository = ptr(s)
		case "submission_id":
			u.SubmissionID = ptr(s)
		case "user_id":
			if id, ok := PositiveID(s); ok {
				u.UserID = &id
			} else {
				u.UserID = nil
			}
		case "edit_user":
			u.EditUser = ptr(s)
		case "review_user":
			u.ReviewUser = ptr(s)
		case "review_comment":
			u.ReviewComment = ptr(s)
		case "review_success":
			if s == "" {
				u.ReviewSuccess = nil
			} else {
				b := s == "true"
				u.ReviewSuccess = &b
			}
		case "updated_at", "created_at", "edited_at", "reviewed_at":
			var t *time.Time
			if tv, ok := v.(time.Time); ok {
				t = &tv
			} else {
				t = parseTime(s)
			}
			switch k {
			case "updated_at":
				if t != nil {
					u.UpdatedAt = *t
				}
			case "created_at":
				if t != nil {
					u.CreatedAt = *t
				}
			case "edited_at":
				u.EditedAt = t
			case "reviewed_at":
				u.ReviewedAt = t
			}
		}
	}
	_ = ctx
}

// deleteFile is Upload#delete_file (field "" for the active file).
func (m UploadModel) deleteFile(ctx context.Context, u *Upload, field string) {
	if m.Storage == nil {
		return
	}
	var f *storage.FileData
	switch field {
	case "":
		// The active attacher: the edit file while editing (without
		// falling back to the original file).
		if EditPhase(u) {
			f = EditFileData(u)
		} else {
			f = FileData(u)
		}
	case "edit_file_data":
		f = EditFileData(u)
	default:
		f = FileData(u)
	}
	if f != nil {
		_ = m.Storage.Delete(ctx, *f)
	}
}

// DeleteFile is Upload#delete_file for the active file.
func (m UploadModel) DeleteFile(ctx context.Context, u *Upload) { m.deleteFile(ctx, u, "") }

// DeleteStoredFiles removes both files of a record (after_destroy).
func (m UploadModel) DeleteStoredFiles(ctx context.Context, u *Upload) {
	m.deleteFile(ctx, u, "file_data")
	m.deleteFile(ctx, u, "edit_file_data")
}
