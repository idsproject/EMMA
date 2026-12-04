package pgstore_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/index/app"
	"github.com/idsproject/emma/internal/index/config"
	"github.com/idsproject/emma/internal/index/pgstore"
	"github.com/idsproject/emma/locales"
)

// exchange is one request/response pair recorded by
// testdata/contract/index_contract.rb, which drives the unmodified Rails
// IngestService and SearchService against emma-index.
type exchange struct {
	Request *struct {
		Method      string  `json:"method"`
		Path        string  `json:"path"`
		Query       *string `json:"query"`
		ContentType *string `json:"content_type"`
		Body        *string `json:"body"`
		APIKey      bool    `json:"api_key"`
	} `json:"request"`
	Response *struct {
		Body   string `json:"body"`
		Status int    `json:"status"`
	} `json:"response"`
	Name string `json:"name"`
}

// TestGoldenContract replays, in order on an empty index, every request the
// Rails clients sent during the contract run and checks that emma-index
// answers with the recorded status and a byte-identical body. The recorded
// data holds no timestamps or generated ids, so no normalization is needed.
func TestGoldenContract(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/golden/1a/index_contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var exchanges []exchange
	if err := json.Unmarshal(raw, &exchanges); err != nil {
		t.Fatal(err)
	}
	pool := scratchDB(t)
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load([]string{"DEPLOYMENT=local", "INGEST_API_KEY=contract-key"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(slog.New(slog.NewTextHandler(io.Discard, nil)), cfg, store, pgstore.New(pool))
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler()

	replayed := 0
	for i, ex := range exchanges {
		if ex.Request == nil || ex.Response == nil {
			continue
		}
		target := ex.Request.Path
		if ex.Request.Query != nil && *ex.Request.Query != "" {
			target += "?" + *ex.Request.Query
		}
		var body io.Reader = http.NoBody
		if ex.Request.Body != nil {
			body = strings.NewReader(*ex.Request.Body)
		}
		req := httptest.NewRequest(ex.Request.Method, target, body)
		if ex.Request.ContentType != nil {
			req.Header.Set("Content-Type", *ex.Request.ContentType)
		}
		if ex.Request.APIKey {
			req.Header.Set("X-API-Key", "contract-key") //nolint:canonicalheader // as the Rails client sends it
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != ex.Response.Status || rec.Body.String() != ex.Response.Body {
			t.Errorf("#%d %s %s %s:\n got %d %s\nwant %d %s", i, ex.Name, ex.Request.Method, target,
				rec.Code, rec.Body.String(), ex.Response.Status, ex.Response.Body)
		}
		replayed++
	}
	if replayed < 15 {
		t.Fatalf("only %d exchanges replayed", replayed)
	}
}
