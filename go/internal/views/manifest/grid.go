package manifest

import (
	"encoding/json"
	"html/template"
	"slices"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/paths"
	recmanifest "github.com/idsproject/emma/internal/records/manifest"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/search"
)

// EmptyValue is BaseDecorator::Fields::EMPTY_VALUE.
const EmptyValue = "–"

// detailsFields are ManifestItemDecorator::DETAILS_FIELDS.
var detailsFields = []string{"field_error", "updated_at", "last_saved", "last_submit"}

// skippedFields are ManifestItemDecorator::SKIPPED_FIELDS.
var skippedFields = []string{"file_status", "data_status", "ready_status", "field_error", "updated_at", "last_saved", "last_submit", "dcterms_dateAccepted"}

// undisplayedFields are ManifestItemDecorator::UNDISPLAYED_FIELDS.
var undisplayedFields = []string{"repository"}

// GridColumns are grid_row_columns: the displayed data columns.
func (b *Builder) GridColumns() []string {
	var out []string
	for _, f := range b.ItemCfg.Fields {
		if slices.Contains(data.ItemNoShowCols, f.Name) || slices.Contains(skippedFields, f.Name) {
			continue
		}
		out = append(out, f.Name)
	}
	return out
}

// GridInput is the state of the grid editor (manifest new / edit).
type GridInput struct {
	Action   string // "new" or "edit"
	Manifest *data.Manifest
	// Name is the manifest name (the default name for a new manifest).
	Name  string
	Items []data.ManifestItem
	Pager *search.Paginator
	Total int
	// Page is the page number.
	Page int
	// Redirect is the line editor redirect field; CancelPath the cancel
	// button data-path.
	Redirect, CancelPath string
	Actions              template.HTML
}

func (b *Builder) manifestTerm(path ...string) string {
	return b.term(nil, append([]string{"manifest"}, path...)...)
}

func (b *Builder) formButton(action, key, sub string) string {
	if v := b.page("manifest", nil, "action", action, key, sub); v != "" {
		return v
	}
	return b.page("manifest", nil, "form", key, sub)
}

// headingBar is ManifestDecorator#manifest_page_heading: the name with the
// title line editor.
func (b *Builder) headingBar(in GridInput) template.HTML {
	id := "page-heading-manifest"
	action := paths.CreateManifest()
	var method template.HTML
	if in.Manifest != nil {
		mid := data.ManifestID(in.Manifest)
		id += "-" + mid
		action = paths.UpdateManifest(mid)
		method = htmlx.El("input", htmlx.A("type", "hidden", "name", "_method", "value", "put", "autocomplete", "off"))
	}
	leader := b.manifestTerm("heading", "leader")
	editLabel := b.manifestTerm("heading", "edit_label")
	editTip := b.manifestTerm("heading", "edit_tooltip")
	h1 := htmlx.El("h1", htmlx.A("id", id, "class", "heading plain"),
		htmlx.El("span", htmlx.A("class", "text label"), htmlx.Text(leader)), template.HTML(" "),
		htmlx.El("span", htmlx.A("class", "text name"), htmlx.Text(in.Name)))
	editor := htmlx.El("form", htmlx.A("class", "line-editor", "autocomplete", "off", "enctype", "multipart/form-data", "action", action,
		"accept-charset", "UTF-8", "method", "post"),
		method,
		htmlx.El("input", append(htmlx.A("class", "hidden-field", "id", "redirect", "name", "redirect"), htmlx.Attr{Key: "value", Val: in.Redirect},
			htmlx.Attr{Key: "autocomplete", Val: "off"}, htmlx.Attr{Key: "type", Val: "hidden"})),
		htmlx.El("label", htmlx.A("class", "sr-only", "for", "value-Name"), htmlx.Text(leader)),
		htmlx.El("input", append(htmlx.A("type", "text", "name", "name", "id", "value-Name"), htmlx.Attr{Key: "value", Val: in.Name},
			htmlx.Attr{Key: "class", Val: "input single value row-1 field-Name required valid"}, htmlx.Attr{Key: "data-field", Val: "name"},
			htmlx.Attr{Key: "data-required", Val: "true"}, htmlx.Attr{Key: "aria-required", Val: "true"})),
		htmlx.El("button", htmlx.A("type", "button", "class", "update"), htmlx.Text(b.page("manifest", nil, "action", "edit", "label"))),
		htmlx.El("button", htmlx.A("type", "button", "class", "cancel"), htmlx.Text(b.formButton(in.Action, "cancel", "label"))))
	return htmlx.El("div", htmlx.A("class", "heading-bar"), h1,
		htmlx.El("button", htmlx.A("type", "button", "title", editTip, "class", "title-edit"), htmlx.Text(editLabel)),
		editor, b.Help("manifest", in.Action))
}

