package upload

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/records/pubid"
	"github.com/idsproject/emma/internal/records/search"
)

// DeletedField is Emma::Constants::DELETED_FIELD: a value marking a field
// to be removed when metadata is merged.
const DeletedField = "\x7f\x7f"

// Meta is EMMA metadata (the parsed :emma_data column) as an ordered hash:
// keys keep their insertion order as Ruby Hash does, which determines the
// key order of the stored JSON.
//
// Values are string, []string, bool, json.Number or nil.
type Meta struct {
	keys []string
	vals map[string]any
}

// NewMeta returns empty metadata.
func NewMeta() *Meta { return &Meta{vals: map[string]any{}} }

// Keys returns the field names in order.
func (m *Meta) Keys() []string { return append([]string(nil), m.keys...) }

// Len is the number of fields.
func (m *Meta) Len() int {
	if m == nil {
		return 0
	}
	return len(m.keys)
}

// Has reports a field.
func (m *Meta) Has(k string) bool { _, ok := m.vals[k]; return ok }

// Get returns a field value.
func (m *Meta) Get(k string) any {
	if m == nil {
		return nil
	}
	return m.vals[k]
}

// Str returns a field as a string (the first element of a list).
func (m *Meta) Str(k string) string {
	switch v := m.Get(k).(type) {
	case string:
		return v
	case []string:
		if len(v) > 0 {
			return v[0]
		}
	case json.Number:
		return v.String()
	case bool:
		return fmt.Sprint(v)
	}
	return ""
}

// List returns a field as a list.
func (m *Meta) List(k string) []string {
	switch v := m.Get(k).(type) {
	case string:
		if v == "" {
			return nil
		}
		return []string{v}
	case []string:
		return v
	}
	return nil
}

// Set assigns a field (appended if new; position kept otherwise).
func (m *Meta) Set(k string, v any) {
	if _, ok := m.vals[k]; !ok {
		m.keys = append(m.keys, k)
	}
	m.vals[k] = v
}

// Delete removes a field.
func (m *Meta) Delete(k string) {
	if _, ok := m.vals[k]; !ok {
		return
	}
	delete(m.vals, k)
	m.keys = slices.DeleteFunc(m.keys, func(x string) bool { return x == k })
}

// Clone returns a copy.
func (m *Meta) Clone() *Meta {
	out := NewMeta()
	if m == nil {
		return out
	}
	for _, k := range m.keys {
		out.Set(k, m.vals[k])
	}
	return out
}

// Merge is Record::EmmaData#merge_metadata: Hash#merge followed by the
// removal of DELETED_FIELD values.
func (m *Meta) Merge(updates *Meta) *Meta {
	out := m.Clone()
	for _, k := range updates.Keys() {
		out.Set(k, updates.vals[k])
	}
	for _, k := range out.Keys() {
		if s, ok := out.vals[k].(string); ok && s == DeletedField {
			out.Delete(k)
		}
	}
	return out
}

// MarshalJSON writes the fields in order (Hash#to_json).
func (m *Meta) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range m.Keys() {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		vb, err := json.Marshal(m.vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// JSON returns the stored JSON text of the metadata.
func (m *Meta) JSON() string {
	b, _ := m.MarshalJSON()
	return string(b)
}

// DecodeMeta decodes a JSON object keeping its key order; non-object or
// invalid input gives nil.
func DecodeMeta(s string) *Meta {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil
	}
	m := NewMeta()
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil
		}
		k, _ := kt.(string)
		var raw any
		if err := dec.Decode(&raw); err != nil {
			return nil
		}
		m.Set(k, normalizeJSON(raw))
	}
	return m
}

// normalizeJSON converts a decoded JSON value to a Meta value.
func normalizeJSON(v any) any {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			switch s := e.(type) {
			case string:
				out = append(out, s)
			case nil:
			default:
				out = append(out, fmt.Sprint(s))
			}
		}
		return out
	case map[string]any:
		b, _ := json.Marshal(x)
		return string(b)
	}
	return v
}

var (
	reLineSep = regexp.MustCompile(`[|\t\n]+`)
	reSemi    = regexp.MustCompile(`;`)
)

func wrap(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		return []string{x}
	case []string:
		return x
	case bool:
		return []string{fmt.Sprint(x)}
	case json.Number:
		return []string{x.String()}
	}
	return []string{fmt.Sprint(v)}
}

