package manifest

import (
	"html/template"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/paths"
	recmanifest "github.com/idsproject/emma/internal/records/manifest"
	"github.com/idsproject/emma/internal/views/htmlx"
)

// submitSteps are ManifestItemDecorator::SUBMIT_STEPS (step => css class).
var submitSteps = [][2]string{
	{"data", "data-status"}, {"file", "file-status"}, {"upload", "upload-status"}, {"index", "index-status"}, {"entry", "entry-status"},
}

// fixStatuses are the statuses whose "fix" link is shown.
var fixStatuses = []string{"unsaved", "file_needed", "file_missing", "data_missing"}

// RemitInput is the state of the submission page.
type RemitInput struct {
	Manifest *data.Manifest
	Items    []data.ManifestItem
	Actions  template.HTML
}

func (b *Builder) statusValue(key string) (css, label string) {
	cfg := b.Store.ConfigSection("bulk", "grid", "status", "value", key)
	css, _ = cfg["css"].(string)
	label, _ = cfg["label"].(string)
	return css, label
}

// statusLabels is the data-labels attribute (css => label).
func (b *Builder) statusLabels() string {
	o := newOrdered()
	for _, k := range b.Store.Keys("emma.bulk.grid.status.value") {
		css, label := b.statusValue(k)
		o.set(css, label)
	}
	return o.json()
}

func (b *Builder) remitButton(action, key string) template.HTML {
	label := b.page("manifest", nil, "action", action, key, "label")
	tip := b.page("manifest", nil, "action", action, key, "if_enabled", "tooltip")
	if key == "monitor" {
		return htmlx.El("button", htmlx.A("type", "button", "aria-haspopup", "dialog", "data-original-tabindex", "0",
			"class", "popup-toggle button monitor-button form-button submission-control", "title", tip,
			"data-modal-class", "SubmitModal", "data-modal-selector", ".monitor-popup"), htmlx.Text(label))
	}
	return htmlx.El("button", htmlx.A("type", "button", "class", "form-button "+key+"-button submission-control", "title", tip), htmlx.Text(label))
}

// itemSteps is ManifestItemDecorator#submission_status: the initial
// status of each submission step.
func itemSteps(it *data.ManifestItem) map[string]string {
	f := data.Fields(it)
	st := map[string]string{}
	val := func(ok bool) string {
		if ok {
			return "ok"
		}
		return "blank"
	}
	st["entry"] = val(recmanifest.Submitted(f))
	st["index"] = val(recmanifest.InIndex(f))
	uploaded := recmanifest.FileUploaded(f)
	st["upload"] = val(uploaded)
	switch {
	case uploaded || recmanifest.FileLiteral(f):
		st["file"] = "ok"
	case recmanifest.FileOK(f):
		st["file"] = "file_needed"
	default:
		st["file"] = "file_missing"
	}
	switch {
	case recmanifest.Unsaved(f):
		st["data"] = "unsaved"
	case recmanifest.DataOK(f):
		st["data"] = "ok"
	default:
		st["data"] = "data_missing"
	}
	return st
}