// buttonTray is ManifestDecorator#form_buttons.
func (b *Builder) buttonTray(in GridInput, mid string) template.HTML {
	tip := func(key, state string) string {
		if v := b.page("manifest", nil, "action", in.Action, key, state, "tooltip"); v != "" {
			return v
		}
		return b.page("manifest", nil, "form", key, state, "tooltip")
	}
	save := b.formButton(in.Action, "submit", "label")
	submission := paths.RemitSelectManifest()
	if mid != "" {
		submission = paths.RemitManifest(mid)
	}
	fileID := "file-" + hexID()
	parts := []template.HTML{
		htmlx.El("input", htmlx.A("type", "submit", "name", "commit", "value", save, "disabled", "disabled", "data-manifest", mid,
			"title", tip("submit", "if_disabled"), "class", "form-button submit-button disabled", "data-disable-with", save)),
		htmlx.El("button", htmlx.A("type", "button", "data-manifest", mid, "data-path", in.CancelPath, "title", tip("cancel", "if_enabled"),
			"class", "form-button cancel-button"), htmlx.Text(b.formButton(in.Action, "cancel", "label"))),
		htmlx.El("a", htmlx.A("data-manifest", mid, "title", tip("submission", "if_enabled"), "class", "form-button submission-button",
			"href", submission), htmlx.Text(b.formButton(in.Action, "submission", "label"))),
		htmlx.El("button", htmlx.A("type", "button", "aria-hidden", "true", "data-manifest", mid, "class", "form-button export-button hidden",
			"title", tip("export", "if_enabled"), "tabindex", "-1"), htmlx.Text(b.formButton(in.Action, "export", "label"))),
		htmlx.El("div", htmlx.A("data-manifest", mid, "class", "form-button import-button"),
			htmlx.El("input", htmlx.A("type", "file", "name", "file", "id", fileID, "accept", "text/csv,text/comma-separated-values",
				"title", tip("import", "if_enabled"), "class", "file-input")),
			htmlx.El("label", htmlx.A("class", "label", "for", fileID), htmlx.Text(b.formButton(in.Action, "import", "label")))),
		htmlx.El("div", htmlx.A("data-manifest", mid, "role", "status", "aria-live", "polite", "class", "comm-status"),
			htmlx.El("span", htmlx.A("class", "offline"), htmlx.Text(b.term(nil, "status", "offline"))),
			htmlx.El("span", htmlx.A("class", "dynamic"))),
	}
	return htmlx.El("div", htmlx.A("class", "button-tray"), htmlx.Join("\n", parts...))
}

// Grid is app/views/manifest/edit.html.erb (and new.html.erb): the
// heading bar and manifest/_grid.
func (b *Builder) Grid(in GridInput) template.HTML {
	mid := ""
	if in.Manifest != nil {
		mid = data.ManifestID(in.Manifest)
	}
	unit := b.page("manifest_item", nil, "unit", "brief")
	if unit == "" {
		unit = "item"
	}
	controls, counts := search.PaginationParts(b.Store, "manifest_item", in.Pager, len(in.Items), unit+"s", b.Test)
	page := in.Page
	if page < 1 {
		page = 1
	}
	top := htmlx.El("div", htmlx.A("class", "pagination-top row-1"),
		b.buttonTray(in, mid),
		htmlx.El("div", htmlx.A("class", "counts"), htmlx.El("div", htmlx.A("class", "page-count"), htmlx.Text("Page "+itoa(page))), stripCounts(counts)),
		controls)
	offset := 0
	if in.Pager != nil {
		offset = in.Pager.PageOffset
	}
	grid := b.renderGrid(mid, in.Items, offset)
	bottom := htmlx.El("div", htmlx.A("class", "pagination-bottom"), controls)
	return htmlx.Join("\n",
		b.headingBar(in),
		htmlx.El("div", htmlx.A("class", "manifest-grid-container"), top, grid, bottom),
		in.Actions)
}

// stripCounts unwraps the counts element produced for list pages.
func stripCounts(c template.HTML) template.HTML {
	s := string(c)
	if strings.HasPrefix(s, `<div class="counts">`) && strings.HasSuffix(s, "</div>") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, `<div class="counts">`), "</div>")
	}
	return template.HTML(s) //nolint:gosec // rendered HTML
}

