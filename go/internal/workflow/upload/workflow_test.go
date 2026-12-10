package upload_test

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/fileformat"
	"github.com/idsproject/emma/internal/i18n"
	recupload "github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/services/ingest"
	"github.com/idsproject/emma/internal/storage"
	"github.com/idsproject/emma/internal/testdb"
	wf "github.com/idsproject/emma/internal/workflow/upload"
	"github.com/idsproject/emma/locales"
)

const golden5 = "../../../testdata/golden/5/"

// fakeIndex records Ingest API requests.
type fakeIndex struct {
	mu       sync.Mutex
	requests []string
	status   int
	body     string
}

func (f *fakeIndex) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path+" "+string(b))
	status, body := f.status, f.body
	f.mu.Unlock()
	if status == 0 {
		status = http.StatusAccepted
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

type env struct {
	deps  *wf.Deps
	index *fakeIndex
	user  *wf.User
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.Open(t)
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.NewFileSystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	idx := &fakeIndex{}
	srv := httptest.NewServer(idx)
	t.Cleanup(srv.Close)
	m := data.UploadModel{
		DB: pool, Cfg: recupload.LoadConfig(store), Groups: recupload.LoadGroups(store),
		Naming: fileformat.Load(store), SIDs: &recupload.SIDGenerator{}, Storage: st,
		BaseURL: "https://emma.example.org",
	}
	d := &wf.Deps{
		Uploads: m, Storage: st, Ingest: ingest.New(srv.URL, "k", "", store, 1000), Store: store,
		MinSize: 100, MissingTitle: "[TITLE MISSING]", Formats: []string{"epub", "pdf"},
	}
	dso := testdb.Identify("test_dso_1")
	return &env{deps: d, index: idx, user: &wf.User{ID: dso, Email: "test_dso_1@virginia.edu"}}
}

// row is the recorded rows_<step>.tsv representation of a record.
func row(u *data.Upload) string {
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	return strings.Join([]string{strconv.FormatInt(u.ID, 10), s(u.State), s(u.Phase), s(u.EditState), s(u.Fmt), s(u.Ext), s(u.EmmaData), s(u.EditEmmaData)}, "\t")
}

// goldenRow returns the recorded row of the record created by the Rails
// write sequence, with its id and submission id replaced by the given ones.
func goldenRow(t *testing.T, step string, id int64, sid, base string) string {
	t.Helper()
	f, err := os.Open(golden5 + "rows_" + step + ".tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "787258273\t") {
			line = strings.Replace(line, "787258273", strconv.FormatInt(id, 10), 1)
			line = strings.ReplaceAll(line, "u6b19b20cn53", sid)
			return strings.ReplaceAll(line, "http://127.0.0.1:3999", base)
		}
	}
	return ""
}

func meta(kv ...string) *recupload.Meta {
	m := recupload.NewMeta()
	for i := 0; i+1 < len(kv); i += 2 {
		m.Set(kv[i], kv[i+1])
	}
	return m
}

