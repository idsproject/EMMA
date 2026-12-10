// Package upload renders the UploadController pages (app/views/upload/**
// with UploadDecorator / UploadsDecorator): the submission lists with their
// state-group panel, the details page, the select menus, the entry form
// used by the Uppy uploader (shared/uploader.js, feature/model-form.js),
// the removal page, the status check modal, the S3 bucket tables and the
// uploads table of the account and organization pages.
package upload

import (
	"bytes"
	"context"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	recupload "github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/views/search"
)

// Builder renders upload pages.
type Builder struct {
	Store  *i18n.Store
	Cfg    *recupload.Config
	Groups *recupload.Groups
	Layout *layout.Builder
	// Search renders EMMA metadata with the search field configuration and
	// supplies the enumeration labels.
	Search *search.Builder
	// LogoURL is the EMMA repository logo image URL.
	LogoURL string
}

// renderTempl renders a templ component to HTML.
func renderTempl(c templ.Component) template.HTML {
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		return ""
	}
	return template.HTML(buf.String()) //nolint:gosec // templ output is escaped
}

func (b *Builder) page(args map[string]any, path ...string) string {
	return b.Store.ConfigPageString(args, append([]string{"upload"}, path...)...)
}

func (b *Builder) term(args map[string]any, path ...string) string {
	return b.Store.ConfigTerm(args, path...)
}

// Help is the help popup of an action (upload_<action>_help).
func (b *Builder) Help(action string) template.HTML {
	return renderTempl(layout.HelpPopupView(b.Layout.HelpPopup("upload", action)))
}

// Heading is LayoutHelper#page_heading with the upload help popup; logo
// adds the repository logo (UploadDecorator#page_heading_logo on the new,
// edit and delete pages).
func (b *Builder) Heading(title, action string, logo bool) template.HTML {
	h := htmlx.El("div", htmlx.A("class", "heading and-help"), htmlx.El("h1", htmlx.A("class", "text"), htmlx.Text(title)), b.Help(action))
	if !logo {
		return h
	}
	img := htmlx.El("img", htmlx.Attrs{{Key: "alt", Val: ""}, {Key: "src", Val: b.LogoURL}})
	l := htmlx.El("span", htmlx.A("role", "presentation", "title", b.page(nil, "logo", "tooltip"), "class", "repository logo emma"), img)
	if b.LogoURL == "" {
		l = ""
	}
	return htmlx.El("div", htmlx.A("class", "heading and-logo"), h, l)
}

// PlainHeading is a heading without help (`<h1 class="heading plain">`).
func PlainHeading(title string) template.HTML {
	return htmlx.El("h1", htmlx.A("class", "heading plain"), htmlx.Text(title))
}

// Texts are the description/directions/notes sections of an action.
func (b *Builder) Texts(action string, args map[string]any, kinds ...string) template.HTML {
	var out []template.HTML
	for _, kind := range kinds {
		if v := b.page(args, "action", action, kind+"_html"); v != "" {
			out = append(out, htmlx.El("div", htmlx.A("class", "page-text-section "+kind), template.HTML(v))) //nolint:gosec // configured HTML
		} else if v := b.page(args, "action", action, kind); v != "" {
			inner := htmlx.El("p", nil, htmlx.Text(v))
			if kind == "directions" {
				inner = htmlx.El("h2", nil, htmlx.Text(v))
			}
			out = append(out, htmlx.El("div", htmlx.A("class", "page-text-section "+kind), inner))
		}
	}
	return htmlx.Join("\n", out...)
}

// Title is the page title of an action (page.upload.action.<a>.title).
func (b *Builder) Title(action string, args map[string]any) string {
	if t := b.page(args, "action", action, "title"); t != "" {
		return t
	}
	return b.page(args, "action", action, "label")
}

// ActionLinks is BaseDecorator::Links#action_list for the upload pages:
// the page.upload.action_links entries the viewer may use.
func (b *Builder) ActionLinks(viewer *auth.Identity, current string, can func(action string) bool) template.HTML {
	var items []template.HTML
	for _, action := range b.Store.Keys("emma.page.upload.action_links") {
		if action == current || !can(action) {
			continue
		}
		label := b.page(nil, "action_links", action, "label")
		if label == "" {
			continue
		}
		label = i18n.Interpolate(label, map[string]any{"an": "an"})
		href := "/upload/" + action
		if action == "index" {
			href = "/upload"
		}
		tip := b.page(nil, "action_links", action, "tooltip")
		if tip == "" {
			tip = b.page(nil, "action", action, "tooltip")
		}
		items = append(items, htmlx.El("li", htmlx.A("class", "page-action"),
			htmlx.El("a", htmlx.A("class", "control", "title", tip, "href", href), htmlx.Text(label))))
	}
	if len(items) == 0 {
		return ""
	}
	return htmlx.El("ul", htmlx.A("class", "page-actions"), htmlx.Join("\n", items...))
}

