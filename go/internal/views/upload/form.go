package upload

import (
	"html/template"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/search"
)

// FormInput is the state of the entry form (new or edit).
type FormInput struct {
	Row *Row
	// Edit selects the edit form.
	Edit bool
	// URL is the form action; CSRF the authenticity token.
	URL  string
	CSRF string
	// Redirect is the redirect hidden field value; Revert the revert data.
	Redirect string
	Revert   string
	// CancelURL is the cancel button data-path.
	CancelURL string
	// Submitters are the users a manager may assign as submitter (value,
	// label); empty when the field is not shown.
	Submitters [][2]string
	// Lookup is the bibliographic lookup button (empty when no lookup
	// service is enabled).
	Lookup template.HTML
}

// dateTimeLocal is the datetime-local form value of a display time.
func dateTimeLocal(s string) string {
	s = strings.TrimSuffix(s, " UTC")
	return strings.Replace(s, " ", "T", 1)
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
	cls := "status-marker " + strings.Join(st, " ")
	sym := htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text(icon))
	disabled := contains(st, "disabled")
	if disabled && !contains(st, "required") {
		return htmlx.El("span", htmlx.A("aria-disabled", "true", "aria-hidden", "true", "data-icon", icon, "class", cls), sym)
	}
	a := htmlx.Attrs{}
	if disabled {
		a = a.Set("aria-disabled", "true")
	}
	a = append(a, htmlx.A("data-title", tip, "title", tip, "data-icon", icon, "class", cls)...)
	return htmlx.El("span", a, sym)
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// control is one label/value row of the form (render_form_pair).
type control struct {
	name, field, base, label, tooltip, placeholder, typ string
	row                                                 int
	readonly, required, array                           bool
	value                                               []string
	options                                             [][2]string
	// idBase overrides the id base (emma_repository).
	idBase string
}

