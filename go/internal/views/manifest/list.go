package manifest

import (
	"html/template"
	"strconv"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/views/search"
)

func itoa(i int) string { return strconv.Itoa(i) }

// Row is the view data of a manifest.
type Row struct {
	M *data.Manifest
	// Owner is the owner's email.
	Owner  string
	Counts data.ManifestCounts
	// CanEdit / CanDelete control the list icons.
	CanEdit, CanDelete bool
}

// ID is the manifest id.
func (r *Row) ID() string { return data.ManifestID(r.M) }

// value is the display text and raw value of a manifest field.
func (r *Row) value(f model.Field) (string, string, bool) {
	switch f.Name {
	case "id":
		return r.ID(), "", false
	case "name":
		return data.ManifestLabel(r.M), "", false
	case "user_id":
		return r.Owner, r.Owner, true
	case "item_count":
		return strconv.FormatInt(r.Counts.Active, 10), "", false
	case "saved_item_count":
		return strconv.FormatInt(r.Counts.Saved, 10), "", false
	case "pending_item_count":
		return strconv.FormatInt(r.Counts.Pending, 10), "", false
	case "completed_item_count":
		return strconv.FormatInt(r.Counts.Completed, 10), "", false
	case "unsaved_item_count":
		return strconv.FormatInt(r.Counts.Unsaved, 10), "", false
	case "never_saved_item_count":
		return strconv.FormatInt(r.Counts.NeverSaved, 10), "", false
	case "incomplete_item_count":
		return strconv.FormatInt(r.Counts.Incomplete, 10), "", false
	case "to_delete_item_count":
		return strconv.FormatInt(r.Counts.ToDelete, 10), "", false
	case "updated_at":
		return FormatTime(r.M.UpdatedAt), "", false
	case "created_at":
		return FormatTime(r.M.CreatedAt), "", false
	}
	return "", "", false
}

func typeClass(f model.Field) string {
	switch f.Type {
	case "", "text":
		return "text"
	case "number":
		return "numeric"
	case "User":
		return "model"
	}
	return f.TypeClass()
}

// pairs is BaseDecorator::List#details for a manifest.
func (b *Builder) pairs(r *Row, fields []model.Field, index string, row int) (template.HTML, int) {
	var parts []template.HTML
	for i, f := range fields {
		base := model.Base(f.Name)
		cls := htmlx.Classes("field-"+base, typeClass(f), "pos-"+itoa(i+1), rowClass(row))
		id := func(kind string) string {
			if index == "" {
				return kind + "-" + base
			}
			return kind + "-" + base + "-" + index
		}
		text, raw, hasRaw := r.value(f)
		la := htmlx.A("class", "label "+cls, "data-field", f.Name, "id", id("label"), "title", f.Tooltip)
		va := htmlx.A("class", "value "+cls, "data-field", f.Name, "id", id("value"), "title", f.Tooltip)
		if hasRaw {
			va = va.Set("data-raw-value", raw)
		}
		va = va.Set("aria-describedby", id("label"))
		parts = append(parts, htmlx.Cat(
			htmlx.El("div", la, htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label))),
			htmlx.El("div", va, htmlx.Text(text))))
	}
	return htmlx.Join("\n", parts...), len(fields)
}

func (b *Builder) iconTray(r *Row, n, idx int) template.HTML {
	var icons []template.HTML
	unit := b.page("manifest", nil, "unit", "brief")
	for _, ic := range []struct {
		action, label string
		ok            bool
	}{{"edit", "Modify", r.CanEdit}, {"delete", "Remove", r.CanDelete}} {
		if !ic.ok {
			continue
		}
		cfg := b.Store.ConfigPageSection("manifest", "control_icons", ic.action)
		sym, _ := cfg["icon"].(string)
		if sym == "" {
			sym = map[string]string{"edit": "🖊", "delete": "✖"}[ic.action]
		}
		tip := ic.label + " " + unit + " " + itoa(n)
		icons = append(icons, htmlx.El("a", htmlx.A("id", ic.action+"-"+r.ID()+"-"+itoa(idx), "title", tip, "aria-label", tip,
			"data-action", ic.action, "class", "icon "+ic.action, "href", "/manifest/"+ic.action+"/"+r.ID()),
			htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text(sym))))
	}
	if len(icons) == 0 {
		return ""
	}
	return htmlx.El("div", htmlx.A("class", "icon-tray"), htmlx.Join("\n", icons...))
}