// ===========================================================================
// Field values
// ===========================================================================

// FormatTime is the display form of a datetime column.
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// typeClass is the value-type class of a top-level field.
func typeClass(f *recupload.Field) string {
	switch f.Type {
	case "number":
		return "numeric"
	case "json":
		return "hierarchy"
	case "User":
		return "model"
	case "text", "datetime", "date", "textarea", "url":
		return f.Type
	case "TrueFalse":
		return "enum"
	}
	return "enum"
}

// Row is the data the views need about an upload record.
type Row struct {
	U *data.Upload
	// Meta is the parsed emma_data.
	Meta *recupload.Meta
	// UserEmail is the submitter's email.
	UserEmail string
	// Group is the state group (data-group).
	Group string
	// Label is the menu label ("<sid> (<filename>)").
	Label string
	// CanEdit / CanDelete control the row icons.
	CanEdit, CanDelete bool
}

// value returns the display text and raw value of a top-level field.
func (b *Builder) value(r *Row, f *recupload.Field) (string, string, bool) {
	u := r.U
	switch f.Name {
	case "id":
		return strconv.FormatInt(u.ID, 10), "", false
	case "submission_id":
		return str(u.SubmissionID), "", false
	case "user_id":
		return r.UserEmail, r.UserEmail, true
	case "state":
		return str(u.State), "", false
	case "fmt":
		return str(u.Fmt), "", false
	case "ext":
		return str(u.Ext), "", false
	case "repository":
		v := str(u.Repository)
		if v == "" {
			return "", "", false
		}
		return b.Search.EnumLabel("EmmaRepository", v), v, true
	case "updated_at":
		return FormatTime(u.UpdatedAt), "", false
	case "created_at":
		return FormatTime(u.CreatedAt), "", false
	case "phase":
		return str(u.Phase), "", false
	case "edit_state":
		return str(u.EditState), "", false
	case "edit_user":
		return str(u.EditUser), "", false
	case "edited_at":
		if u.EditedAt != nil {
			return FormatTime(*u.EditedAt), "", false
		}
	case "edit_emma_data", "edit_file_data":
		if f.Name == "edit_emma_data" {
			return str(u.EditEmmaData), "", false
		}
		return str(u.EditFileData), "", false
	}
	return "", "", false
}

// visible reports a field shown for the action to the viewer.
func visible(f *recupload.Field, viewer *auth.Identity, action string) bool {
	if f.Ignored || !f.Visible(action) {
		return false
	}
	if f.Role != "" && (viewer == nil || !viewer.HasRole(f.Role)) {
		return false
	}
	return true
}

// DetailFields are the fields of the details list for an action.
func (b *Builder) DetailFields(viewer *auth.Identity, action string) []*recupload.Field {
	var out []*recupload.Field
	for _, f := range b.Cfg.Fields {
		if visible(f, viewer, action) {
			out = append(out, f)
		}
	}
	return out
}

// pairOpt are the per-list options of the label/value pairs.
type pairOpt struct {
	// index is the id suffix ("create-0" in lists, "" on the show page).
	index string
	// row is the " row-N" class suffix (0 for none).
	row int
	// emmaIndex is the id suffix of nested pairs.
	emmaIndex string
}

