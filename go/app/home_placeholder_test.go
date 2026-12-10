package app_test

import (
	"net/http"
	"strings"
	"testing"
)

// TestHomePlaceholders checks the slice 8 placeholders for /home/welcome
// and /home/dashboard: no 404, one h1, the flash of the redirect that led
// there, links to Search, Uploads and Account; the dashboard requires
// sign-in as in Rails.
func TestHomePlaceholders(t *testing.T) {
	srv, _ := authServer(t)
	anon := newClient(t, srv)
	if s, loc, _ := anon.get("/home/dashboard"); s != http.StatusFound || !strings.HasPrefix(loc, "/users/sign_in") {
		t.Errorf("anonymous dashboard: %d %q", s, loc)
	}
	user := newClient(t, srv)
	user.signInAs(fixtureUsers["test_dso_1"]) // redirects to /home/dashboard with a flash
	for _, tc := range []struct {
		c     *client
		path  string
		title string
		flash bool
	}{
		{anon, "/home/welcome", "Welcome to EMMA", false},
		{user, "/home/dashboard", "EMMA Account Dashboard", true},
		{user, "/home/welcome", "Welcome to EMMA", false},
	} {
		s, _, body := tc.c.get(tc.path)
		if s != http.StatusOK {
			t.Errorf("%s: %d", tc.path, s)
			continue
		}
		if n := strings.Count(body, "<h1"); n != 1 || !strings.Contains(body, ">"+tc.title+"</h1>") {
			t.Errorf("%s: %d h1, title %q missing", tc.path, n, tc.title)
		}
		for _, href := range []string{`href="/search"`, `href="/upload"`, `href="/account"`} {
			if !strings.Contains(body, href) {
				t.Errorf("%s: no %s link", tc.path, href)
			}
		}
		if got := strings.Contains(body, `class="flash notice"`); got != tc.flash {
			t.Errorf("%s: flash shown %v, want %v", tc.path, got, tc.flash)
		}
	}
}
