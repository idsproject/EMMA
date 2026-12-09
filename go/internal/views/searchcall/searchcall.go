// Package searchcall renders the SearchCall pages (app/views/search_call):
// the administrator table of saved searches and the details of one search.
package searchcall

import (
	"bytes"
	"encoding/json"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/views/htmlx"
)

// emptyValue is BaseDecorator::Fields::EMPTY_VALUE.
const emptyValue = "\u2013"

// Field is one configured SearchCall field.
type Field struct {
	Name, Label, Tooltip, Type string
}

// Base is model_html_id ("user_id" → "UserId").
func (f Field) Base() string {
	parts := strings.Split(f.Name, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

// TypeClass is the value-type class ("json" → "hierarchy").
func (f Field) TypeClass() string {
	switch f.Type {
	case "json":
		return "hierarchy"
	case "number", "integer":
		return "numeric"
	}
	return f.Type
}

// Builder renders search call pages.
type Builder struct {
	Store  *i18n.Store
	Fields []Field
}

// NewBuilder loads "en.emma.record.search_call".
func NewBuilder(store *i18n.Store) *Builder {
	b := &Builder{Store: store}
	for _, name := range store.Keys("emma.record.search_call") {
		if strings.HasPrefix(name, "_") {
			continue
		}
		v, _ := store.Lookup("emma.record.search_call." + name)
		m, _ := v.(map[string]any)
		f := Field{Name: name, Type: "text"}
		if m != nil {
			f.Label, _ = m["label"].(string)
			f.Tooltip, _ = m["tooltip"].(string)
			if t, _ := m["type"].(string); t != "" {
				f.Type = t
			}
		}
		if name == "id" || name == "user_id" {
			f.Type = "number"
		}
		f.Tooltip = strings.TrimSpace(f.Tooltip)
		b.Fields = append(b.Fields, f)
	}
	return b
}

// Row is one search call with the account name of its user.
type Row struct {
	Call    data.SearchCall
	Account string
}

// value is the display value of a field.
func (b *Builder) value(r Row, f Field) template.HTML {
	switch f.Name {
	case "id":
		return htmlx.Text(strconv.FormatInt(r.Call.ID, 10))
	case "user_id":
		if r.Call.UserID == nil {
			return htmlx.Text(emptyValue)
		}
		if r.Account != "" {
			return htmlx.Text(r.Account)
		}
		return htmlx.Text(strconv.FormatInt(*r.Call.UserID, 10))
	case "created_at":
		if r.Call.CreatedAt == nil {
			return htmlx.Text(emptyValue)
		}
		return htmlx.Text(r.Call.CreatedAt.UTC().Format("2006-01-02 15:04:05") + " UTC")
	}
	var raw []byte
	switch f.Name {
	case "query":
		raw = r.Call.Query
	case "filter":
		raw = r.Call.Filter
	case "sort":
		raw = r.Call.Sort
	case "page":
		raw = r.Call.Page
	case "result":
		raw = r.Call.Result
	}
	return htmlx.Text(RubyInspect(raw))
}

// RubyInspect renders a JSON value as Ruby's Hash#inspect would
// (`{"title" => "man"}`); nothing for null.
func RubyInspect(raw []byte) string {
	if len(bytes.TrimSpace(raw)) == 0 {
		return ""
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var b strings.Builder
	if err := inspectValue(dec, &b); err != nil {
		return string(raw)
	}
	return b.String()
}

func inspectValue(dec *json.Decoder, b *strings.Builder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '{' {
			b.WriteByte('{')
			first := true
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return err
				}
				if !first {
					b.WriteString(", ")
				}
				first = false
				b.WriteString(strconv.Quote(k.(string)) + " => ")
				if err := inspectValue(dec, b); err != nil {
					return err
				}
			}
			_, err = dec.Token()
			b.WriteByte('}')
			return err
		}
		b.WriteByte('[')
		first := true
		for dec.More() {
			if !first {
				b.WriteString(", ")
			}
			first = false
			if err := inspectValue(dec, b); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		b.WriteByte(']')
		return err
	case string:
		b.WriteString(strconv.Quote(t))
	case json.Number:
		b.WriteString(t.String())
	case bool:
		b.WriteString(strconv.FormatBool(t))
	case nil:
		b.WriteString("nil")
	}
	return nil
}

func cellClasses(field string, row, col, cols, rows int, head bool) string {
	cs := []string{field}
	if head {
		cs = append(cs, "pageable", "sortable")
	} else {
		if row == 2 {
			cs = append(cs, "row-first")
		}
		if row == rows+1 {
			cs = append(cs, "row-last")
		}
	}
	cs = append(cs, "row-"+strconv.Itoa(row), "col-"+strconv.Itoa(col))
	if col == 1 {
		cs = append(cs, "col-first")
	}
	if col == cols {
		cs = append(cs, "col-last")
	}
	return strings.Join(cs, " ")
}

// Table is SearchCallsDecorator#render_table.
func (b *Builder) Table(rows []Row, total int, path string) template.HTML {
	n := len(b.Fields)
	var head []template.HTML
	sortToggle := htmlx.El("div", htmlx.A("role", "presentation", "class", "sort-toggle"),
		htmlx.El("span", htmlx.A("class", "symbol ascending-sort-toggle", "aria-hidden", "true"), htmlx.Text("\u25B2")),
		htmlx.El("span", htmlx.A("class", "symbol descending-sort-toggle", "aria-hidden", "true"), htmlx.Text("\u25BC")))
	for i, f := range b.Fields {
		head = append(head, htmlx.El("th", htmlx.A("role", "columnheader", "scope", "col", "aria-colindex", strconv.Itoa(i+1),
			"class", cellClasses(f.Name, 1, i+1, n, len(rows), true), "data-field", f.Name, "id", f.Name+"-1-"+strconv.Itoa(i+1)),
			htmlx.El("div", htmlx.A("class", "field"), htmlx.Text(f.Label)), sortToggle))
	}
	thead := htmlx.El("thead", htmlx.A("role", "rowgroup"),
		htmlx.El("tr", htmlx.A("role", "presentation", "aria-hidden", "true", "class", "spanner")),
		htmlx.El("tr", htmlx.A("role", "row", "aria-rowindex", "1"), head...))
	var body []template.HTML
	for ri, r := range rows {
		row := ri + 2
		var cells []template.HTML
		for i, f := range b.Fields {
			id := strconv.Itoa(row) + "-" + strconv.Itoa(i+1)
			v := htmlx.El("div", htmlx.A("class", htmlx.Classes("value", "field-"+f.Base(), f.TypeClass()), "data-field", f.Name, "id", "value-"+f.Base()+"-"+id, "title", f.Tooltip), b.value(r, f))
			cells = append(cells, htmlx.El("td", htmlx.A("role", "cell", "aria-colindex", strconv.Itoa(i+1),
				"class", cellClasses(f.Name, row, i+1, n, len(rows), false), "data-field", f.Name, "id", f.Name+"-"+id), v))
		}
		body = append(body, htmlx.El("tr", htmlx.A("role", "row", "aria-rowindex", strconv.Itoa(row)), cells...))
	}
	tbody := htmlx.El("tbody", htmlx.A("role", "rowgroup"), body...)
	caption := htmlx.El("caption", htmlx.A("class", "sr-only"), htmlx.Text(b.title("index")))
	return htmlx.El("table", htmlx.A("role", "table",
		"class", "model-table search_call columns-"+strconv.Itoa(n)+" head-sticky head-dark pageable sortable",
		"aria-rowcount", strconv.Itoa(len(rows)), "aria-colcount", strconv.Itoa(n),
		"data-record-total", strconv.Itoa(total), "data-turbolinks-permanent", "true", "data-path", path),
		caption, thead, tbody)
}

func (b *Builder) title(action string) string {
	return b.Store.ConfigPageString(nil, "search_call", "action", action, "title")
}

// Label is the page meta label of an action.
func (b *Builder) Label(action string) string {
	if l := b.Store.ConfigPageString(nil, "search_call", "action", action, "label"); l != "" {
		return l
	}
	return b.title(action)
}

// Title is the page title of an action.
func (b *Builder) Title(action string) string { return b.title(action) }

// Index is app/views/search_call/index.html.erb.
func (b *Builder) Index(rows []Row, total int, path string) template.HTML {
	heading := htmlx.El("h1", htmlx.A("class", "heading plain"),
		htmlx.Text(b.title("index")+" ("), htmlx.El("span", htmlx.A("class", "total-count"), htmlx.Text(strconv.Itoa(total))), htmlx.Text(" total)"))
	target := htmlx.El("span", htmlx.A("class", "scroll-to-top-target", "role", "none"))
	return htmlx.Join("\n", heading, target, b.Table(rows, total, path))
}

// Show is app/views/search_call/show.html.erb with _details.
func (b *Builder) Show(r Row) template.HTML {
	heading := htmlx.El("h1", htmlx.A("class", "heading plain"), htmlx.Text(b.title("show")))
	var pairs []template.HTML
	for i, f := range b.Fields {
		cls := htmlx.Classes("field-"+f.Base(), f.TypeClass(), "pos-"+strconv.Itoa(i+1))
		lid := "label-" + f.Base()
		pairs = append(pairs,
			htmlx.El("div", htmlx.A("class", "label "+cls, "data-field", f.Name, "id", lid, "title", f.Tooltip), htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label))),
			htmlx.El("div", htmlx.A("class", "value "+cls, "data-field", f.Name, "id", "value-"+f.Base(), "title", f.Tooltip, "aria-describedby", lid), b.value(r, f)))
	}
	n := strconv.Itoa(len(b.Fields))
	details := htmlx.El("div", htmlx.A("class", "search_call-details columns-"+n+" count-"+n), htmlx.Join("\n", pairs...))
	return htmlx.Join("\n", heading, details)
}

