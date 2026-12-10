package search

import (
	"bytes"
	"context"
	"html/template"
	"regexp"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/records/pubid"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/layout"
)

// renderTempl renders a templ component to a fragment.
func renderTempl(c templ.Component) template.HTML {
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		return ""
	}
	return template.HTML(buf.String()) //nolint:gosec // templ output is escaped
}

// layoutHelpPopup is HelpHelper#help_popup(topic, sub_topic).
func layoutHelpPopup(b *Builder, topic, sub string) templ.Component {
	return layout.HelpPopupView(b.Layout.HelpPopup(topic, sub))
}

// pair is one label/value pair (BaseDecorator::List#render_pair).
type pair struct {
	field Field
	// label is a pre-rendered label (new_section headings); otherwise the
	// field label is used.
	label template.HTML
	value any
	// index is the id suffix ("0", "0-1-1-1").
	index string
	pos   int
	row   int
	// classes are classes already on the options (scopes, field-section).
	classes []string
	// data are data-* attributes for the label, value and wrapper.
	data htmlx.Attrs
	// rawAll is a data-raw-value on all three elements (title hierarchy).
	rawAll    string
	hasRawAll bool
	// fieldAttr overrides data-field (new_part etc.).
	fieldAttr string
	// noFmt suppresses value formatting (pre-rendered values).
	noFmt bool
	// helpTopic is the record repository for the retrieval link help.
	helpRepo string
	wrap     bool
}

var reEnumSplit = regexp.MustCompile(`[,;|\t\n]`)
var reMultiline = regexp.MustCompile(`\s*[;\n]\s*`)

// textareaFields are BaseDecorator::List::TEXTAREA_FIELDS.
var textareaFields = []string{"dc_description", "emma_lastRemediationNote", "rem_comments", "rem_remediationComments", "s_accessibilitySummary"}

// formatValue is the value part of render_pair: enumeration labels,
// language and identifier marking, multi-line splitting and item markup.
// It returns the content and the data-raw-value of enumerations.
func (b *Builder) formatValue(f Field, v any, noFmt bool) (template.HTML, string, bool) {
	if h, ok := v.(template.HTML); ok {
		return h, "", false
	}
	var values []string
	isArray := false
	switch x := v.(type) {
	case string:
		values = []string{x}
	case []string:
		values, isArray = x, true
	case bool:
		values = []string{strconv.FormatBool(x)}
	}
	enum := f.Enum()
	var dv string
	var items []template.HTML
	if enum {
		if !isArray && len(values) == 1 {
			values = reEnumSplit.Split(values[0], -1)
		}
		var vals []string
		for _, s := range values {
			if strings.TrimSpace(s) != "" {
				vals = append(vals, s)
			}
		}
		if f.Type == "LanguageType" {
			codes := make([]string, len(vals))
			for i, s := range vals {
				codes[i], _, _ = b.Enums.Language(s)
			}
			dv = strings.Join(codes, "|")
		} else {
			dv = strings.Join(vals, "|")
		}
		single := !isArray && len(vals) <= 1
		for _, s := range vals {
			switch {
			case noFmt:
				items = append(items, htmlx.Text(s))
			case f.Type == "LanguageType":
				items = append(items, b.markLanguage(s))
			default:
				l, _ := b.Enums.Label(f.Type, s)
				items = append(items, htmlx.Text(l))
			}
		}
		isArray = !single
	} else {
		for _, s := range values {
			switch {
			case noFmt:
				items = append(items, htmlx.Text(s))
			case f.Name == "dc_identifier" || f.Name == "dc_relation":
				items = append(items, b.markIdentifier(s))
			case f.Name == "dc_description" || (contains(textareaFields, f.Name) && f.Name != "dc_description"):
				parts := b.multiline(s)
				if len(parts) > 1 {
					isArray = true
				}
				for _, p := range parts {
					items = append(items, htmlx.Text(p))
				}
			default:
				items = append(items, htmlx.Text(s))
			}
		}
	}
	if f.Array && !noFmt {
		for i := range items {
			items[i] = htmlx.El("div", htmlx.A("class", "item item-"+strconv.Itoa(i+1)), items[i])
		}
		return htmlx.Join("\n", items...), dv, enum
	}
	if len(items) == 1 && !f.Array {
		return items[0], dv, enum
	}
	sep := "<br/>"
	if noFmt {
		sep = "\n"
	}
	return htmlx.Join(sep, items...), dv, enum
}

