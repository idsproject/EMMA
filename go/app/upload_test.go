package app_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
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

var (
	reFlash5       = regexp.MustCompile(`<div class="flash notice" role="status">(.*?)</div></div></div>`)
	reTags5        = regexp.MustCompile(`<[^>]+>`)
	reCreateAction = regexp.MustCompile(`action="/upload/create\?id=(\d+)"`)
	reSID5         = regexp.MustCompile(`id="value-SubmissionId-0" value="([^"]+)"`)
)

// uploadFile posts a file to the Uppy endpoint.
func (c *client) uploadFile(path, name, ctype string, data []byte) (int, string, http.Header) {
	c.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	h.Set("Content-Type", ctype)
	part, _ := mw.CreatePart(h)
	_, _ = part.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, c.base+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", c.token())
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Accept", "*/*")
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

// TestUploadWrites replays the Rails write sequence
// (testdata/contract/record_slice5_writes.sh; writes.tsv): statuses,
// redirects and flash messages, the upload endpoint response, the index
// requests, and the stored file served by /download/:id.
func TestUploadWrites(t *testing.T) {
	srv, _, fi := uploadServer(t)
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_dso_1"])
	epub, err := os.ReadFile("../../test/fixtures/files/pg2148.epub")
	if err != nil {
		t.Fatal(err)
	}

	s, _, body := c.get("/upload/new")
	m, sm := reCreateAction.FindStringSubmatch(body), reSID5.FindStringSubmatch(body)
	if s != 200 || m == nil || sm == nil {
		t.Fatalf("new: %d", s)
	}
	id, sid := m[1], sm[1]

	s, ub, hdr := c.uploadFile("/upload/upload?id="+id, "pg2148.epub", "application/epub+zip", epub)
	if s != 200 || hdr.Get("Content-Type") != "application/json; charset=utf-8" || hdr.Get("Cache-Control") != "no-store" {
		t.Fatalf("upload: %d %v %s", s, hdr, ub)
	}
	reHex := regexp.MustCompile(`"id":"[0-9a-f]{32}\.epub"`)
	want, _ := os.ReadFile(golden5 + "write_upload.json")
	if g, w := reHex.ReplaceAllString(ub, `"id":"X"`), reHex.ReplaceAllString(strings.TrimSpace(string(want)), `"id":"X"`); g != w {
		t.Errorf("upload body:\n got %s\nwant %s", g, w)
	}

	steps := map[string][3]string{}
	for _, row := range readTSV5(t, "writes.tsv") {
		for len(row) < 6 {
			row = append(row, "")
		}
		steps[row[0]] = [3]string{row[3], row[4], strings.ReplaceAll(row[5], "u6b19b20cn53", sid)}
	}
	check := func(step string, s int, loc string) {
		t.Helper()
		w := steps[step]
		if fmtInt(int64(s)) != w[0] || loc != w[1] {
			t.Errorf("%s: %d %q; want %s %q", step, s, loc, w[0], w[1])
			return
		}
		if w[2] != "" {
			page := c.follow(loc)
			flash := ""
			if m := reFlash5.FindStringSubmatch(page); m != nil {
				flash = html.UnescapeString(reTags5.ReplaceAllString(m[1], ""))
			}
			if flash != w[2] {
				t.Errorf("%s: flash %q; want %q", step, flash, w[2])
			}
		}
	}

	s, loc, _ := c.post(http.MethodPost, "/upload/create?id="+id, url.Values{
		"redirect": {"/upload/list_own"}, "upload[revert_data]": {""}, "upload[file_data]": {""}, "commit": {"Upload"},
		"id": {id}, "submission_id": {sid}, "dc_title": {"Test Title"}, "dc_creator": {"Author One"},
		"dc_type": {"movingImage"}, "dc_format": {"rtf"}, "rem_complete": {"true"}, "rem_status": {"bornAccessible"},
		"dc_language[]": {"arm"}, "dc_identifier": {""}, "rem_comments": {"Comment here"},
	})
	check("create", s, loc)
	reqs := fi.all()
	if len(reqs) != 1 || !strings.HasPrefix(reqs[0], "PUT /records ") || !strings.Contains(reqs[0], `"dc_title":"Test Title"`) {
		t.Errorf("create index requests: %v", reqs)
	}

	s, _, body = c.get("/upload/edit/" + id)
	if s != 200 || !strings.Contains(body, `action="/upload/update/`+id+`"`) {
		t.Errorf("edit: %d", s)
	}
	s, loc, _ = c.post(http.MethodPut, "/upload/update/"+id, url.Values{
		"redirect": {"/upload/edit_select"}, "commit": {"Update"}, "id": {id},
		"dc_title": {"Changed Title"}, "dc_creator": {"Author Two"},
	})
	check("update", s, loc)
	reqs = fi.all()
	if len(reqs) != 2 || !strings.Contains(reqs[1], `"dc_title":"Changed Title"`) || !strings.Contains(reqs[1], `"dc_type":"movingImage"`) {
		t.Errorf("update index requests: %v", reqs[1:])
	}

	// The stored file (promoted to the store) is served to its owner.
	s, _, dl, dh := c.do(http.MethodGet, "/download/"+id, nil, "Accept", "text/html")
	if s != 200 || len(dl) != len(epub) || !strings.Contains(dh.Get("Content-Disposition"), "pg2148.epub") {
		t.Errorf("download: %d %d bytes %v", s, len(dl), dh)
	}

	// Cancel new submissions (POST and GET).
	_, _, body = c.get("/upload/new")
	id2 := reCreateAction.FindStringSubmatch(body)[1]
	s, loc, _ = c.post(http.MethodPost, "/upload/cancel?id="+id2, url.Values{})
	check("cancel_post", s, loc)
	_, _, body = c.get("/upload/new")
	id3 := reCreateAction.FindStringSubmatch(body)[1]
	s, loc, _ = c.get("/upload/cancel?id=" + id3 + "&redirect=/upload/list_own")
	check("cancel_get", s, loc)
	for _, x := range []string{id2, id3} {
		if s, _, _ := c.get("/upload/show/" + x); s != 404 {
			t.Errorf("canceled %s still present (%d)", x, s)
		}
	}

	s, _, body = c.get("/upload/delete/" + id)
	if s != 200 || !strings.Contains(body, `action="/upload/destroy/`+id+`"`) {
		t.Errorf("delete: %d", s)
	}
	s, loc, _ = c.post(http.MethodDelete, "/upload/destroy/"+id, url.Values{"redirect": {"/upload/delete_select"}})
	check("destroy", s, loc)
	reqs = fi.all()
	if last := reqs[len(reqs)-1]; !strings.HasPrefix(last, "POST /recordDeletes ") || !strings.Contains(last, sid) {
		t.Errorf("destroy index request: %s", last)
	}
	// A missing record: the Rails flash names the method
	// ("destroy_records"); Go gives the reason (deliberate difference).
	s, loc, _ = c.post(http.MethodDelete, "/upload/destroy/99999", url.Values{})
	if fmtInt(int64(s)) != steps["destroy_missing"][0] || loc != steps["destroy_missing"][1] {
		t.Errorf("destroy_missing: %d %q", s, loc)
	}
}

// TestUploadAuthorization checks that a user cannot edit, remove or
// download another organization's submission.
func TestUploadAuthorization(t *testing.T) {
	srv, _, fi := uploadServer(t)
	other := newClient(t, srv)
	other.signInAs("test_dso_2@two_university.edu")
	id := idOf("edit_example")
	if s, loc, _ := other.get("/upload/edit/" + id); s != 302 || loc == "" {
		t.Errorf("edit by another org: %d %q", s, loc)
	}
	if s, loc, _ := other.post(http.MethodDelete, "/upload/destroy/"+id, url.Values{}); s != 303 || loc != "/home/welcome" {
		t.Errorf("destroy by another org: %d %q", s, loc)
	}
	if len(fi.all()) != 0 {
		t.Errorf("index called: %v", fi.all())
	}
	owner := newClient(t, srv)
	owner.signInAs(fixtureUsers["test_dso_1"])
	if s, _, _ := owner.get("/upload/show/" + id); s != 200 {
		t.Errorf("record removed by another org: %d", s)
	}
}

// TestUploadTooLarge checks UPLOAD_MAX_SIZE.
func TestUploadTooLarge(t *testing.T) {
	srv, _, _ := uploadServer(t, "UPLOAD_MAX_SIZE=1000")
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_dso_1"])
	_, _, body := c.get("/upload/new")
	id := reCreateAction.FindStringSubmatch(body)[1]
	s, b, _ := c.uploadFile("/upload/upload?id="+id, "big.pdf", "application/pdf", bytes.Repeat([]byte("x"), 5000))
	if s != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: %d %s", s, b)
	}
}

// uploadMessage decodes the {"message": ...} body of an endpoint failure.
func uploadMessage(t *testing.T, body string) string {
	t.Helper()
	var m map[string]string
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("upload failure body is not JSON: %q", body)
	}
	return m["message"]
}

// TestUploadEndpointMessages checks that POST /upload/upload answers every
// failure with a plain {"message": ...} (shown by the uploader) and never
// with a redirect, for a draft that no longer exists, a signed-out
// session and a file over UPLOAD_MAX_SIZE.
func TestUploadEndpointMessages(t *testing.T) {
	srv, _, _ := uploadServer(t, "UPLOAD_MAX_SIZE=1000")
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_dso_1"])
	_, _, body := c.get("/upload/new")
	id := reCreateAction.FindStringSubmatch(body)[1]
	// The page is left (the form cancels its draft), then reached again
	// with Back and a file is selected.
	if s, _, _ := c.post(http.MethodPost, "/upload/cancel?id="+id, url.Values{}); s != 200 {
		t.Fatalf("cancel: %d", s)
	}
	for _, tc := range []struct {
		name   string
		c      *client
		size   int
		status int
		msg    string
	}{
		{"expired", c, 10, http.StatusNotFound, "This form has expired. Please reload the page."},
		{"signed out", newClient(t, srv), 10, http.StatusUnauthorized, "Your session has ended. Please sign in again, then reload the page."},
	} {
		s, b, h := tc.c.uploadFile("/upload/upload?id="+id, "a.pdf", "application/pdf", bytes.Repeat([]byte("x"), tc.size))
		if s != tc.status || h.Get("Location") != "" || uploadMessage(t, b) != tc.msg {
			t.Errorf("%s: %d %q %s", tc.name, s, h.Get("Location"), b)
		}
	}
	_, _, body = c.get("/upload/new")
	id = reCreateAction.FindStringSubmatch(body)[1]
	s, b, _ := c.uploadFile("/upload/upload?id="+id, "big.pdf", "application/pdf", bytes.Repeat([]byte("x"), 5000))
	if s != http.StatusRequestEntityTooLarge || uploadMessage(t, b) != "Upload Too Large" {
		t.Errorf("too large: %d %s", s, b)
	}
}