// renderGrid is BaseDecorator::Grid#render_grid for the manifest items.
func (b *Builder) renderGrid(mid string, items []data.ManifestItem, offset int) template.HTML {
	cols := b.GridColumns()
	visible := len(cols) + 1
	head := b.gridHeadRow(cols)
	var rows []template.HTML
	for i := range items {
		var extra []string
		if i == 0 {
			extra = append(extra, "row-first")
		}
		if i == len(items)-1 {
			extra = append(extra, "row-last")
		}
		rows = append(rows, b.gridRow(&items[i], cols, offset+i+1, visible-1, extra, false))
	}
	tmpl := data.ManifestItem{}
	rows = append(rows, b.gridRow(&tmpl, cols, 0, visible-1, []string{"hidden"}, true))
	ta := htmlx.Attrs{{Key: "role", Val: "grid"}}
	if mid != "" {
		ta = ta.Set("data-manifest", mid)
	}
	return htmlx.El("table", append(ta, htmlx.A("aria-labelledby", "page-heading-manifest"+suffix(mid),
		"aria-rowcount", itoa(len(items)+1), "aria-colcount", itoa(len(cols)+1), "class", "manifest_item-grid columns-"+itoa(visible-1))...),
		htmlx.El("thead", htmlx.A("role", "rowgroup"), head),
		htmlx.El("tbody", htmlx.A("role", "rowgroup"), htmlx.Join("\n", rows...)))
}

func suffix(mid string) string {
	if mid == "" {
		return ""
	}
	return "-" + mid
}

// fieldProps are the data-* properties of a header cell
// (FIELD_PROPERTIES and :pairs).
func (b *Builder) fieldProps(f *recmanifest.Field, a htmlx.Attrs) htmlx.Attrs {
	if pairs := b.enumPairs(f.Type); pairs != nil {
		m := newOrdered()
		for _, p := range pairs {
			m.set(p[0], p[1])
		}
		a = a.Set("data-pairs", m.json())
	}
	if f.Max != nil {
		a = a.Set("data-max", itoa(*f.Max))
	}
	a = append(a, htmlx.Attr{Key: "data-min", Val: itoa(f.Min)})
	a = a.Set("data-type", f.Type)
	if f.Array {
		a = a.Set("data-array", "true")
	}
	a = a.Set("data-field", f.Name)
	if f.ReadOnly {
		a = a.Set("data-readonly", "true")
	}
	if f.Required {
		a = a.Set("data-required", "true")
	}
	return a
}

func (b *Builder) enumPairs(typ string) [][2]string {
	if !recmanifest.IsEnumType(typ) || b.Search == nil || b.Search.Enums == nil {
		return nil
	}
	return b.Search.Enums.Pairs(typ)
}

func (b *Builder) itemTerm(path ...string) string {
	return b.term(nil, append([]string{"manifest_item"}, path...)...)
}

func (b *Builder) gridControl(kind, css string) template.HTML {
	tip := b.Store.ConfigItem(nil, "bulk", "grid", "headers", kind, "opener", "tooltip")
	label := b.Store.ConfigItem(nil, "bulk", "grid", "headers", kind, "label")
	t, _ := tip.(string)
	l, _ := label.(string)
	return htmlx.El("button", htmlx.A("type", "button", "title", t, "aria-label", t, "aria-expanded", "false", "class", css),
		htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text(l)))
}

