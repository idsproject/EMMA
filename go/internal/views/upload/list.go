package upload

import (
	"html/template"
	"strconv"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/search"
	"github.com/idsproject/emma/internal/web"
)

// ListInput is the state of a list page (list_all, list_org, list_own).
type ListInput struct {
	Action string
	Rows   []*Row
	// Total is the number of matching records; Counts are the state group
	// counts (with "all").
	Total  int
	Counts map[string]int
	// Group is the selected state group ("" for all).
	Group string
	// Path and Params are the request path and parameters (group links).
	Path   string
	Params *web.Params
	Pager  *search.Paginator
	Test   bool
	// Actions are the page action links.
	Actions template.HTML
	// TitleArgs interpolate the page title (list_org: the org name).
	TitleArgs map[string]any
}

// GroupPanel is UploadsDecorator#state_group_select: a link per enabled
// state group that has records (and "all"), with its count.
func (b *Builder) GroupPanel(in ListInput) template.HTML {
	var links []template.HTML
	current := in.Group
	if current == "" {
		current = "all"
	}
	for _, sg := range b.Groups.StateGroups {
		if !sg.Enabled {
			continue
		}
		n, ok := in.Counts[sg.Name]
		if !ok || (n == 0 && sg.Name != "all") {
			continue
		}
		prm := in.Params.Clone().Delete("group", "page", "offset", "start")
		if sg.Name != "all" {
			prm.Set("group", sg.Name)
		}
		href := web.MakePath(in.Path, prm) + "#main"
		cls := htmlx.Classes("control-button", "control", map[bool]string{true: "current"}[sg.Name == current])
		links = append(links, htmlx.El("a", htmlx.A("class", cls, "data-label", sg.Tooltip, "data-group", sg.Name, "href", href),
			htmlx.El("span", htmlx.A("class", "label"), htmlx.Text(sg.Label)),
			htmlx.El("span", htmlx.A("class", "count"), htmlx.Text("("+strconv.Itoa(n)+")"))))
	}
	label := b.term(nil, "upload", "state_group", "label")
	if label == "" {
		label = "Select records based on their submission state:"
	}
	return htmlx.El("div", htmlx.A("class", "select-group-panel"),
		htmlx.El("div", htmlx.A("id", "label-select-group", "class", "sr-only"), htmlx.Text(label)),
		htmlx.El("div", htmlx.A("class", "select-group", "role", "navigation", "aria-labelledby", "label-select-group"), htmlx.Join("\n", links...)),
		htmlx.El("div", htmlx.A("class", "note-tray", "aria-hidden", "true"), htmlx.El("div", htmlx.A("class", "note", "aria-hidden", "true"), template.HTML("&nbsp;"))))
}

// iconTray is the edit/delete icons of a list entry
// (UploadDecorator#list_item_number with the control icons).
func (b *Builder) iconTray(r *Row, n, idx int) template.HTML {
	var icons []template.HTML
	for _, ic := range []struct {
		action, label, href string
		ok                  bool
	}{
		{"edit", "Modify", "/upload/edit/" + strconv.FormatInt(r.U.ID, 10), r.CanEdit},
		{"delete", "Remove", "/upload/delete/" + strconv.FormatInt(r.U.ID, 10), r.CanDelete},
	} {
		if !ic.ok {
			continue
		}
		cfg := b.Store.ConfigPageSection("upload", "control_icons", ic.action)
		sym, _ := cfg["icon"].(string)
		tip := ic.label + " " + b.page(nil, "unit", "brief") + " " + strconv.Itoa(n)
		icons = append(icons, htmlx.El("a", htmlx.A("id", ic.action+"-"+strconv.FormatInt(r.U.ID, 10)+"-"+strconv.Itoa(idx), "title", tip,
			"aria-label", tip, "data-action", ic.action, "class", "icon "+ic.action, "href", ic.href),
			htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text(sym))))
	}
	if len(icons) == 0 {
		return ""
	}
	return htmlx.El("div", htmlx.A("class", "icon-tray"), htmlx.Join("\n", icons...))
}

