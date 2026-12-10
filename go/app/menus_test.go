package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// walk calls fn for n and every descendant element.
func walk(n *html.Node, fn func(*html.Node)) {
	if n.Type == html.ElementNode {
		fn(n)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, fn)
	}
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var rec func(*html.Node)
	rec = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return b.String()
}

// findForm returns the first form whose action starts with prefix.
func findForm(t *testing.T, page, prefix string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	var form *html.Node
	walk(doc, func(n *html.Node) {
		if form == nil && n.Data == "form" {
			if a, _ := attr(n, "action"); strings.HasPrefix(a, prefix) {
				form = n
			}
		}
	})
	if form == nil {
		t.Fatalf("no form with action %q", prefix)
	}
	return form
}

// browserForm returns the data a browser submits for a form (HTML
// "constructing the entry list"): enabled, named controls; checked
// checkboxes and radios; for a select, the selected option's value — or
// the option's text when it has no value attribute, which is how the
// "(unset)" label reached emma-index.
func browserForm(form *html.Node) url.Values {
	out := url.Values{}
	walk(form, func(n *html.Node) {
		name, ok := attr(n, "name")
		if !ok || name == "" {
			return
		}
		if _, off := attr(n, "disabled"); off {
			return
		}
		switch n.Data {
		case "input":
			typ, _ := attr(n, "type")
			val, _ := attr(n, "value")
			switch typ {
			case "submit", "button", "file", "image", "reset":
			case "checkbox", "radio":
				if _, on := attr(n, "checked"); on {
					if val == "" {
						val = "on"
					}
					out.Add(name, val)
				}
			default:
				out.Add(name, val)
			}
		case "textarea":
			out.Add(name, strings.TrimPrefix(textOf(n), "\n"))
		case "select":
			var first, chosen *html.Node
			walk(n, func(o *html.Node) {
				if o.Data != "option" {
					return
				}
				if first == nil {
					first = o
				}
				if _, sel := attr(o, "selected"); sel {
					chosen = o
				}
			})
			if chosen == nil {
				chosen = first
			}
			if chosen != nil {
				v, has := attr(chosen, "value")
				if !has {
					v = strings.TrimSpace(textOf(chosen))
				}
				out.Add(name, v)
			}
		}
	})
	return out
}

// TestUnsetMenuOptions checks every menu of the forms built with the
// model form builders (upload, org, account, enrollment): each option
// carries a value attribute, and the "(unset)" entry has an empty value,
// so a menu left unset submits nothing that the server keeps.
func TestUnsetMenuOptions(t *testing.T) {
	srv, _, _ := uploadServer(t)
	adm := newClient(t, srv)
	adm.signInAs(fixtureUsers["test_adm"])
	dso := newClient(t, srv)
	dso.signInAs(fixtureUsers["test_dso_1"])
	anon := newClient(t, srv)
	for _, tc := range []struct {
		c      *client
		page   string
		action string
		// noMenus: the enrollment form has text fields only.
		noMenus bool
	}{
		{dso, "/upload/new", "/upload/create", false},
		{dso, "/upload/edit/" + idOf("edit_example"), "/upload/update/", false},
		{adm, "/org/new", "/org/create", false},
		{adm, "/org/edit/" + idOf("edit_example"), "/org/update/", false},
		{adm, "/account/new", "/account/create", false},
		{adm, "/account/edit/" + idOf("test_dso_1"), "/account/update/", false},
		{anon, "/enrollment/new", "/enrollment/create", true},
		{adm, "/enrollment/edit/" + idOf("edit_example"), "/enrollment/update/", true},
	} {
		s, _, body := tc.c.get(tc.page)
		if s != http.StatusOK {
			t.Errorf("%s: %d", tc.page, s)
			continue
		}
		form := findForm(t, body, tc.action)
		menus := 0
		walk(form, func(sel *html.Node) {
			if sel.Data != "select" {
				return
			}
			menus++
			name, _ := attr(sel, "name")
			walk(sel, func(o *html.Node) {
				if o.Data != "option" {
					return
				}
				v, has := attr(o, "value")
				label := strings.TrimSpace(textOf(o))
				if !has {
					t.Errorf("%s: %s option %q has no value attribute", tc.page, name, label)
				}
				if label == "(unset)" && v != "" {
					t.Errorf("%s: %s unset option value %q", tc.page, name, v)
				}
			})
		})
		if (menus == 0) != tc.noMenus {
			t.Errorf("%s: %d menus in the form", tc.page, menus)
		}
		for k, vs := range browserForm(form) {
			for _, v := range vs {
				if v == "(unset)" {
					t.Errorf("%s: %s would be submitted as %q", tc.page, k, v)
				}
			}
		}
	}
}
