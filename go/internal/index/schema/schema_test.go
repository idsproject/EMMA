package schema_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/locales"
)

func loadEnums(t *testing.T) *schema.Enums {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	enums, err := schema.LoadEnums(store)
	if err != nil {
		t.Fatal(err)
	}
	return enums
}

func TestLoadEnums(t *testing.T) {
	enums := loadEnums(t)
	tests := []struct {
		enum  string
		value string
		want  bool
	}{
		{schema.EnumDublinCoreFormat, "epub", true},
		{schema.EnumDublinCoreFormat, "daisyAudio", true},
		{schema.EnumDublinCoreFormat, "grayscalePdf", false}, // commented out in the locale file
		{schema.EnumA11yFeature, "displayTransformability/font-size", true},
		{schema.EnumSearchSort, "relevance", true},
		{schema.EnumSearchSort, "_default", false},
		{schema.EnumSearchGroup, "emma_titleId", true},
		{schema.EnumEmmaRepository, "emma", true},
		{schema.EnumEmmaRepository, "internetArchive", true},
		{schema.EnumEmmaRepository, "_template", false},
		{schema.EnumEmmaRepository, "bogus", false},
	}
	for _, tt := range tests {
		if got := enums.Valid(tt.enum, tt.value); got != tt.want {
			t.Errorf("Valid(%s, %s) = %v", tt.enum, tt.value, got)
		}
	}
}

func TestNormalizeIdentifier(t *testing.T) {
	tests := []struct{ in, prefix, value string }{
		{"isbn:978-0-306-40615-7", "isbn", "9780306406157"},
		{"ISBN:9780306406157", "isbn", "9780306406157"},
		{"oclc:000123", "oclc", "123"},
		{"doi:10.1000/ABC-1", "doi", "10.1000/abc-1"},
		{"9780306406157", "", "9780306406157"},
		{"urn:x", "", "urn:x"},
	}
	for _, tt := range tests {
		p, v := schema.NormalizeIdentifier(tt.in)
		if p != tt.prefix || v != tt.value {
			t.Errorf("NormalizeIdentifier(%q) = %q, %q", tt.in, p, v)
		}
	}
}

func TestComplete(t *testing.T) {
	tests := []struct {
		name              string
		rec               schema.Record
		recordID, titleID string
		sortDate          string
	}{
		{
			name:     "standard identifier",
			rec:      schema.Record{Repository: "emma", RepositoryRecordID: "u1", Format: "pdf", Identifier: []string{"oclc:0042", "isbn:978-0-306-40615-7"}, RemRemediationDate: "2024-02-03", PublicationDate: "2001-01-01"},
			recordID: "emma-u1-pdf", titleID: "isbn:9780306406157", sortDate: "2024-02-03",
		},
		{
			name:     "versioned without identifier",
			rec:      schema.Record{Repository: "ace", RepositoryRecordID: "x9", Format: "epub", FormatVersion: "3", PublicationDate: "2001-01-01"},
			recordID: "ace-x9-epub-3", titleID: "ace-x9", sortDate: "2001-01-01",
		},
		{
			name:     "given sort date kept",
			rec:      schema.Record{Repository: "emma", RepositoryRecordID: "u2", Format: "brf", SortDate: "2020-05-05", RemRemediationDate: "2024-01-01"},
			recordID: "emma-u2-brf", titleID: "emma-u2", sortDate: "2020-05-05",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tt.rec
			schema.Complete(&r)
			if r.RecordID != tt.recordID || r.TitleID != tt.titleID || r.SortDate != tt.sortDate {
				t.Fatalf("got %q %q %q", r.RecordID, r.TitleID, r.SortDate)
			}
		})
	}
}