// ListInput is the state of a list page (list_all, list_org, list_own).
type ListInput struct {
	Action    string
	Rows      []*Row
	Total     int
	Pager     *search.Paginator
	Actions   template.HTML
	TitleArgs map[string]any
}

// List is app/views/manifest/index.html.erb.
func (b *Builder) List(viewer *auth.Identity, in ListInput) template.HTML {
	title := b.Title("manifest", in.Action, in.TitleArgs)
	unit := b.page("manifest", nil, "unit", "brief")
	units := unit + "s"
	controls, counts := search.PaginationParts(b.Store, "manifest", in.Pager, len(in.Rows), units, b.Test)
	list := []template.HTML{htmlx.El("div", htmlx.A("class", "pagination-top row-1"), controls, counts)}
	if len(in.Rows) == 0 {
		list = append(list, htmlx.El("div", htmlx.A("class", "no-records row-2"), htmlx.Text(b.term(nil, "manifest", "no_records"))))
	}
	offset := 0
	if in.Pager != nil {
		offset = in.Pager.PageOffset
	}
	fields := b.Manifest.ShowFields(viewer, "index")
	for i, r := range in.Rows {
		n, row := offset+i+1, i+2
		number := htmlx.El("div", htmlx.A("id", "manifest-"+r.ID()+"-number", "class", "number "+rowClass(row)),
			htmlx.El("h2", htmlx.A("id", "manifest-"+r.ID()+"-container", "class", "container"),
				htmlx.El("span", htmlx.A("class", "sr-only"), htmlx.Text(unit+" ")),
				htmlx.El("span", htmlx.A("class", "value"), htmlx.Text(itoa(n))),
				b.iconTray(r, n, i)))
		pairs, cols := b.pairs(r, fields, itoa(i), row)
		item := htmlx.El("div", htmlx.A("class", "manifest-list-item columns-"+itoa(cols)+" "+rowClass(row), "id", "manifest-"+r.ID()), pairs)
		list = append(list, number, item)
	}
	list = append(list, htmlx.El("div", htmlx.A("class", "pagination-bottom"), controls))
	return htmlx.Join("\n",
		b.Heading("manifest", title, in.Action),
		b.Texts("manifest", in.Action, nil, "description"),
		htmlx.El("div", htmlx.A("class", "manifest-list"), htmlx.Join("\n", list...)),
		b.Texts("manifest", in.Action, nil, "notes"),
		in.Actions)
}

// Show is app/views/manifest/show.html.erb.
func (b *Builder) Show(viewer *auth.Identity, r *Row, actions template.HTML) template.HTML {
	title := b.Title("manifest", "show", map[string]any{"name": data.ManifestLabel(r.M)})
	fields := b.Manifest.ShowFields(viewer, "show")
	pairs, cols := b.pairs(r, fields, "", 0)
	c := itoa(cols)
	return htmlx.Join("\n", PlainHeading(title),
		htmlx.El("div", htmlx.A("role", "article", "class", "manifest-container"),
			htmlx.El("div", htmlx.A("class", "manifest-details columns-"+c+" count-"+c), pairs)),
		actions)
}

// MenuInput is the state of a select page.
type MenuInput struct {
	Action            string
	Own, All          [][2]string
	MyTitle, AllTitle string
	Actions           template.HTML
}

func (b *Builder) menu(action string, items [][2]string, secondary bool) template.HTML {
	id := "id-" + hexID()
	prompt := b.term(nil, "manifest", "select_any")
	if prompt == "" {
		prompt = "Select an existing manifest"
	}
	opts := []template.HTML{htmlx.El("option", htmlx.Attrs{{Key: "value", Val: ""}}, htmlx.Text(prompt))}
	for _, it := range items {
		opts = append(opts, htmlx.El("option", htmlx.Attrs{{Key: "value", Val: it[0]}}, htmlx.Text(it[1])))
	}
	sa := htmlx.A("name", "id", "id", id, "onchange", "this.form.submit();", "class", "advanced single")
	if secondary {
		sa = sa.Set("data-secondary", "true")
	}
	return htmlx.El("form", htmlx.A("class", "select-entry menu-control", "action", "/manifest/"+action, "accept-charset", "UTF-8", "method", "get"),
		htmlx.El("label", htmlx.A("for", id, "class", "sr-only"), htmlx.Text("Id")),
		htmlx.El("select", sa, htmlx.Join("\n", opts...)),
		htmlx.El("noscript", nil, htmlx.El("button", htmlx.A("type", "submit"), htmlx.Text(prompt))))
}

