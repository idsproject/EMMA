// Package search translates the EMMA Unified Search records
// (app/records/search/**): Search::Record::MetadataRecord with its field
// normalizations, Search::Message::SearchRecordList, the title-level
// aggregation of Search::Record::TitleRecord and
// Search::Message::SearchTitleList, and their JSON/XML serializations.
package search

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Kind is the value kind of a MetadataRecord field, which decides its
// default value and serialization.
type Kind int

// Field kinds.
const (
	// KindString is a single string (default "").
	KindString Kind = iota
	// KindDate is an IsoDay (default nil).
	KindDate
	// KindYear is an IsoYear (default nil).
	KindYear
	// KindBool is a Boolean (default nil).
	KindBool
	// KindList is a collection (default []).
	KindList
	// KindIDList is a PublicationIdentifier collection (nil when empty after
	// normalization).
	KindIDList
)

// FieldDef is one MetadataRecord schema field.
type FieldDef struct {
	Name string
	Kind Kind
}

// Schema is the Search::Record::MetadataRecord schema in declaration order
// (emma_recordId, emma_titleId, MetadataCommonRecord, bib_*).
var Schema = []FieldDef{
	{"emma_recordId", KindString},
	{"emma_titleId", KindString},
	{"emma_repository", KindString},
	{"emma_collection", KindList},
	{"emma_repositoryRecordId", KindString},
	{"emma_retrievalLink", KindString},
	{"emma_webPageLink", KindString},
	{"emma_lastRemediationDate", KindDate},
	{"emma_sortDate", KindDate},
	{"emma_repositoryUpdateDate", KindDate},
	{"emma_repositoryMetadataUpdateDate", KindDate},
	{"emma_publicationDate", KindDate},
	{"emma_lastRemediationNote", KindString},
	{"emma_version", KindString},
	{"emma_formatVersion", KindString},
	{"emma_formatFeature", KindList},
	{"dc_title", KindString},
	{"dc_creator", KindList},
	{"dc_identifier", KindIDList},
	{"dc_publisher", KindString},
	{"dc_relation", KindIDList},
	{"dc_language", KindList},
	{"dc_rights", KindString},
	{"dc_description", KindString},
	{"dc_format", KindString},
	{"dc_type", KindString},
	{"dc_subject", KindList},
	{"dcterms_dateAccepted", KindDate},
	{"dcterms_dateCopyright", KindYear},
	{"s_accessibilityFeature", KindList},
	{"s_accessibilityControl", KindList},
	{"s_accessibilityHazard", KindList},
	{"s_accessibilityAPI", KindList},
	{"s_accessibilitySummary", KindString},
	{"s_accessMode", KindList},
	{"s_accessModeSufficient", KindList},
	{"rem_source", KindString},
	{"rem_metadataSource", KindList},
	{"rem_remediatedBy", KindList},
	{"rem_complete", KindBool},
	{"rem_coverage", KindString},
	{"rem_remediatedAspects", KindList},
	{"rem_textQuality", KindString},
	{"rem_status", KindString},
	{"rem_remediationDate", KindDate},
	{"rem_comments", KindString},
	{"rem_remediationComments", KindString},
	{"bib_series", KindString},
	{"bib_seriesType", KindString},
	{"bib_seriesPosition", KindString},
}

var schemaIndex = func() map[string]int {
	m := map[string]int{}
	for i, f := range Schema {
		m[f.Name] = i
	}
	return m
}()

// KindOf returns the kind of a schema field (ok false for other names).
func KindOf(name string) (Kind, bool) {
	i, ok := schemaIndex[name]
	if !ok {
		return 0, false
	}
	return Schema[i].Kind, true
}

// sortedFields are the schema field names in sorted order (Api::Record
// #field_names, the order of Model#to_h).
var sortedFields = func() []string {
	names := make([]string, len(Schema))
	for i, f := range Schema {
		names[i] = f.Name
	}
	sort.Strings(names)
	return names
}()

// Value is one field value: nil (not set), a string, a []string or a bool.
type Value = any

// Record is one Search::Record::MetadataRecord.
type Record struct {
	vals []Value
}

// NewRecord returns a record with the defaults a deserialized Rails record
// has: "" for strings, [] for collections, nil otherwise.
func NewRecord() *Record {
	r := &Record{vals: make([]Value, len(Schema))}
	for i, f := range Schema {
		switch f.Kind {
		case KindString:
			r.vals[i] = ""
		case KindList, KindIDList:
			r.vals[i] = []string{}
		}
	}
	return r
}

// NewEmptyRecord is a MetadataRecord built from no data
// (Search::Message::SearchRecord.new(nil)): collections are nil and
// rem_complete is false.
func NewEmptyRecord() *Record {
	r := &Record{vals: make([]Value, len(Schema))}
	for i, f := range Schema {
		if f.Kind == KindString {
			r.vals[i] = ""
		}
	}
	r.Set("emma_repository", nil)
	r.Set("emma_retrievalLink", nil)
	r.Set("emma_webPageLink", nil)
	r.Set("rem_complete", false)
	return r
}

