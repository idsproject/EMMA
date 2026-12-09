package data_test

import (
	"context"
	"testing"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/fileformat"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/testdb"
	"github.com/idsproject/emma/locales"
)

func uploadModel(t *testing.T) data.UploadModel {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	m := data.UploadModel{
		Cfg: upload.LoadConfig(store), Groups: upload.LoadGroups(store), Naming: fileformat.Load(store),
		SIDs: &upload.SIDGenerator{}, BaseURL: "https://emma.example.org",
	}
	return m
}

// TestUploadValid translates test/models/upload_test.rb: the "example"
// fixture is a valid record (attached_file_valid? adds no error without a
// file).
func TestUploadValid(t *testing.T) {
	pool := testdb.Open(t)
	m := uploadModel(t)
	m.DB = pool
	ctx := context.Background()
	u, err := m.Find(ctx, testdb.UploadFixtureSIDs["example"])
	if err != nil {
		t.Fatal(err)
	}
	if errs := m.Validate(u, 100, false); len(errs) > 0 {
		t.Errorf("example invalid: %v", errs)
	}
	if got := m.Label(u); got != "RWL - The Works of Edgar Allan Poe — Volume 2" {
		t.Errorf("label %q", got)
	}
}

func TestUploadList(t *testing.T) {
	pool := testdb.Open(t)
	m := uploadModel(t)
	m.DB = pool
	ctx := context.Background()
	dso := testdb.Identify("test_dso_1")
	own, err := m.List(ctx, data.UploadQuery{User: &dso})
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 6 {
		t.Errorf("own = %d", len(own))
	}
	org := testdb.Identify("one")
	n, err := m.Count(ctx, data.UploadQuery{OrgID: &org})
	if err != nil || n != 6 {
		t.Errorf("org count = %d %v", n, err)
	}
	completed, _ := m.Count(ctx, data.UploadQuery{States: []string{"completed"}, EditStates: []string{"completed"}})
	if completed != 3 {
		t.Errorf("completed = %d", completed)
	}
	counts, err := m.GroupCounts(ctx, data.UploadQuery{User: &dso})
	if err != nil {
		t.Fatal(err)
	}
	// As the Rails list_own page: Complete (3), ALL (3).
	if counts["done"] != 3 || counts["all"] != 3 || len(counts) != 2 {
		t.Errorf("group counts = %v", counts)
	}
	byID, _ := m.List(ctx, data.UploadQuery{IDs: []int64{testdb.Identify("example")}, SIDs: []string{testdb.UploadFixtureSIDs["edit_example"]}})
	if len(byID) != 2 {
		t.Errorf("ids/sids = %d", len(byID))
	}
	if _, err := m.List(ctx, data.UploadQuery{Sort: []data.SortKey{{Column: "x; drop"}}}); err == nil {
		t.Error("bad sort accepted")
	}
}

// TestUploadAssign follows the Rails recordings of the create workflow
// (testdata/golden/5/rows_new.tsv, rows_create.tsv): the record created by
// GET /upload/new and the metadata merged by POST /upload/create.
func TestUploadAssign(t *testing.T) {
	m := uploadModel(t)
	ctx := context.Background()
	u := &data.Upload{}
	f := upload.NewMeta()
	f.Set("repository", "emma")
	m.Assign(ctx, u, f, data.AssignInitializing, "http://127.0.0.1:3999")
	sid := *u.SubmissionID
	if !upload.ValidSID(sid) {
		t.Fatalf("sid %q", sid)
	}
	want := `{"emma_repository":"emma","emma_repositoryRecordId":"` + sid + `","emma_retrievalLink":"http://127.0.0.1:3999/download/` + sid + `"}`
	if *u.EmmaData != want {
		t.Errorf("new emma_data:\n got %s\nwant %s", *u.EmmaData, want)
	}
	// After the Uppy upload.
	fd := `{"id":"c9868b343e80a8bb5f912990a44f7db0.epub","storage":"cache","metadata":{"filename":"pg2148.epub","size":249387,"mime_type":"application/epub+zip"}}`
	u.FileData = &fd
	st := "validating"
	u.State, u.Phase = &st, ptr("create")
	sub := upload.NewMeta()
	for _, kv := range [][2]string{{"id", "1"}, {"submission_id", sid}, {"dc_title", "Test Title"}, {"dc_creator", "Author One"},
		{"dc_type", "movingImage"}, {"dc_format", "rtf"}, {"rem_complete", "true"}, {"rem_status", "bornAccessible"},
		{"dc_identifier", ""}, {"rem_comments", "Comment here"}} {
		sub.Set(kv[0], kv[1])
	}
	sub.Set("dc_language", []string{"arm"})
	m.Assign(ctx, u, sub, data.AssignUpdate, "http://127.0.0.1:3999")
	want = `{"emma_repository":"emma","emma_repositoryRecordId":"` + sid + `","emma_retrievalLink":"http://127.0.0.1:3999/download/` + sid +
		`","dc_creator":["Author One"],"dc_format":"rtf","dc_language":["arm"],"dc_title":"Test Title","dc_type":"movingImage",` +
		`"rem_comments":"Comment here","rem_complete":true,"rem_status":"bornAccessible"}`
	if *u.EmmaData != want {
		t.Errorf("create emma_data:\n got %s\nwant %s", *u.EmmaData, want)
	}
	if *u.Fmt != "rtf" || *u.Ext != "epub" {
		t.Errorf("fmt/ext = %s/%s", *u.Fmt, *u.Ext)
	}
}

func ptr(s string) *string { return &s }
