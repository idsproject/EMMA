package ingest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	rec "github.com/idsproject/emma/internal/records/ingest"
	"github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/locales"
)

// recorded returns the request bodies the Rails app sent to emma-index
// (testdata/golden/5/ingest_requests.txt: create, update, delete).
func recorded(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../testdata/golden/5/ingest_requests.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.HasPrefix(line, `>>> "`) {
			var body string
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, ">>> ")), &body); err != nil {
				t.Fatal(err)
			}
			out = append(out, body)
		}
	}
	return out
}

func TestRequestBodies(t *testing.T) {
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	cfg := upload.LoadConfig(store)
	want := recorded(t)
	if len(want) != 3 {
		t.Fatalf("%d recorded bodies", len(want))
	}
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, r.Method+" "+r.URL.Path+" "+r.Header.Get("X-API-Key")+" "+string(b))
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	c := New(srv.URL, "seed-key", "", store, 1000)
	opt := rec.Options{MissingTitle: "[TITLE MISSING]", MetadataFmt: func(s string) string { return s }}
	created := upload.DecodeMeta(`{"emma_repository":"emma","emma_repositoryRecordId":"u6b19b20cn53","emma_retrievalLink":"http://127.0.0.1:3999/download/u6b19b20cn53","dc_creator":["Author One"],"dc_format":"rtf","dc_language":["arm"],"dc_title":"Test Title","dc_type":"movingImage","rem_comments":"Comment here","rem_complete":true,"rem_status":"bornAccessible"}`)
	updated := upload.DecodeMeta(`{"dc_creator":["Author Two"],"dc_format":"epub","dc_language":["arm"],"dc_title":"Changed Title","dc_type":"movingImage","emma_repository":"emma","emma_repositoryRecordId":"u6b19b20cn53","emma_retrievalLink":"http://127.0.0.1:3999/download/u6b19b20cn53","rem_comments":"Comment here","rem_complete":true,"rem_status":"bornAccessible"}`)
	ctx := context.Background()
	for _, m := range []*upload.Meta{created, updated} {
		src := rec.Source{Meta: cfg.ParseEmmaData(m, true), Repository: "emma", SubmissionID: "u6b19b20cn53", Fmt: "epub", UpdatedAt: "2026-12-09"}
		if err := c.PutRecords(ctx, []*rec.Record{rec.New(src, opt)}); err != nil {
			t.Fatal(err)
		}
	}
	src := rec.Source{Meta: cfg.ParseEmmaData(updated, true), Repository: "emma", SubmissionID: "u6b19b20cn53", Fmt: "epub"}
	if err := c.DeleteRecords(ctx, rec.IdentifiersFor(src, nil)); err != nil {
		t.Fatal(err)
	}
	prefixes := []string{"PUT /records seed-key ", "PUT /records seed-key ", "POST /recordDeletes seed-key "}
	for i, b := range bodies {
		if b != prefixes[i]+want[i] {
			t.Errorf("request %d:\n got %s\nwant %s%s", i, b, prefixes[i], want[i])
		}
	}
}

func TestResponseErrors(t *testing.T) {
	store, _ := i18n.Load(locales.FS)
	tests := []struct {
		name     string
		status   int
		body     string
		deleting bool
		want     string
	}{
		{"accepted", 202, "", false, ""},
		{"missing fields", 400, `{"document-1":[" : 'emma_repository' is a required property"," : 'dc_format' is a required property"]}`, false,
			"EMMA Unified Ingest service error: 1 - missing fields: emma_repository, dc_format"},
		{"partial", 207, `{"document-2":[" : 'emma_repositoryRecordId' is a required property"]}`, false,
			"EMMA Unified Ingest service error: 2 - missing field: emma_repositoryRecordId"},
		{"field error", 400, `{"document-1":["dc_format,0 : 'xyz' is not one of"]}`, false,
			"EMMA Unified Ingest service error: 1 - field 'dc_format': ''xyz' is not one of'"},
		{"not found ignored", 207, `{"emma-u1-epub":["Document not found"]}`, true, ""},
		{"envelope", 400, `{"status":"error","message":"bad"}`, false, "EMMA Unified Ingest service error: bad"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			c := New(srv.URL, "k", "", store, 1000)
			var err error
			if tt.deleting {
				err = c.DeleteRecords(context.Background(), []rec.Identifier{{Repository: "emma", RepositoryRecordID: "u1", Format: "epub"}})
			} else {
				err = c.PutRecords(context.Background(), []*rec.Record{rec.New(rec.Source{Meta: upload.NewMeta()}, rec.Options{})})
			}
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