// gridHeadRow is render_grid_head_row with the ManifestItemDecorator
// header cells.
func (b *Builder) gridHeadRow(cols []string) template.HTML {
	lid := "controls-cell-" + hexID() + "-1"
	ctlGroup := "controls-group-" + hexID()
	controls := htmlx.El("th", htmlx.A("role", "columnheader", "aria-colindex", "1", "aria-labelledby", lid, "class", "controls-cell row-2"),
		htmlx.El("span", htmlx.A("id", lid, "class", "label text sr-only"), htmlx.Text(b.term(nil, "grid", "controls_lbl"))),
		htmlx.El("div", htmlx.A("aria-labelledby", lid, "role", "group", "id", ctlGroup, "class", "control-group"),
			b.gridControl("column", "column-expander"), b.gridControl("row", "row-expander")))
	parts := []template.HTML{controls}
	// The skipped fields' header cells (siblings of the controls cell, as
	// the browser parses the Rails markup).
	for _, name := range skippedFields {
		f := b.ItemCfg.Field(name)
		if f == nil {
			continue
		}
		id := "cell-" + hexID()
		ro := *f
		ro.ReadOnly = true // grid_head_control_headers: never edited
		parts = append(parts, htmlx.El("th", b.fieldProps(&ro, htmlx.A("role", "columnheader", "aria-hidden", "true", "class", "cell row-2 hidden", "aria-labelledby", id)),
			htmlx.El("span", htmlx.A("id", id, "class", "label text"), htmlx.Text(f.Label))))
	}
	for i, name := range cols {
		f := b.ItemCfg.Field(name)
		col := i + 2
		lid := "cell-" + hexID() + "-" + itoa(col)
		hidden := slices.Contains(undisplayedFields, name)
		a := htmlx.A("role", "columnheader", "aria-colindex", itoa(col), "aria-labelledby", lid)
		a = b.fieldProps(f, a)
		cls := "cell row-2"
		if hidden {
			a = a.Set("aria-hidden", "true")
			cls += " undisplayed"
		}
		a = a.Set("class", cls)
		var label template.HTML
		if f.Required {
			req := b.itemTerm("required")
			if req == "" {
				req = "required"
			}
			label = htmlx.El("span", htmlx.A("id", lid, "class", "label"),
				htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label)),
				htmlx.El("span", htmlx.A("class", "required", "title", "("+req+")"), htmlx.Text("*")),
				htmlx.El("span", htmlx.A("class", "sr-only"), htmlx.Text(" ("+req+")")))
		} else {
			label = htmlx.El("span", htmlx.A("id", lid, "class", "label text"), htmlx.Text(f.Label))
		}
		group := htmlx.El("div", htmlx.A("aria-labelledby", lid, "role", "group", "class", "control-group"),
			b.fieldDetails(f), b.typeDetails(f))
		parts = append(parts, htmlx.El("th", a, label, group))
	}
	return htmlx.El("tr", htmlx.A("role", "row", "aria-rowindex", "1", "class", "manifest_item-grid-item head row-2"), htmlx.Join("\n", parts...))
}

func details(summary template.HTML, lines ...template.HTML) template.HTML {
	return htmlx.El("details", nil,
		htmlx.El("summary", htmlx.A("title", "Click to show details"), summary),
		htmlx.El("div", htmlx.A("class", "content"), htmlx.Join("\n", lines...)))
}

// fieldDetails is ManifestItemDecorator#field_details.
func (b *Builder) fieldDetails(f *recmanifest.Field) template.HTML {
	tag := b.itemTerm("field")
	if tag == "" {
		tag = "field"
	}
	first := htmlx.Cat(htmlx.El("span", htmlx.A("class", "tag"), htmlx.Text(tag+": ")), htmlx.El("span", htmlx.A("class", "field-name"), htmlx.Text(f.Name)))
	if f.Required {
		first = htmlx.Cat(first, htmlx.El("em", nil, htmlx.Text(" ("+b.itemTerm("required")+")")))
	}
	var lines []template.HTML
	switch {
	case f.NotesHTML != "":
		lines = append(lines, template.HTML(f.NotesHTML)) //nolint:gosec // configured HTML
	case f.Notes != "":
		lines = append(lines, htmlx.El("p", nil, htmlx.Text(f.Notes)))
	}
	return details(first, lines...)
}

