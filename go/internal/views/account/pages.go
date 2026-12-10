package account

import (
	"github.com/a-h/templ"
	"strings"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/views/layout"
)

// Heading is LayoutHelper#page_heading: the page h1 with an optional count
// (BaseDecorator::List#table_label_with_count) and help popup.
type Heading struct {
	Title string
	// Count, when set, is rendered as "(<span class="total-count">N</span> total)".
	Count *int
	Unit  string
	Help  *layout.HelpPopup
}

// Text is a page text section (description, directions, notes).
type Text struct {
	Class string
	Text  string
	HTML  bool
}

// Column is one table column.
type Column struct {
	Field string
	Label string
}

// Cell is one table cell.
type Cell struct {
	Field     string
	Base      string
	TypeClass string
	Text      string
	Title     string
	Raw       string
	HasRaw    bool
	Icons     []ControlIcon
}

// Table is BaseCollectionDecorator::Table#render_table for accounts.
type Table struct {
	Caption string
	Columns []Column
	Rows    [][]Cell
	Total   int
	Path    string
}

// Pair is one label/value pair of a details list.
type Pair struct {
	Field  Field
	Base   string
	Text   string
	Raw    string
	HasRaw bool
	Pos    int
}

// IndexPage is app/views/account/index.html.erb.
type IndexPage struct {
	Heading Heading
	Texts   []Text
	Table   Table
	Actions []layout.Link
}

// ShowPage is app/views/account/show.html.erb (with account/_details).
type ShowPage struct {
	Heading Heading
	Texts   []Text
	Details string
	Pairs   []Pair
	// After is rendered after the details (the uploads section).
	After   templ.Component
	Actions []layout.Link
}

// Builder computes account view models.
type Builder struct {
	Config *Config
	Layout *layout.Builder
	// MinPassword and MaxPassword are MINIMUM_PASSWORD_LENGTH and
	// MAXIMUM_PASSWORD_LENGTH (0 means no limit).
	MinPassword int
	MaxPassword int
}

// tableCells returns the row cells for r.
func (b *Builder) tableCells(r Row, fields []Field, icons []ControlIcon) []Cell {
	cells := []Cell{{Field: "actions", Base: "Actions", Icons: icons}}
	for _, f := range fields {
		c := Cell{Field: f.Name, Base: Base(f.Name), TypeClass: f.TypeClass(), Title: f.Tooltip, Text: b.Config.DisplayValue(r, f)}
		if f.Enum() {
			c.Raw, c.HasRaw = r.RawValue(f.Name), true
		} else if f.Model() {
			c.Raw, c.HasRaw = r.RawValue(f.Name), true
		}
		cells = append(cells, c)
	}
	return cells
}

// NewTable builds the account table for rows.
func (b *Builder) NewTable(viewer *auth.Identity, rows []Row, path string) Table {
	fields := b.Config.ShowFields(viewer)
	t := Table{Total: len(rows), Path: path, Caption: b.Config.PageTitle("index", "")}
	t.Columns = append(t.Columns, Column{Field: "actions", Label: "Actions"})
	for _, f := range fields {
		t.Columns = append(t.Columns, Column{Field: f.Name, Label: f.Label})
	}
	for _, r := range rows {
		rec := r
		icons := b.Config.ControlIcons(r.User.ID, func(action string) bool {
			return viewer.Can(action, RecordSubject(rec.User))
		})
		t.Rows = append(t.Rows, b.tableCells(r, fields, icons))
	}
	return t
}

// NewPairs builds the details list (BaseDecorator::List#details).
func (b *Builder) NewPairs(viewer *auth.Identity, r Row) []Pair {
	var out []Pair
	for i, f := range b.Config.ShowFields(viewer) {
		p := Pair{Field: f, Base: Base(f.Name), Text: b.Config.DisplayValue(r, f), Pos: i + 1}
		if f.Enum() || f.Model() {
			p.Raw, p.HasRaw = r.RawValue(f.Name), true
		}
		out = append(out, p)
	}
	return out
}

