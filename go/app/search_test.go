package app_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/idsproject/emma/app"
)

const golden4 = "../testdata/golden/4/"

// fakeIndex stands in for the emma-index Search API: it records each
// request and answers with the index response recorded for title=man
// (testdata/golden/4/records/index_title_man.json). As the real service
// does, it rejects requests without the API key and answers 400 for an
// invalid repository or a publicationDate filter.
type fakeIndex struct {
	mu       sync.Mutex
	requests []string
	headers  []http.Header
	body     []byte
	empty    bool
}

func (f *fakeIndex) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.URL.RequestURI())
	f.headers = append(f.headers, r.Header.Clone())
	empty := f.empty
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("X-API-Key") != "test-key" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"missing or invalid API key"}`))
		return
	}
	q := r.URL.Query()
	if q.Get("repository") == "bogus" || q.Has("publicationDate") {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad query parameter"}`))
		return
	}
	if empty {
		_, _ = w.Write([]byte("[]"))
		return
	}
	_, _ = w.Write(f.body)
}

func (f *fakeIndex) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests, f.headers = nil, nil
}

func (f *fakeIndex) last() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.requests...)
}

// searchServer is authServer with the Search slice wired to a fake index.
func searchServer(t *testing.T, env ...string) (*httptest.Server, *app.Application, *fakeIndex) {
	t.Helper()
	body, err := os.ReadFile(golden4 + "records/index_title_man.json")
	if err != nil {
		t.Fatal(err)
	}
	fi := &fakeIndex{body: body}
	idx := httptest.NewServer(fi)
	t.Cleanup(idx.Close)
	srv, a := authServer(t, append([]string{
		"EMMA_INDEX_URL=" + idx.URL, "INGEST_API_KEY=test-key",
		"IA_ENABLED=true", "ACE_ENABLED=true", "BV_ENABLED=true",
	}, env...)...)
	return srv, a, fi
}

func readTSV(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(golden4 + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if line := sc.Text(); line != "" {
			out = append(out, strings.Split(line, "\t"))
		}
	}
	return out
}

// TestSearchIndexRequests replays the emma-index request the Rails
// application made for each search URL (testdata/golden/4/
// index_requests.tsv, recorded from the Rails log): aliases, pagination,
// identifier extraction, publisher-only formats and the sort rules.
func TestSearchIndexRequests(t *testing.T) {
	srv, _, fi := searchServer(t)
	fi.empty = true
	c := newClient(t, srv)
	for _, row := range readTSV(t, "index_requests.tsv") {
		path, want := row[0], strings.TrimSpace(row[2])
		fi.reset()
		c.get(path)
		got := strings.Join(fi.last(), " ")
		if got != want {
			t.Errorf("%s:\n got  %s\n want %s", path, got, want)
		}
	}
	for _, h := range fi.headers {
		if h.Get("X-API-Key") != "test-key" {
			t.Errorf("index request without X-API-Key")
		}
	}
}

// TestStatusMatrix4 replays the status codes and redirects recorded from
// Rails for the slice-4 routes (testdata/golden/4/status_matrix.tsv).
func TestStatusMatrix4(t *testing.T) {
	srv, _, _ := searchServer(t)
	// Deliberate differences (TRANSLATION_PROGRESS slice 4): the Rails
	// search_call list JSON/XML fails ("String does not have #dig
	// method", 404); Go answers the list.
	skip := map[string]bool{
		"test_adm /search_call.json": true,
		"test_adm /search_call.xml":  true,
	}
	clients := map[string]*client{}
	for _, row := range readTSV(t, "status_matrix.tsv") {
		user, path, status := row[0], row[1], row[2]
		loc := ""
		if len(row) > 3 {
			loc = row[3]
		}
		if skip[user+" "+path] || selfRedirect(path, status, loc) {
			continue
		}
		c := clients[user]
		if c == nil {
			c = newClient(t, srv)
			if user != "anonymous" {
				c.signInAs(fixtureUsers[user])
			}
			clients[user] = c
		}
		s, l, _, _ := c.do(http.MethodGet, path, nil, "Accept", "*/*")
		if fmtInt(int64(s)) != status || l != loc {
			t.Errorf("%s %s = %d %q; want %s %q", user, path, s, l, status, loc)
		}
	}
}

