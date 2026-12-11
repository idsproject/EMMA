// Package layout builds the application page layout (app/views/layouts/
// application.html.erb, modal.html.erb and their partials): the view model
// computed from configuration and the request, and the templ components
// that render it.
//
// The markup keeps every element id, class, data-* attribute and nesting
// relationship listed in go/docs/selectors/1.md; other details follow WCAG
// 2.2 AA rather than the Rails markup.
package layout

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/web"
)

// Link is an anchor or (when Href is empty) a span.
type Link struct {
	Label   string
	Href    string
	Title   string
	Classes string
	// Method is a rails-ujs data-method ("put", "delete").
	Method string
	// External opens in a new window (LinkHelper#external_link).
	External bool
	// Hidden marks the link as not currently presented.
	Hidden bool
}

// NavLink is one entry of the navigation bar.
type NavLink struct {
	Link
	SeparatorClasses string
	SeparatorHidden  bool
	Current          bool
}

// DevControls is the developer control panel in the navigation bar.
type DevControls struct {
	LabelID  string
	Label    string
	Controls []Link
}

// HelpPopup is an inline help popup (HelpHelper#help_popup).
type HelpPopup struct {
	ID          string
	ToggleTitle string
	Symbol      string
	PanelLabel  string
	CloseTitle  string
	CloseIcon   string
	CloseLabel  string
	Path        string
	AttrJSON    string
	Topic       string
	Placeholder string
	LeftGrab    bool
}

// Notice is the deployment notice in the banner.
type Notice struct {
	Title    string
	Text     string
	Before   string
	LinkText string
	LinkHref string
	After    string
}

// Banner is the top application header (layouts/_banner).
type Banner struct {
	LogoHref    string
	LogoTip     string
	LogoSrc     string
	LogoAlt     string
	Tagline     string
	Notice      *Notice
	UserName    string
	UserTip     string
	SignedIn    bool
	HelpPopup   *HelpPopup
	SessionLink Link
}

// FlashMessage is one flash message.
type FlashMessage struct {
	Type string
	Text template.HTML
}

// Role is the ARIA role of the message: "alert" for errors, "status" for
// notices (WCAG 4.1.3 Status Messages).
func (m FlashMessage) Role() string {
	if m.Type == "notice" {
		return "status"
	}
	return "alert"
}

// FlashView is the flash message container (layouts/_flash).
type FlashView struct {
	Classes  string
	Messages []FlashMessage
	// CloserLabel is the accessible name of each message's close button
	// (en.emma.term.popup.close.label), applied by flash.js.
	CloserLabel string
}

// FooterItem is one label/value pair of the footer table.
type FooterItem struct {
	Key     string
	Label   string
	Link    *Link
	Content string
	Classes string
}

// DebugRow is one row of a debug table.
type DebugRow struct {
	Key   string
	Value string
}

// Debug is the session debugging section of the footer (layouts/_debug).
type Debug struct {
	RestoreAvailability *Link
	Session             []DebugRow
	Client              []DebugRow
}

// PageControls are the controller/action links of layouts/_page_controls.
type PageControls struct {
	Label   string
	LabelID string
	// Anchor is the id of the controls ("<action>-page-controls").
	Anchor string
	Links  []Link
}

// SkipNav is the hidden "skip navigation" menu (layouts/_skip_nav).
type SkipNav struct {
	Label string
	Links []Link
}

// Analytics holds the Matomo tracking elements, when enabled.
type Analytics struct {
	TrackerURL string
	ScriptURL  string
	Site       string
	NoJSImage  string
}

// Head holds the <head> contents.
type Head struct {
	Title        string
	Description  string
	CSRFParam    string
	CSRFToken    string
	Favicon      string
	Stylesheets  []string
	AppCSS       string
	AppJS        string
	AssetsScript string
	// Scripts are additional external scripts (async, deferred).
	Scripts []string
}