// typeDetails is ManifestItemDecorator#type_details.
func (b *Builder) typeDetails(f *recmanifest.Field) template.HTML {
	typ := f.Type
	if typ == "" {
		typ = "text"
	}
	var name string
	switch {
	case typ == "date":
		name = "date"
	case typ == "TrueFalse":
		name = "boolean"
	case recmanifest.IsEnumType(typ):
		name = "enum"
	case strings.HasPrefix(typ, "text"):
		if f.Array {
			name = "text"
		} else {
			name = "string"
		}
	}
	cfg := b.Store.ConfigTermSection("manifest_item", "details")
	fieldCfg, _ := cfg[name].(map[string]any)
	tn, _ := fieldCfg["name"].(string)
	if tn == "" {
		tn = typ
	}
	tn = i18n.Interpolate(tn, map[string]any{"type": typ})
	if f.Array {
		tn += "s"
	}
	tagText, _ := cfg["type"].(string)
	first := htmlx.El("span", htmlx.A("class", "tag"), htmlx.Text(tagText+":"))
	if f.Array {
		one, _ := cfg["one_or_more"].(string)
		first = htmlx.Cat(first, template.HTML(" "), htmlx.El("span", htmlx.A("class", "type-count"), htmlx.Text(one)))
	}
	first = htmlx.Cat(first, template.HTML(" "), htmlx.El("span", htmlx.A("class", "type-name"), htmlx.Text(tn)))
	var desc template.HTML
	if v, _ := fieldCfg["desc_html"].(string); v != "" {
		desc = template.HTML(v) //nolint:gosec // configured HTML
	} else if v, _ := fieldCfg["desc"].(string); v != "" {
		desc = htmlx.El("div", nil, htmlx.Text(v))
	} else if pairs := b.enumPairs(typ); pairs != nil {
		dt, _ := cfg["dt"].(string)
		dd, _ := cfg["dd"].(string)
		items := []template.HTML{htmlx.El("dt", htmlx.A("class", "label"), htmlx.Text(dt)), htmlx.El("dd", htmlx.A("class", "label"), htmlx.Text(dd))}
		for _, p := range pairs {
			items = append(items, htmlx.El("dt", nil, htmlx.Text(p[0])), htmlx.El("dd", nil, htmlx.Text(p[1])))
		}
		desc = htmlx.El("dl", nil, htmlx.Join("\n", items...))
	} else {
		t, _ := cfg["type_desc"].(string)
		desc = htmlx.El("div", nil, htmlx.Text(i18n.Interpolate(t, map[string]any{"type": `"` + typ + `"`})))
	}
	return details(first, desc)
}

// statusLabel is the description of a status value (the type label with a
// period).
func (b *Builder) statusLabel(field, value string) string {
	typ := map[string]string{"file_status": "FileStatus", "data_status": "DataStatus", "ready_status": "ReadyStatus"}[field]
	label := value
	if b.Search != nil && b.Search.Enums != nil {
		label, _ = b.Search.Enums.Label(typ, value)
	}
	if label != "" && !strings.HasSuffix(label, ".") && !strings.HasSuffix(label, "?") {
		label += "."
	}
	return label
}

func (b *Builder) iconButton(action string, idx int, template_ bool) template.HTML {
	cfg := b.Store.ConfigSection("bulk", "grid", "icons", action)
	sym, _ := cfg["icon"].(string)
	tip := ""
	if e, ok := cfg["if_enabled"].(map[string]any); ok {
		tip, _ = e["tooltip"].(string)
	}
	id := "control-" + action + "-" + itoa(idx)
	label := strings.ToUpper(action[:1]) + action[1:]
	lbl := htmlx.El("span", htmlx.A("id", "label-"+id, "class", "label"), htmlx.Text(label))
	symbol := htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text(sym))
	if action == "lookup" {
		return htmlx.Cat(htmlx.El("button", htmlx.A("type", "button", "aria-haspopup", "dialog", "data-original-tabindex", "0",
			"class", "popup-toggle icon lookup-button", "data-action", "lookup", "id", id, "aria-labelledby", "label-"+id, "title", tip,
			"data-modal-class", "LookupModal", "data-modal-selector", ".lookup-popup"), symbol), lbl)
	}
	return htmlx.Cat(htmlx.El("button", htmlx.A("type", "button", "id", id, "aria-labelledby", "label-"+id, "title", tip,
		"data-action", action, "class", "icon "+action), symbol), lbl)
}

func detailValue(it *data.ManifestItem, name string) string {
	v := data.ItemValue(it, name)
	switch x := v.(type) {
	case nil:
		return EmptyValue
	case json.RawMessage:
		s := string(x)
		if s == "{}" {
			return EmptyValue
		}
		return s
	}
	return displayValue(v)
}

func displayValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []string:
		return strings.Join(x, "\n")
	case bool:
		return strconv.FormatBool(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case json.RawMessage:
		return string(x)
	}
	if t, ok := v.(interface{ Format(string) string }); ok {
		return t.Format("2006-01-02 15:04:05 UTC")
	}
	return ""
}