// selfRedirect reports a Rails redirect to the request itself (parameters
// re-sorted). Rails PaginationConcern#cleanup_pagination calls
// will_redirect after ParamsConcern#conditional_redirect has run, so the
// flag stays in the session and redirects the next request of a signed-in
// session to itself. Go does not reproduce this (TRANSLATION_PROGRESS
// slice 4, deliberate differences).
func selfRedirect(path, status, loc string) bool {
	if status != "302" || loc == "" {
		return false
	}
	norm := func(s string) string {
		u, err := url.Parse(s)
		if err != nil {
			return s
		}
		return u.Path + "?" + u.Query().Encode()
	}
	return norm(path) == norm(loc)
}

// TestSearchInjection checks that search terms reach emma-index only as
// encoded query values, that only allow-listed parameter names are sent,
// and that the search_call "like" filter is a bind parameter.
func TestSearchInjection(t *testing.T) {
	srv, _, fi := searchServer(t)
	fi.empty = true
	c := newClient(t, srv)
	evil := "man'; DROP TABLE search_calls;--"
	fi.reset()
	c.get("/search/direct?title=" + url.QueryEscape(evil) + "&sort=" + url.QueryEscape("title; DELETE") +
		"&" + url.QueryEscape("repository) OR 1=1--") + "=x&engine=" + url.QueryEscape("http://evil.example/"))
	reqs := fi.last()
	if len(reqs) != 1 {
		t.Fatalf("requests = %v", reqs)
	}
	u, err := url.Parse(reqs[0])
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("title") != evil || q.Get("sort") != "title; DELETE" {
		t.Errorf("values not passed verbatim as parameters: %v", q)
	}
	for k := range q {
		switch k {
		case "title", "sort":
		default:
			t.Errorf("unexpected parameter %q sent to the index", k)
		}
	}
	admin := newClient(t, srv)
	admin.signInAs(fixtureUsers["test_adm"])
	for _, like := range []string{"'; DROP TABLE search_calls;--", `%`, `_`, `\`} {
		s, _, body := admin.get("/search_call?like=" + url.QueryEscape(like))
		if s != http.StatusOK {
			t.Errorf("like %q: status %d", like, s)
		}
		if strings.Contains(body, "Mansfield") {
			t.Errorf("like %q matched literally absent text", like)
		}
	}
	s, _, body := admin.get("/search_call?like=Mansfield")
	if s != http.StatusOK || !strings.Contains(body, `total-count">2<`) {
		t.Errorf("like Mansfield: %d (want 2 rows)", s)
	}
}

// TestSearchSaveSearches checks SEARCH_SAVE_SEARCHES: off by default; when
// true a search is stored with the intended PARAMETER_MAP mapping.
func TestSearchSaveSearches(t *testing.T) {
	count := func(a *app.Application) int {
		var n int
		if err := a.Models.DB.QueryRow(context.Background(), "SELECT count(*) FROM search_calls").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	srv, a, _ := searchServer(t)
	before := count(a)
	newClient(t, srv).get("/search?title=man")
	if count(a) != before {
		t.Errorf("search saved with SEARCH_SAVE_SEARCHES unset")
	}
	srv, a, _ = searchServer(t, "SEARCH_SAVE_SEARCHES=true")
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_dso_1"])
	c.get("/search?title=man&fmt[]=pdf&fmt[]=epub&sort=title&page=2")
	var query, filter, sort, page, result string
	var user int64
	err := a.Models.DB.QueryRow(context.Background(), `SELECT query::text, filter::text, sort::text, page::text,
		coalesce(result::text, ''), user_id FROM search_calls ORDER BY id DESC LIMIT 1`).Scan(&query, &filter, &sort, &page, &result, &user)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`{"title":"man"}`, `{"format":["pdf","epub"]}`, `{"order":"title"}`, `{"number":"2"}`}
	for i, got := range []string{query, filter, sort, page} {
		if got != want[i] {
			t.Errorf("column %d = %s; want %s", i, got, want[i])
		}
	}
	if fmtInt(user) != idOf("test_dso_1") {
		t.Errorf("user_id = %d", user)
	}
	s, _, body := func() (int, string, string) {
		adm := newClient(t, srv)
		adm.signInAs(fixtureUsers["test_adm"])
		var id int64
		_ = a.Models.DB.QueryRow(context.Background(), "SELECT max(id) FROM search_calls").Scan(&id)
		st, _, b, _ := adm.do(http.MethodGet, "/search_call/"+fmtInt(id)+".json", nil)
		return st, "", b
	}()
	var show map[string]map[string]any
	if err := json.Unmarshal([]byte(body), &show); err != nil || s != http.StatusOK {
		t.Fatalf("show json %d %s", s, body)
	}
	if show["search_call"]["title"] != "man" || show["search_call"]["sort"] != "title" {
		t.Errorf("as_search_parameters = %v", show["search_call"])
	}
}

