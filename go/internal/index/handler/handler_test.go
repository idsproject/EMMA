package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/index/handler"
	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/internal/index/search"
	"github.com/idsproject/emma/locales"
)

// memBackend is an in-memory search.Backend: Search returns every record.
type memBackend struct {
	records map[string]schema.Record
	order   []string
}

func newMem() *memBackend { return &memBackend{records: map[string]schema.Record{}} }

func (m *memBackend) Search(_ context.Context, _ *search.Query) ([]schema.Record, error) {
	out := []schema.Record{}
	for _, id := range m.order {
		if r, ok := m.records[id]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memBackend) Upsert(_ context.Context, recs []schema.Record) error {
	for _, r := range recs {
		if _, ok := m.records[r.RecordID]; !ok {
			m.order = append(m.order, r.RecordID)
		}
		m.records[r.RecordID] = r
	}
	return nil
}

func (m *memBackend) match(id schema.Identifier) []string {
	var out []string
	for _, rid := range m.order {
		r, ok := m.records[rid]
		if !ok {
			continue
		}
		if id.Exact() && rid == id.Key() ||
			!id.Exact() && r.Repository == id.Repository && r.RepositoryRecordID == id.RepositoryRecordID && r.Format == id.Format {
			out = append(out, rid)
		}
	}
	return out
}

func (m *memBackend) Delete(_ context.Context, ids []schema.Identifier) ([]bool, error) {
	found := make([]bool, len(ids))
	for i, id := range ids {
		for _, rid := range m.match(id) {
			delete(m.records, rid)
			found[i] = true
		}
	}
	return found, nil
}

func (m *memBackend) Get(_ context.Context, ids []schema.Identifier) ([]schema.Record, error) {
	out := []schema.Record{}
	for _, id := range ids {
		for _, rid := range m.match(id) {
			out = append(out, m.records[rid])
		}
	}
	return out, nil
}

func (m *memBackend) Ping(context.Context) error { return nil }

func newHandler(t *testing.T) (*handler.Handler, *memBackend) {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	enums, err := schema.LoadEnums(store)
	if err != nil {
		t.Fatal(err)
	}
	mem := newMem()
	return &handler.Handler{
		Backend: mem, Enums: enums, APIKey: "secret-key",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, mem
}

func do(t *testing.T, h http.Handler, method, target, body, key string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if key != "" {
		req.Header.Set(handler.HeaderAPIKey, key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

const (
	docU1  = `{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_title":"Moby Dick","dc_format":"epub","dc_identifier":["isbn:9780306406157"]}`
	docU2  = `{"emma_repository":"emma","emma_repositoryRecordId":"u2","dc_title":"Typee","dc_format":"pdf"}`
	docBad = `{"emma_repository":"emma","dc_format":"pdf"}`
)

func TestRequireAPIKey(t *testing.T) {
	h, _ := newHandler(t)
	put := h.RequireAPIKey(http.HandlerFunc(h.PutRecords))
	tests := []struct {
		key  string
		want int
	}{
		{"", http.StatusUnauthorized},
		{"wrong", http.StatusUnauthorized},
		{"secret-key", http.StatusAccepted},
	}
	for _, tt := range tests {
		code, body := do(t, put, http.MethodPut, "/records", "["+docU1+"]", tt.key)
		if code != tt.want {
			t.Errorf("key %q: %d %s", tt.key, code, body)
		}
		if code == http.StatusUnauthorized && !strings.Contains(body, `"status":"error"`) {
			t.Errorf("key %q: body %s", tt.key, body)
		}
	}
}

func TestPutRecords(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantCode int
		wantBody string
	}{
		{"all accepted", "[" + docU1 + "," + docU2 + "]", http.StatusAccepted, ""},
		{"some rejected", "[" + docU1 + "," + docBad + "]", http.StatusMultiStatus,
			`{"document-2":[" : 'emma_repositoryRecordId' is a required property"," : 'dc_title' is a required property"]}`},
		{"all rejected", "[" + docBad + "]", http.StatusBadRequest,
			`{"document-1":[" : 'emma_repositoryRecordId' is a required property"," : 'dc_title' is a required property"]}`},
		{"empty list", "[]", http.StatusBadRequest, `{"message":"invalid request body: no records","status":"error"}`},
		{"not an array", docU1, http.StatusBadRequest, `{"message":"invalid request body: expected a JSON array of records","status":"error"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newHandler(t)
			code, body := do(t, http.HandlerFunc(h.PutRecords), http.MethodPut, "/records", tt.body, "")
			if code != tt.wantCode || body != tt.wantBody {
				t.Fatalf("got %d %s", code, body)
			}
		})
	}
}

func TestPutRecordsLimit(t *testing.T) {
	h, _ := newHandler(t)
	docs := make([]string, handler.MaxRecords+1)
	for i := range docs {
		docs[i] = docU2
	}
	code, _ := do(t, http.HandlerFunc(h.PutRecords), http.MethodPut, "/records", "["+strings.Join(docs, ",")+"]", "")
	if code != http.StatusBadRequest {
		t.Fatalf("got %d", code)
	}
}

func TestDeleteAndGetRecords(t *testing.T) {
	h, mem := newHandler(t)
	if code, body := do(t, http.HandlerFunc(h.PutRecords), http.MethodPut, "/records", "["+docU1+","+docU2+"]", ""); code != http.StatusAccepted {
		t.Fatalf("put: %d %s", code, body)
	}

	get := http.HandlerFunc(h.GetRecords)
	code, body := do(t, get, http.MethodPost, "/recordGets",
		`[{"emma_recordId":"emma-u2-pdf"},{"emma_repository":"emma","emma_repositoryRecordId":"u1","dc_format":"epub"},{"emma_recordId":"emma-zz-pdf"}]`, "")
	if code != http.StatusOK {
		t.Fatalf("get: %d %s", code, body)
	}
	var recs []schema.Record
	if err := json.Unmarshal([]byte(body), &recs); err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || recs[0].RecordID != "emma-u2-pdf" || recs[1].RecordID != "emma-u1-epub" ||
		recs[1].TitleID != "isbn:9780306406157" {
		t.Fatalf("get: %s", body)
	}
	if code, body := do(t, get, http.MethodPost, "/recordGets", `[{"emma_repositoryRecordId":"u1"}]`, ""); code != http.StatusBadRequest {
		t.Fatalf("get invalid: %d %s", code, body)
	}

	del := http.HandlerFunc(h.DeleteRecords)
	code, body = do(t, del, http.MethodPost, "/recordDeletes",
		`[{"emma_recordId":"emma-u1-epub"},{"emma_repository":"emma","emma_repositoryRecordId":"u2","dc_format":"epub"}]`, "")
	if code != http.StatusAccepted || body != "" {
		t.Fatalf("delete with not found: %d %s", code, body)
	}
	code, body = do(t, del, http.MethodPost, "/recordDeletes", `[{"emma_recordId":"emma-zz-pdf"},{"emma_repositoryRecordId":"u9"}]`, "")
	if code != http.StatusMultiStatus || !strings.HasPrefix(body, `{"document-2":[`) {
		t.Fatalf("delete with invalid: %d %s", code, body)
	}
	code, body = do(t, del, http.MethodPost, "/recordDeletes", `[{"emma_repositoryRecordId":"u9"}]`, "")
	if code != http.StatusBadRequest {
		t.Fatalf("delete all invalid: %d %s", code, body)
	}
	code, body = do(t, del, http.MethodPost, "/recordDeletes", `[{"emma_recordId":"emma-u2-pdf"}]`, "")
	if code != http.StatusAccepted || body != "" {
		t.Fatalf("delete: %d %s", code, body)
	}
	if len(mem.records) != 0 {
		t.Fatalf("left: %v", mem.records)
	}
}

func TestSearch(t *testing.T) {
	h, _ := newHandler(t)
	code, body := do(t, http.HandlerFunc(h.Search), http.MethodGet, "/search?q=whale", "", "")
	if code != http.StatusOK || body != "[]" {
		t.Fatalf("empty: %d %s", code, body)
	}
	code, body = do(t, http.HandlerFunc(h.Search), http.MethodGet, "/search?publisher=Penguin", "", "")
	if code != http.StatusBadRequest || !strings.HasPrefix(body, `{"message":"bad query parameter: publisher:`) ||
		!strings.HasSuffix(body, `"status":"error"}`) {
		t.Fatalf("publisher only: %d %s", code, body)
	}
}