// Remit is app/views/manifest/remit.html.erb.
func (b *Builder) Remit(in RemitInput) template.HTML {
	mid := data.ManifestID(in.Manifest)
	var buttons []template.HTML
	for _, k := range []string{"start", "stop", "pause", "resume", "monitor"} {
		buttons = append(buttons, b.remitButton("remit", k))
	}
	var counts []template.HTML
	for _, k := range []string{"total", "ready", "transmitting", "succeeded", "failed"} {
		v := "0"
		if k == "total" {
			v = itoa(len(in.Items))
		}
		label, _ := b.Store.ConfigItem(nil, "bulk", "submit", "counts", k).(string)
		counts = append(counts, htmlx.El("span", htmlx.A("class", k+" count"),
			htmlx.El("span", htmlx.A("class", "label"), htmlx.Text(strings.ToLower(label))), template.HTML(" "),
			htmlx.El("span", htmlx.A("class", "value"), htmlx.Text(v))))
	}
	tray := htmlx.El("div", htmlx.A("class", "button-tray submission-controls", "data-manifest", mid),
		htmlx.Join("\n", buttons...),
		htmlx.El("div", htmlx.A("class", "submission-counts", "role", "status", "aria-live", "polite", "aria-atomic", "true"), htmlx.Join("\n", counts...)))
	var aux []template.HTML
	for _, k := range [][2]string{{"remote", "remote-file"}, {"local", "local-file"}, {"completed", "completed"}} {
		cfg := b.Store.ConfigSection("bulk", "submit", "auxiliary", k[0])
		label, _ := cfg["label"].(string)
		tip, _ := cfg["tooltip"].(string)
		fid := "file-" + hexID()
		ia := htmlx.A("type", "file", "name", "file", "id", fid)
		if k[0] != "completed" {
			ia = ia.Set("multiple", "multiple")
		}
		ia = append(ia, htmlx.A("title", tip, "class", "file-input", "tabindex", "-1")...)
		aux = append(aux, htmlx.El("div", htmlx.A("aria-hidden", "true", "class", "form-button file-button best-choice "+k[1]+" hidden"),
			htmlx.El("input", ia), htmlx.El("label", htmlx.A("class", "label", "for", fid), htmlx.Text(label))))
		var desc template.HTML
		if v, _ := cfg["description_html"].(string); v != "" {
			desc = template.HTML(v) //nolint:gosec // configured HTML
		} else if v, _ := cfg["description"].(string); v != "" {
			desc = htmlx.Text(v)
		}
		aux = append(aux, htmlx.El("div", htmlx.A("aria-hidden", "true", "class", "panel "+k[1]+" hidden"), desc))
	}
	auxTray := htmlx.El("div", htmlx.A("class", "button-tray auxiliary-buttons", "data-manifest", mid), htmlx.Join("\n", aux...))
	return htmlx.Join("\n",
		b.Heading("manifest", b.Title("manifest", "remit", nil), "remit"),
		htmlx.El("h2", htmlx.A("class", "selected-header"), htmlx.Text(data.ManifestLabel(in.Manifest))),
		tray, auxTray,
		b.statusGrid(mid, in.Items),
		htmlx.El("div", htmlx.A("id", "submission-announce", "class", "sr-only", "role", "status", "aria-live", "polite", "aria-atomic", "true")),
		in.Actions)
}

func (b *Builder) stepCell(tag, step, css, status string, col, number int, editHref string) template.HTML {
	sc, label := b.statusValue(status)
	lid := "label-status-" + hexID()
	showFix := false
	for _, s := range fixStatuses {
		if s == status {
			showFix = true
		}
	}
	detailsShown := status == "file_needed"
	ta := htmlx.A("class", "text", "id", lid)
	da := htmlx.A("class", "text")
	if detailsShown {
		ta = htmlx.A("aria-hidden", "true", "class", "text hidden", "id", lid)
	} else {
		da = htmlx.A("aria-hidden", "true", "class", "text hidden")
	}
	parts := []template.HTML{
		htmlx.El("div", ta, htmlx.Text(label)),
		htmlx.El("details", da, htmlx.El("summary", nil, htmlx.Text(label)), htmlx.El("div", htmlx.A("class", "name"))),
	}
	if editHref != "" {
		tip := b.itemTerm("submit", "edit_tooltip")
		fa := htmlx.A("title", tip, "class", "fix", "data-turbolinks", "false", "href", editHref)
		if !showFix {
			fa = htmlx.A("aria-hidden", "true", "title", tip, "class", "fix hidden", "data-turbolinks", "false", "tabindex", "-1", "href", editHref)
		}
		parts = append(parts, htmlx.El("a", fa, htmlx.Text(b.itemTerm("submit", "edit_label"))))
	}
	a := htmlx.A("role", tag, "aria-colindex", itoa(col), "class", htmlx.Classes("status", css, sc))
	if number > 0 {
		a = append(htmlx.Attrs{{Key: "data-number", Val: itoa(number)}}, a...)
	}
	return htmlx.El(map[bool]string{true: "th", false: "td"}[tag == "columnheader"], a,
		htmlx.El("div", htmlx.A("aria-labelledby", lid, "role", "group", "class", "control-group"), htmlx.Join("\n", parts...)))
}