func splitStrip(s string, sep *regexp.Regexp) []string {
	var out []string
	for _, p := range sep.Split(s, -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func compactStrip(vals []string) []string {
	var out []string
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// present is Object#present? for a Meta value.
func present(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(x) != ""
	case []string:
		return len(x) > 0
	case bool:
		return x
	}
	return true
}

// rejectBlanks is HashMethods#reject_blanks! for metadata values (false and
// numbers are kept).
func rejectBlanks(m *Meta) {
	for _, k := range m.Keys() {
		switch v := m.vals[k].(type) {
		case nil:
			m.Delete(k)
		case string:
			if strings.TrimSpace(v) == "" {
				m.Delete(k)
			}
		case []string:
			if c := compactStrip(v); len(c) == 0 {
				m.Delete(k)
			} else {
				m.vals[k] = removeBlankElems(v)
			}
		}
	}
}

func removeBlankElems(v []string) []string {
	var out []string
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// ParseEmmaData is Record::EmmaData#parse_emma_data: each field is
// normalized according to its upload field configuration (identifier lists
// split, booleans cast, text fields joined or split on ";" or lines), blank
// fields are dropped unless blanks is set, the result is sorted by field
// name and normalize_data_fields! is applied; DELETED_FIELD markers are
// appended at the end.
func (c *Config) ParseEmmaData(src *Meta, blanks bool) *Meta {
	if src == nil {
		return NewMeta()
	}
	data := src.Clone()
	if !blanks {
		rejectBlanks(data)
	}
	removed := NewMeta()
	for _, k := range data.Keys() {
		if s, ok := data.vals[k].(string); ok && s == DeletedField {
			removed.Set(k, DeletedField)
			data.Delete(k)
		}
	}
	type kv struct {
		k string
		v any
	}
	var out []kv
	for _, k := range data.Keys() {
		v := wrap(data.vals[k])
		var val any
		prop := c.EmmaField(k)
		array, typ := false, ""
		if prop != nil {
			array, typ = prop.Array, prop.Type
		}
		switch {
		case k == "dc_identifier" || k == "dc_relation":
			val = pubid.Split(v...)
			if !array {
				if l := val.([]string); len(l) > 0 {
					val = l[0]
				} else {
					val = nil
				}
			}
		case typ == "json":
			val = strings.TrimSpace(strings.Join(v, "\n"))
		case typ == "boolean" || typ == "TrueFalse":
			if len(v) == 0 {
				val = nil
			} else if b, ok := data.vals[k].(bool); ok {
				val = b
			} else {
				val = config.IsTrue(v[0])
			}
		case typ == "textarea" || typ == "text" || typ == "":
			join, sep := "\n", reLineSep
			if typ != "textarea" {
				join, sep = ";", reSemi
			}
			if array {
				val = splitStrip(strings.Join(v, join), sep)
			} else {
				val = strings.Join(compactStrip(v), join)
			}
		default:
			val = splitStrip(strings.Join(v, "\n"), reLineSep)
			if !array {
				if l := val.([]string); len(l) > 0 {
					val = l[0]
				} else {
					val = nil
				}
			}
		}
		if l, ok := val.([]string); ok && l == nil {
			val = []string{}
		}
		if _, isBool := val.(bool); blanks || present(val) || isBool {
			out = append(out, kv{k, val})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].k < out[j].k })
	result := NewMeta()
	for _, e := range out {
		result.Set(e.k, e.v)
	}
	NormalizeDataFields(result)
	for _, k := range removed.Keys() {
		result.Set(k, DeletedField)
	}
	return result
}

// setFieldValue is Api::Shared::CommonMethods#set_field_value! on a hash:
// a blank value deletes the field.
func setFieldValue(m *Meta, k string, v any) {
	if present(v) {
		m.Set(k, v)
	} else {
		m.Delete(k)
	}
}

// NormalizeDataFields is Api::Shared::TransformMethods#normalize_data_fields!
// on a hash: identifier fields normalized (at most MAX_IDENTIFIERS each),
// standard identifiers removed from dc_relation, and copyright/publication
// dates filled from each other. (RENAMED_FIELDS is empty, so
// api_transitions! does nothing.)
func NormalizeDataFields(m *Meta) {
	for _, k := range []string{"dc_relation", "dc_identifier"} {
		vals := wrap(m.Get(k))
		if len(vals) > 4 {
			vals = vals[:4]
		}
		if !m.Has(k) {
			continue
		}
		setFieldValue(m, k, nonEmpty(search.NormalizeIdentifiers(vals)))
	}
	std := wrap(m.Get("dc_identifier"))
	var related []string
	for _, r := range wrap(m.Get("dc_relation")) {
		if !slices.Contains(std, r) {
			related = append(related, r)
		}
	}
	setFieldValue(m, "dc_relation", nonEmpty(related))
	cpr, pub := m.Str("dcterms_dateCopyright"), m.Str("emma_publicationDate")
	if !present(m.Get("dcterms_dateCopyright")) {
		cpr = ""
	}
	if !present(m.Get("emma_publicationDate")) {
		pub = ""
	}
	switch {
	case cpr != "" && pub != "":
	case cpr != "":
		setFieldValue(m, "emma_publicationDate", search.IsoDay(cpr))
	case pub != "":
		setFieldValue(m, "dcterms_dateCopyright", search.IsoYear(pub))
	}
}

func nonEmpty(v []string) any {
	if len(v) == 0 {
		return nil
	}
	return v
}
