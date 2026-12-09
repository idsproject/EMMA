// Package search renders the EMMA Unified Search pages: the SearchDecorator /
// SearchesDecorator / SearchTitleDecorator / SearchRecordDecorator output
// (result lists, title hierarchies, retrieval links, pagination) and the
// header search bar and filters (LayoutHelper::SearchBar,
// LayoutHelper::SearchFilters), as HTML fragments for the templ pages.
package search

import (
	"slices"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// Field is the configuration of one search record field
// (Model.configuration_fields(:search)[:index][field]).
type Field struct {
	Name    string
	Label   string
	Tooltip string
	// Type is "text", "textarea", "date", "url" or an enumeration name.
	Type    string
	Array   bool
	Help    []string
	Ignored bool
	Role    string
}

// Enum reports whether the field type is an enumeration (EnumType).
func (f Field) Enum() bool {
	switch f.Type {
	case "", "text", "textarea", "date", "url", "number", "json", "datetime", "time", "year", "check":
		return false
	}
	return true
}

// Fields are the search fields in configuration order.
type Fields struct {
	List   []Field
	byName map[string]int
}

// Get returns the configuration of a field (ok false if unconfigured).
func (fs *Fields) Get(name string) (Field, bool) {
	i, ok := fs.byName[name]
	if !ok {
		return Field{Name: name, Type: "text"}, false
	}
	return fs.List[i], true
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	}
	return 0, false
}

func stringList(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	case string:
		out = append(out, x)
	}
	return out
}

// LoadFields builds the search field configuration as
// Model.configured_fields_for(:search) does: each "en.emma.record.search"
// entry is the "en.emma.record.upload.emma_data" entry of the same name
// with the search properties (a string is a label) and then the page
// "display_fields" properties merged in.
func LoadFields(store *i18n.Store) *Fields {
	fs := &Fields{byName: map[string]int{}}
	base, _ := store.Lookup("emma.record.upload.emma_data")
	baseMap, _ := base.(map[string]any)
	display, _ := store.Lookup("emma.page.search.display_fields")
	displayMap, _ := display.(map[string]any)
	for _, name := range store.Keys("emma.record.search") {
		if strings.HasPrefix(name, "_") {
			continue
		}
		props := map[string]any{}
		if b, ok := baseMap[name].(map[string]any); ok {
			for k, v := range b {
				props[k] = v
			}
		}
		v, _ := store.Lookup("emma.record.search." + name)
		switch x := v.(type) {
		case string:
			props["label"] = x
		case map[string]any:
			for k, val := range x {
				props[k] = val
			}
		}
		if d, ok := displayMap[name].(map[string]any); ok {
			for k, val := range d {
				props[k] = val
			}
		}
		f := Field{Name: name}
		f.Label, _ = props["label"].(string)
		f.Tooltip, _ = props["tooltip"].(string)
		f.Tooltip = strings.TrimSpace(f.Tooltip)
		f.Type, _ = props["type"].(string)
		if f.Type == "" {
			f.Type = "text"
		}
		f.Role, _ = props["role"].(string)
		f.Help = stringList(props["help"])
		if name == "emma_repository" && len(f.Help) == 0 {
			// Model.configured_fields_for adds the repository help topic.
			f.Help = []string{"upload", "repository"}
		}
		maxV, hasMax := props["max"]
		if n, ok := toInt(maxV); ok {
			f.Array = n > 1
			f.Ignored = n == 0
		} else if hasMax && maxV == nil {
			f.Array = true
		}
		// Field normalization: multi-valued text is a textarea and a
		// boolean is a TrueFalse enumeration.
		switch {
		case f.Array && f.Type == "text":
			f.Type = "textarea"
		case f.Type == "boolean":
			f.Type = "TrueFalse"
		}
		if b, ok := props["ignored"].(bool); ok && b {
			f.Ignored = true
		}
		if f.Label == "" {
			f.Label = labelize(name)
		}
		fs.byName[name] = len(fs.List)
		fs.List = append(fs.List, f)
	}
	return fs
}