func (b *Builder) renderControl(c control) template.HTML {
	idBase := c.base
	if c.idBase != "" {
		idBase = c.idBase
	}
	id, labelID := "value-"+idBase, "label-"+idBase
	tooltip := c.tooltip
	if c.readonly {
		id += "-0"
		labelID += "-0"
	}
	hasValue := len(c.value) > 0 && strings.TrimSpace(strings.Join(c.value, "")) != ""
	var st []string
	if c.required {
		st = append(st, "required")
	}
	if c.readonly {
		st = append(st, "disabled")
	}
	switch {
	case hasValue:
		st = append(st, "valid")
	case c.required:
		st = append(st, "invalid")
	}
	rowCls := "row-" + strconv.Itoa(c.row)
	fieldCls := "field-" + c.base
	common := func(kind string) string { return htmlx.Classes(append([]string{kind, rowCls, fieldCls}, st...)...) }
	labelHTML := htmlx.Cat(htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(c.label)), b.statusMarker(c.label, st))
	enum := c.options != nil
	unmod := b.term(nil, "_common", "form", "unmodifiable")

	attrsFor := func(a htmlx.Attrs) htmlx.Attrs {
		if c.readonly {
			a = a.Set("title", unmod)
		}
		a = a.Set("data-field", c.field)
		if c.required {
			a = a.Set("data-required", "true").Set("aria-required", "true")
		}
		return a.Set("aria-labelledby", labelID)
	}

	if enum && c.array {
		// Multi-select checkbox group (render_form_menu_multi).
		var items []template.HTML
		for _, o := range c.options {
			cid := o[0] + "-" + c.field + "-" + id
			ia := htmlx.A("type", "checkbox", "name", c.name+"[]", "id", cid, "value", o[0])
			if contains(c.value, o[0]) {
				ia = ia.Flag("checked")
			}
			if c.readonly {
				ia = ia.Flag("disabled")
			}
			// A plain list of checkboxes: the Rails role="listbox" /
			// role="option" markup nested interactive controls (axe
			// nested-interactive, WCAG 4.1.2).
			items = append(items, htmlx.El("li", htmlx.A("class", "checkbox single"),
				htmlx.El("input", ia), htmlx.El("label", htmlx.A("for", cid), htmlx.Text(o[1]))))
		}
		label := htmlx.El("div", htmlx.A("class", common("label"), "id", labelID, "title", tooltip, "data-label-for", id), labelHTML)
		ul := htmlx.El("ul", htmlx.A("class", htmlx.Classes(append([]string{"value", rowCls, fieldCls}, st...)...), "aria-labelledby", labelID), htmlx.Join("\n", items...))
		ga := htmlx.A("class", htmlx.Classes(append([]string{"menu", "multi", "value", rowCls, fieldCls}, st...)...), "data-field", c.field)
		if c.required {
			ga = ga.Set("data-required", "true")
		}
		ga = append(ga, htmlx.A("id", id, "name", c.name, "role", "group", "aria-labelledby", labelID)...)
		return htmlx.Cat(label, htmlx.El("div", ga, ul))
	}

	label := htmlx.El("label", htmlx.A("class", common("label"), "id", labelID, "title", tooltip, "for", id), labelHTML)
	switch {
	case enum:
		var opts []template.HTML
		unset := b.term(nil, "_common", "form", "unset")
		if unset == "" {
			unset = "(unset)"
		}
		// The value attribute is always written (htmlx.Set drops empty
		// values): without it the browser submits the option label, so
		// an unset menu would send "(unset)" instead of an empty value.
		ua := htmlx.Attrs{}
		if !hasValue {
			ua = ua.Set("selected", "selected")
		}
		opts = append(opts, htmlx.El("option", append(ua, htmlx.Attr{Key: "value", Val: ""}), htmlx.Text(unset)))
		for _, o := range c.options {
			oa := htmlx.Attrs{}
			if contains(c.value, o[0]) {
				oa = oa.Set("selected", "selected")
			}
			opts = append(opts, htmlx.El("option", append(oa, htmlx.Attr{Key: "value", Val: o[0]}), htmlx.Text(o[1])))
		}
		a := attrsFor(htmlx.A("name", c.name, "id", id, "class", htmlx.Classes(append([]string{"menu", "single", "value", rowCls, fieldCls}, st...)...)))
		if c.readonly {
			a = a.Set("disabled", "disabled")
		}
		return htmlx.Cat(label, htmlx.El("select", a, htmlx.Join("\n", opts...)))
	case c.typ == "textarea" || c.array:
		single := "single"
		if c.array {
			single = "multi"
		}
		a := htmlx.A("name", c.name, "id", id, "class", htmlx.Classes(append([]string{"input", single, "value", rowCls, fieldCls}, st...)...))
		if c.readonly {
			a = a.Set("readonly", "readonly")
		}
		a = a.Set("placeholder", c.placeholder)
		return htmlx.Cat(label, htmlx.El("textarea", attrsFor(a), htmlx.Text("\n"+strings.Join(c.value, "\n"))))
	}
	typ := "text"
	val := strings.Join(c.value, "; ")
	switch c.typ {
	case "number":
		typ = "number"
	case "datetime":
		typ = "datetime-local"
		val = dateTimeLocal(val)
	case "date":
		typ = "date"
	}
	a := htmlx.A("type", typ, "name", c.name, "id", id)
	a = append(a, htmlx.Attr{Key: "value", Val: val})
	a = a.Set("class", htmlx.Classes(append([]string{"input", "single", "value", rowCls, fieldCls}, st...)...))
	if c.readonly {
		a = a.Set("readonly", "readonly")
	}
	a = a.Set("placeholder", c.placeholder)
	a = attrsFor(a)
	if typ == "number" {
		a = a.Set("min", "0")
	}
	return htmlx.Cat(label, htmlx.El("input", a))
}

// enumOptions returns the menu entries of an enumeration field.
func (b *Builder) enumOptions(typ string) [][2]string {
	if b.Search == nil || b.Search.Enums == nil {
		return nil
	}
	pairs := b.Search.Enums.Pairs(typ)
	if pairs == nil {
		return [][2]string{}
	}
	return pairs
}

// isEnum reports an enumeration field type.
func isEnum(t string) bool {
	switch t {
	case "", "text", "textarea", "date", "url", "number", "json", "datetime", "time", "year", "check", "User":
		return false
	}
	return true
}

