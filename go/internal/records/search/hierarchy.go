package search

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// Map is an insertion-ordered map (a Ruby Hash) whose values are string,
// []string, bool, *Map, []*Map or nil.
type Map struct {
	keys []string
	vals map[string]any
}

// NewMap returns an empty ordered map.
func NewMap() *Map { return &Map{vals: map[string]any{}} }

// Set assigns key (appending it if new).
func (m *Map) Set(key string, v any) *Map {
	if _, ok := m.vals[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.vals[key] = v
	return m
}

// Get returns the value of key.
func (m *Map) Get(key string) (any, bool) {
	if m == nil {
		return nil, false
	}
	v, ok := m.vals[key]
	return v, ok
}

// Keys returns the keys in order.
func (m *Map) Keys() []string {
	if m == nil {
		return nil
	}
	return m.keys
}

// Len returns the number of entries.
func (m *Map) Len() int {
	if m == nil {
		return 0
	}
	return len(m.keys)
}

// MarshalJSON writes the entries in order (ActiveSupport JSON escaping is
// applied by the caller's encoder).
func (m *Map) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range m.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		vb, err := json.Marshal(m.vals[k])
		if err != nil {
			return nil, err
		}
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// HierarchyNode is one level of "en.emma.page.search.field_hierarchy": either
// a list of fields or named sub-levels (in file order).
type HierarchyNode struct {
	Fields []string
	Keys   []string
	Sub    map[string]*HierarchyNode
}

// FieldHierarchy is TitleRecord::FIELD_HIERARCHY.
type FieldHierarchy struct {
	Root *HierarchyNode
	// Paths is TitleRecord::HIERARCHY_PATHS: each field's section path (the
	// last element of the Rails path, the position, is not needed).
	Paths map[string][]string
}

// LoadFieldHierarchy reads the field hierarchy from the locale files.
func LoadFieldHierarchy(store *i18n.Store) *FieldHierarchy {
	const base = "emma.page.search.field_hierarchy"
	fh := &FieldHierarchy{Paths: map[string][]string{}}
	var load func(key string, path []string) *HierarchyNode
	load = func(key string, path []string) *HierarchyNode {
		v, _ := store.Lookup(key)
		n := &HierarchyNode{Sub: map[string]*HierarchyNode{}}
		switch x := v.(type) {
		case []any:
			for _, f := range x {
				if s, ok := f.(string); ok {
					n.Fields = append(n.Fields, s)
					if _, seen := fh.Paths[s]; !seen || len(path) > 0 {
						fh.Paths[s] = append([]string{}, path...)
					}
				}
			}
		case map[string]any:
			for _, k := range store.Keys(key) {
				if strings.HasPrefix(k, "_") {
					continue
				}
				switch x[k].(type) {
				case []any, map[string]any:
					n.Keys = append(n.Keys, k)
					n.Sub[k] = load(key+"."+k, append(append([]string{}, path...), k))
				}
			}
		}
		return n
	}
	fh.Root = load(base, nil)
	return fh
}

// Node returns the hierarchy node at a path (nil if none).
func (fh *FieldHierarchy) Node(path ...string) *HierarchyNode {
	n := fh.Root
	for _, p := range path {
		if n == nil {
			return nil
		}
		n = n.Sub[p]
	}
	return n
}

// recordFields is TitleRecord#get_record_fields: the listed fields that have
// a non-nil value (ignored fields excluded).
func recordFields(r *Record, fields []string) *Map {
	m := NewMap()
	for _, f := range fields {
		if ignoredFields[f] {
			continue
		}
		if v := r.Get(f); v != nil {
			m.Set(f, v)
		}
	}
	return m
}

// getFields is TitleRecord#get_fields for a hierarchy section.
func (fh *FieldHierarchy) getFields(r *Record, path ...string) *Map {
	n := fh.Node(path...)
	if n == nil || r == nil {
		return NewMap()
	}
	if len(n.Keys) == 0 {
		return recordFields(r, n.Fields)
	}
	m := NewMap()
	for _, k := range n.Keys {
		sub := n.Sub[k]
		if len(sub.Keys) == 0 && sub.Fields != nil {
			m.Set(k, recordFields(r, sub.Fields))
		}
	}
	return m
}

// Part is one part of a title (TitleRecord#get_part_fields).
type Part struct {
	Position string
	Formats  []*Format
}

// Format is one format within a part.
type Format struct {
	Format string
	Files  []*File
}

// File is one file-level record within a format.
type File struct {
	Record *Record
	Fields *Map
}

// Hierarchy is TitleRecord#field_hierarchy.
type Hierarchy struct {
	Title *Map
	Parts []*Part
}

// FieldHierarchy is TitleRecord#field_hierarchy.
func (t *TitleRecord) FieldHierarchy(fh *FieldHierarchy) *Hierarchy {
	h := &Hierarchy{Title: fh.getFields(t.Exemplar, "title")}
	for _, g := range t.partGroups() {
		p := &Part{}
		if g.number != nil {
			p.Position = g.number.String()
		}
		for _, r := range g.recs {
			f := strings.TrimSpace(r.Str("dc_format"))
			var fmtEntry *Format
			for _, e := range p.Formats {
				if e.Format == f {
					fmtEntry = e
					break
				}
			}
			if fmtEntry == nil {
				fmtEntry = &Format{Format: f}
				p.Formats = append(p.Formats, fmtEntry)
			}
			fmtEntry.Files = append(fmtEntry.Files, &File{Record: r, Fields: fh.getFields(r, "parts", "formats", "files")})
		}
		h.Parts = append(h.Parts, p)
	}
	return h
}

// Tree returns the hierarchy as nested maps (TitleRecord#field_hierarchy as
// a Hash); with wrap, parts/formats/files entries are wrapped in
// {part: ...}/{format: ...}/{file: ...} (#wrap_array!).
func (h *Hierarchy) Tree(wrap bool) *Map {
	wrapped := func(name string, m *Map) *Map {
		if !wrap {
			return m
		}
		return NewMap().Set(name, m)
	}
	parts := []*Map{}
	for _, p := range h.Parts {
		formats := []*Map{}
		for _, f := range p.Formats {
			files := []*Map{}
			for _, file := range f.Files {
				files = append(files, wrapped("file", file.Fields))
			}
			var dcFormat any
			if f.Format != "" {
				dcFormat = f.Format
			}
			fm := NewMap().
				Set("bibliographic", NewMap().Set("dc_format", dcFormat)).
				Set("files", files)
			formats = append(formats, wrapped("format", fm))
		}
		pm := NewMap().
			Set("bibliographic", NewMap().Set("bib_seriesPosition", p.Position)).
			Set("formats", formats)
		parts = append(parts, wrapped("part", pm))
	}
	return NewMap().Set("title", h.Title).Set("parts", parts)
}

// RejectBlanks is Emma::Common#reject_blanks applied recursively: blank
// values (nil, "", [], {}) are removed.
func RejectBlanks(v any) any {
	switch x := v.(type) {
	case *Map:
		out := NewMap()
		for _, k := range x.keys {
			if r := RejectBlanks(x.vals[k]); !blankAny(r) {
				out.Set(k, r)
			}
		}
		return out
	case []*Map:
		out := []*Map{}
		for _, e := range x {
			if r, ok := RejectBlanks(e).(*Map); ok && r.Len() > 0 {
				out = append(out, r)
			}
		}
		return out
	case []string:
		out := []string{}
		for _, s := range x {
			if strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return v
}

func blankAny(v any) bool {
	switch x := v.(type) {
	case *Map:
		return x.Len() == 0
	case []*Map:
		return len(x) == 0
	}
	return Blank(v)
}