// Clone returns a copy (`rec.dup`).
func (r *Record) Clone() *Record {
	c := &Record{vals: make([]Value, len(r.vals))}
	for i, v := range r.vals {
		if l, ok := v.([]string); ok {
			v = append([]string{}, l...)
		}
		c.vals[i] = v
	}
	return c
}

// Get returns the raw value of a field (nil if unset or unknown).
func (r *Record) Get(name string) Value {
	i, ok := schemaIndex[name]
	if !ok || r == nil {
		return nil
	}
	return r.vals[i]
}

// Set assigns a field; nil clears it.
func (r *Record) Set(name string, v Value) {
	if i, ok := schemaIndex[name]; ok {
		r.vals[i] = v
	}
}

// Str returns a single-valued field as a string ("" if unset).
func (r *Record) Str(name string) string {
	switch v := r.Get(name).(type) {
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	}
	return ""
}

// List returns a field as a list (a single value as a one-element list).
func (r *Record) List(name string) []string {
	switch v := r.Get(name).(type) {
	case []string:
		return v
	case string:
		if v != "" {
			return []string{v}
		}
	}
	return nil
}

// Bool returns rem_complete (nil if unset).
func (r *Record) Bool(name string) *bool {
	if b, ok := r.Get(name).(bool); ok {
		return &b
	}
	return nil
}

// Blank reports a Ruby-blank value (nil, "", whitespace, empty list).
func Blank(v Value) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []string:
		return len(x) == 0
	}
	return false
}

// RecordID is emma_recordId (TitleMethods#identifier).
func (r *Record) RecordID() string { return r.Str("emma_recordId") }

var reDate = regexp.MustCompile(`^(\d{4})(-(\d{1,2})(-(\d{1,2}))?)?`)

// IsoDay is IsoDay.cast(v).to_s for the forms the index produces: a date
// (time part dropped) or a year ("1958" → "1958-01-01"); "" otherwise.
func IsoDay(v string) string {
	m := reDate.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return ""
	}
	month, day := "01", "01"
	if m[3] != "" {
		month = pad2(m[3])
	}
	if m[5] != "" {
		day = pad2(m[5])
	}
	return m[1] + "-" + month + "-" + day
}

func pad2(s string) string {
	if len(s) < 2 {
		return "0" + s
	}
	return s
}

// IsoYear is IsoYear.cast(v).to_s ("" if no year).
func IsoYear(v string) string {
	m := reDate.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return ""
	}
	return m[1]
}

// decodeValue converts one JSON field of an index record.
func decodeValue(kind Kind, raw json.RawMessage) Value {
	var any_ any
	if err := json.Unmarshal(raw, &any_); err != nil || any_ == nil {
		switch kind {
		case KindString:
			return ""
		case KindList, KindIDList:
			return []string{}
		}
		return nil
	}
	scalar := func(x any) string {
		switch s := x.(type) {
		case string:
			return s
		case bool:
			if s {
				return "true"
			}
			return "false"
		case float64:
			return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%f", s), "0"), ".")
		}
		return ""
	}
	switch kind {
	case KindList, KindIDList:
		out := []string{}
		switch x := any_.(type) {
		case []any:
			for _, e := range x {
				if s := scalar(e); s != "" {
					out = append(out, s)
				}
			}
		default:
			if s := scalar(x); s != "" {
				out = append(out, s)
			}
		}
		return out
	case KindBool:
		switch x := any_.(type) {
		case bool:
			return x
		case string:
			switch strings.ToLower(strings.TrimSpace(x)) {
			case "true", "yes", "1":
				return true
			case "false", "no", "0":
				return false
			}
		}
		return nil
	case KindDate:
		if s := IsoDay(scalar(first(any_))); s != "" {
			return s
		}
		return nil
	case KindYear:
		if s := IsoYear(scalar(first(any_))); s != "" {
			return s
		}
		return nil
	}
	return scalar(first(any_))
}

func first(v any) any {
	if l, ok := v.([]any); ok {
		if len(l) == 0 {
			return nil
		}
		return l[0]
	}
	return v
}

// DecodeRecords parses the Search API response (a JSON array of metadata
// records) into records with Rails defaults; unknown fields are ignored.
func DecodeRecords(body []byte) ([]*Record, error) {
	var raw []map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode search records: %w", err)
	}
	out := make([]*Record, 0, len(raw))
	for _, m := range raw {
		r := NewRecord()
		for i, f := range Schema {
			if v, ok := m[f.Name]; ok {
				r.vals[i] = decodeValue(f.Kind, v)
			}
		}
		out = append(out, r)
	}
	return out, nil
}
