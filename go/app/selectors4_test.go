package app_test

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// searchUser is the email of a fixture user (fixtureUsers plus the upload
// staff user, whose role cannot download).
func searchUser(label string) string {
	if label == "test_staff_1" {
		return "test_staff_1@one_university.edu"
	}
	return fixtureUsers[label]
}

// TestSelectors4 checks exit criterion 9 for slice 4: every selector listed
// in go/docs/selectors/4.md is present in the corresponding Go page.
func TestSelectors4(t *testing.T) {
	doc, err := os.ReadFile("../docs/selectors/4.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := reSelectorBlock.FindAllSubmatch(doc, -1)
	if len(blocks) == 0 {
		t.Fatal("no selector blocks")
	}
	expand := func(s string) string {
		return reFixtureLabel.ReplaceAllStringFunc(s, func(m string) string { return idOf(m[1 : len(m)-1]) })
	}
	srv, _, _ := searchServer(t)
	clients := map[string]*client{}
	for _, b := range blocks {
		path, user := expand(string(b[1])), string(b[2])
		c := clients[user]
		if c == nil {
			c = newClient(t, srv)
			if user != "-" {
				c.signInAs(searchUser(user))
			}
			clients[user] = c
		}
		status, _, body := c.get(path)
		if status != http.StatusOK {
			t.Errorf("%s as %s: status %d", path, user, status)
			continue
		}
		root, err := html.Parse(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(body, "<h1") != 1 {
			t.Errorf("%s: page must have exactly one h1", path)
		}
		for _, sel := range strings.Split(strings.TrimSpace(string(b[3])), "\n") {
			if !anyMatch(root, parseSelector(expand(sel))) {
				t.Errorf("%s as %s: selector %q not found", path, user, sel)
			}
		}
	}
}
