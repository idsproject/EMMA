package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/idsproject/emma/internal/mail"
)

const golden3 = "../testdata/golden/3/"

// recorder captures `deliver_later` messages.
type recorder struct {
	mu   sync.Mutex
	sent []string // "Mailer.method to subject"
	msgs []mail.Message
}

func (r *recorder) DeliverLater(_ context.Context, mailer, method string, msg mail.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, mailer+"."+method+" "+msg.To)
	r.msgs = append(r.msgs, msg)
	return nil
}

// orgServer is authServer with mail delivery recorded.
func orgServer(t *testing.T, env ...string) (*httptest.Server, *recorder) {
	t.Helper()
	srv, a := authServer(t, env...)
	rec := &recorder{}
	a.Orgs.Deliver = rec
	return srv, rec
}

// TestStatusMatrix3 replays the status codes and redirects recorded from
// the Rails application (testdata/golden/3/status_matrix.json, recorded by
// signing in as each fixture user and requesting every slice-3 GET route as
// HTML and as JSON).
func TestStatusMatrix3(t *testing.T) {
	srv, _ := orgServer(t)
	raw, err := os.ReadFile(golden3 + "status_matrix.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		User     string `json:"user"`
		Path     string `json:"path"`
		Accept   string `json:"accept"`
		Location string `json:"location"`
		Status   int    `json:"status"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	// Deliberate differences (TRANSLATION_PROGRESS slice 3): a Rails
	// exception page for a manager asking for a nonexistent org.
	skip := map[string]bool{"test_man_1 /org/show/99999 text/html": true}
	clients := map[string]*client{}
	for _, tc := range cases {
		key := tc.User + " " + tc.Path + " " + tc.Accept
		if skip[key] {
			continue
		}
		ck := tc.User + tc.Accept
		c := clients[ck]
		if c == nil {
			c = newClient(t, srv)
			if tc.User != "anonymous" {
				c.signInAs(fixtureUsers[tc.User])
			}
			clients[ck] = c
		}
		status, loc, _, _ := c.do(http.MethodGet, tc.Path, nil, "Accept", tc.Accept)
		if u, err := url.Parse(loc); err == nil && u.Host != "" {
			loc = u.RequestURI()
		}
		if status != tc.Status || loc != tc.Location {
			t.Errorf("%s: got %d %q, Rails %d %q", key, status, loc, tc.Status, tc.Location)
		}
	}
}

var (
	reTimes3  = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ][0-9:.]+(Z| UTC|[-+][0-9:]+)`)
	reCounts3 = regexp.MustCompile(`"(upload_count|manifest_count)":\d+`)
	reHost3   = regexp.MustCompile(`http://[^/"]+/(org|enrollment)/show/`)
)

// normalize3 removes timestamps, the host and the upload/manifest counts
// (the Go fixtures load no uploads or manifests; those tables belong to
// slices 5 and 6).
func normalize3(s string) string {
	s = reTimes3.ReplaceAllString(s, "<T>")
	s = reCounts3.ReplaceAllString(s, `"$1":N`)
	return reHost3.ReplaceAllString(s, "HOST/$1/show/")
}

// TestGoldenOrgEnrollment compares the org and enrollment JSON/XML with
// responses recorded from the Rails application for the same fixtures.
func TestGoldenOrgEnrollment(t *testing.T) {
	srv, _ := orgServer(t)
	tests := []struct{ user, path, file string }{
		{"test_adm", "/org/list_all.json", "adm_org_list_all.json"},
		{"test_adm", "/org/list_all.xml", "adm_org_list_all.xml"},
		{"test_adm", "/org/show/" + idOf("one") + ".json", "adm_org_show.json"},
		{"test_adm", "/org/show/" + idOf("one") + ".xml", "adm_org_show.xml"},
		{"test_man_1", "/org/show_current.json", "man_org_show_current.json"},
		{"test_man_1", "/org/show_current.xml", "man_org_show_current.xml"},
		{"test_adm", "/enrollment.json", "adm_enrollment_index.json"},
		{"test_adm", "/enrollment.xml", "adm_enrollment_index.xml"},
		{"test_adm", "/enrollment/show/" + idOf("one") + ".json", "adm_enrollment_show.json"},
		{"test_adm", "/enrollment/show/" + idOf("one") + ".xml", "adm_enrollment_show.xml"},
		{"", "/org/list_all.json", "anon_org_list_all.json"},
		{"", "/enrollment.json", "anon_enrollment_index.json"},
	}
	for _, tt := range tests {
		c := newClient(t, srv)
		if tt.user != "" {
			c.signInAs(fixtureUsers[tt.user])
		}
		_, _, body, _ := c.do(http.MethodGet, tt.path, nil)
		want, err := os.ReadFile(golden3 + tt.file)
		if err != nil {
			t.Fatal(err)
		}
		if got, exp := normalize3(body), normalize3(string(want)); got != exp {
			t.Errorf("%s %s differs from Rails:\n got: %.700s\nwant: %.700s", tt.user, tt.path, got, exp)
		}
	}
}

