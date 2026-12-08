package model

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/views/layout"
)

// EmptyValue is BaseDecorator::EMPTY_VALUE (EN DASH), shown for blank
// enrollment fields.
const EmptyValue = "\u2013"

// Value is the rendered value of one field of a record.
type Value struct {
	// Text is the display text.
	Text string
	// Items are the entries of a multi-valued field (rendered as
	// `<div class="item item-N">`).
	Items []string
	// Raw is the data-raw-value of enumeration and model fields.
	Raw    string
	HasRaw bool
	// Form is the value of the form control.
	Form string
}

// Record is one model instance for display.
type Record interface {
	// ID is the record id (0 for a new record).
	ID() int64
	// Value returns the display and form values of a field.
	Value(f Field) Value
	// Subject is the authorization subject of the record.
	Subject() authz.Subject
}

// Heading is LayoutHelper#page_heading: the page h1 with an optional count
// (BaseDecorator::List#table_label_with_count) and help popup.
type Heading struct {
	Title string
	// Count, when set, is rendered as "(<span class="total-count">N</span> total)".
	Count *int
	Unit  string
	Help  *layout.HelpPopup
}

// Text is a page text section (description, directions, notes, alert).
type Text struct {
	Class string
	// Type is the `type` attribute of an alert section.
	Type string
	Text string
	HTML bool
}

// Column is one table column.
type Column struct {
	Field string
	Label string
}

// ControlIcon is one of the row control icons (page._generic.control_icons).
type ControlIcon struct {
	Action    string
	Icon      string
	Tooltip   string
	Href      string
	Invisible bool
}

// Cell is one table cell.
type Cell struct {
	Field     string
	Base      string
	TypeClass string
	Title     string
	Value     Value
	Icons     []ControlIcon
}

// Table is BaseCollectionDecorator::Table#render_table.
type Table struct {
	Model   string
	Caption string
	Columns []Column
	Rows    [][]Cell
	Total   int
	Path    string
}

// Pair is one label/value pair of a details list.
type Pair struct {
	Field Field
	Base  string
	Value Value
	Pos   int
	// Row is the " row-N" class suffix of list rows (delete page).
	Row string
}

// Builder computes model page view models for one controller.
type Builder struct {
	Config *Config
	Layout *layout.Builder
	// Model is the authorization model name ("org", "enrollment").
	Model string
	// Blank is the text of a blank field (EnrollmentDecorator shows
	// EMPTY_VALUE; OrgDecorator shows nothing).
	Blank string
	// Extra adds administrator-only fields to details lists and forms (the
	// IDS member columns of orgs, section 4b.7).
	Extra func(viewer *auth.Identity) []Field
}

// Store returns the locale store.
func (b *Builder) Store() *i18n.Store { return b.Config.Store }

func (b *Builder) value(rec Record, f Field) Value {
	v := rec.Value(f)
	if v.Text == "" && len(v.Items) == 0 && b.Blank != "" && !f.Model() {
		v.Text = b.Blank
	}
	return v
}

// ControlIcons returns the show/edit/delete icons for a row; icons the
// viewer is not authorized to use are marked invisible.
func (b *Builder) ControlIcons(viewer *auth.Identity, rec Record) []ControlIcon {
	s := b.Store()
	cfg, _ := s.Lookup("emma.page._generic.control_icons")
	icons, _ := cfg.(map[string]any)
	unit := b.Config.Unit("brief")
	sid := strconv.FormatInt(rec.ID(), 10)
	var out []ControlIcon
	for _, action := range []string{"show", "edit", "delete"} {
		m, _ := icons[action].(map[string]any)
		icon, _ := m["icon"].(string)
		tip, _ := m["tooltip"].(string)
		out = append(out, ControlIcon{
			Action:    action,
			Icon:      icon,
			Tooltip:   i18n.Interpolate(tip, map[string]any{"item": unit}),
			Href:      "/" + b.Config.Controller + "/" + action + "/" + sid,
			Invisible: !viewer.Can(action, rec.Subject()),
		})
	}
	return out
}