// labelize is a simple fallback label for unconfigured fields.
func labelize(name string) string {
	n := name
	for _, p := range fieldPrefixes {
		if s, ok := strings.CutPrefix(n, p); ok {
			n = s
			break
		}
	}
	if n == "" {
		return name
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

// fieldPrefixes are BaseDecorator::Fields::FIELD_PREFIX.
var fieldPrefixes = []string{"emma_", "dc_", "dcterms_", "s_", "rem_", "bib_"}

// ModelHTMLID is BaseDecorator::Fields#model_html_id: the field name
// without its schema prefix, camelized ("dc_title" → "Title").
func ModelHTMLID(name string) string {
	n := strings.TrimSpace(name)
	if !strings.HasSuffix(n, "_data") && !strings.HasSuffix(n, "_date") {
		for _, p := range fieldPrefixes {
			if s, ok := strings.CutPrefix(n, p); ok {
				n = s
				break
			}
		}
	}
	if n == "" {
		return "None"
	}
	return camelize(n)
}

// camelize is String#camelize for an identifier ("new_part" → "NewPart").
func camelize(s string) string {
	parts := strings.Split(s, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

// Enums are the enumeration labels of "en.emma.type.*" plus the active
// repositories (EmmaRepository) and languages (LanguageType).
type Enums struct {
	store  *i18n.Store
	labels map[string]map[string]string
	order  map[string][]string
}

// LoadEnums indexes every enumeration of the locale files.
func LoadEnums(store *i18n.Store, repoNames [][2]string) *Enums {
	e := &Enums{store: store, labels: map[string]map[string]string{}, order: map[string][]string{}}
	for _, group := range store.Keys("emma.type") {
		for _, typ := range store.Keys("emma.type." + group) {
			key := typ
			if group == "generic" && typ == "language" {
				key = "LanguageType"
			}
			m := map[string]string{}
			for _, v := range store.Keys("emma.type." + group + "." + typ) {
				if strings.HasPrefix(v, "_") {
					continue
				}
				raw, _ := store.Lookup("emma.type." + group + "." + typ + "." + v)
				switch x := raw.(type) {
				case string:
					m[v] = x
				case map[string]any:
					if l, ok := x["label"].(string); ok {
						m[v] = l
					}
				}
				if _, ok := m[v]; ok {
					e.order[key] = append(e.order[key], v)
				}
			}
			if len(m) > 0 {
				if _, dup := e.labels[key]; !dup {
					e.labels[key] = m
				}
			}
		}
	}
	m := map[string]string{}
	for _, p := range repoNames {
		m[p[0]] = p[1]
		e.order["EmmaRepository"] = append(e.order["EmmaRepository"], p[0])
	}
	e.labels["EmmaRepository"] = m
	return e
}

// Label returns the label of value in enumeration typ (ok false when the
// value is not a member, as EnumType.cast).
func (e *Enums) Label(typ, value string) (string, bool) {
	m := e.labels[typ]
	if l, ok := m[value]; ok {
		return l, true
	}
	return value, false
}

// Values returns the members of enumeration typ in order.
func (e *Enums) Values(typ string) []string { return e.order[typ] }

// Has reports whether value is a member of typ.
func (e *Enums) Has(typ, value string) bool {
	_, ok := e.labels[typ][value]
	return ok
}

// Pairs returns (value, label) pairs of typ in order.
func (e *Enums) Pairs(typ string) [][2]string {
	var out [][2]string
	for _, v := range e.order[typ] {
		out = append(out, [2]string{v, e.labels[typ][v]})
	}
	return out
}

// DefaultOf returns the "_default" value of an enumeration.
func (e *Enums) DefaultOf(group, typ string) string {
	v, _ := e.store.Lookup("emma.type." + group + "." + typ + "._default")
	s, _ := v.(string)
	return s
}

// contains is slices.Contains for strings.
func contains(list []string, s string) bool { return slices.Contains(list, s) }
