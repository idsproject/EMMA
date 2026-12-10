package app_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/app"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/i18n"
	indexapp "github.com/idsproject/emma/internal/index/app"
	indexconfig "github.com/idsproject/emma/internal/index/config"
	"github.com/idsproject/emma/internal/index/pgstore"
	"github.com/idsproject/emma/internal/testdb"
	"github.com/idsproject/emma/locales"
)

const integrationKey = "integration-key"

// indexServer runs the real emma-index (pgstore backend) on a scratch
// database migrated with "emma-index migrate". It skips without DB_URL or
// the CREATEDB privilege.
func indexServer(t *testing.T, store *i18n.Store) *httptest.Server {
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
	name := "emma_index_it_" + hex.EncodeToString(b[:])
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
	dir, err := filepath.Abs("../index-migrations")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_URL", u.String())
	t.Setenv("MIGRATIONS_DIR", dir)
	if err := indexapp.RunMigrations(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	cfg, err := indexconfig.Load([]string{"DEPLOYMENT=local", "INGEST_API_KEY=" + integrationKey, "DB_URL=" + u.String()})
	if err != nil {
		t.Fatal(err)
	}
	idx, err := indexapp.New(quietLogger(), cfg, store, pgstore.New(pool))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(idx.Handler())
	t.Cleanup(srv.Close)
	return srv
}

// logCapture keeps the WARN records of the EMMA server.
type logCapture struct {
	mu      sync.Mutex
	records []map[string]string
}

func (l *logCapture) Enabled(_ context.Context, lv slog.Level) bool { return lv >= slog.LevelWarn }
func (l *logCapture) WithAttrs([]slog.Attr) slog.Handler            { return l }
func (l *logCapture) WithGroup(string) slog.Handler                 { return l }
func (l *logCapture) Handle(_ context.Context, r slog.Record) error {
	m := map[string]string{"msg": r.Message}
	r.Attrs(func(a slog.Attr) bool { m[a.Key] = a.Value.String(); return true })
	l.mu.Lock()
	l.records = append(l.records, m)
	l.mu.Unlock()
	return nil
}

func (l *logCapture) find(msg string) map[string]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.records {
		if r["msg"] == msg {
			return r
		}
	}
	return nil
}

// getRecord fetches a submission from emma-index (POST /recordGets);
// nil when it is not indexed.
func getRecord(t *testing.T, idx, sid string) map[string]any {
	t.Helper()
	body := `[{"emma_repository":"emma","emma_repositoryRecordId":"` + sid + `","dc_format":"epub"}]`
	req, _ := http.NewRequest(http.MethodPost, idx+"/recordGets", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", integrationKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("recordGets: %d %s", resp.StatusCode, b)
	}
	var list []map[string]any
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatalf("recordGets: %v %s", err, b)
	}
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// unsetMenus are left unset in every submission of the test.
var unsetMenus = []string{"dc_rights", "dc_type", "rem_source", "rem_textQuality", "rem_status"}

// fillNew completes the rendered new-entry form the way the user and the
// form script do: the uploaded file's data in the hidden fields, the
// format from the upload response, and the required text fields.
func fillNew(t *testing.T, form url.Values, upload string, title string) {
	t.Helper()
	var resp map[string]any
	if err := json.Unmarshal([]byte(upload), &resp); err != nil {
		t.Fatal(err)
	}
	emma, _ := json.Marshal(resp["emma_data"])
	delete(resp, "emma_data")
	fd, _ := json.Marshal(resp)
	form.Set("upload[file_data]", string(fd))
	form.Set("upload[emma_data]", string(emma))
	form.Set("dc_format", "epub")
	form.Set("dc_title", title)
	form.Set("dc_creator", "Author One")
	form.Set("dc_language[]", "eng")
	form.Set("rem_complete", "true")
}