// TestWorkflowSequence drives the single-entry workflow through the steps
// recorded from Rails (testdata/contract/record_slice5_writes.sh) and
// compares the uploads row after each step.
func TestWorkflowSequence(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const base = "http://127.0.0.1:3999"
	opt := wf.Options{ForceDelete: true}

	// GET /upload/new
	w := wf.Generate(ctx, e.deps, nil, wf.Create, e.user, opt, base, "")
	w.Fire(ctx, wf.EvCreate, meta("user_id", strconv.FormatInt(e.user.ID, 10)))
	if w.HasFailures() {
		t.Fatalf("new: %v", w.Failures)
	}
	rec := w.ResultRecord()
	sid := *rec.SubmissionID
	check := func(step string) {
		t.Helper()
		got, err := e.deps.Uploads.Get(ctx, rec.ID)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if want := goldenRow(t, step, rec.ID, sid, base); row(got) != want {
			t.Errorf("%s:\n got %s\nwant %s", step, row(got), want)
		}
	}
	check("new")

	// POST /upload/upload?id=N
	rec, _ = e.deps.Uploads.Get(ctx, rec.ID)
	w = wf.Generate(ctx, e.deps, rec, "", e.user, opt, base, "")
	w.Fire(ctx, wf.EvUpload, wf.Uploader(func(ctx context.Context) wf.UploadResult {
		f, err := e.deps.Storage.Upload(ctx, strings.NewReader(strings.Repeat("x", 249387)),
			storage.Metadata{Filename: "pg2148.epub", Size: 249387, MimeType: "application/epub+zip"})
		if err != nil {
			t.Fatal(err)
		}
		return wf.UploadResult{Status: 200, File: &f}
	}))
	if w.HasFailures() {
		t.Fatalf("upload: %v", w.Failures)
	}
	check("upload")

	// POST /upload/create?id=N
	rec, _ = e.deps.Uploads.Get(ctx, rec.ID)
	w = wf.Generate(ctx, e.deps, rec, "", e.user, opt, base, "")
	sub := meta("id", strconv.FormatInt(rec.ID, 10), "submission_id", sid, "dc_title", "Test Title", "dc_creator", "Author One",
		"dc_type", "movingImage", "dc_format", "rtf", "rem_complete", "true", "rem_status", "bornAccessible",
		"rem_comments", "Comment here", "emma_data", *rec.EmmaData)
	sub.Set("dc_language", []string{"arm"})
	w.Fire(ctx, wf.EvSubmit, sub)
	if w.HasFailures() {
		t.Fatalf("create: %v", w.Failures)
	}
	check("create")
	got, _ := e.deps.Uploads.Get(ctx, rec.ID)
	if f := data.FileData(got); f == nil || f.Storage != storage.Store {
		t.Errorf("file not promoted: %v", got.FileData)
	}

	// GET /upload/edit/N
	rec, _ = e.deps.Uploads.Get(ctx, rec.ID)
	w = wf.Generate(ctx, e.deps, rec, wf.Edit, e.user, opt, base, "")
	w.Fire(ctx, wf.EvEdit, meta("id", strconv.FormatInt(rec.ID, 10)))
	if w.HasFailures() {
		t.Fatalf("edit: %v", w.Failures)
	}
	check("edit")

	// PUT /upload/update/N
	rec, _ = e.deps.Uploads.Get(ctx, rec.ID)
	w = wf.Generate(ctx, e.deps, rec, "", e.user, opt, base, "")
	upd := meta("id", strconv.FormatInt(rec.ID, 10), "dc_title", "Changed Title", "dc_creator", "Author Two",
		"dc_type", "movingImage", "rem_complete", "true", "rem_status", "bornAccessible", "rem_comments", "Comment here")
	upd.Set("dc_language", []string{"arm"})
	w.Fire(ctx, wf.EvSubmit, upd)
	if w.HasFailures() {
		t.Fatalf("update: %v", w.Failures)
	}
	check("update")

	// Cancel a new submission (POST /upload/cancel?id=M).
	w = wf.Generate(ctx, e.deps, nil, wf.Create, e.user, opt, base, "")
	w.Fire(ctx, wf.EvCreate, meta("user_id", strconv.FormatInt(e.user.ID, 10)))
	other := w.ResultRecord()
	other, _ = e.deps.Uploads.Get(ctx, other.ID)
	w = wf.Generate(ctx, e.deps, other, "", e.user, opt, base, "")
	w.Fire(ctx, wf.EvCancel, meta())
	if w.HasFailures() {
		t.Fatalf("cancel: %v", w.Failures)
	}
	if _, err := e.deps.Uploads.Get(ctx, other.ID); err == nil {
		t.Error("canceled submission not removed")
	}
	check("cancel_post")

	// GET /upload/delete/N
	w = wf.Generate(ctx, e.deps, nil, wf.Remove, e.user, opt, base, "")
	w.Fire(ctx, wf.EvRemove, []string{strconv.FormatInt(rec.ID, 10)})
	if w.HasFailures() {
		t.Fatalf("delete: %v", w.Failures)
	}
	check("delete")

	// DELETE /upload/destroy/N
	e.index.requests = nil
	w = wf.Generate(ctx, e.deps, nil, wf.Remove, e.user, opt, base, wf.Removing)
	w.Fire(ctx, wf.EvSubmit, []string{strconv.FormatInt(rec.ID, 10)})
	if w.HasFailures() {
		t.Fatalf("destroy: %v", w.Failures)
	}
	if _, err := e.deps.Uploads.Get(ctx, rec.ID); err == nil {
		t.Error("record not destroyed")
	}
	if len(e.index.requests) != 1 || !strings.HasPrefix(e.index.requests[0], `POST /recordDeletes [{"serializer_type":"json","emma_repository":"emma","emma_repositoryRecordId":"`+sid+`","dc_format":"epub"}]`) {
		t.Errorf("index requests: %v", e.index.requests)
	}
	if len(w.ResultList()) != 1 {
		t.Errorf("destroy results: %v", w.ResultList())
	}

	// DELETE /upload/destroy/99999
	w = wf.Generate(ctx, e.deps, nil, wf.Remove, e.user, opt, base, wf.Removing)
	w.Fire(ctx, wf.EvSubmit, []string{"99999"})
	if !w.HasFailures() {
		t.Error("destroy of a missing record succeeded")
	}
}

// TestIndexFailureRemovesSubmission is add_to_index: a new submission
// the index rejects is removed.
func TestIndexFailureRemovesSubmission(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	opt := wf.Options{}
	w := wf.Generate(ctx, e.deps, nil, wf.Create, e.user, opt, "http://x", "")
	w.Fire(ctx, wf.EvCreate, meta("user_id", strconv.FormatInt(e.user.ID, 10)))
	rec := w.ResultRecord()
	f, err := e.deps.Storage.Upload(ctx, strings.NewReader(strings.Repeat("x", 5000)),
		storage.Metadata{Filename: "a.epub", Size: 5000, MimeType: "application/epub+zip"})
	if err != nil {
		t.Fatal(err)
	}
	_ = e.deps.Uploads.SetColumns(ctx, rec, map[string]any{"file_data": f.JSON()})
	e.index.status, e.index.body = 400, `{"document-1":[" : 'dc_title' is a required property"]}`
	rec, _ = e.deps.Uploads.Get(ctx, rec.ID)
	w = wf.Generate(ctx, e.deps, rec, "", e.user, opt, "http://x", "")
	w.Fire(ctx, wf.EvSubmit, meta("dc_title", "T", "rem_complete", "true"))
	if !w.HasFailures() || !strings.Contains(strings.Join(w.Failures, ";"), "missing field: dc_title") {
		t.Errorf("failures: %v", w.Failures)
	}
	if _, err := e.deps.Uploads.Get(ctx, rec.ID); err == nil {
		t.Error("unindexed submission kept")
	}
}

func TestNoTransition(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	rec, err := e.deps.Uploads.Find(ctx, testdb.UploadFixtureSIDs["emma_completed"])
	if err != nil {
		t.Fatal(err)
	}
	w := wf.Generate(ctx, e.deps, rec, wf.Create, e.user, wf.Options{}, "", "")
	w.Fire(ctx, wf.EvUpload, nil)
	if len(w.Failures) != 1 || w.Failures[0] != "There is no event upload defined for the completed state" {
		t.Errorf("failures: %v", w.Failures)
	}
}
