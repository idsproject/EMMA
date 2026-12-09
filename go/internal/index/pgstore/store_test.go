package pgstore_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/index/app"
	"github.com/idsproject/emma/internal/index/pgstore"
	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/internal/index/search"
	"github.com/idsproject/emma/locales"
)

// scratchDB creates an empty database, runs "emma-index migrate" against it
// and returns a pool on it. It skips without DB_URL or CREATEDB privilege.
func scratchDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		t.Skip("DB_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	var b [4]byte
	_, _ = rand.Read(b[:])
	name := "emma_index_test_" + hex.EncodeToString(b[:])
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Skipf("cannot create scratch database: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)") })

	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	q := u.Query()
	q.Del("search_path")
	u.RawQuery = q.Encode()

	dir, err := filepath.Abs("../../../index-migrations")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_URL", u.String())
	t.Setenv("MIGRATIONS_DIR", dir)
	if err := app.RunMigrations(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestMigrate checks that emma-index migrate records its version in
// index.go_schema_migrations and never creates schema_migrations.
func TestMigrate(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	var version int
	var dirty bool
	if err := pool.QueryRow(ctx, `SELECT version, dirty FROM "index".go_schema_migrations`).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}
	if version != 1 || dirty {
		t.Fatalf("version %d dirty %v", version, dirty)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name = 'schema_migrations'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("schema_migrations created")
	}
	// Re-running is a no-op.
	if err := app.RunMigrations(ctx); err != nil {
		t.Fatal(err)
	}
}

func parse(t *testing.T, enums *schema.Enums, docs ...string) []schema.Record {
	t.Helper()
	out := make([]schema.Record, 0, len(docs))
	for _, d := range docs {
		r, errs := schema.ParseIngestion([]byte(d), enums)
		if len(errs) > 0 {
			t.Fatalf("%s: %v", d, errs)
		}
		out = append(out, *r)
	}
	return out
}

func ids(recs []schema.Record) []string {
	out := make([]string, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.RecordID)
	}
	return out
}