// statusGrid is ManifestDecorator#submission_status_grid.
func (b *Builder) statusGrid(mid string, items []data.ManifestItem) template.HTML {
	hid := hexID()
	head := []template.HTML{htmlx.El("th", htmlx.A("role", "columnheader", "aria-colindex", "1", "class", "controls"),
		htmlx.El("div", htmlx.A("aria-labelledby", "label-controls-"+hid, "role", "group", "class", "control-group"),
			htmlx.El("input", htmlx.A("type", "checkbox", "name", "checkbox-controls-"+hid, "id", "checkbox-controls-"+hid, "value", "1")),
			htmlx.El("label", htmlx.A("id", "label-controls-"+hid, "for", "checkbox-controls-"+hid, "class", "sr-only"), htmlx.Text("Select all items for submission")))),
		htmlx.El("th", htmlx.A("role", "columnheader", "aria-colindex", "2", "class", "item-name"), htmlx.El("div", htmlx.A("class", "text"), htmlx.Text(b.itemTerm("submit", "item_name"))))}
	for i, s := range submitSteps {
		label, _ := b.Store.ConfigItem(nil, "bulk", "grid", "status", "type", s[0]).(string)
		lid := "label-status-" + hexID()
		head = append(head, htmlx.El("th", htmlx.A("role", "columnheader", "aria-colindex", itoa(i+3), "class", "status "+s[1]),
			htmlx.El("div", htmlx.A("aria-labelledby", lid, "role", "group", "class", "control-group"),
				htmlx.El("div", htmlx.A("class", "text", "id", lid), htmlx.Text(label)),
				htmlx.El("details", htmlx.A("aria-hidden", "true", "class", "text hidden"), htmlx.El("summary", nil, htmlx.Text(label)), htmlx.El("div", htmlx.A("class", "name"))))))
	}
	rows := []template.HTML{}
	for i := range items {
		it := &items[i]
		n := i + 1
		f := data.Fields(it)
		ra := htmlx.A("role", "row", "data-number", itoa(n), "data-item-id", strconv.FormatInt(it.ID, 10), "data-manifest", mid)
		name, typ := recmanifest.FileNameType(f)
		switch typ {
		case "name", "uploader":
			ra = ra.Set("data-file-name", name)
		case "url":
			ra = ra.Set("data-file-url", name)
		}
		if recmanifest.Submitted(f) {
			ra = ra.Set("data-submitted", "true")
		}
		ra = append(ra, htmlx.A("aria-rowindex", itoa(n+1), "class", "submission-status")...)
		cid := hexID()
		cells := []template.HTML{htmlx.El("td", htmlx.A("role", "gridcell", "data-number", itoa(n), "aria-colindex", "1", "class", "controls"),
			htmlx.El("div", htmlx.A("aria-labelledby", "label-controls-"+cid, "role", "group", "class", "control-group"),
				htmlx.El("input", htmlx.A("type", "checkbox", "name", "checkbox-controls-"+cid, "id", "checkbox-controls-"+cid, "value", "1")),
				htmlx.El("label", htmlx.A("id", "label-controls-"+cid, "for", "checkbox-controls-"+cid),
					htmlx.Text(strings.ReplaceAll(b.itemTerm("submit", "item_select"), "%{number}", itoa(n))))))}
		cells = append(cells, b.itemNameCell(it, n))
		edit := paths.EditManifest(mid) + "#manifest_item-item-" + itoa(n)
		steps := itemSteps(it)
		for j, s := range submitSteps {
			cells = append(cells, b.stepCell("gridcell", s[0], s[1], steps[s[0]], j+3, n, edit))
		}
		rows = append(rows, htmlx.El("tr", ra, htmlx.Join("\n", cells...)))
	}
	return htmlx.El("table", htmlx.A("role", "grid", "data-labels", b.statusLabels(), "aria-colcount", "7", "aria-rowcount", itoa(len(items)+1),
		"class", "submission-status-grid"),
		htmlx.El("caption", htmlx.A("class", "sr-only"), htmlx.Text(b.Title("manifest", "remit", nil))),
		htmlx.El("thead", htmlx.A("role", "rowgroup"), htmlx.El("tr", htmlx.A("role", "row", "class", "submission-status head", "aria-rowindex", "1"), htmlx.Join("\n", head...))),
		htmlx.El("tbody", htmlx.A("role", "rowgroup"), htmlx.Join("\n", rows...)))
}