// rowControls is grid_row_controls for an item row.
func (b *Builder) rowControls(it *data.ManifestItem, idx int) template.HTML {
	lid := "controls-cell-" + hexID()
	row := itoa(idx)
	if idx == 0 {
		// The template row is cloned for new rows without renumbering.
		row = "a new row"
	}
	label := strings.ReplaceAll(b.term(nil, "grid", "row_controls"), "%{row}", row)
	label = strings.Replace(label, "row a new row", "a new row", 1)
	var icons []template.HTML
	for _, a := range []string{"lookup", "delete", "insert"} {
		if a == "lookup" && !b.Lookup {
			continue
		}
		icons = append(icons, b.iconButton(a, idx, false))
	}
	var dpairs []template.HTML
	for _, name := range detailsFields {
		id := name + "-detail-" + itoa(idx)
		dpairs = append(dpairs,
			htmlx.El("div", htmlx.A("data-field", name, "id", "label-"+id, "class", "label"), htmlx.Text(name)),
			htmlx.El("div", htmlx.A("data-field", name, "id", id, "aria-describedby", "label-"+id, "class", "value"), htmlx.Text(detailValue(it, name))))
	}
	rowDetails := htmlx.El("details", htmlx.A("class", "details"),
		htmlx.El("summary", htmlx.A("title", "Click to show details"), htmlx.Text(b.itemTerm("row_details", "label"))),
		htmlx.El("div", htmlx.A("class", "content"), htmlx.Join("\n", dpairs...)))
	f := data.Fields(it)
	unsaved := it.ID != 0 && recmanifest.Unsaved(f)
	var ind []template.HTML
	for _, name := range []string{"file_status", "data_status", "ready_status"} {
		v, _ := data.ItemValue(it, name).(string)
		if v == "" {
			v = recmanifest.StatusMissing
		}
		if name == "ready_status" && v == recmanifest.StatusReady && unsaved {
			v = recmanifest.StatusUnsaved
		}
		id := name + "-indicator-" + itoa(idx)
		ind = append(ind,
			htmlx.El("div", htmlx.A("data-field", name, "id", id, "aria-describedby", "label-"+id, "class", name+" indicator value value-"+v)),
			htmlx.El("div", htmlx.A("data-field", name, "id", "label-"+id, "class", "label"), htmlx.Text(b.statusLabel(name, v))))
	}
	return htmlx.El("th", htmlx.A("role", "rowheader", "aria-colindex", "1", "aria-labelledby", lid, "class", "controls-cell"),
		htmlx.El("span", htmlx.A("id", lid, "class", "label text sr-only"), htmlx.Text(label)),
		htmlx.El("div", htmlx.A("aria-labelledby", lid, "role", "group", "class", "control-group"),
			htmlx.El("div", htmlx.A("class", "icon-tray"), htmlx.Join("\n", icons...)), rowDetails,
			htmlx.El("div", htmlx.A("class", "indicators"), htmlx.Join("\n", ind...))))
}

// cellTypeClass is the value-type class of a grid cell.
func cellTypeClass(f *recmanifest.Field, arrayCol bool) string {
	enum := recmanifest.IsEnumType(f.Type)
	switch {
	case f.Type == "json":
		return "hierarchy"
	case enum && (arrayCol || f.Array):
		return "multi array enum"
	case enum:
		return "array enum"
	case f.Array:
		return "multi array"
	case f.Type == "textarea":
		return "textbox"
	case f.Type == "date" || f.Type == "datetime":
		return f.Type
	case f.Type == "number":
		return "numeric"
	}
	return "text"
}

// gridRow is ManifestItemDecorator#grid_row.
func (b *Builder) gridRow(it *data.ManifestItem, cols []string, idx, ncols int, extra []string, tmpl bool) template.HTML {
	cells := []template.HTML{b.rowControls(it, idx)}
	for i, name := range cols {
		cells = append(cells, b.gridCell(it, name, idx, i+2, tmpl))
	}
	cls := htmlx.Classes(append(append([]string{"manifest_item-grid-item"}, extra...), "columns-"+itoa(ncols))...)
	a := htmlx.A("role", "row", "class", cls)
	if tmpl {
		a = a.Set("aria-hidden", "true").Set("aria-rowindex", "0")
	} else {
		a = a.Set("class", cls+" row-"+itoa(idx+2)).Set("aria-rowindex", itoa(idx+1))
	}
	a = a.Set("id", "manifest_item-item-"+itoa(idx))
	if it.ID != 0 {
		a = a.Set("data-item-id", strconv.FormatInt(it.ID, 10))
	}
	row, delta := "0", "0"
	if it.Row != nil {
		row = itoa(int(*it.Row))
	}
	if it.Delta != nil {
		delta = itoa(int(*it.Delta))
	}
	a = append(a, htmlx.Attr{Key: "data-item-row", Val: row}, htmlx.Attr{Key: "data-item-delta", Val: delta})
	return htmlx.El("tr", a, htmlx.Join("\n", cells...))
}

