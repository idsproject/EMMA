package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/web"
	"github.com/idsproject/emma/locales"
)

func testClient(t *testing.T, url string) (*Client, *i18n.Store) {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	repos := rec.LoadRepositories(store, rec.PartnerFlags{IA: true, ACE: true, BV: true})
	return New(url, "key", "gateway-secret", repos, []string{"pdf", "epub"}), store
}

func TestQuery(t *testing.T) {
	c, _ := testClient(t, "http://index.invalid")
	for _, tc := range []struct{ in, want string }{
		{"title=man", "title=man"},
		{"q=man%20isbn:9781006335204", "identifier=isbn%3A9781006335204&q=man"},
		{"title[]=old&title[]=man", "title=%22old%22+%22man%22"},
		{"fmt[]=pdf&fmt[]=epub&title=man", "format=epub&format=pdf&title=man"},
		{"q=*&query=sea", "q=sea"},
		{"publisher=vintage", "format=epub&format=pdf&publisher=vintage"},
		{"title=man&sort=relevance&prev_id=a", "title=man"},
		{"title=man&sort=title&offset=100&prev_id=a&prev_value=The%2BMan", "searchAfterId=a&searchAfterValue=The+Man&sort=title&title=man"},
		{"identifier=oclc:00100000", "identifier=oclc%3A100000"},
		{"title=man&engine=http://evil&fatal=true&bogus=1", "title=man"},
	} {
		if got := c.Query(web.ParseParams(tc.in)).Encode(); got != tc.want {
			t.Errorf("%s: %s; want %s", tc.in, got, tc.want)
		}
	}
}

func TestGetRecordsErrors(t *testing.T) {
	var headers http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header.Clone()
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad query parameter"}`))
	}))
	defer srv.Close()
	c, store := testClient(t, srv.URL)
	res := c.GetRecords(context.Background(), web.ParseParams("repository=bogus"))
	if res.Err == nil || res.Err.Kind != ErrResponse || res.Err.Status != http.StatusBadRequest {
		t.Fatalf("err = %+v", res.Err)
	}
	if got := res.Err.Message(store); got != "EMMA Unified Search service error: bad query parameter" {
		t.Errorf("message = %q", got)
	}
	if headers.Get("X-API-Key") != "key" || headers.Get("X-Gateway-Auth") != "gateway-secret" {
		t.Errorf("headers = %v", headers)
	}
	c, _ = testClient(t, "http://127.0.0.1:1")
	if res := c.GetRecords(context.Background(), web.ParseParams("title=man")); res.Err == nil || res.Err.Kind != ErrConnect {
		t.Errorf("unreachable: %+v", res.Err)
	}
}