// post sends a form with the session's CSRF token.
func (c *client) post(method, path string, form url.Values) (int, string, string) {
	c.t.Helper()
	form.Set("authenticity_token", c.token())
	if method != http.MethodPost {
		form.Set("_method", strings.ToLower(method))
	}
	s, l, b, _ := c.do(http.MethodPost, path, form, "Accept", "text/html")
	return s, l, b
}

// follow returns the page that a redirect leads to.
func (c *client) follow(loc string) string {
	c.t.Helper()
	for range 3 {
		status, next, body := c.get(loc)
		if status < 300 || status >= 400 {
			return body
		}
		loc = next
	}
	return ""
}

// TestOrgWrites translates the create/update/destroy assertions of
// test/controllers/org_controller_test.rb and the OrgConcern rules.
func TestOrgWrites(t *testing.T) {
	srv, rec := orgServer(t)
	adm := newClient(t, srv)
	adm.signInAs(fixtureUsers["test_adm"])
	man := newClient(t, srv)
	man.signInAs(fixtureUsers["test_man_1"])

	tests := []struct {
		name     string
		c        *client
		method   string
		path     string
		form     url.Values
		status   int
		location string
		flash    string
	}{
		{"duplicate name", adm, http.MethodPost, "/org/create", url.Values{"long_name": {"Two University"}, "short_name": {"TU"}},
			302, "/org", "There is already an organization with long_name &#34;Two University&#34;"},
		{"missing name", adm, http.MethodPost, "/org/create", url.Values{"short_name": {"QQ"}}, 302, "/org", "Missing organization name"},
		{"bad abbreviation", adm, http.MethodPost, "/org/create", url.Values{"long_name": {"Zed Org"}, "short_name": {"9ab"}},
			302, "/org", "Please begin abbreviation with a letter"},
		{"create derives abbreviation", adm, http.MethodPost, "/org/create",
			url.Values{"long_name": {"the zeta institute of testing"}, "ip_domain": {"z.edu; y.edu"}, "ids_school_id": {"S-1"}},
			302, "/org", "The zeta institute of testing"},
		{"manager cannot create", man, http.MethodPost, "/org/create", url.Values{"long_name": {"Man Org"}}, 302, "/", ""},
		{"manager updates own org", man, http.MethodPut, "/org/update/" + idOf("one"), url.Values{"ip_domain": {"one_university.edu"}},
			303, "/org/edit_select", ""},
		{"manager cannot update other org", man, http.MethodPut, "/org/update/" + idOf("two"), url.Values{"ip_domain": {"x.edu"}},
			303, "/org/edit_select", ""},
		{"manager cannot destroy", man, http.MethodDelete, "/org/destroy/" + idOf("delete_example"), url.Values{}, 302, "/", ""},
		{"destroy missing", adm, http.MethodDelete, "/org/destroy/99999", url.Values{}, 303, "/org/delete_select", ""},
		{"destroy", adm, http.MethodDelete, "/org/destroy/" + idOf("delete_example"), url.Values{}, 303, "/org/delete_select",
			"Third University - delete example"},
	}
	for _, tt := range tests {
		status, loc, _ := tt.c.post(tt.method, tt.path, tt.form)
		if status != tt.status || loc != tt.location {
			t.Errorf("%s: got %d %q, want %d %q", tt.name, status, loc, tt.status, tt.location)
			continue
		}
		if tt.flash != "" && loc != "/" {
			if body := tt.c.follow(loc); !strings.Contains(body, tt.flash) {
				t.Errorf("%s: flash %q not shown", tt.name, tt.flash)
			}
		}
	}

	// The created org: derived abbreviation, split domains, IDS member id.
	_, _, body, _ := adm.do(http.MethodGet, "/org/list_all.json", nil)
	if !strings.Contains(body, `"long_name":"The zeta institute of testing"`) || !strings.Contains(body, `"short_name":"zit"`) ||
		!strings.Contains(body, `"ip_domain":["z.edu","y.edu"]`) {
		t.Errorf("created org not as expected: %.2000s", body)
	}
	if strings.Contains(body, "ids_school_id") {
		t.Error("org JSON must not include the IDS member columns")
	}
	if len(rec.sent) != 0 {
		t.Errorf("no welcome email expected without welcome=true: %v", rec.sent)
	}
}