// Menu is layouts/_menu_page for manifests.
func (b *Builder) Menu(in MenuInput) template.HTML {
	base := in.Action[:len(in.Action)-len("_select")]
	own := htmlx.El("div", htmlx.A("class", "select-menu own-items"),
		htmlx.El("h2", htmlx.A("class", "select-title"), htmlx.Text(in.MyTitle)), b.menu(base, in.Own, true))
	all := htmlx.El("div", htmlx.A("class", "select-menu all-items"),
		htmlx.El("h2", htmlx.A("class", "select-title"), htmlx.Text(in.AllTitle)), b.menu(base, in.All, false))
	return htmlx.Join("\n",
		b.Heading("manifest", b.Title("manifest", in.Action, nil), in.Action),
		b.Texts("manifest", in.Action, nil, "description", "directions"),
		htmlx.El("div", htmlx.A("class", "select-menus"), own, all),
		in.Actions)
}

// DeleteInput is the state of the removal page.
type DeleteInput struct {
	Rows   []*Row
	Action string
	CSRF   string
}

// Delete is app/views/manifest/delete.html.erb.
func (b *Builder) Delete(viewer *auth.Identity, in DeleteInput) template.HTML {
	name := ""
	if len(in.Rows) == 1 {
		name = `"` + data.ManifestLabel(in.Rows[0].M) + `"`
	}
	title := b.Title("manifest", "delete", map[string]any{"name": name})
	fields := b.Manifest.ShowFields(viewer, "delete")
	var items []template.HTML
	for i, r := range in.Rows {
		panel := "selected-details-" + hexID()
		header := b.term(nil, "manifest", "selected")
		if header == "" {
			header = "Selected manifest details:"
		}
		pairs, cols := b.pairs(r, fields, "", i+1)
		details := htmlx.El("div", htmlx.A("class", "manifest-list-item columns-"+itoa(cols)+" row-"+itoa(i+1), "id", "manifest-"+r.ID()), pairs)
		items = append(items, htmlx.El("div", htmlx.A("class", "selected-item"),
			htmlx.El("div", htmlx.A("class", "toggle-panel-title"),
				htmlx.El("h2", htmlx.A("class", "selected-header"), htmlx.Text(header)),
				htmlx.El("button", htmlx.A("type", "button", "aria-controls", panel, "aria-expanded", "false", "title", "See more", "class", "toggle for-panel"),
					template.HTML("More&nbsp;"), htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text("▼")))),
			htmlx.El("div", htmlx.A("id", panel, "class", "selected-details row-"+itoa(i)), details)))
	}
	submit := b.page("manifest", nil, "action", "delete", "submit", "label")
	submitTip := b.page("manifest", nil, "action", "delete", "submit", "if_enabled", "tooltip")
	cancel := b.page("manifest", nil, "action", "delete", "cancel", "label")
	cancelTip := b.page("manifest", nil, "action", "delete", "cancel", "if_enabled", "tooltip")
	form := htmlx.El("div", htmlx.A("class", "form-container delete manifest"),
		htmlx.El("div", htmlx.A("class", "model-form delete manifest"),
			htmlx.El("form", htmlx.A("class", "button_to", "method", "post", "action", in.Action),
				htmlx.El("input", htmlx.A("type", "hidden", "name", "_method", "value", "delete", "autocomplete", "off")),
				htmlx.El("button", htmlx.A("title", submitTip, "class", "submit-button best-choice", "type", "submit"), htmlx.Text(submit)),
				htmlx.El("input", htmlx.A("type", "hidden", "name", "authenticity_token", "value", in.CSRF, "autocomplete", "off"))),
			htmlx.El("a", htmlx.A("title", cancelTip, "class", "form-button cancel-button", "href", "javascript:history.back();"), htmlx.Text(cancel))))
	return htmlx.Join("\n",
		b.Heading("manifest", title, "delete"),
		b.Texts("manifest", "delete", nil, "description"),
		htmlx.Join("\n", items...),
		form)
}

