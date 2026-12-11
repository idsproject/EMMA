// Package manifest renders the ManifestController and ManifestItemController
// pages (app/views/manifest/**, app/views/manifest_item/** with
// ManifestDecorator, ManifestsDecorator, ManifestItemDecorator and
// ManifestItemsDecorator): the manifest lists, details and select menus,
// the bulk grid editor used by controllers/manifest-edit.js, the removal
// page, the submission (remit) page used by controllers/manifest-remit.js
// with the submission monitor modal (shared/submit-modal.js), the lookup
// modal (shared/lookup-modal.js) and the manifest item pages.
//
// The element ids, classes, data-* attributes, field names and nesting
// listed in go/docs/selectors/6.md are kept; other markup follows WCAG 2.2
// AA.
package manifest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"html/template"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/i18n"
	recmanifest "github.com/idsproject/emma/internal/records/manifest"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/views/search"
)

// Builder renders manifest pages.
type Builder struct {
	Store  *i18n.Store
	Layout *layout.Builder
	// Manifest and Item are the field configurations of the "manifest" and
	// "manifest_item" controllers (labels, tooltips, display fields).
	Manifest *model.Config
	Item     *model.Config
	// ItemCfg is the ManifestItem database field configuration.
	ItemCfg *recmanifest.Config
	// Search supplies the enumeration labels and menus.
	Search *search.Builder
	// Lookup reports whether any lookup service is enabled (the Lookup
	// buttons are rendered only then).
	Lookup bool
	// Test is EMMA_TEST_SIGN_IN (pagination test markers).
	Test bool
}

func renderTempl(c templ.Component) template.HTML {
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		return ""
	}
	return template.HTML(buf.String()) //nolint:gosec // templ output is escaped
}

// hexID is CssHelper#hex_rand (8 upper-case hex digits).
func hexID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

func (b *Builder) page(ctrl string, args map[string]any, path ...string) string {
	return b.Store.ConfigPageString(args, append([]string{ctrl}, path...)...)
}

func (b *Builder) term(args map[string]any, path ...string) string {
	return b.Store.ConfigTerm(args, path...)
}

// Title is the page title of an action (page.<ctrl>.action.<a>.title).
func (b *Builder) Title(ctrl, action string, args map[string]any) string {
	if t := b.page(ctrl, args, "action", action, "title"); t != "" {
		return t
	}
	return b.page(ctrl, args, "action", action, "label")
}

// Help is the help popup of an action.
func (b *Builder) Help(ctrl, action string) template.HTML {
	if ctrl == "manifest_item" {
		// There is no manifest_item help topic (the Rails toggle had no
		// usable name); the item pages use the bulk upload help.
		ctrl, action = "manifest", ""
	}
	return renderTempl(layout.HelpPopupView(b.Layout.HelpPopup(ctrl, action)))
}

// Heading is LayoutHelper#page_heading with the help popup.
func (b *Builder) Heading(ctrl, title, action string) template.HTML {
	return htmlx.El("div", htmlx.A("class", "heading and-help"),
		htmlx.El("h1", htmlx.A("class", "text"), htmlx.Text(title)), b.Help(ctrl, action))
}

// PlainHeading is a heading without help.
func PlainHeading(title string) template.HTML {
	return htmlx.El("h1", htmlx.A("class", "heading plain"), htmlx.Text(title))
}

// Texts are the description/directions/notes sections of an action.
func (b *Builder) Texts(ctrl, action string, args map[string]any, kinds ...string) template.HTML {
	var out []template.HTML
	for _, kind := range kinds {
		if v := b.page(ctrl, args, "action", action, kind+"_html"); v != "" {
			out = append(out, htmlx.El("div", htmlx.A("class", "page-text-section "+kind), template.HTML(v))) //nolint:gosec // configured HTML
		} else if v := b.page(ctrl, args, "action", action, kind); v != "" {
			inner := htmlx.El("p", nil, htmlx.Text(v))
			if kind == "directions" {
				inner = htmlx.El("h2", nil, htmlx.Text(v))
			}
			out = append(out, htmlx.El("div", htmlx.A("class", "page-text-section "+kind), inner))
		}
	}
	return htmlx.Join("\n", out...)
}

// FormatTime is the display form of a datetime value.
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

func rowClass(row int) string {
	if row <= 0 {
		return ""
	}
	return "row-" + itoa(row)
}