// TestOrgIDSFieldsAdminOnly checks that the IDS member fields appear on the
// org form for administrators only and that only administrators can set
// them (section 4b.7).
func TestOrgIDSFieldsAdminOnly(t *testing.T) {
	srv, _ := orgServer(t)
	adm := newClient(t, srv)
	adm.signInAs(fixtureUsers["test_adm"])
	man := newClient(t, srv)
	man.signInAs(fixtureUsers["test_man_1"])
	if _, _, body := adm.get("/org/edit/" + idOf("one")); !strings.Contains(body, `name="ids_school_id"`) || !strings.Contains(body, `name="ids_library_id"`) {
		t.Error("administrator org form lacks the IDS member fields")
	}
	if _, _, body := man.get("/org/edit_current"); strings.Contains(body, "ids_school_id") {
		t.Error("manager org form must not show the IDS member fields")
	}
	man.post(http.MethodPut, "/org/update/"+idOf("one"), url.Values{"ids_school_id": {"HACK"}, "ip_domain": {"one_university.edu"}})
	if _, _, body := adm.get("/org/show/" + idOf("one")); strings.Contains(body, "HACK") {
		t.Error("a manager must not set ids_school_id")
	}
	adm.post(http.MethodPut, "/org/update/"+idOf("one"), url.Values{"ids_school_id": {"SCH-1"}, "ids_library_id": {"LIB-1"}})
	if _, _, body := adm.get("/org/show/" + idOf("one")); !strings.Contains(body, "SCH-1") || !strings.Contains(body, "LIB-1") {
		t.Error("administrator update of the IDS member fields not saved")
	}
}

// TestOrgStatusUpdatesUsers covers the Org#update_users callback.
func TestOrgStatusUpdatesUsers(t *testing.T) {
	srv, _ := orgServer(t)
	adm := newClient(t, srv)
	adm.signInAs(fixtureUsers["test_adm"])
	adm.post(http.MethodPut, "/org/update/"+idOf("two"), url.Values{"status": {"inactive"}})
	_, _, body, _ := adm.do(http.MethodGet, "/account/list_all.json", nil)
	var users []map[string]any
	if err := json.Unmarshal([]byte(body), &users); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, u := range users {
		if oid, _ := u["org_id"].(float64); int64(oid) == mustInt(idOf("two")) {
			n++
			if u["status"] != "inactive" {
				t.Errorf("user %v of an inactive org has status %v", u["email"], u["status"])
			}
		}
	}
	if n == 0 {
		t.Error("no users of org two found")
	}
}

func mustInt(s string) int64 {
	var n int64
	for _, r := range s {
		n = n*10 + int64(r-'0')
	}
	return n
}