// TestSearchValidate checks /search/validate.
func TestSearchValidate(t *testing.T) {
	srv, _, _ := searchServer(t)
	c := newClient(t, srv)
	// Recorded from Rails: the identifier terms are joined before casting.
	s, _, body, _ := c.do(http.MethodGet, "/search/validate?identifier=isbn:9781006335204%20foo%20isbn:123", nil)
	want := `{"valid":false,"ids":[],"errors":["\"isbn:9781006335204fooisbn123\" is not a valid ISBN"]}`
	if s != http.StatusOK || body != want {
		t.Errorf("validate = %d %s\nwant %s", s, body, want)
	}
	if s, _, _, _ := c.do(http.MethodGet, "/search/validate", nil); s != http.StatusNoContent {
		t.Errorf("validate without identifier = %d", s)
	}
}

// TestSearchIndexUnavailable checks the error page when emma-index cannot
// be reached.
func TestSearchIndexUnavailable(t *testing.T) {
	srv, _ := authServer(t, "EMMA_INDEX_URL=http://127.0.0.1:1", "INGEST_API_KEY=test-key")
	c := newClient(t, srv)
	s, _, body := c.get("/search?title=man")
	if s != http.StatusBadRequest || !strings.Contains(body, "EMMA Unified Search") {
		t.Errorf("unreachable index: %d", s)
	}
	s, _, jbody, _ := c.do(http.MethodGet, "/search.json?title=man", nil)
	if s != http.StatusBadRequest || !strings.Contains(jbody, `"parts"`) {
		t.Errorf("unreachable index json: %d %s", s, jbody)
	}
}

// TestSearchPartnerFlags checks section 4c: with the partner flags off,
// partner records, repository filter entries and links do not appear.
func TestSearchPartnerFlags(t *testing.T) {
	body, err := os.ReadFile(golden4 + "records/index_title_man.json")
	if err != nil {
		t.Fatal(err)
	}
	fi := &fakeIndex{body: body}
	idx := httptest.NewServer(fi)
	t.Cleanup(idx.Close)
	srv, _ := authServer(t, "EMMA_INDEX_URL="+idx.URL, "INGEST_API_KEY=test-key",
		"IA_ENABLED=false", "ACE_ENABLED=false", "BV_ENABLED=false")
	c := newClient(t, srv)
	for _, path := range []string{"/search?title=man", "/search/direct?title=man"} {
		s, _, page := c.get(path)
		if s != http.StatusOK {
			t.Fatalf("%s: %d", path, s)
		}
		for _, partner := range []string{"internetArchive", "ace", "biblioVault"} {
			for _, marker := range []string{`value="` + partner + `"`, `data-dl-src="` + partner + `"`, `class="repository logo ` + partner + `"`} {
				if strings.Contains(page, marker) {
					t.Errorf("%s: %s shown with its flag off (%s)", path, partner, marker)
				}
			}
		}
		if !strings.Contains(page, `data-dl-src="emma"`) {
			t.Errorf("%s: EMMA records missing", path)
		}
	}
}
