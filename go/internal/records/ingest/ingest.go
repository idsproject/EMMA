// Package ingest holds the EMMA Unified Ingest API payloads
// (app/records/ingest/**): Ingest::Record::IngestionRecord built from an
// Upload, and Ingest::Record::IdentifierRecord for deletions and lookups.
package ingest

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/idsproject/emma/internal/records/pubid"
	"github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/records/upload"
)

// commonFields are the Search::Record::MetadataCommonRecord fields (the
// IngestionRecord schema) in declaration order.
var commonFields = func() []search.FieldDef {
	var out []search.FieldDef
	for _, f := range search.Schema {
		switch {
		case f.Name == "emma_recordId", f.Name == "emma_titleId", strings.HasPrefix(f.Name, "bib_"):
			continue
		}
		out = append(out, f)
	}
	return out
}()

// DayFields are Ingest::Shared::DateMethods::DAY_FIELDS.
var DayFields = []string{
	"dcterms_dateAccepted", "emma_lastRemediationDate", "emma_publicationDate",
	"emma_repositoryMetadataUpdateDate", "emma_repositoryUpdateDate", "emma_sortDate", "rem_remediationDate",
}

// Source is what an IngestionRecord is built from: an Upload's
// emma_metadata and columns.
type Source struct {
	Meta         *upload.Meta
	Repository   string
	SubmissionID string
	Fmt          string
	// UpdatedAt is the record's updated_at as an ISO day.
	UpdatedAt string
}

// Record is one IngestionRecord.
type Record struct {
	vals map[string]any
}

// Options give the defaults of an IngestionRecord.
type Options struct {
	// MissingTitle is Ingest::Shared::TransformMethods::MISSING_TITLE.
	MissingTitle string
	// MetadataFmt is FileFormat.metadata_fmt.
	MetadataFmt func(string) string
	// RetrievalLink is Upload.make_retrieval_link (BULK_BASE_URL).
	RetrievalLink func(rid string) string
}

// New is Ingest::Record::IngestionRecord.new(upload) with
// normalize_data_fields!.
func New(src Source, o Options) *Record {
	data := src.Meta.Clone()
	setDefault := func(k string, v any) {
		if !present(data.Get(k)) && present(v) {
			data.Set(k, v)
		}
	}
	setDefault("emma_repository", src.Repository)
	setDefault("emma_repositoryRecordId", src.SubmissionID)
	setDefault("dc_title", o.MissingTitle)
	if o.MetadataFmt != nil {
		setDefault("dc_format", o.MetadataFmt(src.Fmt))
	}
	for _, f := range []string{"emma_lastRemediationDate", "emma_repositoryMetadataUpdateDate", "emma_repositoryUpdateDate", "rem_remediationDate"} {
		setDefault(f, src.UpdatedAt)
	}
	r := &Record{vals: map[string]any{}}
	for _, f := range commonFields {
		v := data.Get(f.Name)
		if !present(v) {
			if b, ok := v.(bool); !ok || f.Kind != search.KindBool {
				continue
			} else {
				r.vals[f.Name] = b
				continue
			}
		}
		switch f.Kind {
		case search.KindList, search.KindIDList:
			r.vals[f.Name] = list(v)
		case search.KindBool:
			switch x := v.(type) {
			case bool:
				r.vals[f.Name] = x
			default:
				r.vals[f.Name] = strings.EqualFold(data.Str(f.Name), "true")
			}
		default:
			r.vals[f.Name] = data.Str(f.Name)
		}
	}
	r.normalize(o)
	return r
}

func present(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(x) != ""
	case []string:
		return len(x) > 0
	case bool:
		return x
	}
	return true
}

func list(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case string:
		return []string{x}
	}
	return nil
}

