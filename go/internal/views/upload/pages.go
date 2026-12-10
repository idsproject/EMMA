package upload

import (
	"crypto/rand"
	"encoding/hex"
	"html/template"
	"strconv"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/services/awss3"
	"github.com/idsproject/emma/internal/views/htmlx"
)

func hexID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// MenuInput is the state of a select page (show_select, edit_select,
// delete_select).
type MenuInput struct {
	Action string
	// Own are the viewer's entries; All the organization's (or every)
	// entry. Each is (value, label).
	Own, All [][2]string
	// MyTitle and AllTitle are the menu headings.
	MyTitle, AllTitle string
	Actions           template.HTML
}

// menu is BaseDecorator::Menu#items_menu.
func (b *Builder) menu(action string, items [][2]string, secondary bool) template.HTML {
	id := "id-" + hexID()
	prompt := b.term(nil, "upload", "select_any")
	if prompt == "" {
		prompt = "Select an existing EMMA entry"
	}
	opts := []template.HTML{htmlx.El("option", htmlx.Attrs{{Key: "value", Val: ""}}, htmlx.Text(prompt))}
	for _, it := range items {
		opts = append(opts, htmlx.El("option", htmlx.Attrs{{Key: "value", Val: it[0]}}, htmlx.Text(it[1])))
	}
	sa := htmlx.A("name", "id", "id", id, "onchange", "this.form.submit();", "class", "advanced single")
	if secondary {
		sa = sa.Set("data-secondary", "true")
	}
	return htmlx.El("form", htmlx.A("class", "select-entry menu-control", "action", "/upload/"+action, "accept-charset", "UTF-8", "method", "get"),
		htmlx.El("label", htmlx.A("for", id, "class", "sr-only"), htmlx.Text("Id")),
		htmlx.El("select", sa, htmlx.Join("\n", opts...)),
		htmlx.El("noscript", nil, htmlx.El("button", htmlx.A("type", "submit"), htmlx.Text(prompt))))
}

// Menu is layouts/_menu_page (two menus: own entries and all entries).
func (b *Builder) Menu(in MenuInput) template.HTML {
	base := in.Action[:len(in.Action)-len("_select")]
	own := htmlx.El("div", htmlx.A("class", "select-menu own-items"),
		htmlx.El("h2", htmlx.A("class", "select-title"), htmlx.Text(in.MyTitle)),
		b.menu(base, in.Own, true))
	all := htmlx.El("div", htmlx.A("class", "select-menu all-items"),
		htmlx.El("h2", htmlx.A("class", "select-title"), htmlx.Text(in.AllTitle)),
		b.menu(base, in.All, false))
	return htmlx.Join("\n",
		b.Heading(b.Title(in.Action, nil), in.Action, false),
		b.Texts(in.Action, nil, "description", "directions"),
		htmlx.El("div", htmlx.A("class", "select-menus"), own, all),
		in.Actions)
}

// DeleteInput is the state of the removal page.
type DeleteInput struct {
	Rows      []*Row
	Action    string // form action (/upload/destroy/<ids>)
	CSRF      string
	CancelURL string
	Notes     map[string]any
}