// controls are the form rows: the top-level columns, then the EMMA
// metadata fields (row numbers count every non-ignored column and every
// metadata field, as render_form_fields does).
func (b *Builder) controls(viewer *auth.Identity, in FormInput) []template.HTML {
	r := in.Row
	var out []template.HTML
	row := 0
	for _, f := range b.Cfg.Fields {
		if f.Ignored {
			continue
		}
		row++
		if f.JSON() || !visible(f, viewer, "new") {
			continue
		}
		c := control{
			name: f.Name, field: f.Name, base: search.ModelHTMLID(f.Name), label: f.Label, tooltip: f.Tooltip,
			placeholder: f.Placeholder, typ: f.Type, row: row, readonly: f.ReadOnly, required: f.Required,
		}
		text, raw, _ := b.value(r, f)
		switch f.Name {
		case "repository":
			c.options = b.enumOptions("EmmaRepository")
			c.value = []string{raw}
		case "user_id":
			if len(in.Submitters) == 0 {
				continue
			}
			c.options = in.Submitters
			if r.U.UserID != nil {
				c.value = []string{strconv.FormatInt(*r.U.UserID, 10)}
			}
		default:
			if text != "" {
				c.value = []string{text}
			}
		}
		out = append(out, b.renderControl(c))
	}
	meta := r.Meta
	for _, f := range b.Cfg.EmmaFields() {
		row++
		if f.Ignored {
			continue
		}
		c := control{
			name: f.Name, field: f.Name, base: search.ModelHTMLID(f.Name), label: f.Label, tooltip: f.Tooltip,
			placeholder: f.Placeholder, typ: f.Type, row: row, readonly: f.ReadOnly, required: f.Required, array: f.Array,
		}
		if f.Name == "emma_repository" {
			c.idBase = "EmmaRepository"
		}
		if isEnum(f.Type) {
			c.options = b.enumOptions(f.Type)
		}
		if meta != nil {
			switch v := meta.Get(f.Name).(type) {
			case []string:
				c.value = v
			case bool:
				c.value = []string{strconv.FormatBool(v)}
			default:
				if s := meta.Str(f.Name); s != "" {
					c.value = []string{s}
				}
			}
		}
		out = append(out, b.renderControl(c))
	}
	return out
}

// buttonTray is the submit/cancel tray (with the file input in the top
// tray, where shared/uploader.js mounts the Uppy FileInput).
func (b *Builder) buttonTray(action string, in FormInput, top bool) template.HTML {
	submit := b.page(nil, "action", action, "submit", "label")
	submitTip := b.page(nil, "action", action, "submit", "if_disabled", "tooltip")
	cancel := b.page(nil, "action", action, "cancel", "label")
	cancelTip := b.page(nil, "action", action, "cancel", "if_enabled", "tooltip")
	parts := []template.HTML{
		htmlx.El("input", htmlx.A("type", "submit", "name", "commit", "value", submit, "disabled", "disabled", "title", submitTip,
			"class", "form-button submit-button disabled", "data-disable-with", submit)),
		htmlx.El("button", htmlx.A("type", "button", "data-path", in.CancelURL, "title", cancelTip, "class", "form-button cancel-button"), htmlx.Text(cancel)),
	}
	if top {
		sel := b.page(nil, "action", action, "select", "label")
		if sel == "" {
			sel = "Select file"
		}
		parts = append(parts,
			htmlx.El("label", htmlx.A("class", "sr-only", "id", "fi_label", "for", "upload_file"), htmlx.Text(sel)),
			htmlx.El("input", htmlx.A("type", "file", "name", "upload[file]", "id", "upload_file")),
			htmlx.El("div", htmlx.A("class", "uploaded-filename"),
				htmlx.El("span", htmlx.A("class", "leader"), htmlx.Text(b.term(nil, "upload", "uploaded_file", "leader"))),
				htmlx.El("span", htmlx.A("class", "filename"))),
			// Accessible status of the uploader (fed by upload-status.js from
			// the uploader's DOM changes).
			htmlx.El("div", htmlx.A("id", "upload-status", "class", "upload-status sr-only", "role", "status", "aria-live", "polite", "aria-atomic", "true")),
			htmlx.El("div", htmlx.A("id", "upload-alert", "class", "upload-alert sr-only", "role", "alert")),
			in.Lookup,
		)
	}
	return htmlx.El("div", htmlx.A("class", "button-tray"), htmlx.Join("\n", parts...))
}

