package app_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// uvaText matches UVA addresses and hosts (virginia.edu, uvacreate).
var uvaText = regexp.MustCompile(`(?i)[a-z0-9._%+-]*(?:@|%40)?[a-z0-9.-]*(?:virginia\.edu|uvacreate)[^"'<\s&]*`)

// fixtureAddress matches the e-mail addresses of the Rails test fixture
// users (test_adm@virginia.edu, ...), which are data, not page text.
var fixtureAddress = regexp.MustCompile(`(?i)^test_[a-z0-9_]+(?:@|%40)virginia\.edu\.?$`)

// TestNoUVAAddresses renders the slice 1-6 pages (layout, banner, footer,
// enrollment, accounts, orgs, uploads, manifests, search forms) for a
// signed-out visitor and several users and checks that no UVA address or
// host appears except fixture user e-mail addresses: the footer contact is
// CONTACT_EMAIL, the deployment notice and enrollment links use
// PRODUCTION_URL, and the mailing list sentence is left out while
// MAILING_LIST_EMAIL is unset.
func TestNoUVAAddresses(t *testing.T) {
	srv, _, _ := uploadServer(t)
	m := "4b4387f3-0755-5de4-a5a6-ffd36b4a40f5"
	pages := map[string][]string{
		"anonymous": {"/users/sign_in", "/enrollment/new", "/home/welcome", "/search/advanced", "/health/run_state", "/system_unavailable"},
		"test_dso_1": {"/home/dashboard", "/account/show_current", "/account/edit_current", "/org/show_current", "/upload/new",
			"/upload/list_own", "/manifest/list_own", "/manifest/new", "/manifest/edit/" + m, "/manifest/remit/" + m,
			"/manifest/show/" + m, "/manifest_item/" + m, "/users/edit"},
		"test_man_1": {"/org/edit_current", "/account/new", "/account/list_org", "/enrollment/new"},
		"test_adm":   {"/enrollment", "/org/new", "/org/list_all", "/upload/admin", "/manifest/list_all", "/enrollment/new"},
	}
	for user, paths := range pages {
		c := newClient(t, srv)
		if email := fixtureUsers[user]; email != "" {
			c.signInAs(email)
		}
		for _, p := range paths {
			s, _, body := c.get(p)
			if s != http.StatusOK {
				t.Errorf("%s %s: status %d", user, p, s)
				continue
			}
			for _, hit := range uvaText.FindAllString(body, -1) {
				if !fixtureAddress.MatchString(hit) {
					t.Errorf("%s %s: UVA text %q", user, p, hit)
				}
			}
			if p == "/enrollment/new" && strings.Contains(body, "subscribed to the") {
				t.Errorf("%s %s: mailing list sentence shown while MAILING_LIST_EMAIL is unset", user, p)
			}
		}
	}

	// With MAILING_LIST_EMAIL set the sentence names that list.
	srv2, _, _ := uploadServer(t, "MAILING_LIST_EMAIL=emma-users@example.org")
	if _, _, body := newClient(t, srv2).get("/enrollment/new"); !strings.Contains(body, `subscribed to the <a href="mailto:emma-users@example.org">emma-users@example.org</a> email`) {
		t.Errorf("enrollment page with MAILING_LIST_EMAIL: mailing list link missing")
	}
}
