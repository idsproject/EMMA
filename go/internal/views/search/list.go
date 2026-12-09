package search

import (
	"html/template"
	"strconv"
	"strings"

	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/views/htmlx"
)

// treeButton is TreeHelper#tree_button (PanelHelper#toggle_button).
func (b *Builder) treeButton(context, controls string, open bool, row int) template.HTML {
	label, tip := b.page(nil, "tree", "control", "label"), b.page(nil, "tree", "control", "tooltip")
	if open {
		label, tip = b.page(nil, "tree", "control", "open", "label"), b.page(nil, "tree", "control", "open", "tooltip")
	}
	css := "toggle for-" + context
	a := htmlx.Attrs{{Key: "type", Val: "button"}}
	if row > 0 {
		r := "row-" + strconv.Itoa(row)
		a = a.Set("class", css+" "+r).Set("data-row", "."+r)
	} else {
		a = a.Set("class", htmlx.Classes(css, map[bool]string{true: "open"}[open]))
	}
	a = a.Set("title", tip).Set("aria-controls", controls).Set("aria-expanded", strconv.FormatBool(open))
	return htmlx.El("button", a, htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.NonBreaking(label)))
}

// itemNumber is BaseDecorator::List#list_item_number with the
// SearchDecorator toggle (title results).
func (v *View) itemNumber(index, row int, titleID, controls string, toggle bool, level int) template.HTML {
	inner := []template.HTML{
		htmlx.El("span", htmlx.A("class", "sr-only"), htmlx.Text(v.b.term("list", "one_entry")+" ")),
		htmlx.El("span", htmlx.A("class", "value"), htmlx.Text(strconv.Itoa(index+1))),
	}
	var outer []template.HTML
	if toggle {
		t := v.b.treeButton("item", controls, false, row)
		inner = append(inner, t)
		outer = append(outer, t)
	}
	tag := "h" + strconv.Itoa(level)
	container := htmlx.El(tag, htmlx.A("class", "container"), inner...)
	a := htmlx.A("class", "number row-"+strconv.Itoa(row), "data-title_id", titleID)
	return htmlx.El("div", a, append([]template.HTML{container}, outer...)...)
}

// scopes are the "scope-*" classes of a field (field_scopes).
func (v *View) scopes(field string) []string {
	var out []string
	for _, s := range v.b.Hier.Paths[field] {
		out = append(out, "scope-"+s)
	}
	return out
}

// columns is the item's columns-N (the non-ignored configured fields).
func (b *Builder) columns() int {
	n := 0
	for _, f := range b.Fields.List {
		if !f.Ignored {
			n++
		}
	}
	return n
}

// visible reports whether the viewer may see the field (role check).
func (v *View) visible(f Field) bool {
	if f.Ignored {
		return false
	}
	return f.Role == "" || v.Viewer.HasRole(f.Role)
}

// FileItem is SearchRecordDecorator#list_row: the number and the record
// item (render_field_values).
func (v *View) FileItem(r *rec.Record, index, row int) template.HTML {
	id := itemID(r.RecordID())
	number := v.itemNumber(index, row, r.Str("emma_titleId"), id, false, 2)
	var pairs []template.HTML
	pos := 0
	for _, f := range v.b.Fields.List {
		if !v.visible(f) {
			continue
		}
		pos++
		value := v.fieldDisplay(r, f.Name, r.Get(f.Name), index)
		pairs = append(pairs, v.b.renderPair(pair{
			field: f, value: value, index: strconv.Itoa(index), pos: pos, row: row,
			classes: v.scopes(f.Name), noFmt: isHTML(value), wrap: true,
			helpRepo: r.Str("emma_repository"),
		}))
	}
	body := htmlx.Join("\n", append([]template.HTML{" "}, pairs...)...)
	body = template.HTML(strings.TrimPrefix(string(body), " ")) //nolint:gosec // joined safe fragments
	item := htmlx.El("div", htmlx.A("class", "search-list-item columns-"+strconv.Itoa(v.b.columns())+" row-"+strconv.Itoa(row), "id", id), body)
	return htmlx.Cat(number, item)
}

func isHTML(v any) bool { _, ok := v.(template.HTML); return ok }

// line is one line of a title hierarchy (BaseDecorator::Hierarchy).
type line struct {
	html template.HTML
	// format / file are the data-format / data-file values (count_unique).
	format, file int
}