// normalize is Ingest::Shared::TransformMethods#normalize_data_fields!.
func (r *Record) normalize(o Options) {
	// normalize_day_fields!
	for _, f := range DayFields {
		s, ok := r.vals[f].(string)
		if !ok {
			continue
		}
		if d := search.IsoDay(s); d != "" {
			r.vals[f] = d
		} else {
			delete(r.vals, f)
		}
	}
	// make_retrieval_link!
	link, _ := r.vals["emma_retrievalLink"].(string)
	rid, _ := r.vals["emma_repositoryRecordId"].(string)
	if link == "" && rid != "" && o.RetrievalLink != nil {
		if l := o.RetrievalLink(rid); l != "" {
			r.vals["emma_retrievalLink"] = l
		}
	}
	// Api::Shared::TransformMethods (identifiers: Ingest keeps only valid
	// identifiers).
	for _, f := range []string{"dc_relation", "dc_identifier"} {
		vals, ok := r.vals[f].([]string)
		if !ok {
			continue
		}
		if len(vals) > 4 {
			vals = vals[:4]
		}
		var out []string
		for _, s := range pubid.Split(vals...) {
			id := pubid.Cast(s, true)
			if id == nil || !id.Valid() {
				continue
			}
			if v := id.String(); !contains(out, v) {
				out = append(out, v)
			}
		}
		if len(out) > 0 {
			r.vals[f] = out
		} else {
			delete(r.vals, f)
		}
	}
	if rel, ok := r.vals["dc_relation"].([]string); ok {
		std, _ := r.vals["dc_identifier"].([]string)
		var out []string
		for _, v := range rel {
			if !contains(std, v) {
				out = append(out, v)
			}
		}
		if len(out) > 0 {
			r.vals["dc_relation"] = out
		} else {
			delete(r.vals, "dc_relation")
		}
	}
	cpr, _ := r.vals["dcterms_dateCopyright"].(string)
	pub, _ := r.vals["emma_publicationDate"].(string)
	switch {
	case cpr != "" && pub != "":
	case cpr != "":
		if d := search.IsoDay(cpr); d != "" {
			r.vals["emma_publicationDate"] = d
		}
	case pub != "":
		if y := search.IsoYear(pub); y != "" {
			r.vals["dcterms_dateCopyright"] = y
		}
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// Get returns a field value.
func (r *Record) Get(name string) any { return r.vals[name] }

// MarshalJSON writes the record as the IngestService request body does:
// "serializer_type" first, then the schema fields in order (nil omitted).
func (r *Record) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(`{"serializer_type":"json"`)
	for _, f := range commonFields {
		v, ok := r.vals[f.Name]
		if !ok {
			continue
		}
		b.WriteByte(',')
		k, _ := json.Marshal(f.Name)
		b.Write(k)
		b.WriteByte(':')
		vb, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Identifier is Ingest::Record::IdentifierRecord.
type Identifier struct {
	RecordID           string
	Repository         string
	RepositoryRecordID string
	FormatVersion      string
	Format             string
}

// MarshalJSON writes the identifier in schema order (blank fields omitted).
func (id Identifier) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(`{"serializer_type":"json"`)
	for _, f := range []struct{ k, v string }{
		{"emma_recordId", id.RecordID}, {"emma_repository", id.Repository},
		{"emma_repositoryRecordId", id.RepositoryRecordID}, {"emma_formatVersion", id.FormatVersion},
		{"dc_format", id.Format},
	} {
		if f.v == "" {
			continue
		}
		k, _ := json.Marshal(f.k)
		v, _ := json.Marshal(f.v)
		b.WriteByte(',')
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// IdentifiersFor is IngestService#identifier_records for an Upload: its
// emma_repository / emma_repositoryRecordId / emma_formatVersion /
// dc_format, one identifier per DublinCoreFormat value when the format is
// unknown or "*". Records whose repository id is all digits are skipped
// (allowed_repository_id?).
func IdentifiersFor(src Source, formats []string) []Identifier {
	m := src.Meta
	get := func(k, fallback string) string {
		if v := m.Str(k); strings.TrimSpace(v) != "" {
			return v
		}
		return fallback
	}
	if rid := m.Str("emma_recordId"); rid != "" {
		return []Identifier{{RecordID: rid}}
	}
	id := Identifier{
		Repository:         get("emma_repository", src.Repository),
		RepositoryRecordID: get("emma_repositoryRecordId", src.SubmissionID),
		FormatVersion:      get("emma_formatVersion", ""),
		Format:             get("dc_format", src.Fmt),
	}
	if strings.Contains(id.RepositoryRecordID, "-") {
		parts := strings.Split(id.RepositoryRecordID, "-")
		id.RepositoryRecordID = parts[1]
		if id.Repository == "" {
			id.Repository = parts[0]
		}
		if len(parts) > 2 && id.Format == "" {
			id.Format = parts[2]
		}
	}
	if id.RepositoryRecordID == "" || isDigits(id.RepositoryRecordID) {
		return nil
	}
	if id.Repository == "" {
		id.Repository = "emma"
	}
	if id.Format != "" && id.Format != "*" {
		return []Identifier{id}
	}
	out := make([]Identifier, 0, len(formats))
	for _, f := range formats {
		c := id
		c.Format = f
		out = append(out, c)
	}
	return out
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