// Delete is app/views/upload/delete.html.erb.
func (b *Builder) Delete(viewer *auth.Identity, in DeleteInput) template.HTML {
	name := ""
	if len(in.Rows) == 1 {
		name = `"` + Filename(in.Rows[0]) + `"`
	}
	title := b.Title("delete", map[string]any{"name": name})
	var items []template.HTML
	for i, r := range in.Rows {
		panel := "selected-details-" + hexID()
		header := b.term(map[string]any{"id": r.U.ID}, "upload", "record", "details")
		if header == "" {
			header = "Record " + strconv.FormatInt(r.U.ID, 10) + " details:"
		}
		fields := b.DetailFields(viewer, "delete")
		pairs, cols := b.pairs(r, fields, pairOpt{index: r.Group, row: i + 1, emmaIndex: strconv.Itoa(i)})
		itemID := "upload-" + str(r.U.SubmissionID)
		details := htmlx.El("div", htmlx.A("class", "upload-list-item columns-"+strconv.Itoa(cols)+" row-"+strconv.Itoa(i+1), "id", itemID, "data-group", r.Group), pairs)
		items = append(items, htmlx.El("div", htmlx.A("class", "selected-item"),
			htmlx.El("div", htmlx.A("class", "toggle-panel-title"),
				htmlx.El("h2", htmlx.A("class", "selected-header"), htmlx.Text(header)),
				htmlx.El("button", htmlx.A("type", "button", "aria-controls", panel, "aria-expanded", "false", "title", "See more", "class", "toggle for-panel"),
					template.HTML("More&nbsp;"), htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text("▼")))),
			htmlx.El("div", htmlx.A("id", panel, "class", "selected-details row-"+strconv.Itoa(i)), details)))
	}
	submit := b.page(nil, "action", "delete", "submit", "label")
	submitTip := b.page(nil, "action", "delete", "submit", "if_enabled", "tooltip")
	cancel := b.page(nil, "action", "delete", "cancel", "label")
	cancelTip := b.page(nil, "action", "delete", "cancel", "if_enabled", "tooltip")
	form := htmlx.El("div", htmlx.A("class", "form-container delete upload"),
		htmlx.El("div", htmlx.A("class", "model-form delete upload"),
			htmlx.El("form", htmlx.A("class", "button_to", "method", "post", "action", in.Action),
				htmlx.El("input", htmlx.A("type", "hidden", "name", "_method", "value", "delete", "autocomplete", "off")),
				htmlx.El("button", htmlx.A("class", "submit-button best-choice", "title", submitTip, "type", "submit"), htmlx.Text(submit)),
				htmlx.El("input", htmlx.A("type", "hidden", "name", "authenticity_token", "value", in.CSRF, "autocomplete", "off"))),
			htmlx.El("a", htmlx.A("class", "form-button cancel-button", "href", in.CancelURL, "title", cancelTip), htmlx.Text(cancel))))
	return htmlx.Join("\n",
		b.Heading(title, "delete", true),
		b.Texts("delete", nil, "description"),
		htmlx.Join("\n", items...),
		b.Texts("delete", in.Notes, "notes"),
		form)
}

// Check is app/views/upload/check.html.erb: the heading and one paragraph
// per status message.
func (b *Builder) Check(messages []string) template.HTML {
	parts := []template.HTML{PlainHeading(b.Title("check", nil))}
	for _, m := range messages {
		parts = append(parts, htmlx.El("p", nil, htmlx.Text(m)))
	}
	return htmlx.Join("\n", parts...)
}

// Admin is app/views/upload/admin.html.erb: the AWS S3 bucket tables
// (AwsHelper#html_s3_bucket_table).
func (b *Builder) Admin(table awss3.Table, note string) template.HTML {
	parts := []template.HTML{PlainHeading(b.Title("admin", nil)),
		htmlx.El("h2", htmlx.A("class", "admin-section"), htmlx.Text("AWS S3 buckets"))}
	if note != "" {
		parts = append(parts, htmlx.El("p", htmlx.A("class", "admin-note"), htmlx.Text(note)))
	}
	for _, bucket := range table.Buckets {
		var rows []template.HTML
		for _, o := range table.Objects[bucket] {
			rows = append(rows, htmlx.El("tr", nil,
				htmlx.El("td", htmlx.A("class", "prefix"), htmlx.Text(o.Prefix)),
				htmlx.El("td", htmlx.A("class", "key"), htmlx.Text(o.Key)),
				htmlx.El("td", htmlx.A("class", "size"), htmlx.Text(strconv.FormatInt(o.Size, 10))),
				htmlx.El("td", htmlx.A("class", "last_modified"), htmlx.Text(FormatTime(o.LastModified)))))
		}
		if len(rows) == 0 {
			rows = append(rows, htmlx.El("tr", nil, htmlx.El("td", htmlx.A("colspan", "4"), htmlx.Text("(empty)"))))
		}
		head := htmlx.El("thead", nil, htmlx.El("tr", nil,
			htmlx.El("th", htmlx.A("scope", "col"), htmlx.Text("Prefix")),
			htmlx.El("th", htmlx.A("scope", "col"), htmlx.Text("Key")),
			htmlx.El("th", htmlx.A("scope", "col"), htmlx.Text("Size")),
			htmlx.El("th", htmlx.A("scope", "col"), htmlx.Text("Last modified"))))
		parts = append(parts, htmlx.El("table", htmlx.A("class", "aws-bucket"),
			htmlx.El("caption", nil, htmlx.Text(bucket)), head, htmlx.El("tbody", nil, htmlx.Join("\n", rows...))))
	}
	return htmlx.Join("\n", parts...)
}