// gridCell is grid_data_cell_render_pair: the label, the display value and
// the edit control of one field.
func (b *Builder) gridCell(it *data.ManifestItem, name string, idx, col int, tmpl bool) template.HTML {
	f := b.ItemCfg.Field(name)
	base := search.ModelHTMLID(name)
	_, arrayCol := data.ItemColumnInfo.Column(name)
	tc := cellTypeClass(f, arrayCol)
	hidden := slices.Contains(undisplayedFields, name)
	enum := recmanifest.IsEnumType(f.Type)
	sfx := "-" + itoa(idx)
	v := data.ItemValue(it, name)
	if tmpl {
		v = nil
	}
	text := displayValue(v)
	var raw string
	if enum {
		raw = text
		if l, ok := v.([]string); ok {
			raw = strings.Join(l, "|")
		}
	}
	shown := text
	if strings.TrimSpace(shown) == "" {
		shown = EmptyValue
		raw = EmptyValue
	}
	common := htmlx.Classes("field-"+base, tc)
	if hidden {
		common += " undisplayed"
	}
	ca := htmlx.A("role", "gridcell", "class", "cell "+common, "data-field", name, "id", "cell-"+base+sfx, "title", f.Tooltip,
		"aria-colindex", itoa(col))
	if name == "file_data" {
		dv := text
		if dv == "" {
			dv = "{}"
		}
		ca = ca.Set("class", "file-data-container cell "+common).Set("id", "file-data-container-cell-"+base+sfx)
		ca = append(htmlx.Attrs{{Key: "data-value", Val: dv}}, ca...)
	}
	if hidden {
		ca = ca.Set("aria-hidden", "true")
	}
	label := htmlx.El("div", htmlx.A("class", "label "+common, "data-field", name, "id", "label-"+base+sfx), htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label)))
	va := htmlx.A("class", "value "+common, "data-field", name, "id", "value-"+base+sfx)
	if enum {
		va = va.Set("data-raw-value", raw)
	}
	va = va.Set("aria-describedby", "label-"+base+sfx)
	value := htmlx.El("div", va, htmlx.Text(shown))
	edit := b.cellEdit(f, base, sfx, tc, hidden, v, tmpl)
	return htmlx.El("td", ca, label, value, edit)
}

// statusMarker is BaseDecorator::Form#status_marker.
func (b *Builder) statusMarker(label string, st []string) template.HTML {
	if len(st) == 0 {
		return ""
	}
	cfg := b.Store.ConfigPageSection("_generic", "status_marker", st[0])
	icon, _ := cfg["label"].(string)
	tip, _ := cfg["tooltip"].(string)
	tip = i18n.Interpolate(tip, map[string]any{"This": "'" + label + "'", "this": "'" + label + "'"})
	return htmlx.El("span", htmlx.A("data-title", tip, "title", tip, "data-icon", icon, "class", "status-marker "+strings.Join(st, " ")),
		htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text(icon)))
}

