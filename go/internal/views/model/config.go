// Package model renders the generic model pages that BaseDecorator and
// BaseCollectionDecorator produce for a database model controller (the
// "/org" and "/enrollment" pages): the model table, the details list, the
// model form, the select menus and the delete page.
//
// The field configuration comes from en.emma.record.<model> as adjusted by
// en.emma.page.<controller>.display_fields (and per-action display_fields).
// Element ids, classes, data-* attributes, field names and nesting listed in
// go/docs/selectors/3.md are kept; other details follow WCAG 2.2 AA.
package model

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/i18n"
)

// Field is the configuration of one record field.
type Field struct {
	Name    string
	Label   string
	Tooltip string
	// Type is "text", "number", "datetime", "textarea", "json", or a class
	// name: an enumeration ("MemberStatus", "AuthProvider") or a model
	// ("User").
	Type   string
	Min    int
	Max    int
	Multi  bool // max: ~ (multi-valued)
	Origin string
	Role   string
	// Ignored fields are never displayed (max: 0 or `ignored: true`).
	Ignored bool
	// Synthetic fields are computed (_synthetic).
	Synthetic bool
}

// Required is `min > 0`.
func (f Field) Required() bool { return f.Min > 0 }

// ReadOnly is `origin` other than "user".
func (f Field) ReadOnly() bool { return f.Origin != "" && f.Origin != "user" }

// Enum reports a menu-valued (EnumType) field.
func (f Field) Enum() bool { return f.Type == "MemberStatus" || f.Type == "AuthProvider" }

// Model reports a record-valued field (contact).
func (f Field) Model() bool { return f.Type == "User" || f.Type == "Org" }

// TypeClass is the CSS class of the field's value type.
func (f Field) TypeClass() string {
	switch {
	case f.Multi:
		return "multi array"
	case f.Type == "number":
		return "numeric"
	case f.Type == "textarea":
		return "textbox"
	case f.Type == "json":
		return "hierarchy"
	case f.Enum():
		return "enum"
	case f.Model():
		return "model"
	case f.Type == "":
		return "text"
	}
	return f.Type
}

