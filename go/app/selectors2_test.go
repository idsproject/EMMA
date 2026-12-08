package app_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

var reSelectorBlock = regexp.MustCompile("(?s)```selectors (\\S+) (\\S+)\n(.*?)```")

// TestSelectors2 checks exit criterion 9 for slice 2: every selector listed
// in go/docs/selectors/2.md is present in the corresponding Go page.
func TestSelectors2(t *testing.T) {
	doc, err := os.ReadFile("../docs/selectors/2.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := reSelectorBlock.FindAllSubmatch(doc, -1)
	if len(blocks) == 0 {
		t.Fatal("no selector blocks")
	}
	srv, _ := authServer(t)
	clients := map[string]*client{}
	for _, b := range blocks {
		path, user := string(b[1]), string(b[2])
		path = strings.ReplaceAll(path, "edit_example", idOf("edit_example"))
		c := clients[user]
		if c == nil {
			c = newClient(t, srv)
			if user != "-" {
				c.signInAs(fixtureUsers[user])
			}
			clients[user] = c
		}
		status, _, body := c.get(path)
		if status != 200 {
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
			if !anyMatch(root, parseSelector(sel)) {
				t.Errorf("%s as %s: selector %q not found", path, user, sel)
			}
		}
	}
}