func editLines(v any, array bool) string {
	switch x := v.(type) {
	case []string:
		return strings.Join(x, "\n")
	case string:
		if !array {
			return x
		}
		var out []string
		for _, p := range strings.FieldsFunc(x, func(r rune) bool { return r == ';' || r == '\n' }) {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return strings.Join(out, "\n")
	}
	return displayValue(v)
}

// cellEdit is grid_data_cell_edit: the control group of a cell.
func (b *Builder) cellEdit(f *recmanifest.Field, base, sfx, tc string, hidden bool, v any, tmpl bool) template.HTML {
	id, lid := "edit-"+base+sfx, "edit-label-"+base+sfx
	text := displayValue(v)
	hasValue := strings.TrimSpace(text) != ""
	var st []string
	if !tmpl {
		if f.Required {
			st = append(st, "required")
		}
		switch {
		case hasValue:
			st = append(st, "valid")
		case f.Required:
			st = append(st, "invalid")
		}
	}
	required := f.Required && !tmpl
	cls := func(kind ...string) string {
		parts := append(append([]string{}, kind...), "edit", "field-"+base)
		parts = append(parts, st...)
		parts = append(parts, strings.Fields(strings.ReplaceAll(tc, "multi ", ""))...)
		if hidden {
			parts = append(parts, "undisplayed")
		}
		return htmlx.Classes(parts...)
	}
	labelCls := htmlx.Classes(append(append([]string{"label", "sr-only", "field-" + base}, st...), strings.Fields(tc)...)...)
	labelInner := htmlx.Cat(htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label)), b.statusMarker(f.Label, st))
	common := func(a htmlx.Attrs) htmlx.Attrs {
		a = a.Set("data-field", f.Name).Set("aria-describedby", "label-"+base+sfx)
		if required {
			a = a.Set("data-required", "true").Set("aria-required", "true")
		}
		if hidden {
			a = a.Set("aria-hidden", "true").Set("tabindex", "-1")
		}
		return a.Set("aria-labelledby", lid)
	}
	var control template.HTML
	enum := recmanifest.IsEnumType(f.Type)
	_, arrayCol := data.ItemColumnInfo.Column(f.Name)
	switch {
	case enum && (arrayCol || f.Array):
		var sel []string
		if l, ok := v.([]string); ok {
			sel = l
		}
		var lis []template.HTML
		for _, p := range b.enumPairs(f.Type) {
			cid := p[0] + "-" + f.Name + "-" + id
			ia := htmlx.A("type", "checkbox", "name", f.Name+"[]", "id", cid, "value", p[0])
			if slices.Contains(sel, p[0]) {
				ia = ia.Flag("checked")
			}
			lis = append(lis, htmlx.El("li", htmlx.A("role", "option", "class", "checkbox single"), htmlx.El("input", ia), htmlx.El("label", htmlx.A("for", cid), htmlx.Text(p[1]))))
		}
		lbl := htmlx.El("div", htmlx.A("class", labelCls, "data-field", f.Name, "aria-describedby", "label-"+base+sfx, "id", lid, "title", f.Tooltip), labelInner)
		// CheckboxGroup (shared/nav-group.js) manages this list as a listbox:
		// CB_GROUP 'ul[role="listbox"]', CB_ENTRY 'li[role="option"]'; the
		// checkboxes are taken out of the tab order by the script.
		ua := htmlx.A("class", cls(), "aria-describedby", "label-"+base+sfx, "aria-labelledby", lid, "role", "listbox", "name", f.Name,
			"multiple", "multiple", "aria-multiselectable", "true", "tabindex", "0")
		ul := htmlx.El("ul", ua, htmlx.Join("\n", lis...))
		ga := common(htmlx.A("class", cls("menu", "multi"), "id", id, "name", f.Name))
		return htmlx.El("div", htmlx.A("aria-labelledby", lid, "role", "group", "class", "control-group"), lbl, htmlx.El("div", ga, ul))
	case enum:
		unset := b.term(nil, "_common", "form", "unset")
		if unset == "" {
			unset = "(unset)"
		}
		ua := htmlx.Attrs{}
		if !hasValue {
			ua = ua.Set("selected", "selected")
		}
		opts := []template.HTML{htmlx.El("option", append(ua, htmlx.Attr{Key: "value", Val: ""}), htmlx.Text(unset))}
		for _, p := range b.enumPairs(f.Type) {
			oa := htmlx.Attrs{}
			if p[0] == text {
				oa = oa.Set("selected", "selected")
			}
			opts = append(opts, htmlx.El("option", append(oa, htmlx.Attr{Key: "value", Val: p[0]}), htmlx.Text(p[1])))
		}
		control = htmlx.El("select", common(htmlx.A("name", f.Name, "id", id, "class", cls("menu", "single"))), htmlx.Join("\n", opts...))
	case f.Type == "date":
		a := htmlx.A("type", "date", "name", f.Name, "id", id)
		a = append(a, htmlx.Attr{Key: "value", Val: text})
		control = htmlx.El("input", common(a.Set("class", cls("input", "single"))))
	default:
		single := "single"
		if f.Array {
			single = "multi"
		}
		a := htmlx.A("name", f.Name, "id", id, "class", cls("input", single))
		a = a.Set("placeholder", f.Placeholder)
		control = htmlx.El("textarea", common(a), htmlx.Text("\n"+editLines(v, f.Array)))
	}
	lbl := htmlx.El("label", htmlx.A("class", labelCls, "data-field", f.Name, "aria-describedby", "label-"+base+sfx, "id", lid, "title", f.Tooltip, "for", id), labelInner)
	return htmlx.El("div", htmlx.A("aria-labelledby", lid, "role", "group", "class", "control-group"), lbl, control)
}

// ordered is a small insertion-ordered string map for JSON attributes.
type ordered struct {
	keys []string
	vals map[string]string
}

func newOrdered() *ordered { return &ordered{vals: map[string]string{}} }

func (o *ordered) set(k, v string) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

func (o *ordered) json() string {
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(o.vals[k])
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.String()
}