// fieldGroups is the field filter radio group (page._generic.field_group).
func (b *Builder) fieldGroups(viewer *auth.Identity) template.HTML {
	var labels []template.HTML
	for _, g := range b.Store.Keys("emma.page._generic.field_group") {
		e := b.Store.ConfigPageSection("_generic", "field_group", g)
		if role, _ := e["role"].(string); role != "" && (viewer == nil || !viewer.HasRole(role)) {
			continue
		}
		label, _ := e["label"].(string)
		narrow, _ := e["label_narrow"].(string)
		tip, _ := e["tooltip"].(string)
		labels = append(labels, htmlx.El("label", htmlx.A("class", "radio", "title", tip, "for", "field-group_"+g),
			htmlx.El("input", htmlx.A("type", "radio", "name", "field-group", "id", "field-group_"+g, "value", g, "role", "radio")),
			htmlx.El("span", htmlx.A("class", "not-narrow-screen"), htmlx.Text(label)),
			htmlx.El("span", htmlx.A("class", "narrow-screen"), htmlx.Text(narrow))))
	}
	legend := b.term(nil, "_common", "form", "filter")
	return htmlx.El("fieldset", htmlx.A("role", "radiogroup", "tabindex", "0", "class", "field-group"),
		htmlx.El("legend", htmlx.A("class", "sr-only"), htmlx.Text(legend)), htmlx.Join("\n", labels...))
}

// Form is UploadDecorator#model_form for the new and edit pages.
func (b *Builder) Form(viewer *auth.Identity, in FormInput) template.HTML {
	action := "new"
	if in.Edit {
		action = "edit"
	}
	r := in.Row
	cls := action + " upload file-data-container"
	var hidden []template.HTML
	if in.Edit {
		hidden = append(hidden, htmlx.El("input", htmlx.A("type", "hidden", "name", "_method", "value", "put", "autocomplete", "off")))
	}
	hidden = append(hidden,
		htmlx.El("input", htmlx.A("type", "hidden", "name", "authenticity_token", "value", in.CSRF, "autocomplete", "off")),
		htmlx.El("input", append(htmlx.A("class", "hidden-field", "id", "redirect", "name", "redirect"), htmlx.Attr{Key: "value", Val: in.Redirect}, htmlx.Attr{Key: "autocomplete", Val: "off"}, htmlx.Attr{Key: "type", Val: "hidden"})),
		htmlx.El("input", append(htmlx.A("class", "hidden-field", "id", "revert_data"), htmlx.Attr{Key: "value", Val: in.Revert}, htmlx.Attr{Key: "autocomplete", Val: "off"}, htmlx.Attr{Key: "type", Val: "hidden"}, htmlx.Attr{Key: "name", Val: "upload[revert_data]"})),
		htmlx.El("input", append(htmlx.A("class", "hidden-field", "id", "entry_file_data"), htmlx.Attr{Key: "value", Val: str(r.U.FileData)}, htmlx.Attr{Key: "autocomplete", Val: "off"}, htmlx.Attr{Key: "type", Val: "hidden"}, htmlx.Attr{Key: "name", Val: "upload[file_data]"})),
		htmlx.El("input", append(htmlx.A("class", "hidden-field", "id", "entry_emma_data"), htmlx.Attr{Key: "value", Val: emmaJSON(r)}, htmlx.Attr{Key: "autocomplete", Val: "off"}, htmlx.Attr{Key: "type", Val: "hidden"}, htmlx.Attr{Key: "name", Val: "upload[emma_data]"})),
	)
	top := htmlx.El("div", htmlx.A("class", "controls top"), b.buttonTray(action, in, true), b.fieldGroups(viewer))
	fields := htmlx.El("div", htmlx.A("class", "form-fields upload"),
		htmlx.Join("\n", b.controls(viewer, in)...),
		htmlx.El("div", htmlx.A("class", "no-fields"), htmlx.Text(b.term(nil, "_common", "form", "no_fields"))))
	bottom := htmlx.El("div", htmlx.A("class", "controls bottom"), b.buttonTray(action, in, false))
	form := htmlx.El("form", htmlx.A("class", "model-form "+cls+" scroll-to-top-target", "autocomplete", "off", "enctype", "multipart/form-data",
		"action", in.URL, "accept-charset", "UTF-8", "method", "post"),
		htmlx.Join("\n", hidden...), top, fields, bottom)
	return htmlx.El("div", htmlx.A("class", "form-container "+cls), form)
}

func emmaJSON(r *Row) string {
	if r.U.EmmaData == nil {
		return ""
	}
	return *r.U.EmmaData
}

// FormPage is app/views/upload/{new,edit}.html.erb.
func (b *Builder) FormPage(viewer *auth.Identity, in FormInput) template.HTML {
	action := "new"
	var args map[string]any
	if in.Edit {
		action = "edit"
		args = map[string]any{"name": `"` + Filename(in.Row) + `"`}
	}
	return htmlx.Join("\n",
		b.Heading(b.Title(action, args), action, true),
		b.Texts(action, nil, "description", "directions"),
		b.Form(viewer, in),
		b.Texts(action, nil, "notes"))
}