// Page is the complete view model of a laid-out page.
type Page struct {
	Lang           string
	Modal          bool
	BodyClasses    string
	Head           Head
	FirstOperation bool
	Banner         Banner
	NavLinks       []NavLink
	DevControls    *DevControls
	PageControls   *PageControls
	Flash          FlashView
	Footer         []FooterItem
	Debug          *Debug
	ScrollTitle    string
	ScrollSymbol   string
	SkipNav        SkipNav
	Search         template.HTML
	Analytics      *Analytics
	Content        templ.Component
	// Modals are the page modal popups placed after the footer
	// (LayoutHelper::Overlay#page_modals).
	Modals template.HTML
}

var reCSSUnsafe = regexp.MustCompile(`[^a-zA-Z_0-9-]`)

// PageClasses returns LayoutHelper::PageClasses#default_page_classes for a
// controller/action ("health-run_state health run_state"), plus "modal".
func PageClasses(rt web.Route, modal bool, extra ...string) string {
	var items []string
	c, a := rt.Controller, rt.Action
	if c != "" && a != "" {
		items = append(items, c+"-"+a)
	}
	if c != "" {
		items = append(items, c)
	}
	if a != "" {
		items = append(items, a)
	}
	if modal {
		items = append(items, "modal")
	}
	items = append(items, extra...)
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, it := range items {
		it = reCSSUnsafe.ReplaceAllString(it, "_")
		if it != "" && !seen[it] {
			seen[it] = true
			out = append(out, it)
		}
	}
	return strings.Join(out, " ")
}

// MetaTitle formats the page <title> (HeadHelper::PageTitle
// #emit_page_meta_title): "<title> | <suffix>", unless the title already
// ends with the suffix.
func MetaTitle(title, prefix, suffix string) string {
	title = squish(title)
	var parts []string
	if !strings.HasPrefix(title, prefix) {
		parts = append(parts, prefix)
	}
	parts = append(parts, title)
	if !strings.HasSuffix(title, suffix) {
		parts = append(parts, "| "+suffix)
	}
	return squish(strings.Join(parts, " "))
}

// MetaDescription prefixes the description (HeadHelper::MetaTags).
func MetaDescription(desc, prefix string) string {
	desc = squish(desc)
	if prefix == "" || strings.HasPrefix(desc, prefix) {
		return desc
	}
	if !strings.HasSuffix(prefix, " ") {
		prefix += " - "
	}
	return prefix + desc
}

func squish(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// randomID is LayoutHelper#css_randomize: base plus 8 uppercase hex digits.
func randomID(base string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return base + "-" + strings.ToUpper(hex.EncodeToString(b[:]))
}

func itoa(i int) string { return strconv.Itoa(i) }

// SessionPublicID derives the SESSION_ID script setting from the session
// token. The Rails layout exposed the session id itself; the Go layout
// exposes a one-way hash of it so the HttpOnly session cookie value never
// reaches page JavaScript.
func SessionPublicID(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:16])
}

// withQuery returns the request path with a query parameter changed
// (used for developer controls).
func withQuery(r *http.Request, key, value string) string {
	q := url.Values{}
	for k, v := range r.URL.Query() {
		if k == "limit" {
			continue
		}
		q[k] = v
	}
	q.Set(key, value)
	return r.URL.Path + "?" + q.Encode()
}

// linkAttrs returns the non-empty attributes of a link (LinkHelper#make_link
// and #external_link).
func linkAttrs(l Link) templ.Attributes {
	attrs := templ.Attributes{}
	if l.External {
		attrs["target"] = "_blank"
		attrs["rel"] = "noopener"
	}
	if l.Classes != "" {
		attrs["class"] = l.Classes
	}
	if l.Title != "" {
		attrs["title"] = l.Title
	}
	if l.Method != "" {
		attrs["rel"] = "nofollow"
		attrs["data-method"] = l.Method
	}
	return attrs
}