// pairs is BaseDecorator::List#details for an upload: label/value divs for
// each field, the file_data and emma_data hierarchies nested in data-list
// divs. It also returns the number of non-hierarchical fields (columns-N).
func (b *Builder) pairs(r *Row, fields []*recupload.Field, o pairOpt) (template.HTML, int) {
	var parts []template.HTML
	cols := 0
	for i, f := range fields {
		base := search.ModelHTMLID(f.Name)
		tc := typeClass(f)
		if !f.JSON() {
			cols++
		}
		cls := htmlx.Classes("field-"+base, tc, "pos-"+strconv.Itoa(i+1), rowClass(o.row))
		id := func(kind string) string {
			s := kind + "-" + base
			if o.index != "" {
				s += "-" + o.index
			}
			return s
		}
		var content template.HTML
		var raw string
		var hasRaw bool
		switch f.Name {
		case "file_data":
			content = b.fileDataList(r, f, o.emmaIndex)
		case "emma_data":
			content = b.emmaDataList(r, o.emmaIndex)
		default:
			var text string
			text, raw, hasRaw = b.value(r, f)
			content = htmlx.Text(text)
		}
		la := htmlx.A("class", "label "+cls, "data-field", f.Name, "id", id("label"), "title", f.Tooltip)
		va := htmlx.A("class", "value "+cls, "data-field", f.Name, "id", id("value"), "title", f.Tooltip)
		if hasRaw {
			va = va.Set("data-raw-value", raw)
		}
		va = va.Set("aria-describedby", id("label"))
		parts = append(parts, htmlx.Cat(
			htmlx.El("div", la, htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label))),
			htmlx.El("div", va, content)))
	}
	return htmlx.Join("\n", parts...), cols
}

func rowClass(row int) string {
	if row <= 0 {
		return ""
	}
	return "row-" + strconv.Itoa(row)
}

// fileDataList renders the file_data hierarchy.
func (b *Builder) fileDataList(r *Row, f *recupload.Field, index string) template.HTML {
	fd := data.FileData(r.U)
	if fd == nil {
		return ""
	}
	vals := map[string]string{"id": fd.ID, "storage": fd.Storage}
	meta := map[string]string{
		"filename": fd.Metadata.Filename, "size": strconv.FormatInt(fd.Metadata.Size, 10), "mime_type": fd.Metadata.MimeType,
	}
	var parts []template.HTML
	for i, sub := range f.Fields {
		base := "FileData" + search.ModelHTMLID(sub.Name)
		tc := typeClass(sub)
		cls := htmlx.Classes("field-"+base, tc, "pos-"+strconv.Itoa(i+1), "scope-file_data", "scope-"+sub.Name)
		var content template.HTML
		if sub.Name == "metadata" {
			var inner []template.HTML
			for j, m := range sub.Fields {
				mb := base + search.ModelHTMLID(m.Name)
				mcls := htmlx.Classes("field-"+mb, typeClass(m), "pos-"+strconv.Itoa(j+1), "scope-"+m.Name)
				inner = append(inner, nestedPair(mb, mcls, "file_data metadata "+m.Name, m, index, htmlx.Text(meta[m.Name])))
			}
			content = htmlx.El("div", htmlx.A("class", "data-list"), htmlx.Join("\n", inner...))
		} else {
			content = htmlx.Text(vals[sub.Name])
		}
		parts = append(parts, nestedPair(base, cls, "file_data "+sub.Name, sub, index, content))
	}
	return htmlx.El("div", htmlx.A("class", "data-list"), htmlx.Join("\n", parts...))
}

func nestedPair(base, cls, field string, f *recupload.Field, index string, content template.HTML) template.HTML {
	id := func(kind string) string {
		s := kind + "-" + base
		if index != "" {
			s += "-" + index
		}
		return s
	}
	return htmlx.Cat(
		htmlx.El("div", htmlx.A("class", "label "+cls, "data-field", field, "id", id("label"), "title", f.Tooltip),
			htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label))),
		htmlx.El("div", htmlx.A("class", "value "+cls, "data-field", field, "id", id("value"), "title", f.Tooltip, "aria-describedby", id("label")), content))
}

// emmaDataList renders the emma_data hierarchy.
func (b *Builder) emmaDataList(r *Row, index string) template.HTML {
	if r.Meta == nil || r.Meta.Len() == 0 {
		return ""
	}
	var names []string
	for _, f := range b.Cfg.EmmaFields() {
		names = append(names, f.Name)
	}
	pairs := b.Search.MetadataPairs(names, r.Meta.Get, index)
	if pairs == "" {
		return ""
	}
	return htmlx.El("div", htmlx.A("class", "data-list"), pairs)
}

// Items is the plural unit of the menu headings ("Emma entries").
func (b *Builder) Items() string {
	u := strings.ToLower(b.page(nil, "unit", "brief"))
	switch {
	case strings.HasSuffix(u, "y"):
		u = u[:len(u)-1] + "ies"
	case u != "":
		u += "s"
	}
	if u == "" {
		return ""
	}
	return strings.ToUpper(u[:1]) + u[1:]
}
