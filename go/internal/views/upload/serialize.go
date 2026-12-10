package upload

import (
	"time"

	"github.com/idsproject/emma/internal/data"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/storage"
)

func jsonTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func jsonTimePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return jsonTime(*t)
}

func strOrNil(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func int64OrNil(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// UserJSON is the :user value of an upload record (the users row).
// OAuth tokens are never included (the Rails output had them).
func UserJSON(u *data.User) any {
	if u == nil {
		return nil
	}
	return rec.NewMap().
		Set("id", u.ID).Set("email", u.Email).
		Set("created_at", jsonTime(u.CreatedAt)).Set("updated_at", jsonTime(u.UpdatedAt)).
		Set("first_name", strOrNil(u.FirstName)).Set("last_name", strOrNil(u.LastName)).
		Set("access_token", nil).Set("refresh_token", nil).
		Set("effective_id", int64OrNil(u.EffectiveID)).Set("provider", strOrNil(u.Provider)).
		Set("preferred_email", strOrNil(u.PreferredEmail)).Set("phone", strOrNil(u.Phone)).
		Set("address", strOrNil(u.Address)).Set("status", strOrNil(u.Status)).
		Set("status_date", jsonTimePtr(u.StatusDate)).Set("org_id", int64OrNil(u.OrgID)).
		Set("role", strOrNil(u.Role))
}

func fileDataValue(s *string) any {
	f := storage.ParseFileData(str(s))
	if f == nil {
		return nil
	}
	return rec.NewMap().Set("id", f.ID).Set("storage", f.Storage).
		Set("metadata", rec.NewMap().Set("filename", f.Metadata.Filename).Set("size", f.Metadata.Size).Set("mime_type", f.Metadata.MimeType))
}

// RecordJSON is the JSON of an upload record (show_values / the list
// entries): every column, file_data parsed, and the user record.
func RecordJSON(u *data.Upload, user *data.User) *rec.Map {
	return rec.NewMap().
		Set("id", u.ID).Set("file_data", fileDataValue(u.FileData)).Set("emma_data", strOrNil(u.EmmaData)).
		Set("user_id", int64OrNil(u.UserID)).Set("repository", strOrNil(u.Repository)).
		Set("submission_id", strOrNil(u.SubmissionID)).Set("fmt", strOrNil(u.Fmt)).Set("ext", strOrNil(u.Ext)).
		Set("state", strOrNil(u.State)).Set("created_at", jsonTime(u.CreatedAt)).Set("updated_at", jsonTime(u.UpdatedAt)).
		Set("phase", strOrNil(u.Phase)).Set("edit_state", strOrNil(u.EditState)).Set("edit_user", strOrNil(u.EditUser)).
		Set("edit_file_data", fileDataValue(u.EditFileData)).Set("edit_emma_data", strOrNil(u.EditEmmaData)).
		Set("edited_at", jsonTimePtr(u.EditedAt)).Set("review_user", strOrNil(u.ReviewUser)).
		Set("review_success", boolOrNil(u.ReviewSuccess)).Set("review_comment", strOrNil(u.ReviewComment)).
		Set("reviewed_at", jsonTimePtr(u.ReviewedAt)).Set("user", UserJSON(user))
}

func boolOrNil(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}

// xmlValue converts JSON values for make_xml (numbers as int, times as
// "YYYY-MM-DD HH:MM:SS UTC", the user as its email).
func xmlValue(v any) any {
	switch x := v.(type) {
	case int64:
		return int(x)
	case *rec.Map:
		out := rec.NewMap()
		for _, k := range x.Keys() {
			val, _ := x.Get(k)
			out.Set(k, xmlValue(val))
		}
		return out
	case string:
		if t, err := time.Parse("2006-01-02T15:04:05.000Z", x); err == nil {
			return FormatTime(t)
		}
	}
	return v
}

// RecordXML is the make_xml value of an upload record.
func RecordXML(u *data.Upload, user *data.User) *rec.Map {
	m := RecordJSON(u, user)
	out := xmlValue(m).(*rec.Map)
	if user != nil {
		out.Set("user", user.Email)
	}
	return out
}

// ListJSON is index_values: {entries: {properties: {total, limit,
// links}, list}}.
func ListJSON(list []*rec.Map, total int) *rec.Map {
	if list == nil {
		list = []*rec.Map{}
	}
	return rec.NewMap().Set("entries", rec.NewMap().
		Set("properties", rec.NewMap().Set("total", total).Set("limit", nil).Set("links", nil)).
		Set("list", list))
}

// ListXML is index_values for make_xml.
func ListXML(list []*rec.Map, total int) string {
	props := rec.NewMap().Set("total", total)
	entries := make([]any, 0, len(list))
	for _, e := range list {
		entries = append(entries, rec.NewMap().Set("entry", e))
	}
	body := rec.MakeXML(rec.NewMap().Set("entries", rec.NewMap().Set("properties", props).Set("list", entries)))
	return body
}
