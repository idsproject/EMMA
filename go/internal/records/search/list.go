package search

import (
	"sort"
	"strconv"
	"strings"
)

// ===========================================================================
// Search::Message::SearchTitleList
// ===========================================================================

// groupingLevels are TitleRecord::GROUPING_LEVELS.
var groupingLevels = [][]string{
	{"normalized_title"},
	{"emma_repository"},
	{"dc_creator", "dc_publisher", "emma_publicationDate"},
}

// criteria is SearchTitleList::GroupingCriteria (no grouping level uses
// identifier fields, so only the comparable values matter).
type criteria []string

func (c criteria) match(o criteria) bool {
	if strings.Join(c, "\x01") == strings.Join(o, "\x01") {
		return true
	}
	if len(c) == 0 || len(o) == 0 {
		return false
	}
	for i := range c {
		if c[i] == "" || i >= len(o) || o[i] == "" || c[i] == o[i] {
			continue
		}
		return false
	}
	return true
}

func groupValue(r *Record, field string) string {
	switch field {
	case "normalized_title":
		return comparable(NormalizedTitle(r))
	case "dc_creator":
		var vals []string
		for _, v := range r.List(field) {
			if c := comparable(v); c != "" {
				vals = append(vals, c)
			}
		}
		sort.Strings(vals)
		return strings.Join(vals, "\x00")
	}
	return comparable(r.Str(field))
}

func groupFields(r *Record, level int) criteria {
	c := criteria{}
	for _, f := range groupingLevels[level] {
		c = append(c, groupValue(r, f))
	}
	return c
}

// Aggregate is SearchTitleList#aggregate: the records grouped by title,
// repository and creator/publisher/date, each group a TitleRecord (groups in
// order of first appearance).
func (rs *Repositories) Aggregate(recs []*Record, canonical bool, productionHost string) []*TitleRecord {
	var out []*TitleRecord
	var rec func(group []*Record, level int)
	rec = func(group []*Record, level int) {
		if level == len(groupingLevels) {
			if t := rs.NewTitleRecord(group, canonical, productionHost); len(t.Records) > 0 {
				out = append(out, t)
			}
			return
		}
		var keys []criteria
		var groups [][]*Record
		for _, r := range group {
			c := groupFields(r, level)
			found := false
			for i, k := range keys {
				if k.match(c) {
					groups[i] = append(groups[i], r)
					found = true
					break
				}
			}
			if !found {
				keys = append(keys, c)
				groups = append(groups, []*Record{r})
			}
		}
		for _, g := range groups {
			rec(g, level+1)
		}
	}
	rec(recs, 0)
	return out
}

// ===========================================================================
// Serialization
// ===========================================================================

// RecordHash is Model#to_h for a MetadataRecord: every schema field in
// sorted order with its value (nil as null).
func RecordHash(r *Record) *Map {
	m := NewMap()
	for _, name := range sortedFields {
		m.Set(name, r.Get(name))
	}
	return m
}

// TitleHash is TitleRecord#to_h: the field hierarchy without blanks and the
// file-level records. With item, hierarchy entries and records are wrapped
// (XML). Records are written as RecordHash (the Rails JSON dumped each
// record object's instance variables; see TRANSLATION_PROGRESS slice 4).
func (t *TitleRecord) TitleHash(fh *FieldHierarchy, item bool) *Map {
	tree := RejectBlanks(t.FieldHierarchy(fh).Tree(item))
	recs := make([]any, 0, len(t.Records))
	for _, r := range t.Records {
		if item {
			recs = append(recs, NewMap().Set("record", r))
		} else {
			recs = append(recs, RecordHash(r))
		}
	}
	return NewMap().Set("fields", tree).Set("records", recs)
}

// escapeHTML is CGI.escape_html.
var escapeHTML = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

// MakeXML is SerializationHelper#make_xml: hashes become elements, arrays
// are joined with newlines, blank values are dropped and records are
// written with their own XML serializer. The result is "" for a blank item.
func MakeXML(item any) string {
	const sep = "\n"
	switch x := item.(type) {
	case nil:
		return ""
	case *Map:
		var parts []string
		for _, k := range x.keys {
			v := MakeXML(x.vals[k])
			if v == "" {
				continue
			}
			if strings.HasSuffix(v, ">") {
				v = sep + v + sep
			}
			parts = append(parts, "<"+k+">"+v+"</"+k+">")
		}
		return strings.Join(parts, sep)
	case []*Map:
		var parts []string
		for _, e := range x {
			if v := MakeXML(e); v != "" {
				parts = append(parts, v)
			}
		}
		return strings.Join(parts, sep)
	case []any:
		var parts []string
		for _, e := range x {
			if v := MakeXML(e); v != "" {
				parts = append(parts, v)
			}
		}
		return strings.Join(parts, sep)
	case []string:
		var parts []string
		for _, e := range x {
			if strings.TrimSpace(e) != "" {
				parts = append(parts, escapeHTML.Replace(e))
			}
		}
		return strings.Join(parts, sep)
	case *Record:
		return RecordXML(x)
	case string:
		if strings.TrimSpace(x) == "" {
			return ""
		}
		return escapeHTML.Replace(x)
	case bool:
		// make_xml uses value.presence: false is blank.
		if !x {
			return ""
		}
		return "true"
	case int:
		return strconv.Itoa(x)
	}
	return ""
}

// xmlText escapes element text as the representable/Nokogiri serializer.
var xmlText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// RecordXML is MetadataRecord#to_xml (representable): schema order, nil
// values omitted, empty strings as empty elements, collections as repeated
// elements.
func RecordXML(r *Record) string {
	var b strings.Builder
	b.WriteString(`<MetadataRecord xmlns="https://emma.lib.virginia.edu/schema" xmlns:xs="http://www.w3.org/2001/XMLSchema">` + "\n")
	for i, f := range Schema {
		switch v := r.vals[i].(type) {
		case string:
			if v == "" {
				b.WriteString("  <" + f.Name + "/>\n")
			} else {
				b.WriteString("  <" + f.Name + ">" + xmlText.Replace(v) + "</" + f.Name + ">\n")
			}
		case []string:
			for _, e := range v {
				b.WriteString("  <" + f.Name + ">" + xmlText.Replace(e) + "</" + f.Name + ">\n")
			}
		case bool:
			b.WriteString("  <" + f.Name + ">" + strconv.FormatBool(v) + "</" + f.Name + ">\n")
		}
	}
	b.WriteString("</MetadataRecord>")
	return b.String()
}
