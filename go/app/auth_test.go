package app_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/idsproject/emma/app"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/testdb"
	"github.com/idsproject/emma/locales"
	"golang.org/x/crypto/bcrypt"
)

const golden2 = "../testdata/golden/2/"

// authServer starts the application on a scratch database loaded with the
// Rails fixtures (users.yml, orgs.yml).
func authServer(t *testing.T, env ...string) (*httptest.Server, *app.Application) {
	t.Helper()
	pool := testdb.Open(t)
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(store, append([]string{"DEPLOYMENT=local", "EMMA_TEST_SIGN_IN=true", "SHRINE_STORAGE_DIR=" + t.TempDir()}, env...), "unknown")
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(quietLogger(), cfg, store, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	return srv, a
}

// client is a browser-like client (cookies kept, redirects not followed).
type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, srv *httptest.Server) *client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: srv.URL, http: &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *client) do(method, path string, form url.Values, headers ...string) (int, string, string, http.Header) {
	c.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		c.t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
	loc := strings.TrimPrefix(resp.Header.Get("Location"), c.base)
	return resp.StatusCode, loc, string(b), resp.Header
}

func (c *client) get(path string) (int, string, string) {
	c.t.Helper()
	s, l, b, _ := c.do(http.MethodGet, path, nil, "Accept", "text/html")
	return s, l, b
}

var reCSRF = regexp.MustCompile(`name="csrf-token" content="([^"]+)"`)

// token returns a CSRF token from a page of the session.
func (c *client) token() string {
	c.t.Helper()
	status, _, body := c.get("/users/sign_in")
	if status != http.StatusOK {
		_, _, body = c.get("/account/show_current")
	}
	m := reCSRF.FindStringSubmatch(body)
	if m == nil {
		c.t.Fatal("no csrf-token meta tag")
	}
	return m[1]
}

func (c *client) signInAs(email string) {
	c.t.Helper()
	status, loc, _ := c.get("/users/sign_in_as?id=" + url.QueryEscape(email))
	if status != http.StatusFound || loc != "/home/dashboard" {
		c.t.Fatalf("sign_in_as %s: %d %q", email, status, loc)
	}
}

var fixtureUsers = map[string]string{
	"anonymous":    "",
	"test_guest_1": "test_guest_1@one_university.edu",
	"test_dso_1":   "test_dso_1@one_university.edu",
	"test_man_1":   "test_man_1@one_university.edu",
	"test_adm":     "test_adm@virginia.edu",
}

func idOf(label string) string {
	return fmtInt(testdb.Identify(label))
}

func fmtInt(n int64) string { return strconv.FormatInt(n, 10) }

// TestAccountController translates test/controllers/account_controller_test.rb
// (HTML format) for the five test users.
func TestAccountController(t *testing.T) {
	srv, _ := authServer(t)
	other := map[string]string{
		"anonymous": "test_dso_1", "test_guest_1": "test_dso_1", "test_dso_1": "test_guest_1",
		"test_man_1": "test_guest_1", "test_adm": "example",
	}
	type want map[string]int
	ok, redir := http.StatusOK, http.StatusFound
	tests := []struct {
		name string
		path func(user string) string
		want want
	}{
		{"show", func(u string) string { return "/account/show/" + idOf(other[u]) },
			want{"anonymous": redir, "test_guest_1": ok, "test_dso_1": ok, "test_man_1": ok, "test_adm": ok}},
		{"show_current", func(string) string { return "/account/show_current" },
			want{"anonymous": redir, "test_guest_1": ok, "test_dso_1": ok, "test_man_1": ok, "test_adm": ok}},
		{"new", func(string) string { return "/account/new" },
			want{"anonymous": redir, "test_guest_1": redir, "test_dso_1": redir, "test_man_1": ok, "test_adm": ok}},
		{"edit_current", func(string) string { return "/account/edit_current" },
			want{"anonymous": redir, "test_guest_1": redir, "test_dso_1": ok, "test_man_1": ok, "test_adm": ok}},
		{"edit", func(string) string { return "/account/edit/" + idOf("edit_example") },
			want{"anonymous": redir, "test_guest_1": redir, "test_dso_1": redir, "test_man_1": ok, "test_adm": ok}},
		{"delete", func(string) string { return "/account/delete/" + idOf("delete_example") },
			want{"anonymous": redir, "test_guest_1": redir, "test_dso_1": redir, "test_man_1": ok, "test_adm": ok}},
		{"list_all", func(string) string { return "/account/list_all" },
			want{"anonymous": redir, "test_guest_1": redir, "test_dso_1": redir, "test_man_1": redir, "test_adm": ok}},
		{"list_org", func(string) string { return "/account/list_org" },
			want{"anonymous": redir, "test_guest_1": ok, "test_dso_1": ok, "test_man_1": ok, "test_adm": redir}},
	}
	for label, email := range fixtureUsers {
		c := newClient(t, srv)
		if email != "" {
			c.signInAs(email)
		}
		for _, tt := range tests {
			status, loc, _ := c.get(tt.path(label))
			if status != tt.want[label] {
				t.Errorf("%s %s: status %d (-> %q); want %d", label, tt.name, status, loc, tt.want[label])
			}
			if label == "anonymous" && loc != "/users/sign_in" {
				t.Errorf("anonymous %s: redirect %q; want /users/sign_in", tt.name, loc)
			}
		}
		// index redirects to the list for the user's organization.
		status, loc, _ := c.get("/account")
		wantLoc := "/account/list_org"
		switch label {
		case "anonymous":
			wantLoc = "/users/sign_in"
		case "test_adm":
			wantLoc = "/account/list_all"
		}
		if status != redir || loc != wantLoc {
			t.Errorf("%s index: %d %q; want 302 %q", label, status, loc, wantLoc)
		}
	}
}