// TestEnrollmentWrites translates test/controllers/enrollment_controller_test.rb
// (create, update, destroy, finalize) and the EnrollmentConcern rules.
func TestEnrollmentWrites(t *testing.T) {
	srv, rec := orgServer(t)
	anon := newClient(t, srv)
	adm := newClient(t, srv)
	adm.signInAs(fixtureUsers["test_adm"])

	// Missing contact: back to the form with the values entered.
	status, loc, _ := anon.post(http.MethodPost, "/enrollment/create", url.Values{"long_name": {"New U"}})
	if status != 302 || loc != "/enrollment/new?long_name=New+U" {
		t.Errorf("create without contact: %d %q", status, loc)
	}
	if body := anon.follow(loc); !strings.Contains(body, "No contact information given") || !strings.Contains(body, `value="New U"`) {
		t.Error("create failure must show the message and keep the entered values")
	}
	// Name already used by an organization.
	status, loc, _ = anon.post(http.MethodPost, "/enrollment/create", url.Values{"long_name": {"Two University"}, "short_name": {"TU"}, "org_users[email]": {"a@b.edu"}})
	if status != 302 || !strings.HasPrefix(loc, "/enrollment/new?") {
		t.Errorf("duplicate create: %d %q", status, loc)
	}
	// Success, with a help ticket (ticket=true outside production).
	form := url.Values{
		"long_name": {"Brand New University"}, "org_users[email]": {"ann@bnu.edu"}, "org_users[first_name]": {"Ann"},
		"org_users[last_name]": {"Lee"}, "request_notes": {"line one; line two"}, "ticket": {"true"},
		"admin_notes": {"must be ignored"}, "to": {"evil@example.com"},
	}
	status, loc, _ = anon.post(http.MethodPost, "/enrollment/create", form)
	if status != 302 || loc != "/home/welcome" {
		t.Errorf("create: %d %q", status, loc)
	}
	if len(rec.msgs) != 1 || rec.msgs[0].To != "emma-enroll@example.org" || rec.msgs[0].ReplyTo != "ann@bnu.edu" ||
		rec.msgs[0].Subject != "TESTING - ENROLLMENT REQUEST - Brand New University" {
		t.Fatalf("request email: %+v", rec.msgs)
	}
	_, _, body, _ := adm.do(http.MethodGet, "/enrollment.json", nil)
	var list []map[string]any
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	var created map[string]any
	for _, e := range list {
		if e["long_name"] == "Brand New University" {
			created = e
		}
	}
	if created == nil {
		t.Fatal("enrollment not created")
	}
	if created["short_name"] != "BNU" || created["request_notes"] != "line one;\nline two" || created["admin_notes"] != nil {
		t.Errorf("created enrollment: %v", created)
	}
	if users, _ := json.Marshal(created["org_users"]); string(users) != `[{"email":"ann@bnu.edu","first_name":"Ann","last_name":"Lee"}]` {
		t.Errorf("org_users = %s", users)
	}
	link, ok := created["url"].(string)
	if !ok {
		t.Fatal("no url")
	}
	id := strings.TrimSuffix(link[strings.LastIndex(link, "/")+1:], ".json")

	// Non-administrators cannot list or finalize.
	man := newClient(t, srv)
	man.signInAs(fixtureUsers["test_man_1"])
	if status, loc, _ := man.get("/enrollment"); status != 302 || loc != "/users/sign_in" {
		t.Errorf("manager index: %d %q", status, loc)
	}

	// Update and finalize with welcome emails.
	if status, loc, _ := adm.post(http.MethodPut, "/enrollment/update/"+id, url.Values{"admin_notes": {"ok"}, "redirect": {"/enrollment"}}); status != 303 || loc != "/enrollment" {
		t.Errorf("update: %d %q", status, loc)
	}
	rec.msgs, rec.sent = nil, nil
	status, loc, _ = adm.post(http.MethodPost, "/enrollment/finalize?id="+id+"&welcome=true", url.Values{})
	if status != 302 || loc != "/enrollment" {
		t.Errorf("finalize: %d %q", status, loc)
	}
	if body := adm.follow(loc); !strings.Contains(body, "EMMA enrollment request complete; organization created.") {
		t.Error("finalize flash missing")
	}
	want := []string{"AccountMailer.new_org_email ann@bnu.edu", "AccountMailer.new_user_email ann@bnu.edu"}
	if strings.Join(rec.sent, "|") != strings.Join(want, "|") {
		t.Errorf("finalize emails = %v, want %v", rec.sent, want)
	}
	_, _, body, _ = adm.do(http.MethodGet, "/org/list_all.json", nil)
	if !strings.Contains(body, `"long_name":"Brand New University"`) || !strings.Contains(body, `"status":"active"`) {
		t.Error("finalize did not create the organization")
	}
	_, _, body, _ = adm.do(http.MethodGet, "/account/list_all.json", nil)
	if !strings.Contains(body, `"email":"ann@bnu.edu"`) || !strings.Contains(body, `"role":"manager"`) {
		t.Error("finalize did not create the manager account")
	}
	if status, _, _ := adm.get("/enrollment/show/" + id); status == 200 {
		t.Error("finalized enrollment must be removed")
	}
	// Destroy.
	if status, loc, _ := adm.post(http.MethodDelete, "/enrollment/destroy/"+idOf("delete_example"), url.Values{}); status != 303 || loc != "/enrollment/delete_select" {
		t.Errorf("destroy: %d %q", status, loc)
	}
}