func TestStore(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	enums, err := schema.LoadEnums(store)
	if err != nil {
		t.Fatal(err)
	}
	s := pgstore.New(pool)
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	recs := parse(t, enums,
		`{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_title":"Moby Dick; or, The Whale","dc_format":"epub",
		  "dc_creator":["Melville, Herman"],"dc_identifier":["isbn:978-0-306-40615-7"],"dc_publisher":"Harper",
		  "emma_formatFeature":["tts"],"s_accessibilityFeature":["MathML"],"emma_collection":["classics"],
		  "emma_publicationDate":"1851-10-18","rem_remediationDate":"2024-03-01"}`,
		`{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_title":"Moby Dick; or, The Whale","dc_format":"pdf",
		  "dc_creator":["Melville, Herman"],"dc_identifier":["isbn:9780306406157"],"rem_remediationDate":"2024-01-15"}`,
		`{"emma_repository":"ace","emma_repositoryRecordId":"a7","dc_title":"Whaling Voyages","dc_format":"pdf",
		  "emma_formatVersion":"1.7","dc_creator":["Scoresby, William"],"dc_identifier":["oclc:0042"],"dc_publisher":"Penguin Books",
		  "dc_description":"An account of arctic whaling.","emma_publicationDate":"1820-01-01"}`,
		`{"emma_repository":"emma","emma_repositoryRecordId":"u3","dc_title":"A Treatise on Algebra","dc_format":"brf",
		  "dc_creator":["Peacock, George"],"dc_subject":["Mathematics"],"rem_remediationDate":"2023-06-30"}`,
		`{"emma_repository":"internetArchive","emma_repositoryRecordId":"it1","dc_title":"It","dc_format":"daisy",
		  "dc_creator":["King, Stephen"]}`,
		`{"emma_repository":"internetArchive","emma_repositoryRecordId":"ham1","dc_title":"Hamlet","dc_format":"daisy",
		  "dc_creator":["Shakespeare, William"],"dc_description":"To be, or not to be: that is the question."}`,
	)
	if err := s.Upsert(ctx, recs); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"keyword stems", "q=whales", []string{"ace-a7-pdf-1.7", "emma-u1-epub", "emma-u1-pdf"}},
		{"keyword AND", "q=moby+whale", []string{"emma-u1-epub", "emma-u1-pdf"}},
		{"keyword phrase", "q=%22arctic+whaling%22", []string{"ace-a7-pdf-1.7"}},
		{"subject", "q=mathematics", []string{"emma-u3-brf"}},
		{"title", "title=algebra", []string{"emma-u3-brf"}},
		{"creator", "creator=melville", []string{"emma-u1-epub", "emma-u1-pdf"}},
		{"identifier typed", "identifier=isbn:9780306406157", []string{"emma-u1-epub", "emma-u1-pdf"}},
		{"identifier bare and oclc zeros", "identifier=42", []string{"ace-a7-pdf-1.7"}},
		{"identifier OR", "identifier=oclc:42+isbn:9780306406157&sort=title", []string{"emma-u1-epub", "emma-u1-pdf", "ace-a7-pdf-1.7"}},
		{"format OR", "format=epub&format=brf&sort=title", []string{"emma-u3-brf", "emma-u1-epub"}},
		{"publisher with format", "publisher=penguin&format=pdf", []string{"ace-a7-pdf-1.7"}},
		{"format feature", "formatFeature=tts", []string{"emma-u1-epub"}},
		{"a11y feature", "accessibilityFeature=MathML", []string{"emma-u1-epub"}},
		{"collection", "collection=classics", []string{"emma-u1-epub"}},
		{"repository", "repository=ace", []string{"ace-a7-pdf-1.7"}},
		{"format version", "formatVersion=1.7", []string{"ace-a7-pdf-1.7"}},
		{"remediation date on or after", "lastRemediationDate=2024-01-15&sort=title", []string{"emma-u1-epub", "emma-u1-pdf"}},
		{"publication date", "publicationDate=1850-01-01", []string{"emma-u1-epub"}},
		{"sort title", "repository=emma&sort=title", []string{"emma-u3-brf", "emma-u1-epub", "emma-u1-pdf"}},
		{"sort title after", "repository=emma&sort=title&searchAfterId=emma-u1-epub&searchAfterValue=Moby+Dick%3B+or%2C+The+Whale", []string{"emma-u1-pdf"}},
		{"sort remediation date", "format=epub&format=pdf&format=brf&sort=lastRemediationDate", []string{"emma-u1-epub", "emma-u1-pdf", "emma-u3-brf", "ace-a7-pdf-1.7"}},
		{"sort date after", "format=epub&format=pdf&format=brf&sort=lastRemediationDate&searchAfterId=emma-u1-pdf&searchAfterValue=2024-01-15", []string{"emma-u3-brf", "ace-a7-pdf-1.7"}},
		{"sort date after nulls", "format=pdf&sort=publicationDate&searchAfterId=ace-a7-pdf-1.7&searchAfterValue=1820-01-01", []string{"emma-u1-pdf"}},
		{"sort date within nulls", "format=pdf&sort=publicationDate&searchAfterId=emma-u1-pdf&searchAfterValue=", nil},
		{"size and from", "repository=emma&sort=title&size=1&from=1", []string{"emma-u1-epub"}},
		{"group by title id", "q=whale&group=emma_titleId", []string{"ace-a7-pdf-1.7", "emma-u1-epub", "emma-u1-pdf"}},
		{"group page size", "q=whale&group=emma_titleId&size=1", []string{"ace-a7-pdf-1.7"}},
		{"group page offset", "q=whale&group=emma_titleId&size=1&from=1", []string{"emma-u1-epub", "emma-u1-pdf"}},
		{"group by repository record id", "format=pdf&format=epub&group=emma_repositoryRecordId&size=1", []string{"ace-a7-pdf-1.7"}},
		{"no match", "q=zebra", nil},
		// Terms made only of English stop words fall back to the 'simple'
		// configuration; other terms keep the 'english' configuration.
		{"stop word title", "title=the&sort=title", []string{"emma-u1-epub", "emma-u1-pdf"}},
		{"stop word title it", "title=It", []string{"internetArchive-it1-daisy"}},
		{"stop word phrase", "q=To+be+or+not+to+be", []string{"internetArchive-ham1-daisy"}},
		{"stop words plus content", "q=the+hamlet", []string{"internetArchive-ham1-daisy"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatal(err)
			}
			q, err := search.ParseQuery(values, enums)
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Search(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(ids(got), tt.want) {
				t.Fatalf("got %v, want %v", ids(got), tt.want)
			}
		})
	}

	// Relevance: the record matching in title and description ranks first.
	q, err := search.ParseQuery(url.Values{"q": {"whaling"}}, enums)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Search(ctx, q)
	if err != nil || len(got) != 3 || got[0].TitleID != "oclc:42" {
		t.Fatalf("whaling: %v %v", ids(got), err)
	}

	// Update replaces the stored document.
	upd := parse(t, enums, `{"emma_repository":"emma","emma_repositoryRecordId":"u3","dc_title":"Algebra Revised","dc_format":"brf"}`)
	if err := s.Upsert(ctx, upd); err != nil {
		t.Fatal(err)
	}
	got, err = s.Get(ctx, []schema.Identifier{
		{RecordID: "emma-u3-brf"},
		{Repository: "emma", RepositoryRecordID: "u1", Format: "pdf"},
		{RecordID: "emma-u3-brf"},
		{RecordID: "emma-none-pdf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids(got), []string{"emma-u3-brf", "emma-u1-pdf"}) || got[0].Title != "Algebra Revised" || got[0].DateAccepted != "" ||
		len(got[0].Subject) != 0 {
		t.Fatalf("get: %+v", got)
	}

	// Delete: an identifier without a version removes every version.
	found, err := s.Delete(ctx, []schema.Identifier{
		{Repository: "ace", RepositoryRecordID: "a7", Format: "pdf"},
		{RecordID: "emma-u1-epub"},
		{RecordID: "emma-u1-epub"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(found, []bool{true, true, false}) {
		t.Fatalf("found %v", found)
	}
	q, err = search.ParseQuery(url.Values{"format": {"epub", "pdf", "brf"}, "sort": {"title"}}, enums)
	if err != nil {
		t.Fatal(err)
	}
	got, err = s.Search(ctx, q)
	if err != nil || !slices.Equal(ids(got), []string{"emma-u3-brf", "emma-u1-pdf"}) {
		t.Fatalf("after delete: %v %v", ids(got), err)
	}
}