// Base is BaseDecorator::Fields#model_html_id: the CamelCase field name
// ("short_name" -> "ShortName").
func Base(name string) string {
	var b strings.Builder
	for p := range strings.SplitSeq(name, "_") {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

// Titleize is ActiveSupport String#titleize for a field name.
func Titleize(name string) string {
	parts := strings.Split(name, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

func fieldFrom(name string, m map[string]any) Field {
	f := Field{Name: name}
	f.Label, _ = m["label"].(string)
	f.Tooltip, _ = m["tooltip"].(string)
	f.Type, _ = m["type"].(string)
	f.Origin, _ = m["origin"].(string)
	f.Role, _ = m["role"].(string)
	f.Min = toInt(m["min"])
	f.Max = toInt(m["max"])
	if v, ok := m["max"]; ok && v == nil {
		f.Multi = true
	}
	if v, ok := m["max"]; ok && v != nil && f.Max == 0 {
		f.Ignored = true
	}
	if b, ok := m["ignored"].(bool); ok && b {
		f.Ignored = true
	}
	return f
}

// Config is the field configuration of one controller.
type Config struct {
	Store *i18n.Store
	// Controller is the controller name ("org", "enrollment").
	Controller string
	// Fields are the page display_fields (in order).
	Fields []Field
	// actions holds per-action display_fields.
	actions map[string][]Field
	record  map[string]any
	synth   map[string]any
}

// LoadConfig reads the field configuration of controller (whose record
// configuration is en.emma.record.<controller>).
func LoadConfig(store *i18n.Store, controller string) *Config {
	c := &Config{Store: store, Controller: controller, actions: map[string][]Field{}}
	record, _ := store.Lookup("emma.record." + controller)
	c.record, _ = record.(map[string]any)
	c.synth, _ = c.record["_synthetic"].(map[string]any)
	display, _ := store.Lookup("emma.page." + controller + ".display_fields")
	c.Fields = c.fields(display)
	for _, action := range store.Keys("emma.page." + controller + ".action") {
		v, ok := store.Lookup("emma.page." + controller + ".action." + action + ".display_fields")
		if !ok {
			continue
		}
		if list := c.fields(v); len(list) > 0 {
			c.actions[action] = list
		}
	}
	return c
}

func (c *Config) fields(display any) []Field {
	list, _ := display.([]any)
	var out []Field
	for _, item := range list {
		var name string
		var override map[string]any
		switch v := item.(type) {
		case string:
			name = v
		case map[string]any:
			for k, o := range v {
				name = k
				override, _ = o.(map[string]any)
			}
		}
		if name == "" {
			continue
		}
		base, _ := c.record[name].(map[string]any)
		synthetic := false
		if base == nil {
			base, _ = c.synth[name].(map[string]any)
			synthetic = base != nil
		}
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range override {
			m[k] = v
		}
		f := fieldFrom(name, m)
		f.Synthetic = synthetic
		out = append(out, f)
	}
	return out
}

// Field returns the configuration of a field.
func (c *Config) Field(name string) (Field, bool) {
	for _, f := range c.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// visible reports whether the viewer may see the field
// (IdentityHelper#user_has_role? for the field's :role).
func visible(f Field, viewer *auth.Identity) bool {
	if f.Ignored {
		return false
	}
	if f.Role == "" {
		return true
	}
	return viewer.HasRole(f.Role)
}

// ShowFields are the fields of the details list for an action (the
// action's own display_fields if it has them).
func (c *Config) ShowFields(viewer *auth.Identity, action string) []Field {
	fields := c.Fields
	if list, ok := c.actions[action]; ok {
		fields = list
	}
	var out []Field
	for _, f := range fields {
		if visible(f, viewer) {
			out = append(out, f)
		}
	}
	return out
}

// TableFields are the columns of the model table.
func (c *Config) TableFields(viewer *auth.Identity) []Field {
	return c.ShowFields(viewer, "index")
}

// FormField is a form row candidate: the field and its row number
// (counted over every database field, visible or not, as
// BaseDecorator::Form#form_field_rows numbers them).
type FormField struct {
	Field
	Row int
}

// FormFields are the database fields of the model form for viewer.
func (c *Config) FormFields(viewer *auth.Identity) []FormField {
	var out []FormField
	row := 0
	for _, f := range c.Fields {
		if f.Synthetic || f.Ignored {
			continue
		}
		row++
		if visible(f, viewer) {
			out = append(out, FormField{Field: f, Row: row})
		}
	}
	return out
}

// PageTitle returns en.emma.page.<ctrl>.action.<action>.title with %{name}.
func (c *Config) PageTitle(action, name string) string {
	return c.Store.ConfigPageString(map[string]any{"name": name}, c.Controller, "action", action, "title")
}

// ActionText returns a string entry of en.emma.page.<ctrl>.action.<action>.
func (c *Config) ActionText(action string, key ...string) string {
	path := append([]string{c.Controller, "action", action}, key...)
	return c.Store.ConfigPageString(nil, path...)
}

// Unit returns en.emma.page.<ctrl>.unit.<kind> ("brief", "long").
func (c *Config) Unit(kind string) string {
	return c.Store.ConfigPageString(nil, c.Controller, "unit", kind)
}

// EnumLabel returns the label of an enumeration value (EnumType#label).
func EnumLabel(store *i18n.Store, typ, value string) string {
	if value == "" {
		return ""
	}
	if v, ok := store.Lookup(enumSection(typ) + "." + value + ".label"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	if v, ok := store.Lookup(enumSection(typ) + "." + value); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return value
}

func enumSection(typ string) string {
	return "emma.type.account." + typ
}

// EnumValues lists an enumeration's values in configuration order.
func EnumValues(store *i18n.Store, typ string) []string {
	var out []string
	for _, k := range store.Keys(enumSection(typ)) {
		if !strings.HasPrefix(k, "_") {
			out = append(out, k)
		}
	}
	return out
}

// Quoted is Ruby String#inspect for a label in page titles ("nil" for an
// item without a label).
func Quoted(s *string) string {
	if s == nil {
		return "nil"
	}
	return strconv.Quote(*s)
}

func itoa(i int) string { return strconv.Itoa(i) }

// cellClass returns the classes of a table cell ("short_name row-2 col-3").
func cellClass(field string, row, col, ncols int, firstRow bool) string {
	parts := []string{field}
	if row == 1 {
		parts = append(parts, "sortable")
	}
	if firstRow {
		parts = append(parts, "row-first")
	}
	parts = append(parts, fmt.Sprintf("row-%d", row), fmt.Sprintf("col-%d", col))
	if col == 1 {
		parts = append(parts, "col-first")
	}
	if col == ncols {
		parts = append(parts, "col-last")
	}
	return strings.Join(parts, " ")
}

// rowLast returns " row-last" for the last body row.
func rowLast(r, n int) string {
	if r == n-1 {
		return " row-last"
	}
	return ""
}

// hasStatus reports whether st includes s.
func hasStatus(st []string, s string) bool { return slices.Contains(st, s) }