// TestEnrollmentRecaptcha checks reCAPTCHA on the public enrollment form
// against a stub siteverify service.
func TestEnrollmentRecaptcha(t *testing.T) {
	verify := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("secret") == "sec" && r.PostForm.Get("response") == "good" {
			_, _ = w.Write([]byte(`{"success": true}`))
			return
		}
		_, _ = w.Write([]byte(`{"success": false, "error-codes": ["invalid-input-response"]}`))
	}))
	t.Cleanup(verify.Close)
	srv, a := authServer(t, "RECAPTCHA_SITE_KEY=site", "RECAPTCHA_SECRET_KEY=sec")
	a.Orgs.Deliver = &recorder{}
	a.Orgs.Recaptcha.VerifyURL = verify.URL
	anon := newClient(t, srv)
	_, _, page := anon.get("/enrollment/new")
	for _, want := range []string{`class="g-recaptcha recaptcha recaptcha-invisible"`, `data-sitekey="site"`, `data-callback="successfulRecaptcha"`,
		"recaptcha-verification", `src="https://www.recaptcha.net/recaptcha/api.js"`} {
		if !strings.Contains(page, want) {
			t.Errorf("enrollment form lacks %s", want)
		}
	}
	form := url.Values{"long_name": {"Captcha University"}, "org_users[email]": {"c@cu.edu"}, "g-recaptcha-response": {"bad"}}
	status, loc, _ := anon.post(http.MethodPost, "/enrollment/create", form)
	if status != 302 || !strings.HasPrefix(loc, "/enrollment/new?") {
		t.Errorf("failed verification: %d %q", status, loc)
	}
	if body := anon.follow(loc); !strings.Contains(body, "reCAPTCHA verification failed") {
		t.Error("verification failure message missing")
	}
	form.Set("g-recaptcha-response", "good")
	if status, loc, _ := anon.post(http.MethodPost, "/enrollment/create", form); status != 302 || loc != "/home/welcome" {
		t.Errorf("verified create: %d %q", status, loc)
	}
	// Administrators are not asked for reCAPTCHA.
	adm := newClient(t, srv)
	adm.signInAs(fixtureUsers["test_adm"])
	if _, _, body := adm.get("/enrollment/new"); strings.Contains(body, "g-recaptcha") {
		t.Error("administrator form must not use reCAPTCHA")
	}
}

// TestEnrollmentRateLimit checks the per-IP limit on POST /enrollment/create.
func TestEnrollmentRateLimit(t *testing.T) {
	srv, _ := orgServer(t)
	anon := newClient(t, srv)
	var status int
	for range 11 {
		status, _, _ = anon.post(http.MethodPost, "/enrollment/create", url.Values{"long_name": {"Spam U"}})
	}
	if status != http.StatusTooManyRequests {
		t.Errorf("11th request: %d, want 429", status)
	}
}

// TestEnrollRedirect covers GET /enroll.
func TestEnrollRedirect(t *testing.T) {
	srv, _ := orgServer(t)
	if status, loc, _ := newClient(t, srv).get("/enroll"); status != 301 || loc != "/enrollment/new" {
		t.Errorf("/enroll: %d %q", status, loc)
	}
}