// TestAccountWrites translates the create/update/destroy tests: managers and
// administrators get 204 for a create without a redirect, other users are
// redirected; update and destroy redirect for everyone (HTML).
func TestAccountWrites(t *testing.T) {
	srv, a := authServer(t)
	for label, email := range fixtureUsers {
		c := newClient(t, srv)
		if email != "" {
			c.signInAs(email)
		}
		tok := c.token()
		form := url.Values{
			"authenticity_token": {tok},
			"email":              {"test_new_" + label + "@one_university.edu"},
			"first_name":         {"New"},
			"org_id":             {idOf("one")},
			"role":               {"standard"},
		}
		status, _, _, _ := c.do(http.MethodPost, "/account/create", form)
		want := http.StatusFound
		if label == "test_man_1" || label == "test_adm" {
			want = http.StatusNoContent
		}
		if status != want {
			t.Errorf("%s create: %d; want %d", label, status, want)
		}
		if want == http.StatusNoContent {
			u, err := a.Models.Users.FindByEmail(context.Background(), "test_new_"+label+"@one_university.edu")
			if err != nil {
				t.Fatalf("%s create: %v", label, err)
			}
			upd := url.Values{"authenticity_token": {c.token()}, "_method": {"put"}, "last_name": {"Changed"}}
			status, loc, _, _ := c.do(http.MethodPost, "/account/update/"+fmtInt(u.ID), upd)
			if status != http.StatusSeeOther || loc != "/account/edit_select" {
				t.Errorf("%s update: %d %q; want 303 /account/edit_select", label, status, loc)
			}
			del := url.Values{"authenticity_token": {c.token()}, "_method": {"delete"}}
			status, loc, _, _ = c.do(http.MethodPost, "/account/destroy/"+fmtInt(u.ID), del)
			if status != http.StatusSeeOther || loc != "/account/delete_select" {
				t.Errorf("%s destroy: %d %q", label, status, loc)
			}
			if _, err := a.Models.Users.Get(context.Background(), u.ID); !errors.Is(err, data.ErrRecordNotFound) {
				t.Errorf("%s destroy: record still present (%v)", label, err)
			}
		} else {
			upd := url.Values{"authenticity_token": {c.token()}, "_method": {"put"}, "last_name": {"Changed"}}
			status, _, _, _ := c.do(http.MethodPost, "/account/update/"+idOf("edit_example"), upd)
			if status != http.StatusFound && status != http.StatusSeeOther {
				t.Errorf("%s update: %d; want a redirect", label, status)
			}
		}
	}
	// A manager may not delete the own account.
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_man_1"])
	del := url.Values{"authenticity_token": {c.token()}, "_method": {"delete"}}
	if status, _, _, _ := c.do(http.MethodPost, "/account/destroy/"+idOf("test_man_1"), del); status != http.StatusSeeOther {
		t.Errorf("self destroy: %d; want 303", status)
	}
	if _, err := a.Models.Users.Get(context.Background(), testdb.Identify("test_man_1")); err != nil {
		t.Errorf("self destroy removed the account: %v", err)
	}
}

