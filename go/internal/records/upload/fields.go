// Package upload holds the Upload record logic that is independent of the
// database: the field configuration of en.emma.record.upload (as adjusted
// by en.emma.page.upload.display_fields, i.e. Model.configuration_fields
// (:upload)), the EMMA metadata (:emma_data) parsing and merging rules of
// Record::EmmaData, submission ids (Record::EmmaIdentification), the
// workflow state groups (Upload::WorkflowMethods) and labels
// (Upload::RenderMethods).
package upload

import (
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// Field is the configuration of one Upload field (or nested file_data /
// emma_data field).
type Field struct {
	Name        string
	Label       string
	Type        string
	Min         int
	Max         *int // nil: unbounded
	Tooltip     string
	Placeholder string
	Origin      string
	Role        string
	// Category is the field category ("bibliographic", "remediation").
	Category string
	Help        []string
	Notes       string
	NotesHTML   string
	Ignored     bool
	Required    bool
	ReadOnly    bool
	Array       bool
	// Only / Except are the :cond action lists.
	Only   []string
	Except []string
	// Fields are the nested fields of a "json" field.
	Fields []*Field

	explicit map[string]bool
	hasMax   bool
	typed    bool
}

// Field returns a nested field by name.
func (f *Field) Field(name string) *Field {
	for _, c := range f.Fields {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// JSON reports a hierarchical field.
func (f *Field) JSON() bool { return f.Type == "json" }

// Visible reports whether the field applies to an action (:cond).
func (f *Field) Visible(action string) bool {
	if len(f.Only) > 0 && !contains(f.Only, action) {
		return false
	}
	return !contains(f.Except, action)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Config is the Upload field configuration.
type Config struct {
	// Fields are the top-level fields in display_fields order.
	Fields []*Field
	byName map[string]*Field
}

// Field returns a top-level field.
func (c *Config) Field(name string) *Field { return c.byName[name] }

// EmmaField returns the configuration of an emma_data field
// (Field.configuration_for(name, :upload)).
func (c *Config) EmmaField(name string) *Field {
	if ed := c.byName["emma_data"]; ed != nil {
		return ed.Field(name)
	}
	return nil
}

// EmmaFields are the emma_data fields in configuration order.
func (c *Config) EmmaFields() []*Field {
	if ed := c.byName["emma_data"]; ed != nil {
		return ed.Fields
	}
	return nil
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

func strs(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

var fieldKeys = map[string]bool{
	"min": true, "max": true, "label": true, "tooltip": true, "type": true, "origin": true, "role": true,
	"placeholder": true, "help": true, "notes": true, "notes_html": true, "ignored": true, "readonly": true,
	"cond": true, "required": true, "array": true, "field": true, "category": true,
}

// isField reports a field definition (a map holding field properties).
func isField(m map[string]any) bool {
	for k := range m {
		if fieldKeys[k] {
			return true
		}
	}
	return false
}

func newField(store *i18n.Store, path, name string, m map[string]any) *Field {
	f := &Field{Name: name, explicit: map[string]bool{}}
	f.apply(m)
	for _, k := range store.Keys(path) {
		if fieldKeys[k] {
			continue
		}
		if sub, ok := m[k].(map[string]any); ok && isField(sub) {
			f.Fields = append(f.Fields, newField(store, path+"."+k, k, sub))
		}
	}
	f.derive()
	return f
}

func (f *Field) apply(m map[string]any) {
	if v, ok := m["label"].(string); ok {
		f.Label = v
	}
	if v, ok := m["tooltip"].(string); ok {
		f.Tooltip = strings.TrimSpace(v)
	}
	if v, ok := m["placeholder"].(string); ok {
		f.Placeholder = v
	}
	if v, ok := m["type"].(string); ok && v != "" {
		f.Type = valueClass(v)
		f.typed = true
	}
	if v, ok := m["origin"].(string); ok {
		f.Origin = v
	}
	if v, ok := m["role"].(string); ok {
		f.Role = v
	}
	if v, ok := m["category"].(string); ok {
		f.Category = v
	}
	if v, ok := m["notes"].(string); ok {
		f.Notes = v
	}
	if v, ok := m["notes_html"].(string); ok {
		f.NotesHTML = v
	}
	if v, ok := m["help"]; ok {
		f.Help = strs(v)
	}
	if v, ok := toInt(m["min"]); ok {
		f.Min = v
	}
	if v, ok := m["max"]; ok {
		f.hasMax = true
		if n, ok := toInt(v); ok {
			f.Max = &n
		} else if v == nil {
			f.Max = nil
		}
	}
	for k, p := range map[string]*bool{"ignored": &f.Ignored, "readonly": &f.ReadOnly, "required": &f.Required, "array": &f.Array} {
		if v, ok := m[k].(bool); ok {
			*p = v
			f.explicit[k] = true
		}
	}
	if c, ok := m["cond"].(map[string]any); ok {
		f.Only = strs(c["only"])
		f.Except = strs(c["except"])
	}
}

// derive is Field::Property#finalize!: computed properties that were not
// given explicitly. Fields with nested fields get none.
func (f *Field) derive() {
	if f.Label == "" {
		f.Label = titleize(f.Name)
	}
	if len(f.Fields) > 0 {
		if f.Type == "" {
			f.Type = "json"
		}
		return
	}
	mx := 0
	if f.Max != nil {
		mx = *f.Max
	}
	if !f.explicit["ignored"] {
		f.Ignored = f.hasMax && f.Max != nil && mx <= 0
	}
	if !f.explicit["required"] {
		f.Required = f.Min > 0
	}
	if !f.explicit["readonly"] {
		f.ReadOnly = strings.ReplaceAll(f.Origin, "user", "") != ""
	}
	if !f.explicit["array"] {
		f.Array = (f.hasMax && f.Max == nil) || f.Min > 1 || mx > 1
	}
	if !f.typed {
		if f.Array {
			f.Type = "textarea"
		} else {
			f.Type = "text"
		}
	}
}

// valueClass is Field::Property#value_class for the type names used in
// the record configuration.
func valueClass(t string) string {
	if t == "boolean" {
		return "TrueFalse"
	}
	return t
}

func titleize(name string) string {
	parts := strings.Split(name, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// LoadConfig reads en.emma.record.upload with the overrides of
// en.emma.page.upload.display_fields.
func LoadConfig(store *i18n.Store) *Config {
	record, _ := store.Lookup("emma.record.upload")
	rm, _ := record.(map[string]any)
	c := &Config{byName: map[string]*Field{}}
	display, _ := store.Lookup("emma.page.upload.display_fields")
	list, _ := display.([]any)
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
		base, _ := rm[name].(map[string]any)
		if base == nil {
			continue
		}
		f := newField(store, "emma.record.upload."+name, name, base)
		if override != nil {
			f.apply(override)
			for k, v := range override {
				sub, ok := v.(map[string]any)
				if !ok {
					continue
				}
				if child := f.Field(k); child != nil {
					child.apply(sub)
					child.derive()
				}
			}
			f.derive()
		}
		c.Fields = append(c.Fields, f)
		c.byName[name] = f
	}
	// Model.configured_fields_for: without Upload::SELECT_REPO the "Source
	// Repository" menu is fixed.
	if repo := c.EmmaField("emma_repository"); repo != nil {
		repo.ReadOnly, repo.Origin = true, "system"
	}
	return c
}
