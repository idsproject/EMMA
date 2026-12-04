package web_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"

	"github.com/idsproject/emma/internal/session"
	"github.com/idsproject/emma/internal/web"
)

// client keeps the session cookie across requests.
type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func (c *client) do(req *http.Request) *httptest.ResponseRecorder {
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == session.CookieName {
			c.cookie = ck
		}
	}
	return rec
}

func newSessions() *scs.SessionManager {
	return session.New(nil, session.Options{})
}

// TestCSRF covers `protect_from_forgery with: :reset_session` with the token
// from the X-CSRF-Token header or the authenticity_token form field.
func TestCSRF(t *testing.T) {
	sm := newSessions()
	csrf := web.CSRF{Sessions: sm}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /token", func(w http.ResponseWriter, r *http.Request) {
		sm.Put(r.Context(), "app.marker", "kept")
		_, _ = io.WriteString(w, csrf.Token(r))
	})
	mux.HandleFunc("/action", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, sm.GetString(r.Context(), "app.marker"))
	})
	h := sm.LoadAndSave(web.MethodOverride(csrf.Middleware(mux)))

	c := &client{t: t, h: h}
	token := c.do(httptest.NewRequest(http.MethodGet, "/token", nil)).Body.String()
	token2 := c.do(httptest.NewRequest(http.MethodGet, "/token", nil)).Body.String()
	if token == "" || token == token2 {
		t.Fatalf("masked tokens should differ per request: %q %q", token, token2)
	}

	post := func(body string, hdr map[string]string) string {
		req := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		return c.do(req).Body.String()
	}
	if got := post("", map[string]string{"X-CSRF-Token": token}); got != "kept" {
		t.Errorf("header token: session = %q", got)
	}
	if got := post("authenticity_token="+url.QueryEscape(token2)+"&_method=patch", nil); got != "kept" {
		t.Errorf("form token: session = %q", got)
	}
	if got := post("", map[string]string{"X-CSRF-Token": token, "Origin": "https://evil.example"}); got != "" {
		t.Errorf("cross-origin request kept session: %q", got)
	}
	// The session was reset by the failure above; a fresh one works again.
	token = c.do(httptest.NewRequest(http.MethodGet, "/token", nil)).Body.String()
	if got := post("authenticity_token=bogus", nil); got != "" {
		t.Errorf("bad token kept session: %q", got)
	}
	_ = token
}

func TestMethodOverride(t *testing.T) {
	var method, original string
	h := web.MethodOverride(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		method, original = r.Method, web.OriginalMethod(r)
	}))
	tests := []struct {
		method, ctype, body, header, want string
	}{
		{"POST", "application/x-www-form-urlencoded", "_method=delete", "", "DELETE"},
		{"POST", "application/x-www-form-urlencoded", "_method=PATCH&x=1", "", "PATCH"},
		{"POST", "", "", "put", "PUT"},
		{"POST", "application/x-www-form-urlencoded", "_method=bogus", "", "POST"},
		{"GET", "application/x-www-form-urlencoded", "_method=delete", "", "GET"},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(tt.method, "/", strings.NewReader(tt.body))
		if tt.ctype != "" {
			req.Header.Set("Content-Type", tt.ctype)
		}
		if tt.header != "" {
			req.Header.Set("X-HTTP-Method-Override", tt.header)
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
		if method != tt.want || original != tt.method {
			t.Errorf("%s %q: method %s (original %s), want %s", tt.method, tt.body, method, original, tt.want)
		}
	}
}