// ListItem is BaseDecorator::List#list_row for one upload: the numbered
// heading and the upload-list-item details.
func (b *Builder) ListItem(viewer *auth.Identity, r *Row, action string, n, idx, row int) template.HTML {
	itemID := "upload-" + str(r.U.SubmissionID)
	if str(r.U.SubmissionID) == "" {
		itemID = "upload-" + strconv.FormatInt(r.U.ID, 10)
	}
	number := htmlx.El("div", htmlx.A("id", itemID+"-number", "class", "number "+rowClass(row), "data-group", r.Group),
		htmlx.El("h2", htmlx.A("id", itemID+"-container", "class", "container"),
			htmlx.El("span", htmlx.A("class", "sr-only"), htmlx.Text("Entry ")),
			htmlx.El("span", htmlx.A("class", "value"), htmlx.Text(strconv.Itoa(n))),
			b.iconTray(r, n, idx)))
	// The list pages render app/views/upload/index (the :index fields).
	fields := b.DetailFields(viewer, "index")
	pairs, cols := b.pairs(r, fields, pairOpt{index: r.Group + "-" + strconv.Itoa(idx), row: row, emmaIndex: strconv.Itoa(idx)})
	item := htmlx.El("div", htmlx.A("class", "upload-list-item columns-"+strconv.Itoa(cols)+" "+rowClass(row), "id", itemID, "data-group", r.Group), pairs)
	return htmlx.Cat(number, item)
}

// List is app/views/upload/index.html.erb (with upload/_list).
func (b *Builder) List(viewer *auth.Identity, in ListInput) template.HTML {
	title := b.Title(in.Action, in.TitleArgs)
	var parts []template.HTML
	parts = append(parts, b.Heading(title, in.Action, false))
	parts = append(parts, b.Texts(in.Action, nil, "description"))
	parts = append(parts, b.GroupPanel(in))
	unit := b.page(nil, "unit", "brief")
	controls, counts := search.PaginationParts(b.Store, "upload", in.Pager, len(in.Rows), unit, in.Test)
	var list []template.HTML
	list = append(list, htmlx.El("div", htmlx.A("class", "pagination-top row-1"), controls, counts))
	if len(in.Rows) == 0 {
		list = append(list, htmlx.El("div", htmlx.A("class", "no-records row-2"), htmlx.Text(b.term(nil, "upload", "no_records"))))
	}
	offset := 0
	if in.Pager != nil {
		offset = in.Pager.PageOffset
	}
	for i, r := range in.Rows {
		list = append(list, b.ListItem(viewer, r, in.Action, offset+i+1, i, i+2))
	}
	list = append(list, htmlx.El("div", htmlx.A("class", "pagination-bottom row-"+strconv.Itoa(len(in.Rows)+2)), controls))
	parts = append(parts, htmlx.El("div", htmlx.A("class", "upload-list"), htmlx.Join("\n", list...)))
	parts = append(parts, b.Texts(in.Action, nil, "notes"))
	parts = append(parts, in.Actions)
	return htmlx.Join("\n", parts...)
}

// ShowInput is the state of the details page.
type ShowInput struct {
	Row     *Row
	Actions template.HTML
}

// Show is app/views/upload/show.html.erb (with upload/_details).
func (b *Builder) Show(viewer *auth.Identity, in ShowInput) template.HTML {
	name := `"` + Filename(in.Row) + `"`
	title := b.Title("show", map[string]any{"name": name})
	fields := b.DetailFields(viewer, "show")
	pairs, cols := b.pairs(in.Row, fields, pairOpt{})
	c := strconv.Itoa(cols)
	details := htmlx.El("div", htmlx.A("role", "article", "class", "upload-container"),
		htmlx.El("div", htmlx.A("class", "upload-details columns-"+c+" count-"+c), pairs))
	return htmlx.Join("\n", PlainHeading(title), details, in.Actions)
}

// Filename is the record's file name (else its submission id).
func Filename(r *Row) string {
	if f := data.Filename(r.U); f != "" {
		return f
	}
	return str(r.U.SubmissionID)
}