// TestUserSessions translates test/controllers/user_sessions_controller_test.rb.
func TestUserSessions(t *testing.T) {
	srv, _ := authServer(t)
	c := newClient(t, srv)
	if status, _, body := c.get("/users/sign_in"); status != http.StatusOK || !strings.Contains(body, `id="local_new_user"`) {
		t.Fatalf("sign-in page: %d", status)
	}
	// POST without credentials re-renders the sign-in page.
	status, _, body, _ := c.do(http.MethodPost, "/users/sign_in", url.Values{"authenticity_token": {c.token()}})
	if status != http.StatusOK || !strings.Contains(body, "Invalid Email or password.") {
		t.Errorf("create without params: %d", status)
	}
	// Sign-out as anonymous.
	status, loc, _, _ := c.do(http.MethodDelete, "/users/sign_out?revoke=false", nil, "X-CSRF-Token", c.token())
	if status != http.StatusFound || loc != "/home/welcome" {
		t.Errorf("anonymous sign-out: %d %q", status, loc)
	}
	// Sign in and out.
	c.signInAs(fixtureUsers["test_dso_1"])
	// Double sign-in: "already signed in" redirect.
	status, loc, _ = c.get("/users/sign_in_as?id=" + url.QueryEscape(fixtureUsers["test_dso_1"]))
	if status != http.StatusFound || loc != "/home/dashboard" {
		t.Errorf("double sign-in: %d %q", status, loc)
	}
	tok := c.token()
	status, loc, _, _ = c.do(http.MethodDelete, "/users/sign_out?revoke=false", nil, "X-CSRF-Token", tok)
	if status != http.StatusFound || loc != "/home/welcome" {
		t.Errorf("sign-out: %d %q", status, loc)
	}
	if status, loc, _ := c.get("/account/show_current"); status != http.StatusFound || loc != "/users/sign_in" {
		t.Errorf("after sign-out: %d %q", status, loc)
	}
}

// TestLocalSignIn covers database_authenticatable sign-in, trackable
// columns, the remember-me cookie and the failed-attempt rate limit.
func TestLocalSignIn(t *testing.T) {
	srv, a := authServer(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.MinCost)
	email := fixtureUsers["test_dso_1"]
	ctx := context.Background()
	u, _ := a.Models.Users.FindByEmail(ctx, email)
	u.EncryptedPassword = string(hash)
	if _, err := a.Models.Users.Update(ctx, u); err != nil {
		t.Fatal(err)
	}
	c := newClient(t, srv)
	form := func(pw string) url.Values {
		return url.Values{"authenticity_token": {c.token()}, "user[email]": {" TEST_DSO_1@one_university.edu "},
			"user[password]": {pw}, "user[remember_me]": {"1"}}
	}
	if status, _, _, _ := c.do(http.MethodPost, "/users/sign_in", form("wrong")); status != http.StatusOK {
		t.Errorf("wrong password: %d; want 200 (sign-in page)", status)
	}
	status, loc, _, hdr := c.do(http.MethodPost, "/users/sign_in", form("secret-pass"))
	if status != http.StatusFound || loc != "/home/dashboard" {
		t.Fatalf("sign-in: %d %q", status, loc)
	}
	if !strings.Contains(strings.Join(hdr.Values("Set-Cookie"), ";"), "remember_user_token=") {
		t.Error("no remember-me cookie")
	}
	u, _ = a.Models.Users.FindByEmail(ctx, email)
	if u.SignInCount != 1 || u.CurrentSignInIp == nil || u.RememberCreatedAt == nil {
		t.Errorf("trackable/rememberable columns not updated: %+v", u)
	}
	// Bad CSRF token on sign-in: the session is reset and sign-in fails.
	c2 := newClient(t, srv)
	bad := url.Values{"authenticity_token": {"bogus"}, "user[email]": {email}, "user[password]": {"secret-pass"}}
	status, _, _, _ = c2.do(http.MethodPost, "/users/sign_in", bad)
	if status == http.StatusFound {
		if s, _, _ := c2.get("/account/show_current"); s == http.StatusOK {
			t.Error("sign-in with a bad CSRF token must not sign in")
		}
	}
	// Rate limit after repeated failures.
	c3 := newClient(t, srv)
	got := 0
	for range 12 {
		f := url.Values{"authenticity_token": {c3.token()}, "user[email]": {"nobody@example.org"}, "user[password]": {"x"}}
		s, _, _, h := c3.do(http.MethodPost, "/users/sign_in", f)
		if s == http.StatusTooManyRequests {
			got++
			if h.Get("Retry-After") == "" {
				t.Error("429 without Retry-After")
			}
		}
	}
	if got == 0 {
		t.Error("no 429 after repeated failed sign-ins")
	}
}