// tableFields are the columns of the manifests table (manifest/_table).
var tableFields = []string{"name", "user_id", "item_count", "saved_item_count", "pending_item_count", "updated_at", "created_at"}

// TableInput is the manifests table of an account or organization page.
type TableInput struct {
	Rows    []*Row
	Total   int
	Path    string
	Heading string
}

// Table is manifest/_table: a toggle panel holding the manifests table.
func (b *Builder) Table(in TableInput) template.HTML {
	id := "manifest-table-" + hexID()
	cols := []template.HTML{htmlx.El("th", htmlx.A("role", "columnheader", "scope", "col", "aria-colindex", "1", "class", "actions", "data-field", "actions"), htmlx.Text("Actions"))}
	for i, name := range tableFields {
		f, _ := b.Manifest.Field(name)
		label := f.Label
		if label == "" {
			label = model.Titleize(name)
		}
		cols = append(cols, htmlx.El("th", htmlx.A("role", "columnheader", "scope", "col", "aria-colindex", itoa(i+2), "class", name, "data-field", name), htmlx.Text(label)))
	}
	unit := b.page("manifest", nil, "unit", "brief")
	var rows []template.HTML
	for r, row := range in.Rows {
		show := htmlx.El("a", htmlx.A("class", "icon show", "data-action", "show", "href", paths.ShowManifest(row.ID()),
			"title", "View this "+unit, "aria-label", "View this "+unit),
			htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text("🔍")))
		cells := []template.HTML{htmlx.El("td", htmlx.A("role", "cell", "aria-colindex", "1", "class", "actions"), htmlx.El("div", htmlx.A("class", "icon-tray"), show))}
		for i, name := range tableFields {
			f, _ := b.Manifest.Field(name)
			f.Name = name
			text, _, _ := row.value(f)
			cells = append(cells, htmlx.El("td", htmlx.A("role", "cell", "aria-colindex", itoa(i+2), "class", name, "data-field", name), htmlx.Text(text)))
		}
		rows = append(rows, htmlx.El("tr", htmlx.A("role", "row", "aria-rowindex", itoa(r+2)), htmlx.Join("", cells...)))
	}
	n := len(tableFields) + 1
	cls := "manifest-table model-table manifest columns-" + itoa(n)
	if in.Total > len(in.Rows) {
		cls += " partial"
	} else {
		cls += " complete"
	}
	table := htmlx.El("table", htmlx.A("role", "table", "class", cls, "aria-rowcount", itoa(len(in.Rows)+1), "aria-colcount", itoa(n),
		"data-record-total", itoa(in.Total), "data-path", in.Path),
		htmlx.El("caption", htmlx.A("class", "sr-only"), htmlx.Text(in.Heading)),
		htmlx.El("thead", htmlx.A("role", "rowgroup"), htmlx.El("tr", htmlx.A("role", "row", "aria-rowindex", "1"), htmlx.Join("", cols...))),
		htmlx.El("tbody", htmlx.A("role", "rowgroup"), htmlx.Join("\n", rows...)))
	var link template.HTML
	if in.Total > len(in.Rows) && in.Path != "" {
		link = htmlx.El("div", htmlx.A("class", "full-table-link"), htmlx.El("a", htmlx.A("href", in.Path), htmlx.Text("See all "+itoa(in.Total))))
	}
	title := htmlx.El("div", htmlx.A("class", "toggle-panel-title"),
		htmlx.El("h2", htmlx.A("class", "list-heading"), htmlx.Text(in.Heading+" ("), htmlx.El("span", htmlx.A("class", "total-count"), htmlx.Text(itoa(in.Total))), htmlx.Text(")")),
		htmlx.El("button", htmlx.A("type", "button", "aria-controls", id, "aria-expanded", "false", "title", "See more", "class", "toggle for-panel"),
			template.HTML("More&nbsp;"), htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text("▼"))))
	return htmlx.Cat(title, htmlx.El("div", htmlx.A("id", id, "class", "toggle-panel manifest-table"), table, link))
}