// SearchParameters is SearchCall#as_search_parameters (as intended: the
// stored JSON keys are read as strings).
func SearchParameters(c data.SearchCall) [][2]any {
	cols := map[string]map[string]any{}
	for name, raw := range map[string][]byte{"query": c.Query, "filter": c.Filter, "sort": c.Sort, "page": c.Page} {
		m := map[string]any{}
		if len(raw) > 0 && json.Unmarshal(raw, &m) == nil {
			cols[name] = m
		}
	}
	pairs := []struct{ key, col, field string }{
		{"identifier", "query", "identifier"}, {"title", "query", "title"}, {"creator", "query", "creator"},
		{"publisher", "query", "publisher"}, {"q", "query", "q"}, {"sort", "sort", "order"},
		{"direction", "sort", "direction"}, {"limit", "page", "limit"}, {"start", "page", "start"},
		{"offset", "page", "offset"}, {"accessibilityFeature", "filter", "a11y_feature"},
		{"braille", "filter", "braille"}, {"contentType", "filter", "content_type"},
		{"country", "filter", "country"}, {"fmt", "filter", "format"},
		{"formatFeature", "filter", "format_feature"}, {"language", "filter", "language"},
		{"repository", "filter", "repository"},
	}
	var out [][2]any
	for _, p := range pairs {
		if v, ok := cols[p.col][p.field]; ok && v != nil {
			out = append(out, [2]any{p.key, v})
		}
	}
	return out
}

// Attributes are the search call columns for the JSON/XML list.
func Attributes(c data.SearchCall) [][2]any {
	raw := func(b []byte) any {
		if len(b) == 0 {
			return nil
		}
		return json.RawMessage(b)
	}
	var created any
	if c.CreatedAt != nil {
		created = c.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	var user any
	if c.UserID != nil {
		user = *c.UserID
	}
	return [][2]any{
		{"id", c.ID}, {"query", raw(c.Query)}, {"filter", raw(c.Filter)}, {"sort", raw(c.Sort)},
		{"page", raw(c.Page)}, {"result", raw(c.Result)}, {"user_id", user}, {"created_at", created},
	}
}