// TestCSRFResetSignsOut: an account update with an invalid token resets the
// session (protect_from_forgery with: :reset_session), so the request runs
// signed out and is redirected to sign-in.
func TestCSRFResetSignsOut(t *testing.T) {
	srv, _ := authServer(t)
	c := newClient(t, srv)
	c.signInAs(fixtureUsers["test_man_1"])
	form := url.Values{"authenticity_token": {"bogus"}, "_method": {"put"}, "last_name": {"Evil"}}
	status, loc, _, _ := c.do(http.MethodPost, "/account/update/"+idOf("edit_example"), form)
	if status != http.StatusFound || loc != "/users/sign_in" {
		t.Errorf("bad token update: %d %q; want 302 /users/sign_in", status, loc)
	}
	form = url.Values{"authenticity_token": {"bogus"}, "_method": {"delete"}}
	status, loc, _, _ = c.do(http.MethodPost, "/account/destroy/"+idOf("delete_example"), form)
	if status != http.StatusFound || loc != "/users/sign_in" {
		t.Errorf("bad token destroy: %d %q", status, loc)
	}
}

// TestPasswordReset covers recoverable: paranoid create, token edit, update.
func TestPasswordReset(t *testing.T) {
	srv, a := authServer(t)
	c := newClient(t, srv)
	status, loc, _, _ := c.do(http.MethodPost, "/users/password",
		url.Values{"authenticity_token": {c.token()}, "user[email]": {"nobody@example.org"}})
	if status != http.StatusFound || loc != "/users/sign_in" {
		t.Errorf("unknown email: %d %q", status, loc)
	}
	if status, loc, _ := c.get("/users/password/edit"); status != http.StatusFound || loc != "/users/sign_in" {
		t.Errorf("edit without token: %d %q", status, loc)
	}
	// Set a known token directly and reset.
	ctx := context.Background()
	u, _ := a.Models.Users.FindByEmail(ctx, fixtureUsers["test_dso_1"])
	raw, digest, _ := a.Auth.Auth.Keys.NewResetToken()
	if err := a.Models.Users.SetResetPasswordToken(ctx, u.ID, digest); err != nil {
		t.Fatal(err)
	}
	if status, _, body := c.get("/users/password/edit?reset_password_token=" + raw); status != http.StatusOK || !strings.Contains(body, `id="user_reset_password_token"`) {
		t.Fatalf("edit: %d", status)
	}
	upd := url.Values{"authenticity_token": {c.token()}, "_method": {"put"},
		"user[reset_password_token]": {raw}, "user[password]": {"new-secret"}, "user[password_confirmation]": {"new-secret"}}
	status, loc, _, _ = c.do(http.MethodPost, "/users/password", upd)
	if status != http.StatusFound || loc != "/home/dashboard" {
		t.Fatalf("update: %d %q", status, loc)
	}
	u, _ = a.Models.Users.FindByEmail(ctx, fixtureUsers["test_dso_1"])
	if u.ResetPasswordToken != nil || bcrypt.CompareHashAndPassword([]byte(u.EncryptedPassword), []byte("new-secret")) != nil {
		t.Error("password not reset")
	}
	c2 := newClient(t, srv)
	upd.Set("authenticity_token", c2.token())
	_, _, body, _ := c2.do(http.MethodPost, "/users/password", upd)
	if !strings.Contains(body, "Reset password token is invalid") {
		t.Error("reused token must be invalid")
	}
}