func TestParseIngestion(t *testing.T) {
	enums := loadEnums(t)
	tests := []struct {
		name    string
		doc     string
		wantErr []string
		check   func(t *testing.T, r *schema.Record)
	}{
		{
			name: "valid, unknown fields dropped",
			doc: `{"emma_repository":"emma","emma_repositoryRecordId":"u5eed3496l10","dc_title":"Title",
				"dc_format":"pdf","dc_creator":["A","",  "B"],"rem_complete":true,"bogus":"x",
				"emma_recordId":"ignored","rem_remediationDate":"2024-03-04T10:11:12Z",
				"dcterms_dateCopyright":2001,"bib_series":"dropped"}`,
			check: func(t *testing.T, r *schema.Record) {
				t.Helper()
				if r.RecordID != "emma-u5eed3496l10-pdf" || r.RemRemediationDate != "2024-03-04" ||
					r.DateCopyright != "2001" || r.BibSeries != "" || !slices.Equal(r.Creator, []string{"A", "B"}) ||
					r.RemComplete == nil || !*r.RemComplete || r.SortDate != "2024-03-04" {
					t.Fatalf("record = %+v", r)
				}
			},
		},
		{
			name:    "missing required",
			doc:     `{"emma_repository":"emma","dc_format":"pdf","dc_title":""}`,
			wantErr: []string{" : 'emma_repositoryRecordId' is a required property", " : 'dc_title' is a required property"},
		},
		{
			name: "bad values",
			doc: `{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_title":"T","dc_format":"pdf",
				"emma_formatFeature":["tts","bogus"],"dc_rights":"nope","dc_creator":"single",
				"rem_remediationDate":"yesterday","rem_complete":"maybe"}`,
			wantErr: []string{
				"emma_formatFeature,1 : 'bogus' is not one of the allowed values",
				"dc_creator,0 : \"single\" is not of type 'array'",
				"dc_rights,0 : 'nope' is not one of the allowed values",
				"rem_complete,0 : \"maybe\" is not of type 'boolean'",
				"rem_remediationDate,0 : 'yesterday' is not a 'date'",
			},
		},
		{
			name:    "bad repository and dash in record id",
			doc:     `{"emma_repository":"bookshop","emma_repositoryRecordId":"a-b","dc_title":"T","dc_format":"pdf"}`,
			wantErr: []string{"emma_repository,0 : 'bookshop' is not one of the allowed values", "emma_repositoryRecordId,0 : 'a-b' must not contain '-' or spaces"},
		},
		{
			name:    "not an object",
			doc:     `"emma-u1-pdf"`,
			wantErr: []string{" : document is not an object"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, errs := schema.ParseIngestion(json.RawMessage(tt.doc), enums)
			if !slices.Equal(errs, tt.wantErr) {
				t.Fatalf("errs = %#v\nwant %#v", errs, tt.wantErr)
			}
			if tt.check != nil {
				tt.check(t, r)
			}
		})
	}
}

func TestRecordJSONOrder(t *testing.T) {
	yes := true
	r := schema.Record{RecordID: "emma-u1-pdf", Repository: "emma", Title: "T", RemComplete: &yes, BibSeries: "S"}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"emma_recordId":"emma-u1-pdf","emma_repository":"emma","dc_title":"T","rem_complete":true,"bib_series":"S"}`
	if string(b) != want {
		t.Fatalf("got %s", b)
	}
}

func TestParseIdentifier(t *testing.T) {
	enums := loadEnums(t)
	tests := []struct {
		doc     string
		key     string
		exact   bool
		wantErr bool
	}{
		{`{"emma_recordId":"emma-u1-pdf"}`, "emma-u1-pdf", true, false},
		{`{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_format":"pdf"}`, "emma-u1-pdf", false, false},
		{`{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_format":"pdf","emma_formatVersion":"2"}`, "emma-u1-pdf-2", true, false},
		{`{"emma_repositoryRecordId":"u1"}`, "", false, true},
		{`{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_format":"bogus"}`, "", false, true},
	}
	for _, tt := range tests {
		id, errs := schema.ParseIdentifier(json.RawMessage(tt.doc), enums)
		if (len(errs) > 0) != tt.wantErr {
			t.Errorf("%s: errs = %v", tt.doc, errs)
			continue
		}
		if !tt.wantErr && (id.Key() != tt.key || id.Exact() != tt.exact) {
			t.Errorf("%s: key %q exact %v", tt.doc, id.Key(), id.Exact())
		}
	}
}