func (b *Builder) itemNameCell(it *data.ManifestItem, n int) template.HTML {
	title, _ := data.ItemValue(it, "dc_title").(string)
	author, _ := data.ItemValue(it, "dc_creator").(string)
	ident, _ := data.ItemValue(it, "dc_identifier").(string)
	var names []string
	for _, s := range []string{title, author, ident} {
		if s != "" && len(names) < 2 {
			names = append(names, s)
		}
	}
	sid := hexID()
	pair := func(base, label, v string) template.HTML {
		return htmlx.Cat(htmlx.El("div", htmlx.A("class", "label field-"+base, "id", "label-"+base+"-"+sid), htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(label))),
			htmlx.El("div", htmlx.A("class", "value field-"+base, "id", "value-"+base+"-"+sid, "aria-describedby", "label-"+base+"-"+sid), htmlx.Text(v)))
	}
	lid := "label-item-name-" + hexID()
	return htmlx.El("td", htmlx.A("role", "gridcell", "data-number", itoa(n), "aria-colindex", "2", "class", "item-name"),
		htmlx.El("div", htmlx.A("aria-labelledby", lid, "role", "group", "class", "control-group"),
			htmlx.El("details", htmlx.A("class", "text"),
				htmlx.El("summary", htmlx.A("id", lid, "title", "Click to show details"), htmlx.Text(strings.Join(names, " / "))),
				htmlx.El("div", htmlx.A("class", "content"),
					pair("Identifier", "Identifier", ident), pair("Title", "Title", title), pair("Author", "Author", author)))))
}

// closer is the modal close icon.
func (b *Builder) closer() template.HTML {
	tip := b.term(nil, "popup", "close", "tooltip")
	if tip == "" {
		tip = "Close this popup"
	}
	return htmlx.El("button", htmlx.A("type", "button", "class", "closer icon", "title", tip, "aria-label", tip),
		htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text("X")))
}

func pair(cls, label, id, textCls string) template.HTML {
	return htmlx.El("div", htmlx.A("class", htmlx.Classes(cls, "pair")),
		htmlx.El("label", htmlx.A("class", "label", "for", id), htmlx.Text(label)),
		htmlx.El("textarea", htmlx.A("name", id, "id", id, "class", textCls+" value", "readonly", "readonly")))
}

// MonitorModal is BaseDecorator::Submission#monitor_control's modal
// (shared/submit-modal.js).
func (b *Builder) MonitorModal() template.HTML {
	h := hexID()
	label := "Listing of completed submission attempts"
	return htmlx.El("div", htmlx.A("aria-hidden", "true", "data-modal-class", "SubmitModal", "data-modal-selector", ".monitor-popup",
		"aria-label", label, "class", "modal-popup monitor-popup hidden", "role", "dialog", "aria-modal", "true"),
		b.closer(),
		htmlx.El("div", htmlx.A("class", "monitor-container", "role", "region", "aria-labelledby", "monitor-heading-"+h, "tabindex", "0"),
			htmlx.El("h2", htmlx.A("id", "monitor-heading-"+h, "class", "monitor-heading"), htmlx.Text("Bulk Submission Monitor")),
			htmlx.El("div", htmlx.A("class", "monitor-status"), htmlx.El("div", htmlx.A("class", "notice", "role", "status", "aria-live", "polite"))),
			htmlx.El("div", htmlx.A("class", "monitor-output"),
				htmlx.El("div", htmlx.A("class", "success"), htmlx.El("h3", nil, htmlx.Text("Submitted Items")), htmlx.El("div", htmlx.A("class", "display"))),
				htmlx.El("div", htmlx.A("class", "failure"), htmlx.El("h3", nil, htmlx.Text("Submission Errors")), htmlx.El("div", htmlx.A("class", "display")))),
			htmlx.El("div", htmlx.A("class", "monitor-log"),
				pair("results", "Messages", "results-"+h, "item-results"),
				pair("errors", "Errors", "errors-"+h, "item-errors"),
				pair("diagnostics", "Diagnostics", "diagnostics-"+h, "item-diagnostics"))),
		htmlx.El("div", htmlx.A("class", "popup-controls"),
			htmlx.El("button", htmlx.A("type", "button", "title", "View WebSocket communications", "class", "log-toggle"), htmlx.Text("Diagnostics")),
			htmlx.El("button", htmlx.A("type", "button", "class", "closer text", "title", "Close this popup"), htmlx.Text("Close"))))
}

