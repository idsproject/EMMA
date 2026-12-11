package app_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// raw sends a request with a body and headers (with the CSRF token).
func (c *client) raw(method, path string, body io.Reader, headers ...string) (int, string, string, http.Header) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		c.t.Fatal(err)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimPrefix(resp.Header.Get("Location"), c.base), string(b), resp.Header
}

func multipartBody(t *testing.T, fields [][2]string, file ...string) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, f := range fields {
		_ = mw.WriteField(f[0], f[1])
	}
	if len(file) == 3 {
		w, _ := mw.CreateFormFile(file[0], file[1])
		_, _ = w.Write([]byte(file[2]))
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

var (
	reUUID6 = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	reNum6  = regexp.MustCompile(`"\d{6,}"|\b\d{9,10}\b`)
	reHex6  = regexp.MustCompile(`[0-9a-f]{32}\.(txt|epub|pdf)`)
)

// shape6 normalizes ids and times of a JSON body for comparison.
func shape6(t *testing.T, s string) string {
	t.Helper()
	s = reUUID6.ReplaceAllString(s, "<UUID>")
	s = reHex6.ReplaceAllString(s, "<FILE>")
	s = reTimes5.ReplaceAllString(s, "<T>")
	return reNum6.ReplaceAllString(s, "<ID>")
}

// TestManifestWrites replays the Rails manifest write sequence
// (testdata/contract/record_slice6_writes.sh) and compares statuses and
// response bodies; the deliberate differences are noted at each step.
func TestManifestWrites(t *testing.T) {
	srv, _, _ := uploadServer(t)
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_dso_1"])
	tok := c.token()
	steps := map[string][]string{}
	for _, row := range readTSV6(t, "writes.tsv") {
		for len(row) < 6 {
			row = append(row, "")
		}
		steps[row[0]] = row
	}
	golden := func(step string) string {
		b, _ := os.ReadFile(golden6 + "write_" + step + ".body")
		return string(b)
	}
	xhr := []string{"X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "application/json, text/javascript, */*; q=0.01"}
	form := func(kv ...string) io.Reader {
		v := url.Values{}
		for i := 0; i+1 < len(kv); i += 2 {
			v.Add(kv[i], kv[i+1])
		}
		return strings.NewReader(v.Encode())
	}
	formHdr := append(append([]string{}, xhr...), "Content-Type", "application/x-www-form-urlencoded")
	check := func(step string, s int, loc, body string, compareBody bool) {
		t.Helper()
		w := steps[step]
		if w == nil {
			t.Fatalf("no recorded step %s", step)
		}
		if fmtInt(int64(s)) != w[3] || loc != w[4] {
			t.Errorf("%s: %d %q; want %s %q", step, s, loc, w[3], w[4])
		}
		if compareBody {
			if g, want := shape6(t, strings.TrimSpace(body)), shape6(t, strings.TrimSpace(golden(step))); g != want {
				i := 0
				for i < len(g) && i < len(want) && g[i] == want[i] {
					i++
				}
				t.Errorf("%s body differs at %d:\n got %.400s\nwant %.400s", step, i, g[max(0, i-200):], want[max(0, i-200):])
			}
		}
	}

	s, l, body, _ := c.raw(http.MethodPost, "/manifest/create", form("name", "Recorded manifest"), formHdr...)
	check("create", s, l, body, true)
	var mf map[string]any
	_ = json.Unmarshal([]byte(body), &mf)
	m, _ := mf["id"].(string)
	s, l, body, _ = c.raw(http.MethodPut, "/manifest/update/"+m, form("name", "Recorded manifest renamed"), formHdr...)
	check("update", s, l, body, true)
	// POST has no route (Rails: RoutingError, 500 in the test environment).
	if s, _, _, _ = c.raw(http.MethodPost, "/manifest/update/"+m, form("name", "x"), formHdr...); s != http.StatusNotFound {
		t.Errorf("update_post: %d", s)
	}

	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/create/"+m, form("manifest_item[row]", "1", "manifest_item[delta]", "0", "manifest_item[dc_title]", "Row One"), formHdr...)
	check("item_create", s, l, body, true)
	var it map[string]any
	_ = json.Unmarshal([]byte(body), &it)
	item := fmtInt(int64(it["id"].(float64))) //nolint:forcetypeassert // test
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/start_edit/"+item, form("row", "1", "delta", "0"), formHdr...)
	check("start_edit", s, l, body, true)
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/finish_edit/"+item, form("manifest_item[row]", "1", "manifest_item[delta]", "0", "manifest_item[dc_creator]", "Author One"), formHdr...)
	check("finish_edit", s, l, body, true)
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/finish_edit/"+item, form("manifest_item[row]", "1", "manifest_item[delta]", "0", "manifest_item[emma_publicationDate]", "not a date"), formHdr...)
	check("finish_edit_bad", s, l, body, true)
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/row_update/"+item, form("manifest_item[row]", "1", "manifest_item[delta]", "0", "manifest_item[dc_language]", "eng", "manifest_item[dc_identifier]", "isbn:9780306406157"), formHdr...)
	check("row_update", s, l, body, true)

	csvData, err := os.ReadFile("../../test/fixtures/files/import.csv")
	if err != nil {
		t.Fatal(err)
	}
	jsonData, err := os.ReadFile("../../test/fixtures/files/import.json")
	if err != nil {
		t.Fatal(err)
	}
	// manifest-edit.js: a form body with "Content-Type: multipart/form-data".
	jsHdr := []string{"X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "text/html", "Content-Type", "multipart/form-data"}
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/bulk/create/"+m, form("data", string(csvData), "type", "csv", "row", "1", "delta", "0"), jsHdr...)
	check("bulk_create_js", s, l, body, true)
	mp, ct := multipartBody(t, [][2]string{{"data", string(csvData)}, {"type", "csv"}, {"row", "1"}, {"delta", "1"}})
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/bulk/create/"+m, mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "text/html", "Content-Type", ct)
	check("bulk_create_mp", s, l, body, true)
	// bulk_update failed in Rails (PUT: PG "json = json"; POST: no route);
	// Go accepts both.
	for _, meth := range []string{http.MethodPost, http.MethodPut} {
		mp, ct = multipartBody(t, [][2]string{{"data", string(jsonData)}, {"type", "json"}, {"row", "2"}, {"delta", "0"}})
		if s, _, body, _ = c.raw(meth, "/manifest_item/bulk/update/"+m, mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "text/html", "Content-Type", ct); s != http.StatusOK || !strings.Contains(body, `"total":3`) {
			t.Errorf("bulk_update %s: %d %.300s", meth, s, body)
		}
	}
	ids := itemIDs(t, c, m)
	if len(ids) < 3 {
		t.Fatalf("items %v", ids)
	}
	i2, i3 := ids[1], ids[2]
	mp, ct = multipartBody(t, [][2]string{{"data[" + i2 + "][file_data][name]", "file_b.txt"}, {"data[" + i2 + "][file_data][size]", "7"}})
	s, l, body, _ = c.raw(http.MethodPut, "/manifest_item/bulk/fields/"+m, mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "text/html", "Content-Type", ct)
	check("bulk_fields", s, l, body, true)
	mp, ct = multipartBody(t, [][2]string{{"ids[]", i3}})
	s, l, body, _ = c.raw(http.MethodDelete, "/manifest_item/bulk/destroy/"+m, mp, append(append([]string{}, xhr...), "Content-Type", ct)...)
	check("bulk_destroy", s, l, body, true)
	small := "This is file_a.txt (test fixture)\n"
	mp, ct = multipartBody(t, [][2]string{{"id", item}}, "file", "file_a.txt", small)
	s, l, body, hdr := c.raw(http.MethodPost, "/manifest_item/upload", mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "*/*", "Content-Type", ct)
	check("upload", s, l, "", false)
	if hdr.Get("X-Flash-Message") != steps["upload"][5] {
		t.Errorf("upload flash %q", hdr.Get("X-Flash-Message"))
	}
	mp, ct = multipartBody(t, [][2]string{{"id", i2}}, "file", "file_b.txt", small)
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/upload", mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "*/*", "Content-Type", ct, "X-Update-FileData-Only", "true")
	check("upload_fd_only", s, l, body, false)
	if !strings.Contains(body, `"storage":"cache","metadata":{"filename":"file_b.txt","size":34,"mime_type":"text/plain"},"emma_data":{}`) {
		t.Errorf("upload_fd_only body %s", body)
	}
	// save: the 34-byte upload is below FILE_UPLOAD_MIN_SIZE (Rails saved
	// the rows before the failing one; Go saves nothing).
	s, l, _, hdr = c.raw(http.MethodPost, "/manifest/save/"+m, nil, xhr...)
	check("save", s, l, "", false)
	if hdr.Get("X-Flash-Message") != steps["save"][5] {
		t.Errorf("save flash %q", hdr.Get("X-Flash-Message"))
	}
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/start_edit/"+item, form("row", "1", "delta", "0"), formHdr...)
	check("start_edit2", s, l, body, true)
	s, l, body, _ = c.raw(http.MethodPost, "/manifest_item/finish_edit/"+item, form("manifest_item[row]", "1", "manifest_item[delta]", "0", "manifest_item[dc_title]", "Changed"), formHdr...)
	check("finish_edit2", s, l, "", false)
	s, l, body, _ = c.raw(http.MethodPost, "/manifest/cancel/"+m, nil, xhr...)
	check("cancel", s, l, body, false)
	if !strings.Contains(body, `"name":"Recorded manifest renamed"`) {
		t.Errorf("cancel body %s", body)
	}
	// Nothing was saved, so the never-saved items are gone and (with no
	// items left) the manifest too (Rails kept the row saved before the
	// failure).
	if s, _, _, _ = c.do(http.MethodGet, "/manifest/show/"+m+".json", nil, "Accept", "*/*"); s != http.StatusNotFound {
		t.Errorf("manifest after cancel: %d", s)
	}
	// get_job_result: an unknown job is not found (Rails: "null").
	if s, _, _, _ = c.raw(http.MethodGet, "/manifest/get_job_result/00000000-0000-4000-8000-000000000001", nil, xhr...); s != http.StatusNotFound {
		t.Errorf("job_result: %d", s)
	}
	if s, _, _, _ = c.raw(http.MethodGet, "/manifest/get_job_result/00000000-0000-4000-8000-000000000001?column=bogus", nil, xhr...); s != http.StatusBadRequest {
		t.Errorf("job_result bogus column: %d", s)
	}

	// HTML forms.
	html := []string{"X-CSRF-Token", tok, "Accept", "text/html", "Content-Type", "application/x-www-form-urlencoded"}
	s, l, _, _ = c.raw(http.MethodPost, "/manifest/create", form("name", "Form manifest"), html...)
	check("create_html", s, l, "", false)
	m2 := manifestByName(t, c, "Form manifest")
	s, l, _, _ = c.raw(http.MethodPut, "/manifest/update/"+m2, form("name", "Form manifest 2"), html...)
	// Rails redirected to /org/edit_select by mistake.
	if s != http.StatusSeeOther || l != "/manifest/edit_select" {
		t.Errorf("update_html: %d %q", s, l)
	}
	s, l, _, _ = c.raw(http.MethodDelete, "/manifest/destroy/"+m2, nil, html...)
	check("destroy_html", s, l, "", false)
	s, l, _, _ = c.raw(http.MethodDelete, "/manifest/destroy/"+otherManifest, nil, html...)
	check("destroy_other", s, l, "", false)
	if s, _, _, _ = c.do(http.MethodGet, "/manifest/show/"+otherManifest+".json", nil, "Accept", "*/*"); s != http.StatusNotFound {
		t.Errorf("other manifest visible: %d", s)
	}
}

// itemIDs are the item ids of a manifest in id order.
func itemIDs(t *testing.T, c *client, m string) []string {
	t.Helper()
	_, _, body, _ := c.do(http.MethodGet, "/manifest_item/"+m+".json", nil, "Accept", "*/*")
	var v struct {
		Items struct {
			List []struct {
				ID int64 `json:"id"`
			} `json:"list"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("items: %v %.200s", err, body)
	}
	var out []int64
	for _, it := range v.Items.List {
		out = append(out, it.ID)
	}
	slices.Sort(out)
	ids := make([]string, 0, len(out))
	for _, id := range out {
		ids = append(ids, fmtInt(id))
	}
	return ids
}

// manifestByName is the id of the viewer's manifest with a name.
func manifestByName(t *testing.T, c *client, name string) string {
	t.Helper()
	_, _, body, _ := c.do(http.MethodGet, "/manifest/list_own.json", nil, "Accept", "*/*")
	var list []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.Name == name {
			return m.ID
		}
	}
	t.Fatalf("no manifest %q", name)
	return ""
}

// TestManifestImportLimits checks MANIFEST_IMPORT_MAX_SIZE (413),
// MANIFEST_IMPORT_MAX_ROWS (422) and the per-row messages ("Row N: ...").
func TestManifestImportLimits(t *testing.T) {
	srv, _, _ := uploadServer(t, "MANIFEST_IMPORT_MAX_SIZE=2000", "MANIFEST_IMPORT_MAX_ROWS=2")
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_dso_1"])
	tok := c.token()
	hdr := []string{"X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "application/json", "Content-Type", "application/x-www-form-urlencoded"}
	_, _, body, _ := c.raw(http.MethodPost, "/manifest/create", strings.NewReader("name=Limits"), hdr...)
	var mf map[string]any
	_ = json.Unmarshal([]byte(body), &mf)
	m, _ := mf["id"].(string)
	post := func(data, typ string) (int, string) {
		mp, ct := multipartBody(t, [][2]string{{"data", data}, {"type", typ}, {"row", "1"}, {"delta", "0"}})
		s, _, _, h := c.raw(http.MethodPost, "/manifest_item/bulk/create/"+m, mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "text/html", "Content-Type", ct)
		return s, h.Get("X-Flash-Message")
	}
	if s, msg := post("dc_title\n"+strings.Repeat("x", 3000)+"\n", "csv"); s != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: %d %q", s, msg)
	}
	if s, msg := post("dc_title\na\nb\nc\n", "csv"); s != http.StatusUnprocessableEntity || !strings.Contains(msg, "more than 2 rows") {
		t.Errorf("too many rows: %d %q", s, msg)
	}
	if s, msg := post(`[{"dc_title":"a"}, 7]`, "json"); s != http.StatusUnprocessableEntity || msg != "Row 2: not an object" {
		t.Errorf("bad row: %d %q", s, msg)
	}
	if s, msg := post("dc_title\na\nb\n", "csv"); s != http.StatusOK {
		t.Errorf("within limits: %d %q", s, msg)
	}
	// Only the posted data is read: a "src" naming a server path (or a
	// URL), which ImportConcern#fetch_data would have read, is ignored.
	mp, ct := multipartBody(t, [][2]string{{"src", "/etc/passwd"}, {"type", "csv"}})
	s, _, body, _ := c.raw(http.MethodPost, "/manifest_item/bulk/create/"+m, mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "text/html", "Content-Type", ct)
	if s == http.StatusOK || strings.Contains(body, "root:") {
		t.Errorf("src import: %d %.200s", s, body)
	}
}
