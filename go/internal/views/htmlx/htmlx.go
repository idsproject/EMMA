// Package htmlx builds HTML fragments the way the Rails view helpers do
// (html_div, html_span, html_tag, make_link): elements with ordered
// attributes, escaped text, and safe concatenation. Every attribute value
// and text node is escaped; only fragments built here (or explicitly marked
// safe) are inserted unescaped.
package htmlx

import (
	"html"
	"html/template"
	"slices"
	"strconv"
	"strings"
)

// Attr is one attribute; Bool attributes are written without a value.
type Attr struct {
	Key, Val string
	Bool     bool
}

// Attrs are attributes in output order.
type Attrs []Attr

// A builds attributes from key/value pairs; empty values are skipped.
func A(kv ...string) Attrs {
	var a Attrs
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			a = append(a, Attr{Key: kv[i], Val: kv[i+1]})
		}
	}
	return a
}

// Set assigns (or appends) an attribute; an empty value removes it.
func (a Attrs) Set(k, v string) Attrs {
	for i := range a {
		if a[i].Key == k {
			if v == "" {
				return slices.Delete(a, i, i+1)
			}
			a[i].Val, a[i].Bool = v, false
			return a
		}
	}
	if v == "" {
		return a
	}
	return append(a, Attr{Key: k, Val: v})
}

// Flag adds a boolean attribute.
func (a Attrs) Flag(k string) Attrs { return append(a, Attr{Key: k, Bool: true}) }

// Get returns an attribute value.
func (a Attrs) Get(k string) string {
	for _, x := range a {
		if x.Key == k {
			return x.Val
		}
	}
	return ""
}

// Clone copies the attributes.
func (a Attrs) Clone() Attrs { return append(Attrs{}, a...) }

// Text escapes plain text.
func Text(s string) template.HTML { return template.HTML(html.EscapeString(s)) } //nolint:gosec // escaped

// Join concatenates fragments with an (unescaped) separator.
func Join(sep string, parts ...template.HTML) template.HTML {
	var b strings.Builder
	first := true
	for _, p := range parts {
		if p == "" {
			continue
		}
		if !first {
			b.WriteString(sep)
		}
		first = false
		b.WriteString(string(p))
	}
	return template.HTML(b.String()) //nolint:gosec // joined safe fragments
}

// Cat concatenates fragments.
func Cat(parts ...template.HTML) template.HTML { return Join("", parts...) }

var void = map[string]bool{"img": true, "input": true, "br": true, "hr": true, "meta": true, "link": true}

// El writes <tag attrs>children</tag>.
func El(tag string, a Attrs, children ...template.HTML) template.HTML {
	var b strings.Builder
	b.WriteString("<" + tag)
	for _, x := range a {
		b.WriteString(" " + x.Key)
		if !x.Bool {
			b.WriteString(`="` + html.EscapeString(x.Val) + `"`)
		}
	}
	b.WriteString(">")
	if void[tag] {
		return template.HTML(b.String()) //nolint:gosec // escaped attributes
	}
	for _, c := range children {
		b.WriteString(string(c))
	}
	b.WriteString("</" + tag + ">")
	return template.HTML(b.String()) //nolint:gosec // escaped attributes, safe children
}

// Classes joins CSS classes, dropping blanks and duplicates
// (css_classes).
func Classes(cs ...string) string {
	var out []string
	for _, c := range cs {
		for _, f := range strings.Fields(c) {
			f = strings.TrimPrefix(f, ".")
			if f != "" && !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	return strings.Join(out, " ")
}

// NonBreaking replaces spaces with &nbsp; (HtmlHelper#non_breaking).
func NonBreaking(s string) template.HTML {
	return template.HTML(strings.ReplaceAll(html.EscapeString(s), " ", "&nbsp;")) //nolint:gosec // escaped
}

// ItoA is strconv.Itoa.
func ItoA(i int) string { return strconv.Itoa(i) }