// LookupModal is BaseDecorator::Lookup#lookup_control's modal
// (shared/lookup-modal.js).
func (b *Builder) LookupModal() template.HTML {
	h := hexID()
	label := "Search for additional bibliographic details"
	return htmlx.El("div", htmlx.A("aria-hidden", "true", "data-modal-class", "LookupModal", "data-modal-selector", ".lookup-popup",
		"aria-label", label, "class", "modal-popup lookup-popup hidden", "role", "dialog", "aria-modal", "true"),
		b.closer(),
		htmlx.El("div", htmlx.A("class", "lookup-container"),
			htmlx.El("div", htmlx.A("aria-hidden", "true", "class", "loading-in-progress hidden"), htmlx.El("div", htmlx.A("class", "content"))),
			htmlx.El("div", htmlx.A("class", "lookup-query"),
				htmlx.El("div", htmlx.A("id", "label-lookup-query-"+h), htmlx.Text("Query")),
				htmlx.El("div", htmlx.A("class", "terms", "aria-describedby", "label-lookup-query-"+h))),
			htmlx.El("div", htmlx.A("class", "lookup-prompt"),
				htmlx.El("div", htmlx.A("class", "item-terms"),
					htmlx.El("label", htmlx.A("for", "item-terms-"+h), htmlx.Text("Query:")),
					htmlx.El("input", htmlx.A("type", "text", "name", "terms", "id", "item-terms-"+h)),
					htmlx.El("button", htmlx.A("type", "button", "class", "submit"), htmlx.Text("Lookup"))),
				htmlx.El("fieldset", htmlx.A("id", "item-separator-"+h, "class", "item-separator"),
					htmlx.El("legend", nil, htmlx.Text("Term Separators")),
					htmlx.El("input", htmlx.A("type", "radio", "name", "separator", "id", "item-separator-"+h+"-0", "value", "space", "checked", "checked")),
					htmlx.El("label", htmlx.A("for", "item-separator-"+h+"-0"), template.HTML("Space, tab, and <strong>|</strong> (pipe)")),
					htmlx.El("input", htmlx.A("type", "radio", "name", "separator", "id", "item-separator-"+h+"-1", "value", "pipe")),
					htmlx.El("label", htmlx.A("for", "item-separator-"+h+"-1"), template.HTML("Only <strong>|</strong> (pipe)")))),
			htmlx.El("div", htmlx.A("class", "lookup-status", "role", "status", "aria-live", "polite"),
				htmlx.El("div", htmlx.A("class", "services invisible"), htmlx.El("span", htmlx.A("class", "label"), htmlx.Text("Searching:"))),
				htmlx.El("div", htmlx.A("class", "notice"))),
			htmlx.El("h2", htmlx.A("id", "lookup-heading-"+h, "class", "lookup-heading"), htmlx.Text("Results")),
			htmlx.El("div", htmlx.A("class", "lookup-output"),
				htmlx.El("textarea", htmlx.A("name", "item-results-"+h, "id", "item-results-"+h, "aria-labelledby", "lookup-heading-"+h, "class", "item-results value", "readonly", "readonly")),
				pair("", "Errors", "item-errors-"+h, "item-errors"),
				pair("", "Diagnostics", "item-diagnostics-"+h, "item-diagnostics"))),
		htmlx.El("div", htmlx.A("class", "popup-controls"),
			htmlx.El("button", htmlx.A("type", "submit", "title", "Replace submission field values with these changes", "class", "commit"), htmlx.Text("Update")),
			htmlx.El("button", htmlx.A("type", "button", "title", "Don't make any changes to submission field values", "class", "closer text"), htmlx.Text("Cancel"))))
}

// LookupButton is the entry form's Lookup button (BaseDecorator::Lookup
// #lookup_control).
func LookupButton() template.HTML {
	return htmlx.El("button", htmlx.A("type", "button", "aria-haspopup", "dialog", "data-original-tabindex", "0",
		"class", "popup-toggle button lookup-button", "data-modal-class", "LookupModal", "data-modal-selector", ".lookup-popup"), htmlx.Text("Lookup"))
}