// NewTable builds the model table for records.
func (b *Builder) NewTable(viewer *auth.Identity, recs []Record, path, caption string) Table {
	fields := b.Config.TableFields(viewer)
	t := Table{Model: b.Config.Controller, Total: len(recs), Path: path, Caption: caption}
	t.Columns = append(t.Columns, Column{Field: "actions", Label: "Actions"})
	for _, f := range fields {
		t.Columns = append(t.Columns, Column{Field: f.Name, Label: f.Label})
	}
	for _, rec := range recs {
		cells := []Cell{{Field: "actions", Base: "Actions", Icons: b.ControlIcons(viewer, rec)}}
		for _, f := range fields {
			cells = append(cells, Cell{Field: f.Name, Base: Base(f.Name), TypeClass: f.TypeClass(), Title: f.Tooltip, Value: b.value(rec, f)})
		}
		t.Rows = append(t.Rows, cells)
	}
	return t
}

// NewPairs builds the details list (BaseDecorator::List#details) for an
// action; row is the list row number of the delete page (0 for none).
func (b *Builder) NewPairs(viewer *auth.Identity, rec Record, action string, row int) []Pair {
	fields := b.Config.ShowFields(viewer, action)
	if b.Extra != nil {
		fields = append(fields, b.Extra(viewer)...)
	}
	var out []Pair
	for i, f := range fields {
		p := Pair{Field: f, Base: Base(f.Name), Value: b.value(rec, f), Pos: i + 1}
		if row > 0 {
			p.Row = " row-" + strconv.Itoa(row)
		}
		out = append(out, p)
	}
	return out
}

// Texts returns the description/directions/notes sections of an action.
func (b *Builder) Texts(action string, args map[string]any, kinds ...string) []Text {
	s := b.Store()
	if len(kinds) == 0 {
		kinds = []string{"description", "directions", "notes"}
	}
	var out []Text
	for _, kind := range kinds {
		if v := s.ConfigPageString(args, b.Config.Controller, "action", action, kind+"_html"); v != "" {
			out = append(out, Text{Class: kind, Text: v, HTML: true})
		} else if v := s.ConfigPageString(args, b.Config.Controller, "action", action, kind); v != "" {
			out = append(out, Text{Class: kind, Text: v})
		}
	}
	return out
}

// Alert is LayoutHelper::PageSections#page_alert_section for a key of the
// action configuration (e.g. "enroll_production").
func (b *Builder) Alert(action, key string, args map[string]any) *Text {
	s := b.Store()
	if v := s.ConfigPageString(args, b.Config.Controller, "action", action, key+"_html"); v != "" {
		return &Text{Class: "alert " + key, Type: key, Text: v, HTML: true}
	}
	if v := s.ConfigPageString(args, b.Config.Controller, "action", action, key); v != "" {
		return &Text{Class: "alert " + key, Type: key, Text: v}
	}
	return nil
}

// ActionLinks is BaseDecorator::Links#action_list: the
// page.<ctrl>.action_links entries the viewer may use; on a non-menu page
// the "another" entry (same base action as the current page) comes first.
func (b *Builder) ActionLinks(viewer *auth.Identity, current string) []layout.Link {
	s := b.Store()
	ctrl := b.Config.Controller
	another := s.ConfigTerm(nil, "another")
	var out []layout.Link
	first := -1
	for _, action := range s.Keys("emma.page." + ctrl + ".action_links") {
		if action == current && strings.HasPrefix(current, "list_") {
			continue
		}
		if !viewer.Can(action, authz.ModelSubject(b.Model)) {
			continue
		}
		raw := s.ConfigPageString(nil, ctrl, "action_links", action, "label")
		if raw == "" {
			continue
		}
		an := indefiniteArticle(raw)
		if baseAction(action) == baseAction(current) {
			an = another
			if first < 0 {
				first = len(out)
			}
		}
		href := "/" + ctrl + "/" + action
		if action == "index" {
			href = "/" + ctrl
		}
		out = append(out, layout.Link{
			Label:   i18n.Interpolate(raw, map[string]any{"an": an}),
			Href:    href,
			Title:   s.ConfigPageString(nil, ctrl, "action", action, "tooltip"),
			Classes: "control",
		})
	}
	if first >= 0 {
		link := out[first]
		out = append(out[:first], out[first+1:]...)
		if !strings.HasSuffix(current, "_select") {
			out = append([]layout.Link{link}, out...)
		}
	}
	return out
}