// ActionLinks is BaseDecorator::Links#action_list for the account pages:
// the page.account.action_links entries the viewer may use.
func (b *Builder) ActionLinks(viewer *auth.Identity, current string) []layout.Link {
	s := b.Config.Store
	type entry struct{ action, path, ability string }
	entries := []entry{
		{"new", "/account/new", "new"},
		{"edit", "/account/edit", "edit"},
		{"delete", "/account/delete", "delete"},
		{"list_all", "/account/list_all", "list_all"},
		{"list_org", "/account/list_org", "list_org"},
	}
	base := baseAction(current)
	var out []layout.Link
	for _, e := range entries {
		if e.action == current {
			continue
		}
		if !viewer.Can(e.ability, ModelSubject()) {
			continue
		}
		if role := s.ConfigPageString(nil, "account", "action", e.action, "role"); role != "" && !viewer.HasRole(role) {
			continue
		}
		an := "a"
		if e.action == base {
			an = s.ConfigTerm(nil, "another")
		}
		label := s.ConfigPageString(map[string]any{"an": an}, "account", "action_links", e.action, "label")
		if label == "" {
			continue
		}
		out = append(out, layout.Link{
			Label:   label,
			Href:    e.path,
			Title:   s.ConfigPageString(nil, "account", "action", e.action, "tooltip"),
			Classes: "control",
		})
	}
	return out
}

// baseAction strips "_select" / "_current" (Paginator#base_action).
func baseAction(action string) string {
	action = strings.TrimSuffix(action, "_select")
	action = strings.TrimSuffix(action, "_current")
	return action
}

// PageControls is LayoutHelper::PageControls for the account controller.
func (b *Builder) PageControls(viewer *auth.Identity, action string) *layout.PageControls {
	if viewer == nil {
		return nil
	}
	s := b.Config.Store
	actions, _ := s.Lookup("emma.page.account.page_controls.actions")
	list, _ := actions.([]any)
	subject := RecordSubject(viewer.User)
	base := baseAction(action)
	var links []layout.Link
	for _, item := range list {
		ctrl, act, label := "account", "", ""
		switch v := item.(type) {
		case string:
			act = v
		case map[string]any:
			ctrl, _ = v["controller"].(string)
			act, _ = v["action"].(string)
			label, _ = v["label"].(string)
		}
		if act == "" {
			continue
		}
		if !viewer.Can(act, subject) {
			continue
		}
		cfgCtrl := ctrl
		if role := s.ConfigPageString(nil, cfgCtrl, "action", act, "role"); role != "" && !viewer.HasRole(role) {
			continue
		}
		if label == "" {
			label = s.ConfigPageString(nil, cfgCtrl, "action", act, "label")
		}
		tip := s.ConfigPageString(nil, cfgCtrl, "action", act, "tooltip")
		classes := "control"
		if ctrl == "account" && baseAction(act) == base {
			classes += " current"
		}
		path := "/" + ctrl + "/" + act
		links = append(links, layout.Link{Label: label, Href: path, Title: tip, Classes: classes})
	}
	if len(links) == 0 {
		return nil
	}
	return &layout.PageControls{
		Label:  s.ConfigPageString(nil, "account", "page_controls", "label"),
		Anchor: action + "-page-controls",
		Links:  links,
	}
}

// Texts returns the description/directions/notes sections of an action.
func (b *Builder) Texts(action string) []Text {
	s := b.Config.Store
	var out []Text
	for _, kind := range []string{"description", "directions", "notes"} {
		if v := s.ConfigPageString(nil, "account", "action", action, kind+"_html"); v != "" {
			out = append(out, Text{Class: kind, Text: v, HTML: true})
		} else if v := s.ConfigPageString(nil, "account", "action", action, kind); v != "" {
			out = append(out, Text{Class: kind, Text: v})
		}
	}
	return out
}

// ModelSubject is the authorization subject for all accounts (User).
func ModelSubject() authz.Subject { return authz.ModelSubject(authz.User) }

// RecordSubject is the authorization subject for one account.
func RecordSubject(u *data.User) authz.Subject {
	return authz.RecordSubject(authz.UserRecord{ID: u.ID, OrgID: u.OrgID})
}
