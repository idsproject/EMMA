package lookup

import (
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"

	rec "github.com/idsproject/emma/internal/records/search"
)

// Fields is LookupService::Data::Item::FIELDS.
var Fields = []string{
	"dc_title", "dc_creator", "dc_identifier", "dc_subject", "dc_language", "dc_publisher", "dc_description",
	"bib_series", "bib_seriesType", "bib_seriesPosition", "emma_publicationDate", "dcterms_dateCopyright",
}

// Item is LookupService::Data::Item: the EMMA metadata of one result
// (blank values omitted).
type Item map[string]any

// Identifier is the first dc_identifier (the table key).
func (it Item) Identifier() string {
	switch v := it["dc_identifier"].(type) {
	case []string:
		if len(v) > 0 {
			return v[0]
		}
	case string:
		return v
	}
	return ""
}

// MarshalJSON writes the fields in Fields order.
func (it Item) MarshalJSON() ([]byte, error) {
	m := rec.NewMap()
	for _, f := range Fields {
		if v, ok := it[f]; ok && !blankValue(v) {
			m.Set(f, v)
		}
	}
	return json.Marshal(m)
}

func blankValue(v any) bool {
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

// set assigns a field unless blank (compact_blank).
func (it Item) set(field string, v any) {
	if l, ok := v.([]string); ok {
		var out []string
		for _, s := range l {
			if s = strings.TrimSpace(s); s != "" && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		v = out
	}
	if !blankValue(v) {
		it[field] = v
	}
}

// Data is LookupService::Data: identifier => items.
type Data struct {
	keys  []string
	table map[string][]Item
	// Diagnostic is the raw service data (extended responses).
	Diagnostic any
}

// NewData groups items by their first identifier (make_table).
func NewData(items []Item) *Data {
	d := &Data{table: map[string][]Item{}}
	for _, it := range items {
		if len(it) == 0 {
			continue
		}
		k := it.Identifier()
		if _, ok := d.table[k]; !ok {
			d.keys = append(d.keys, k)
		}
		d.table[k] = append(d.table[k], it)
	}
	return d
}

// Count is item_count.
func (d *Data) Count() int {
	n := 0
	for _, l := range d.table {
		n += len(l)
	}
	return n
}

// Items is item_values: identifier => [item].
func (d *Data) Items() *rec.Map {
	m := rec.NewMap()
	for _, k := range d.keys {
		m.Set(k, d.table[k])
	}
	return m
}

var (
	reFamilyGivenDates = regexp.MustCompile(`^([^,]+),\s*(.*?)[\s,;]+(\[.*\]|\(.*\)|\d+.*\d+|\d+-?)$`)
	reFamilyGiven      = regexp.MustCompile(`^([^,]+),\s*(.*)$`)
)

// fixNames is LookupService.fix_names ("Last, First" -> "First Last").
func fixNames(values []string) []string {
	out := make([]string, 0, len(values))
	for _, n := range values {
		if m := reFamilyGivenDates.FindStringSubmatch(n); m != nil {
			out = append(out, m[2]+" "+m[1]+", "+m[3])
		} else if m := reFamilyGiven.FindStringSubmatch(n); m != nil {
			out = append(out, m[2]+" "+m[1])
		} else {
			out = append(out, n)
		}
	}
	return out
}

// eliminateSubstrings is LookupService.eliminate_substrings: values whose
// normalized form is contained in a longer value are dropped.
func eliminateSubstrings(values []string) []string {
	type entry struct {
		i    int
		norm string
	}
	norm := make([]entry, len(values))
	for i, v := range values {
		norm[i] = entry{i, rec.Normalized(v)}
	}
	sort.SliceStable(norm, func(a, b int) bool { return len(norm[a].norm) > len(norm[b].norm) })
	drop := map[int]bool{}
	for a := range norm {
		for b := a + 1; b < len(norm); b++ {
			if strings.Contains(norm[a].norm, norm[b].norm) {
				drop[norm[b].i] = true
			}
		}
	}
	var out []string
	for i, v := range values {
		if !drop[i] {
			out = append(out, v)
		}
	}
	return out
}

func values(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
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

// Blend is LookupService.blend_data: the field values of all entries
// combined.
func Blend(entries []Item) *rec.Map {
	result := rec.NewMap()
	vals := map[string][]string{}
	for _, f := range Fields {
		var all []string
		for _, e := range entries {
			all = append(all, values(e[f])...)
		}
		if len(all) == 0 {
			continue
		}
		if f == "dc_creator" {
			all = fixNames(all)
		}
		vals[f] = eliminateSubstrings(all)
	}
	// normalize_dates!
	pub := vals["emma_publicationDate"]
	var pubYears, pubDays []string
	for _, d := range pub {
		if strings.HasSuffix(d, "-01-01") {
			pubYears = append(pubYears, d)
		} else {
			pubDays = append(pubDays, d)
		}
	}
	cpr := append([]string{}, vals["dcterms_dateCopyright"]...)
	for _, y := range pubYears {
		cpr = append(cpr, first4(y))
	}
	var keep []string
	for _, c := range cpr {
		remove := false
		for _, d := range pubDays {
			if c == first4(d) {
				remove = true
			}
		}
		if !remove && !slices.Contains(keep, c) {
			keep = append(keep, c)
		}
	}
	for _, f := range Fields {
		switch f {
		case "dcterms_dateCopyright":
			if v := scalarOrSorted(keep); v != nil {
				result.Set(f, v)
			}
		case "emma_publicationDate":
			if v := scalarOrSorted(pubDays); v != nil {
				result.Set(f, v)
			}
		default:
			l, ok := vals[f]
			if !ok {
				continue
			}
			if f == "dc_subject" {
				sort.SliceStable(l, func(a, b int) bool { return l[a] < l[b] })
			}
			result.Set(f, l)
		}
	}
	return result
}

func first4(s string) string {
	if len(s) < 4 {
		return s
	}
	return s[:4]
}

func scalarOrSorted(l []string) any {
	switch len(l) {
	case 0:
		return nil
	case 1:
		return l[0]
	}
	s := append([]string{}, l...)
	sort.Strings(s)
	return s
}

// MergeData is LookupService.merge_data: the worker results blended over
// the entries that match the requested identifiers (or identifiers that
// appear in more than one entry).
func MergeData(results []*Response, req *Request) *rec.Map {
	var entries []Item
	var allIDs []string
	for _, r := range results {
		if r == nil || r.Data == nil {
			continue
		}
		for _, k := range r.Data.keys {
			for _, e := range r.Data.table[k] {
				ids := values(e["dc_identifier"])
				if len(ids) == 0 {
					continue
				}
				allIDs = append(allIDs, ids...)
				entries = append(entries, e)
			}
		}
	}
	var matching []string
	if req != nil {
		matching = req.IDStrings()
	}
	if len(matching) == 0 {
		count := map[string]int{}
		for _, id := range allIDs {
			count[id]++
		}
		for _, id := range allIDs {
			if count[id] > 1 && !slices.Contains(matching, id) {
				matching = append(matching, id)
			}
		}
	}
	blend := rec.NewMap()
	if len(matching) > 0 {
		var keep []Item
		for _, e := range entries {
			for _, id := range values(e["dc_identifier"]) {
				if slices.Contains(matching, id) {
					keep = append(keep, e)
					break
				}
			}
		}
		if len(keep) > 0 {
			blend = Blend(keep)
		}
	}
	return rec.NewMap().Set("blend", blend)
}
