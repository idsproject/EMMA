package app_test

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/idsproject/emma/app"
)

const golden5 = "../testdata/golden/5/"

// users5 are the fixture accounts of the slice 5 recordings.
func users5(label string) string {
	if label == "test_staff_1" {
		return "test_staff_1@one_university.edu"
	}
	return fixtureUsers[label]
}

// fakeIngest answers the Ingest API (202) and records the requests.
type fakeIngest struct {
	mu       sync.Mutex
	requests []string
}

func (f *fakeIngest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path+" "+string(b))
	f.mu.Unlock()
	w.WriteHeader(http.StatusAccepted)
}

func (f *fakeIngest) all() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.requests...)
}

// uploadServer is authServer with the Uploads slice wired to a fake
// emma-index and file system storage.
func uploadServer(t *testing.T, env ...string) (*httptest.Server, *app.Application, *fakeIngest) {
	t.Helper()
	fi := &fakeIngest{}
	idx := httptest.NewServer(fi)
	t.Cleanup(idx.Close)
	srv, a := authServer(t, append([]string{"EMMA_INDEX_URL=" + idx.URL, "INGEST_API_KEY=test-key"}, env...)...)
	return srv, a, fi
}

func readTSV5(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(golden5 + name)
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

// TestStatusMatrix5 replays the status codes and redirects recorded from
// Rails for the slice-5 GET routes (testdata/golden/5/status_matrix.tsv).
func TestStatusMatrix5(t *testing.T) {
	srv, _, _ := uploadServer(t)
	clients := map[string]*client{}
	for _, row := range readTSV5(t, "status_matrix.tsv") {
		user, path, status := row[0], row[2], row[3]
		loc := ""
		if len(row) > 4 {
			loc = row[4]
		}
		if deliberate5(user, path) {
			continue
		}
		c := clients[user]
		if c == nil {
			c = newClient(t, srv)
			if user != "anonymous" {
				c.signInAs(users5(user))
			}
			clients[user] = c
		}
		s, l, _, _ := c.do(http.MethodGet, path, nil, "Accept", "text/html")
		if fmtInt(int64(s)) != status || l != loc {
			t.Errorf("%s %s = %d %q; want %s %q", user, path, s, l, status, loc)
		}
	}
}

// deliberate5 are the recorded Rails responses that Go deliberately does
// not reproduce (TRANSLATION_PROGRESS slice 5): /upload/records and the
// admin page failed in Rails with file system storage, and /download/:id
// redirected to a server file path.
func deliberate5(user, path string) bool {
	switch {
	case strings.HasPrefix(path, "/upload/records"):
		return true
	case strings.HasPrefix(path, "/upload/admin") && user == "test_adm":
		return true
	case strings.HasPrefix(path, "/download/") && (user == "test_dso_1" || user == "test_man_1" || user == "test_adm"):
		return true
	}
	return false
}

var reTimes5 = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(\.\d+)?(Z| UTC)`)

// normJSON5 decodes JSON and re-encodes it with timestamps replaced, so
// that escaping differences (ActiveSupport "\u2014") do not matter.
func normJSON5(t *testing.T, s string) string {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("json: %v: %.200s", err, s)
	}
	b, _ := json.Marshal(v)
	return reTimes5.ReplaceAllString(string(b), "<T>")
}

// TestGoldenUploads compares the list, show and admin JSON/XML with the
// Rails recordings for each fixture user.
func TestGoldenUploads(t *testing.T) {
	srv, _, _ := uploadServer(t)
	paths := map[string]string{
		"list_all": "/upload/list_all", "list_org": "/upload/list_org", "list_own": "/upload/list_own",
		"show": "/upload/show/" + idOf("delete_example"),
	}
	compared := 0
	defer func() {
		if compared < 30 {
			t.Errorf("only %d responses compared", compared)
		}
	}()
	for _, user := range []string{"anonymous", "test_guest_1", "test_staff_1", "test_dso_1", "test_man_1", "test_adm"} {
		c := newClient(t, srv)
		if user != "anonymous" {
			c.signInAs(users5(user))
		}
		for name, p := range paths {
			for _, ext := range []string{"json", "xml"} {
				want, err := os.ReadFile(golden5 + user + "_" + name + "." + ext)
				if err != nil {
					t.Fatal(err)
				}
				s, _, body, _ := c.do(http.MethodGet, p+"."+ext, nil, "Accept", "*/*")
				if s != http.StatusOK {
					if !strings.Contains(string(want), "error") && !strings.Contains(string(want), "<error") {
						t.Errorf("%s %s.%s: status %d", user, p, ext, s)
					}
					continue
				}
				compared++
				if ext == "json" {
					if g, w := normJSON5(t, body), normJSON5(t, string(want)); g != w {
						t.Errorf("%s %s.json:\n got %.600s\nwant %.600s", user, p, g, w)
					}
				} else if g, w := reTimes5.ReplaceAllString(strings.TrimSpace(body), "<T>"), reTimes5.ReplaceAllString(strings.TrimSpace(string(want)), "<T>"); g != w {
					t.Errorf("%s %s.xml:\n got %.600s\nwant %.600s", user, p, g, w)
				}
			}
		}
	}
}
