package app_test

import (
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// compound is one simple-selector sequence: tag#id.class[attr=value].
type compound struct {
	tag     string
	id      string
	classes []string
	attrs   []attrCond
}

type attrCond struct {
	name, op, value string
}

var reCompoundPart = regexp.MustCompile(`([#.]?[A-Za-z0-9_-]+)|\[([A-Za-z0-9_-]+)(?:([\^*]?=)("[^"]*"|[^\]]*))?\]`)

func parseCompound(s string) compound {
	var c compound
	for _, m := range reCompoundPart.FindAllStringSubmatch(s, -1) {
		switch {
		case m[2] != "":
			c.attrs = append(c.attrs, attrCond{name: m[2], op: m[3], value: strings.Trim(m[4], `"`)})
		case strings.HasPrefix(m[1], "#"):
			c.id = m[1][1:]
		case strings.HasPrefix(m[1], "."):
			c.classes = append(c.classes, m[1][1:])
		default:
			c.tag = m[1]
		}
	}
	return c
}

func attr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val, true
		}
	}
	return "", false
}

func (c compound) matches(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if c.tag != "" && n.Data != c.tag {
		return false
	}
	if c.id != "" {
		if v, _ := attr(n, "id"); v != c.id {
			return false
		}
	}
	cls, _ := attr(n, "class")
	have := strings.Fields(cls)
	for _, want := range c.classes {
		found := false
		for _, h := range have {
			if h == want {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	for _, a := range c.attrs {
		v, ok := attr(n, a.name)
		switch {
		case !ok:
			return false
		case a.op == "=" && v != a.value:
			return false
		case a.op == "^=" && !strings.HasPrefix(v, a.value):
			return false
		case a.op == "*=" && !strings.Contains(v, a.value):
			return false
		}
	}
	return true
}

// step is a compound with the combinator that links it to the previous step.
type step struct {
	c     compound
	child bool
}

func parseSelector(sel string) []step {
	var steps []step
	child := false
	for _, tok := range strings.Fields(sel) {
		if tok == ">" {
			child = true
			continue
		}
		steps = append(steps, step{c: parseCompound(tok), child: child})
		child = false
	}
	return steps
}

// matchFrom reports whether n matches the last step and its ancestors match
// the earlier steps.
func matchFrom(n *html.Node, steps []step) bool {
	last := steps[len(steps)-1]
	if !last.c.matches(n) {
		return false
	}
	if len(steps) == 1 {
		return true
	}
	rest := steps[:len(steps)-1]
	for p := n.Parent; p != nil; p = p.Parent {
		if matchFrom(p, rest) {
			return true
		}
		if last.child {
			return false
		}
	}
	return false
}

func anyMatch(root *html.Node, steps []step) bool {
	if matchFrom(root, steps) {
		return true
	}
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if anyMatch(c, steps) {
			return true
		}
	}
	return false
}

// TestSelectors checks exit criterion 9: every selector in
// go/docs/selectors/1.md is present in the slice's templ output.
func TestSelectors(t *testing.T) {
	doc, err := os.ReadFile("../docs/selectors/1.md")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile("(?s)```selectors\n(.*?)```").FindSubmatch(doc)
	if block == nil {
		t.Fatal("no selectors block")
	}
	rec := do(t, localApp(t).Handler(), http.MethodGet, "/health/run_state", nil)
	root, err := html.Parse(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	for _, sel := range strings.Split(strings.TrimSpace(string(block[1])), "\n") {
		if !anyMatch(root, parseSelector(sel)) {
			t.Errorf("selector %q not found", sel)
		}
	}
}

// TestModalLayout: `?modal=true` selects the modal layout with body.modal.
func TestModalLayout(t *testing.T) {
	rec := do(t, localApp(t).Handler(), http.MethodGet, "/health/run_state?modal=true", nil)
	root, err := html.Parse(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	for _, sel := range []string{"html.modal", "body.modal", "main.layout-content.modal#main", "body > .flash-messages.inline"} {
		if !anyMatch(root, parseSelector(sel)) {
			t.Errorf("modal: %q not found", sel)
		}
	}
	for _, sel := range []string{"header", "footer", "meta[name=csrf-token]"} {
		if anyMatch(root, parseSelector(sel)) {
			t.Errorf("modal: unexpected %q", sel)
		}
	}
}

// TestPageBasics checks WCAG-related structure of the laid-out page.
func TestPageBasics(t *testing.T) {
	body := do(t, localApp(t).Handler(), http.MethodGet, "/health/run_state", nil).Body.String()
	if strings.Count(body, "<h1") != 1 {
		t.Error("page must have exactly one h1")
	}
	for _, want := range []string{`<html lang="en">`, "<title data-turbolinks-eval=\"false\">System Available | EMMA</title>", "<header", "<nav", "<main", "<footer"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, "uvacreate") {
		t.Error("UVA project site link must not appear (PROJECT_SITE_URL unset)")
	}
}