var (
	reTimes = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ][0-9:.]+(Z| UTC|[-+][0-9:]+)`)
	reTrack = regexp.MustCompile(`"(sign_in_count|current_sign_in_ip|last_sign_in_ip)":("[^"]*"|\d+|null)`)
	reTrkX  = regexp.MustCompile(`<(sign_in_count|current_sign_in_ip|last_sign_in_ip)>[^<]*</(sign_in_count|current_sign_in_ip|last_sign_in_ip)>|<(current_sign_in_ip|last_sign_in_ip)/>`)
	reTrkT  = regexp.MustCompile(`<(current_sign_in_at|last_sign_in_at)/>|"(current_sign_in_at|last_sign_in_at)":null`)
	reHost  = regexp.MustCompile(`http://[^/"]+/account/show/`)
)

// normalizeAccount removes timestamps, sign-in tracking values (which depend
// on the session that recorded the response) and the host.
func normalizeAccount(s string) string {
	s = reTimes.ReplaceAllString(s, "<T>")
	s = reTrack.ReplaceAllString(s, `"$1":X`)
	s = reTrkX.ReplaceAllString(s, "<track>X</track>")
	s = reTrkT.ReplaceAllString(s, "<T>")
	s = strings.ReplaceAll(s, `"current_sign_in_at":"<T>"`, "<T>")
	s = strings.ReplaceAll(s, `"last_sign_in_at":"<T>"`, "<T>")
	s = regexp.MustCompile(`<(current_sign_in_at|last_sign_in_at)><T></(current_sign_in_at|last_sign_in_at)>`).ReplaceAllString(s, "<T>")
	return reHost.ReplaceAllString(s, "HOST/account/show/")
}

// TestGoldenAccount compares the account JSON/XML with responses recorded
// from the Rails application for the same fixtures (normalized timestamps,
// sign-in tracking and host).
func TestGoldenAccount(t *testing.T) {
	srv, _ := authServer(t)
	tests := []struct {
		user, path, file string
	}{
		{"", "/account/list_all.json", "anon_account_list_all.json"},
		{"", "/account/list_all.xml", "anon_account_list_all.xml"},
		{"test_adm", "/account/list_all.json", "adm_account_list_all.json"},
		{"test_adm", "/account/list_all.xml", "adm_account_list_all.xml"},
		{"test_adm", "/account/show_current.json", "adm_account_show_current.json"},
		{"test_adm", "/account/show_current.xml", "adm_account_show_current.xml"},
		{"test_man_1", "/account/list_org.json", "man_account_list_org.json"},
	}
	for _, tt := range tests {
		c := newClient(t, srv)
		if tt.user != "" {
			c.signInAs(fixtureUsers[tt.user])
		}
		_, _, body, _ := c.do(http.MethodGet, tt.path, nil)
		want, err := os.ReadFile(golden2 + tt.file)
		if err != nil {
			t.Fatal(err)
		}
		if got, exp := normalizeAccount(body), normalizeAccount(string(want)); got != exp {
			t.Errorf("%s %s differs from Rails:\n got: %.600s\nwant: %.600s", tt.user, tt.path, got, exp)
		}
	}
}

// TestCreateAdmin covers the create-admin command.
func TestCreateAdmin(t *testing.T) {
	pool := testdb.Open(t)
	users := data.NewModels(pool).Users
	ctx := context.Background()
	u, err := app.CreateAdminAccount(ctx, users, []string{"--email", " First.Admin@Example.org ", "--first-name", "First"}, "", strings.NewReader("pw-from-stdin\n"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "first.admin@example.org" || u.Role == nil || *u.Role != "administrator" || u.OrgID == nil || *u.OrgID != 0 {
		t.Errorf("created %+v", u)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.EncryptedPassword), []byte("pw-from-stdin")) != nil {
		t.Error("password not set")
	}
	if _, err := app.CreateAdminAccount(ctx, users, []string{"--email", "first.admin@example.org"}, "x", nil, bcrypt.MinCost); !errors.Is(err, app.ErrAdminExists) {
		t.Errorf("duplicate: %v", err)
	}
	if _, err := app.CreateAdminAccount(ctx, users, nil, "x", nil, bcrypt.MinCost); !errors.Is(err, app.ErrAdminUsage) {
		t.Errorf("usage: %v", err)
	}
}