// indefiniteArticle is Emma::Common::FormatMethods#indefinite_article for
// the word that follows "%{an}" in a label ("an" before a vowel).
func indefiniteArticle(label string) string {
	_, rest, ok := strings.Cut(label, "%{an}")
	if !ok {
		rest = label
	}
	rest = strings.TrimSpace(rest)
	if rest != "" && strings.ContainsRune("AEIOUaeiou", rune(rest[0])) {
		return "an"
	}
	return "a"
}

// baseAction strips "_select" / "_current" (Paginator#base_action).
func baseAction(action string) string {
	action = strings.TrimSuffix(action, "_select")
	action = strings.TrimSuffix(action, "_current")
	return action
}

// PageControls is LayoutHelper::PageControls for the controller.
func (b *Builder) PageControls(viewer *auth.Identity, action string) *layout.PageControls {
	if viewer == nil {
		return nil
	}
	s := b.Store()
	ctrl := b.Config.Controller
	actions, _ := s.Lookup("emma.page." + ctrl + ".page_controls.actions")
	list, _ := actions.([]any)
	base := baseAction(action)
	var links []layout.Link
	for _, item := range list {
		c, act, label := ctrl, "", ""
		switch v := item.(type) {
		case string:
			act = v
		case map[string]any:
			if x, ok := v["ctrlr"].(string); ok {
				c = x
			}
			if x, ok := v["controller"].(string); ok {
				c = x
			}
			act, _ = v["action"].(string)
			label, _ = v["label"].(string)
		}
		if act == "" {
			continue
		}
		model := b.Model
		if c != ctrl {
			model = c
			if c == "account" {
				model = authz.User
			}
		}
		if !viewer.Can(act, authz.ModelSubject(model)) {
			continue
		}
		if role := s.ConfigPageString(nil, c, "action", act, "role"); role != "" && !viewer.HasRole(role) {
			continue
		}
		if label == "" {
			label = s.ConfigPageString(nil, c, "action", act, "label")
		}
		tip := s.ConfigPageString(nil, c, "action", act, "tooltip")
		classes := "control"
		if c == ctrl && baseAction(act) == base {
			classes += " current"
		}
		path := "/" + c + "/" + act
		if act == "index" {
			path = "/" + c
		}
		links = append(links, layout.Link{Label: label, Href: path, Title: tip, Classes: classes})
	}
	if len(links) == 0 {
		return nil
	}
	return &layout.PageControls{
		Label:  s.ConfigPageString(nil, ctrl, "page_controls", "label"),
		Anchor: action + "-page-controls",
		Links:  links,
	}
}

// Option is a menu entry.
type Option struct {
	Value    string
	Label    string
	Selected bool
}

// MenuPage is layouts/_menu_page for the select pages.
type MenuPage struct {
	Heading Heading
	Texts   []Text
	Action  string // form action path
	MenuID  string
	Label   string
	Prompt  string
	Options []Option
	Actions []layout.Link
}

// SelectedItem is one record on the delete page (<ctrl>/_selected).
type SelectedItem struct {
	Title   string
	PanelID string
	Row     int
	ListID  string
	Pairs   []Pair
	Columns int
}

// DeletePage is app/views/<ctrl>/delete.html.erb.
type DeletePage struct {
	Model     string
	Heading   Heading
	Texts     []Text
	Items     []SelectedItem
	Notes     []Text
	Action    string
	CSRFToken string
	Submit    string
	SubmitTip string
	Forbidden bool
	Cancel    string
	CancelTip string
	CancelURL string
}

// IndexPage is app/views/<ctrl>/index.html.erb.
type IndexPage struct {
	Heading Heading
	Texts   []Text
	Table   Table
	Notes   []Text
	Actions []layout.Link
}

// ShowPage is app/views/<ctrl>/show.html.erb with <ctrl>/_details.
type ShowPage struct {
	Model   string
	Heading Heading
	Texts   []Text
	Pairs   []Pair
	// After is rendered after the details (the org users section, the
	// enrollment finalize button).
	After   templ.Component
	Notes   []Text
	Actions []layout.Link
}