func TestFormats(t *testing.T) {
	var path string
	var formats []string
	h := web.Formats(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		path, formats = r.URL.Path, web.RequestFormats(r)
	}))
	tests := []struct {
		target, accept string
		xhr            bool
		path           string
		formats        []string
	}{
		{"/health/run_state.json", "", false, "/health/run_state", []string{"json"}},
		{"/health/run_state.xml", "text/html", false, "/health/run_state", []string{"xml"}},
		{"/health/check/database.json", "", false, "/health/check/database", []string{"json"}},
		{"/health/run_state?format=xml", "", false, "/health/run_state", []string{"xml"}},
		{"/health/run_state", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8", false, "/health/run_state", []string{"html"}},
		{"/health/run_state", "application/json", false, "/health/run_state", []string{"json"}},
		{"/health/run_state", "*/*", false, "/health/run_state", []string{"any"}},
		{"/health/run_state", "", true, "/health/run_state", []string{"js"}},
		{"/health/check/a.b", "", false, "/health/check/a.b", []string{"html"}},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(http.MethodGet, tt.target, nil)
		if tt.accept != "" {
			req.Header.Set("Accept", tt.accept)
		}
		if tt.xhr {
			req.Header.Set("X-Requested-With", "XMLHttpRequest")
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
		if path != tt.path || !reflect.DeepEqual(formats, tt.formats) {
			t.Errorf("%s (%s): path %q formats %v, want %q %v", tt.target, tt.accept, path, formats, tt.path, tt.formats)
		}
	}
}

// TestFlash: a flash set by one request is shown by the next one only.
func TestFlash(t *testing.T) {
	sm := newSessions()
	mux := http.NewServeMux()
	mux.HandleFunc("/set", func(_ http.ResponseWriter, r *http.Request) {
		web.FlashOf(r).Set(web.FlashNotice, "Saved")
		web.FlashOf(r).Now(web.FlashAlert, "now only")
	})
	mux.HandleFunc("/show", func(w http.ResponseWriter, r *http.Request) {
		f := web.FlashOf(r)
		_, _ = io.WriteString(w, strings.Join(append(f.Messages(web.FlashAlert), f.Messages(web.FlashNotice)...), "|"))
	})
	c := &client{t: t, h: sm.LoadAndSave(web.FlashMiddleware(sm)(mux))}
	c.do(httptest.NewRequest(http.MethodGet, "/set", nil))
	if got := c.do(httptest.NewRequest(http.MethodGet, "/show", nil)).Body.String(); got != "Saved" {
		t.Errorf("next request: %q", got)
	}
	if got := c.do(httptest.NewRequest(http.MethodGet, "/show", nil)).Body.String(); got != "" {
		t.Errorf("second request: %q", got)
	}
}

// TestTurbolinks covers the turbolinks gem's redirect behavior.
func TestTurbolinks(t *testing.T) {
	sm := newSessions()
	rd := web.Redirector{Sessions: sm}
	mux := http.NewServeMux()
	mux.HandleFunc("/go", func(w http.ResponseWriter, r *http.Request) { rd.Redirect(w, r, "/there", 0) })
	mux.HandleFunc("/there", func(http.ResponseWriter, *http.Request) {})
	c := &client{t: t, h: sm.LoadAndSave(web.Turbolinks(sm)(mux))}

	// XHR non-GET: Turbolinks.visit script.
	req := httptest.NewRequest(http.MethodPost, "http://emma.test/go", nil)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	rec := c.do(req)
	if rec.Code != 200 || rec.Header().Get("X-Xhr-Redirect") != "http://emma.test/there" ||
		rec.Body.String() != "Turbolinks.clearCache()\nTurbolinks.visit(\"http://emma.test/there\", {\"action\":\"replace\"})" {
		t.Errorf("xhr redirect: %d %q %q", rec.Code, rec.Header().Get("X-Xhr-Redirect"), rec.Body.String())
	}

	// Turbolinks visit: 302, then Turbolinks-Location on the next response.
	req = httptest.NewRequest(http.MethodGet, "http://emma.test/go", nil)
	req.Header.Set("Turbolinks-Referrer", "http://emma.test/")
	rec = c.do(req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "http://emma.test/there" {
		t.Errorf("visit redirect: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = c.do(httptest.NewRequest(http.MethodGet, "http://emma.test/there", nil))
	if got := rec.Header().Get("Turbolinks-Location"); got != "http://emma.test/there" {
		t.Errorf("Turbolinks-Location %q", got)
	}
	rec = c.do(httptest.NewRequest(http.MethodGet, "http://emma.test/there", nil))
	if got := rec.Header().Get("Turbolinks-Location"); got != "" {
		t.Errorf("Turbolinks-Location repeated: %q", got)
	}
}

// TestParseNestedQuery covers Rails param coercion (section 4.6).
func TestParseNestedQuery(t *testing.T) {
	tests := []struct {
		in   string
		want map[string]any
	}{
		{"upload%5Bfile_data%5D=x&upload%5Bemma_data%5D=y", map[string]any{"upload": map[string]any{"file_data": "x", "emma_data": "y"}}},
		{"ids[]=1&ids[]=2", map[string]any{"ids": []any{"1", "2"}}},
		{"a[b][c]=1", map[string]any{"a": map[string]any{"b": map[string]any{"c": "1"}}}},
		{"items[][name]=a&items[][id]=1&items[][name]=b", map[string]any{"items": []any{
			map[string]any{"name": "a", "id": "1"}, map[string]any{"name": "b"}}}},
		{"q=hello+world&page=2", map[string]any{"q": "hello world", "page": "2"}},
	}
	for _, tt := range tests {
		if got := web.ParseNestedQuery(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParseNestedQuery(%q) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}

func TestOrderedMapAndJSON(t *testing.T) {
	m := web.NewOrderedMap().Set("z", 1).Set("a", "<b>&").Set("μ", "μsec")
	b, err := web.EncodeJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != `{"z":1,"a":"\u003cb\u003e\u0026","μ":"μsec"}` {
		t.Errorf("EncodeJSON = %s", got)
	}
}