// TestUploadAgainstEmmaIndex submits, updates and removes an entry through
// the rendered forms against the real Go emma-index (no recordings), with
// the dc_rights, dc_type, rem_source, rem_textQuality and rem_status menus
// left unset, and checks a failed submission: back to the form with
// emma-index's message, and a WARN log line with the submission id.
func TestUploadAgainstEmmaIndex(t *testing.T) {
	pool := testdb.Open(t)
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	idx := indexServer(t, store)
	cfg, err := config.Load(store, []string{"DEPLOYMENT=local", "EMMA_TEST_SIGN_IN=true", "SHRINE_STORAGE_DIR=" + t.TempDir(),
		"EMMA_INDEX_URL=" + idx.URL, "INGEST_API_KEY=" + integrationKey}, "unknown")
	if err != nil {
		t.Fatal(err)
	}
	logs := &logCapture{}
	a, err := app.New(slog.New(logs), cfg, store, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_dso_1"])
	epub, err := os.ReadFile("../../test/fixtures/files/pg2148.epub")
	if err != nil {
		t.Fatal(err)
	}

	newEntry := func() (string, string, url.Values) {
		t.Helper()
		s, _, body := c.get("/upload/new")
		m, sm := reCreateAction.FindStringSubmatch(body), reSID5.FindStringSubmatch(body)
		if s != 200 || m == nil || sm == nil {
			t.Fatalf("new: %d", s)
		}
		form := browserForm(findForm(t, body, "/upload/create"))
		for _, k := range unsetMenus {
			if v := form.Get(k); v != "" {
				t.Fatalf("new form: unset menu %s submits %q", k, v)
			}
		}
		s, ub, _ := c.uploadFile("/upload/upload?id="+m[1], "pg2148.epub", "application/epub+zip", epub)
		if s != 200 {
			t.Fatalf("upload: %d %s", s, ub)
		}
		fillNew(t, form, ub, "Integration Title")
		return m[1], sm[1], form
	}
	submit := func(path string, form url.Values) (int, string) {
		t.Helper()
		form.Del("authenticity_token")
		s, loc, _ := c.post(http.MethodPost, path, form)
		return s, loc
	}
	flashOn := func(loc string) string {
		t.Helper()
		return html.UnescapeString(reTags5.ReplaceAllString(c.follow(loc), ""))
	}
	unsetIn := func(step string, rec map[string]any) {
		t.Helper()
		for _, k := range unsetMenus {
			if v, ok := rec[k]; ok {
				t.Errorf("%s: %s indexed as %v", step, k, v)
			}
		}
	}

	// Create.
	id, sid, form := newEntry()
	s, loc := submit("/upload/create?id="+id, form)
	if s != http.StatusFound || loc != "/home/welcome" {
		t.Fatalf("create: %d %q", s, loc)
	}
	if page := flashOn(loc); !strings.Contains(page, "Created EMMA entry "+sid) {
		t.Errorf("create: no success flash")
	}
	rec := getRecord(t, idx.URL, sid)
	if rec == nil || rec["dc_title"] != "Integration Title" {
		t.Fatalf("create: indexed %v", rec)
	}
	unsetIn("create", rec)

	// Update: the rendered edit form with a new title, menus still unset.
	s, _, body := c.get("/upload/edit/" + id)
	if s != 200 {
		t.Fatalf("edit: %d", s)
	}
	form = browserForm(findForm(t, body, "/upload/update/"+id))
	for _, k := range unsetMenus {
		if v := form.Get(k); v != "" {
			t.Fatalf("edit form: unset menu %s submits %q", k, v)
		}
	}
	form.Set("dc_title", "Changed Title")
	s, loc = submit("/upload/update/"+id, form)
	if s != http.StatusSeeOther {
		t.Fatalf("update: %d %q", s, loc)
	}
	rec = getRecord(t, idx.URL, sid)
	if rec == nil || rec["dc_title"] != "Changed Title" {
		t.Fatalf("update: indexed %v", rec)
	}
	unsetIn("update", rec)

	// A form rendered before the fix sent the "(unset)" label: it is left
	// out like an empty value.
	id2, sid2, form := newEntry()
	form.Set("dc_rights", "(unset)")
	if s, loc := submit("/upload/create?id="+id2, form); s != http.StatusFound || loc != "/home/welcome" {
		t.Fatalf("create with (unset): %d %q", s, loc)
	}
	if rec := getRecord(t, idx.URL, sid2); rec == nil {
		t.Error("create with (unset): not indexed")
	} else {
		unsetIn("create with (unset)", rec)
	}

	// A value emma-index rejects: back to the new-entry form with
	// emma-index's message, logged with the submission id.
	id3, sid3, form := newEntry()
	form.Set("dc_type", "notAType")
	s, loc = submit("/upload/create?id="+id3, form)
	if s != http.StatusFound || loc != "/upload/new" {
		t.Fatalf("rejected create: %d %q", s, loc)
	}
	if page := flashOn(loc); !strings.Contains(page, "'notAType' is not one of the allowed values") {
		t.Errorf("rejected create: emma-index message not shown on the form")
	}
	if w := logs.find("upload create failed"); w == nil || w["submission_id"] != sid3 || !strings.Contains(w["err"], "notAType") {
		t.Errorf("rejected create: WARN %v", w)
	}
	if getRecord(t, idx.URL, sid3) != nil {
		t.Error("rejected create: indexed")
	}

	// Remove: the rendered delete form.
	s, _, body = c.get("/upload/delete/" + id)
	if s != 200 {
		t.Fatalf("delete: %d", s)
	}
	form = browserForm(findForm(t, body, "/upload/destroy/"+id))
	s, loc = submit("/upload/destroy/"+id, form)
	if s != http.StatusSeeOther {
		t.Fatalf("destroy: %d %q", s, loc)
	}
	if page := flashOn(loc); !strings.Contains(page, "Removed EMMA entry "+sid) {
		t.Errorf("destroy: no success flash")
	}
	if rec := getRecord(t, idx.URL, sid); rec != nil {
		t.Errorf("destroy: still indexed %v", rec)
	}
}
