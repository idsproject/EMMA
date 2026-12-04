package search_test

import (
	"errors"
	"net/url"
	"slices"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/internal/index/search"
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

func TestParseQuery(t *testing.T) {
	enums := loadEnums(t)
	tests := []struct {
		name    string
		query   string
		wantErr bool
		check   func(t *testing.T, q *search.Query)
	}{
		{
			name:  "keyword with defaults",
			query: "q=moby+dick",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if q.Q != "moby dick" || q.Size != search.DefaultSize || q.From != 0 || q.Sort != "" {
					t.Fatalf("%+v", q)
				}
			},
		},
		{
			name:  "multi filters from repeated keys (FlatParamsEncoder)",
			query: "title=whale&format=epub&format=pdf&formatFeature=tts&accessibilityFeature=MathML&collection=a,b&repository=emma",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if !slices.Equal(q.Formats, []string{"epub", "pdf"}) || !slices.Equal(q.Collections, []string{"a", "b"}) ||
					q.Repository != "emma" || q.Title != "whale" {
					t.Fatalf("%+v", q)
				}
			},
		},
		{
			name:  "identifier terms",
			query: "identifier=isbn:9780306406157+oclc:123",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if !slices.Equal(q.Identifiers, []string{"isbn:9780306406157", "oclc:123"}) {
					t.Fatalf("%+v", q)
				}
			},
		},
		{
			name:  "relevance is no sort",
			query: "q=x&sort=relevance",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if q.Sort != "" {
					t.Fatalf("%+v", q)
				}
			},
		},
		{
			name:  "keyset paging on date sort",
			query: "q=x&sort=sortDate&searchAfterId=emma-u1-pdf&searchAfterValue=2024-01-02",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if !q.SearchAfter || q.SearchAfterValue != "2024-01-02" || q.SearchAfterID != "emma-u1-pdf" {
					t.Fatalf("%+v", q)
				}
			},
		},
		{
			name:  "keyset paging on undated record",
			query: "q=x&sort=publicationDate&searchAfterId=emma-u1-pdf&searchAfterValue=",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if !q.SearchAfter || q.SearchAfterValue != "" {
					t.Fatalf("%+v", q)
				}
			},
		},
		{
			name:  "filter-only search",
			query: "repository=emma&size=5&from=10",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if q.Size != 5 || q.From != 10 {
					t.Fatalf("%+v", q)
				}
			},
		},
		{
			name:  "publisher with format",
			query: "publisher=Penguin&format=epub",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if q.Publisher != "Penguin" {
					t.Fatalf("%+v", q)
				}
			},
		},
		{
			name:  "group",
			query: "q=x&group=emma_titleId",
			check: func(t *testing.T, q *search.Query) {
				t.Helper()
				if q.Group != search.GroupTitleID {
					t.Fatalf("%+v", q)
				}
			},
		},
		{name: "no terms", query: "", wantErr: true},
		{name: "publisher only", query: "publisher=Penguin", wantErr: true},
		{name: "publisher with repository only", query: "publisher=Penguin&repository=emma", wantErr: true},
		{name: "bad format", query: "q=x&format=mp3", wantErr: true},
		{name: "bad repository", query: "q=x&repository=nowhere", wantErr: true},
		{name: "bad sort", query: "q=x&sort=author", wantErr: true},
		{name: "bad date", query: "q=x&publicationDate=2024", wantErr: true},
		{name: "size too large", query: "q=x&size=1001", wantErr: true},
		{name: "size not a number", query: "q=x&size=ten", wantErr: true},
		{name: "window too large", query: "q=x&from=9950&size=100", wantErr: true},
		{name: "search after without sort", query: "q=x&searchAfterId=a&searchAfterValue=b", wantErr: true},
		{name: "search after id alone", query: "q=x&sort=title&searchAfterId=a", wantErr: true},
		{name: "search after bad date", query: "q=x&sort=sortDate&searchAfterId=a&searchAfterValue=x", wantErr: true},
		{name: "group with sort", query: "q=x&group=emma_titleId&sort=title", wantErr: true},
		{name: "bad group", query: "q=x&group=dc_title", wantErr: true},
		{name: "two repositories", query: "q=x&repository=emma&repository=ace", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatal(err)
			}
			q, err := search.ParseQuery(values, enums)
			if tt.wantErr {
				if !errors.Is(err, search.ErrBadParam) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, q)
		})
	}
}

func TestSortValue(t *testing.T) {
	r := &schema.Record{Title: "T", PublicationDate: "2001-01-01", SortDate: "2002-02-02", LastRemediationDate: "2003-03-03"}
	tests := map[string]string{
		search.SortTitle: "T", search.SortPublicationDate: "2001-01-01",
		search.SortSortDate: "2002-02-02", search.SortLastRemediationDate: "2003-03-03", "": "",
	}
	for sort, want := range tests {
		if got := search.SortValue(sort, r); got != want {
			t.Errorf("SortValue(%q) = %q", sort, got)
		}
	}
}