// multiline is BaseDecorator::Fields#format_multiline (format_description
// for the description texts the index holds).
func (b *Builder) multiline(s string) []string {
	var out []string
	for _, p := range reMultiline.Split(s, -1) {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return out
}

// markLanguage is BaseDecorator::Fields#mark_invalid_languages (no code).
func (b *Builder) markLanguage(v string) template.HTML {
	code, label, valid := b.Enums.Language(v)
	switch {
	case !valid:
		return htmlx.El("span", htmlx.A("class", "invalid", "title", b.term("fields", "invalid_lang")), htmlx.Text(code))
	case strings.EqualFold(code, label):
		return htmlx.Text(code)
	}
	tip := strings.ReplaceAll(b.term("fields", "valid_lang"), "%s", code)
	return htmlx.El("span", htmlx.A("title", tip), htmlx.Text(label))
}

// markIdentifier is BaseDecorator::Fields#mark_invalid_identifiers.
func (b *Builder) markIdentifier(v string) template.HTML {
	typ, idPart, ok := strings.Cut(v, ":")
	if !ok {
		return htmlx.Text(v)
	}
	if id := pubid.Create(idPart, typ); id != nil && id.Valid() {
		return htmlx.Text(id.String())
	}
	tip := strings.ReplaceAll(b.term("fields", "invalid_id"), "%{TYPE}", strings.ToUpper(typ))
	tip = strings.ReplaceAll(tip, "%{type}", typ)
	return htmlx.El("span", htmlx.A("class", "invalid", "title", tip), htmlx.Text(v))
}

// typeClasses are the value-type classes of render_pair.
func typeClasses(f Field, enum bool) []string {
	if f.Name == "dc_title" {
		return nil
	}
	var cs []string
	if f.Array {
		cs = append(cs, "multi", "array")
	} else if !enum {
		switch f.Type {
		case "textarea":
			cs = append(cs, "textbox")
		case "number":
			cs = append(cs, "numeric")
		case "json":
			cs = append(cs, "hierarchy")
		default:
			cs = append(cs, f.Type)
		}
	}
	if enum {
		cs = append(cs, "enum")
	}
	return cs
}

// helpNormalize is HelpHelper#help_normalize for the topics used here.
func helpNormalize(topic, sub string) (string, string) {
	if topic == "upload" && sub == "repository" {
		return "upload", "repo_step"
	}
	return topic, sub
}

// renderPair is BaseDecorator::List#render_pair (SearchDecorator: nothing
// for a blank value).
func (b *Builder) renderPair(p pair) template.HTML {
	if blankValue(p.value) {
		return ""
	}
	f := p.field
	base := ModelHTMLID(f.Name)
	if p.fieldAttr != "" {
		base = ModelHTMLID(p.fieldAttr)
	}
	idBase := base
	if f.Name == "emma_repository" {
		idBase = "Emma" + base
	}
	id := func(kind string) string {
		s := kind + "-" + idBase
		if p.index != "" {
			s += "-" + p.index
		}
		return s
	}
	content, dv, enum := b.formatValue(f, p.value, p.noFmt)
	if p.label != "" {
		enum = false
	}
	classes := []string{"field-" + base}
	if p.label == "" {
		classes = append(classes, typeClasses(f, enum)...)
	}
	if p.pos > 0 {
		classes = append(classes, "pos-"+strconv.Itoa(p.pos))
	}
	if p.row > 0 {
		classes = append(classes, "row-"+strconv.Itoa(p.row))
	}
	classes = append(classes, p.classes...)
	cls := strings.Join(classes, " ")
	fieldAttr := f.Name
	if p.fieldAttr != "" {
		fieldAttr = p.fieldAttr
	}
	tooltip := f.Tooltip
	if f.Name == "dc_title" || p.label != "" {
		tooltip = ""
	}
	common := func(kind string) htmlx.Attrs {
		var a htmlx.Attrs
		if p.hasRawAll {
			a = a.Set("data-raw-value", p.rawAll)
		}
		a = a.Set("class", kind+" "+cls)
		a = append(a, p.data...)
		return a.Set("data-field", fieldAttr)
	}
	labelID := id("label")
	labelHTML := p.label
	if labelHTML == "" {
		labelHTML = htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label))
		if len(f.Help) > 0 {
			help := append([]string{}, f.Help...)
			if f.Name == "emma_retrievalLink" && p.helpRepo != "" {
				help[len(help)-1] = p.helpRepo
			}
			topic, sub := help[0], ""
			if len(help) > 1 {
				sub = help[1]
			}
			topic, sub = helpNormalize(topic, sub)
			labelHTML += renderTempl(layoutHelpPopup(b, topic, sub))
		}
	}
	la := common("label").Set("id", labelID)
	if !p.wrap && tooltip != "" {
		la = la.Set("title", tooltip)
	}
	va := common("value").Set("id", id("value"))
	if !p.wrap && tooltip != "" {
		va = va.Set("title", tooltip)
	}
	if dv != "" && !p.hasRawAll {
		va = va.Set("data-raw-value", dv)
	}
	va = va.Set("aria-describedby", labelID)
	parts := htmlx.Cat(htmlx.El("div", la, labelHTML), htmlx.El("div", va, content))
	if !p.wrap {
		return parts
	}
	wa := common("pair").Set("id", id("pair"))
	if tooltip != "" {
		wa = wa.Set("title", tooltip)
	}
	wa = wa.Set("aria-labelledby", labelID)
	return htmlx.El("div", wa, parts)
}

func blankValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []string:
		for _, s := range x {
			if strings.TrimSpace(s) != "" {
				return false
			}
		}
		return true
	case template.HTML:
		return x == ""
	}
	return false
}

// MetadataPairs renders EMMA metadata as label/value pairs with the search
// field configuration (the :emma_data hierarchy of an Upload rendered by
// BaseDecorator::List#render_pair): fields in names order, blank values
// skipped, positions counted over the rendered pairs, ids suffixed with
// index. Values are string, []string or bool.
func (b *Builder) MetadataPairs(names []string, get func(string) any, index string) template.HTML {
	var parts []template.HTML
	pos := 0
	for _, name := range names {
		v := get(name)
		if blankValue(v) {
			continue
		}
		f, _ := b.Fields.Get(name)
		pos++
		parts = append(parts, b.renderPair(pair{field: f, value: v, index: index, pos: pos}))
	}
	return htmlx.Join("\n", parts...)
}

// EnumLabel returns the label of an enumeration value.
func (b *Builder) EnumLabel(typ, value string) string {
	l, _ := b.Enums.Label(typ, value)
	return l
}