// TableInput is the uploads table of an account or organization page
// (upload/_table).
type TableInput struct {
	Rows []*Row
	// Total is the number of records; when it exceeds the rows shown, a
	// link to the full list (Path) is given.
	Total int
	Path  string
	// Heading is the panel heading ("EMMA Submissions").
	Heading string
}

// tableFields are the columns of the uploads table (UploadsDecorator
// table columns).
var tableFields = []string{"submission_id", "state", "fmt", "ext", "updated_at", "created_at"}

// Table is upload/_table: a toggle panel holding the uploads table.
func (b *Builder) Table(viewer *auth.Identity, in TableInput) template.HTML {
	id := "upload-table-" + hexID()
	var cols []template.HTML
	cols = append(cols, htmlx.El("th", htmlx.A("role", "columnheader", "scope", "col", "aria-colindex", "1", "class", "actions"), htmlx.Text("Actions")))
	for i, name := range tableFields {
		f := b.Cfg.Field(name)
		cols = append(cols, htmlx.El("th", htmlx.A("role", "columnheader", "scope", "col", "aria-colindex", strconv.Itoa(i+2), "class", name, "data-field", name), htmlx.Text(f.Label)))
	}
	var rows []template.HTML
	for r, row := range in.Rows {
		var cells []template.HTML
		show := htmlx.El("a", htmlx.A("class", "icon show", "data-action", "show", "href", "/upload/show/"+strconv.FormatInt(row.U.ID, 10),
			"title", "View this "+b.page(nil, "unit", "brief"), "aria-label", "View this "+b.page(nil, "unit", "brief")),
			htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text("🔍")))
		cells = append(cells, htmlx.El("td", htmlx.A("role", "cell", "aria-colindex", "1", "class", "actions"), htmlx.El("div", htmlx.A("class", "icon-tray"), show)))
		for i, name := range tableFields {
			text, _, _ := b.value(row, b.Cfg.Field(name))
			cells = append(cells, htmlx.El("td", htmlx.A("role", "cell", "aria-colindex", strconv.Itoa(i+2), "class", name, "data-field", name), htmlx.Text(text)))
		}
		rows = append(rows, htmlx.El("tr", htmlx.A("role", "row", "aria-rowindex", strconv.Itoa(r+2)), htmlx.Join("", cells...)))
	}
	n := len(tableFields) + 1
	cls := "upload-table model-table upload columns-" + strconv.Itoa(n)
	if in.Total > len(in.Rows) {
		cls += " partial"
	} else {
		cls += " complete"
	}
	table := htmlx.El("table", htmlx.A("role", "table", "class", cls, "aria-rowcount", strconv.Itoa(len(in.Rows)+1), "aria-colcount", strconv.Itoa(n),
		"data-record-total", strconv.Itoa(in.Total), "data-path", in.Path),
		htmlx.El("caption", htmlx.A("class", "sr-only"), htmlx.Text(in.Heading)),
		htmlx.El("thead", htmlx.A("role", "rowgroup"), htmlx.El("tr", htmlx.A("role", "row", "aria-rowindex", "1"), htmlx.Join("", cols...))),
		htmlx.El("tbody", htmlx.A("role", "rowgroup"), htmlx.Join("\n", rows...)))
	var link template.HTML
	if in.Total > len(in.Rows) && in.Path != "" {
		link = htmlx.El("div", htmlx.A("class", "full-table-link"), htmlx.El("a", htmlx.A("href", in.Path), htmlx.Text("See all "+strconv.Itoa(in.Total))))
	}
	title := htmlx.El("div", htmlx.A("class", "toggle-panel-title"),
		htmlx.El("h2", nil, htmlx.Text(in.Heading+" ("), htmlx.El("span", htmlx.A("class", "total-count"), htmlx.Text(strconv.Itoa(in.Total))), htmlx.Text(" total)")),
		htmlx.El("button", htmlx.A("type", "button", "aria-controls", id, "aria-expanded", "false", "title", "See more", "class", "toggle for-panel"),
			template.HTML("More&nbsp;"), htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text("▼"))))
	return htmlx.Cat(title, htmlx.El("div", htmlx.A("id", id, "class", "toggle-panel upload-table"), table, link))
}
