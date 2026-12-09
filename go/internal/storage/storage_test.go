package storage_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/idsproject/emma/internal/s3fake"
	"github.com/idsproject/emma/internal/services/awss3"
	"github.com/idsproject/emma/internal/storage"
)

// TestFileDataJSON checks the Shrine file_data shape against the fixture
// value of test/fixtures/uploads.yml (emma_completed).
func TestFileDataJSON(t *testing.T) {
	const fixture = `{"id":"e26602a61f196d2a022e9399af04619c.epub","storage":"store","metadata":{"filename":"pg2148.epub","size":249387,"mime_type":"application/epub+zip"}}`
	f := storage.ParseFileData(fixture)
	if f == nil {
		t.Fatal("not parsed")
	}
	if got := f.JSON(); got != fixture {
		t.Errorf("JSON = %s", got)
	}
	if f.Extension() != "epub" {
		t.Errorf("Extension = %q", f.Extension())
	}
	for _, blank := range []string{"", " ", "{}", "nope", `{"storage":"cache"}`} {
		if storage.ParseFileData(blank) != nil {
			t.Errorf("%q parsed", blank)
		}
	}
}

var reGenerated = regexp.MustCompile(`^[0-9a-f]{32}(\.[a-z0-9]+)?$`)

func TestGenerateID(t *testing.T) {
	for name, ext := range map[string]string{
		"pg2148.epub": ".epub", "../../etc/passwd": "", "a.P D-F": ".pdf", "noext": "", "x.tar.gz": ".gz",
	} {
		id := storage.GenerateID(name)
		if !reGenerated.MatchString(id) || !strings.HasSuffix(id, ext) || (ext == "" && strings.Contains(id, ".")) {
			t.Errorf("GenerateID(%q) = %q", name, id)
		}
	}
	for _, bad := range []string{"../x", "a/b", "", ".hidden", "a..b"} {
		if storage.ValidID(bad) {
			t.Errorf("ValidID(%q)", bad)
		}
	}
}

func roundTrip(t *testing.T, s *storage.Storage) {
	t.Helper()
	ctx := context.Background()
	body := []byte(strings.Repeat("remediated content ", 20))
	f, err := s.Upload(ctx, bytes.NewReader(body), storage.Metadata{Filename: "book.epub", Size: int64(len(body)), MimeType: "application/epub+zip"})
	if err != nil {
		t.Fatal(err)
	}
	if f.Storage != storage.Cache || !reGenerated.MatchString(f.ID) {
		t.Fatalf("upload: %+v", f)
	}
	stored, err := s.Promote(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Storage != storage.Store || stored.ID == f.ID || stored.Metadata != f.Metadata {
		t.Fatalf("promote: %+v", stored)
	}
	if ok, _ := s.CacheBackend.Exists(ctx, f.ID); ok {
		t.Error("cached copy not deleted")
	}
	rc, err := s.Open(ctx, stored)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, body) {
		t.Error("content differs")
	}
	if err := s.Delete(ctx, stored); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, stored); err != storage.ErrNotFound {
		t.Errorf("open deleted: %v", err)
	}
	if err := s.Delete(ctx, stored); err != nil {
		t.Errorf("delete missing: %v", err)
	}
	if _, err := s.Open(ctx, storage.FileData{ID: "../secret", Storage: storage.Store}); err != storage.ErrInvalidID {
		t.Errorf("traversal: %v", err)
	}
}

func TestFileSystem(t *testing.T) {
	s, err := storage.NewFileSystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, s)
	if u, _ := s.URL(context.Background(), storage.FileData{ID: "abc.epub", Storage: storage.Store}, time.Hour); u != "" {
		t.Errorf("file system URL = %q", u)
	}
}

func TestS3(t *testing.T) {
	fake := s3fake.New()
	defer fake.Close()
	client, err := awss3.NewClient(context.Background(), awss3.Options{Region: "us-east-1", AccessKey: "AKID", SecretKey: "SECRET", Endpoint: fake.URL})
	if err != nil {
		t.Fatal(err)
	}
	s := storage.NewS3(client, "emma-bucket", false)
	roundTrip(t, s)
	for _, req := range fake.Requests {
		if strings.HasPrefix(req, "PUT ") && !strings.Contains(req, "/emma-bucket/rwl_upload") {
			t.Errorf("object outside the local prefixes: %s", req)
		}
	}

	// Presigned download URL.
	ctx := context.Background()
	f, err := s.Upload(ctx, strings.NewReader("data data data"), storage.Metadata{Filename: "x.pdf", Size: 14})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.URL(ctx, f, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u, "X-Amz-Expires=600") || !strings.Contains(u, "/emma-bucket/rwl_upload_cache/"+f.ID) {
		t.Errorf("presigned URL = %s", u)
	}
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "data data data" {
		t.Errorf("GET presigned = %q", b)
	}

	// Deployed prefixes.
	d := storage.NewS3(client, "emma-bucket", true)
	if b := d.StoreBackend.(*storage.S3); b.Prefix != "upload" {
		t.Errorf("deployed prefix %q", b.Prefix)
	}

	// Bucket listing for the admin page.
	svc := &awss3.Service{Client: client, Buckets: map[string]string{"emma": "emma-bucket"}}
	table, err := svc.ObjectTable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Buckets) != 1 || len(table.Objects["emma-bucket"]) != 1 || table.Objects["emma-bucket"][0].Prefix != "rwl_upload_cache/" {
		t.Errorf("table = %+v", table)
	}
}