// TitleItem is SearchTitleDecorator#list_row with render_field_hierarchy.
func (v *View) TitleItem(t *rec.TitleRecord, index, row int) template.HTML {
	ex := t.Exemplar
	id := itemID(ex.RecordID())
	if len(t.Records) > 0 {
		id = itemID(t.Records[0].RecordID())
	}
	number := v.itemNumber(index, row, ex.Str("emma_titleId"), id, true, 2)
	h := t.FieldHierarchy(v.b.Hier)
	rows := 0
	idx := strconv.Itoa(index)
	var lines []template.HTML
	// Title-level fields.
	tnode := v.b.Hier.Node("title")
	for _, sec := range tnode.Keys {
		fields, _ := h.Title.Get(sec)
		m, _ := fields.(*rec.Map)
		for _, name := range m.Keys() {
			rows++
			val, _ := m.Get(name)
			f, _ := v.b.Fields.Get(name)
			lines = append(lines, v.hierPair(ex, f, val, idx, rows, []string{"title", sec}, nil, index))
		}
	}
	// Parts.
	many := len(h.Parts) > 1
	for pNo, part := range h.Parts {
		pIdx := idx + "-" + strconv.Itoa(pNo+1)
		pData := htmlx.A("data-part", strconv.Itoa(pNo+1))
		hRow := rows
		rows++
		var plines []line
		for fNo, f := range part.Formats {
			fIdx := pIdx + "-" + strconv.Itoa(fNo+1)
			fData := append(pData.Clone(), htmlx.Attr{Key: "data-format", Val: strconv.Itoa(fNo + 1)})
			fhRow := rows
			rows++
			var flines []line
			for fileNo, file := range f.Files {
				fiIdx := fIdx + "-" + strconv.Itoa(fileNo+1)
				fiData := append(fData.Clone(), htmlx.Attr{Key: "data-file", Val: strconv.Itoa(fileNo + 1)})
				rows++
				value := ""
				if len(f.Files) > 1 {
					value = strconv.Itoa(fileNo + 1)
				}
				label := capitalize(v.b.term("hierarchy", "file_term")) + " " + strconv.Itoa(fileNo+1)
				flines = append(flines, line{html: v.section("file", htmlx.Text(label), value, "", fiIdx, fiData, rows), format: fNo + 1, file: fileNo + 1})
				fnode := v.b.Hier.Node("parts", "formats", "files")
				for _, sec := range fnode.Keys {
					fields, _ := file.Fields.Get(sec)
					m, _ := fields.(*rec.Map)
					for _, name := range m.Keys() {
						rows++
						val, _ := m.Get(name)
						fc, _ := v.b.Fields.Get(name)
						flines = append(flines, line{html: v.hierPair(file.Record, fc, val, fiIdx, rows, []string{"parts", "formats", "files", sec}, fiData, index), format: fNo + 1, file: fileNo + 1})
					}
				}
			}
			name := htmlx.Text(strconv.Itoa(fNo + 1))
			if f.Format != "" {
				name = htmlx.Text(strings.ToUpper(titleize(f.Format)))
			}
			details := countUnique(flines, false, v.b.term("hierarchy", "file_term"))
			heading := line{html: v.section("format", name, f.Format, details, fIdx, fData, fhRow+1), format: fNo + 1}
			plines = append(plines, heading)
			plines = append(plines, flines...)
		}
		value := part.Position
		var name template.HTML
		switch {
		case many && value == "":
			value = "all"
			name = htmlx.Text(v.b.term("hierarchy", "complete"))
		case value != "":
			name = htmlx.Text("Part " + strconv.Quote(value))
		default:
			name = htmlx.Text("Part " + strconv.Itoa(pNo+1))
		}
		details := countUnique(plines, true, "format")
		lines = append(lines, v.section("part", name, value, details, pIdx, pData, hRow+1))
		for _, l := range plines {
			lines = append(lines, l.html)
		}
	}
	body := template.HTML("\n" + string(htmlx.Join("\n", lines...))) //nolint:gosec // joined safe fragments
	item := htmlx.El("div", htmlx.A("class", "search-list-item columns-"+strconv.Itoa(v.b.columns())+" row-"+strconv.Itoa(row), "id", id), body)
	return htmlx.Cat(number, item)
}

// titleize is String#titleize for a format name ("daisyAudio" →
// "Daisy Audio").
func titleize(s string) string {
	words := strings.Fields(strings.ReplaceAll(underscore(s), "_", " "))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// pluralize covers the hierarchy units ("format", "copy").
func pluralize(word string, n int) string {
	if n == 1 {
		return word
	}
	if strings.HasSuffix(word, "y") {
		return word[:len(word)-1] + "ies"
	}
	return word + "s"
}

// countUnique is BaseDecorator::Hierarchy#count_unique.
func countUnique(lines []line, format bool, term string) string {
	seen := map[int]bool{}
	for _, l := range lines {
		n := l.file
		if format {
			n = l.format
		}
		if n > 0 {
			seen[n] = true
		}
	}
	return "(" + strconv.Itoa(len(seen)) + " " + pluralize(strings.ToLower(term), len(seen)) + ")"
}

// section is BaseDecorator::Hierarchy#new_section.
func (v *View) section(typ string, name template.HTML, dataValue, details, index string, data htmlx.Attrs, row int) template.HTML {
	field := "new_" + typ
	base := ModelHTMLID(field)
	toggle := v.b.treeButton(typ, "pair-"+base+"-"+index, true, 0)
	label := htmlx.Cat(toggle, htmlx.El("span", htmlx.A("class", "text"), name))
	value := template.HTML("&nbsp;")
	if details != "" {
		value = htmlx.Text(details)
	}
	d := htmlx.A("data-value", dataValue)
	d = append(d, data...)
	return v.b.renderPair(pair{
		field: Field{Name: field}, label: label,
		value: htmlx.El("span", htmlx.A("class", "details"), value),
		index: index, row: row, classes: []string{"field-section", "open"},
		data: d, fieldAttr: field, noFmt: true, wrap: true,
	})
}

// hierPair is BaseDecorator::Hierarchy#render_field.
func (v *View) hierPair(r *rec.Record, f Field, val any, index string, row int, scopes []string, data htmlx.Attrs, itemIndex int) template.HTML {
	raw := ""
	switch x := val.(type) {
	case string:
		raw = x
	case []string:
		raw = strings.Join(x, "|")
	case bool:
		raw = strconv.FormatBool(x)
	}
	value := v.fieldDisplay(r, f.Name, val, itemIndex)
	var cs []string
	for _, s := range scopes {
		cs = append(cs, "scope-"+s)
	}
	return v.b.renderPair(pair{
		field: f, value: value, index: index, row: row, classes: cs,
		data: data, rawAll: raw, hasRawAll: true, noFmt: isHTML(value), wrap: true,
		helpRepo: r.Str("emma_repository"),
	})
}
