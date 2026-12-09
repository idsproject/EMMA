package search

import (
	_ "embed"
	"strings"
)

// iso639Data is the ISO 639-2 code list published by the Library of
// Congress (ISO 639-2 Registration Authority), as shipped with the iso-639
// gem the Rails application used (lib/data/ISO-639-2_utf-8.txt):
// "alpha3-bibliographic|alpha3-terminologic|alpha2|English name|French name".
//
//go:embed data/ISO-639-2_utf-8.txt
var iso639Data string

type isoEntry struct {
	fields [5]string
}

var isoEntries, isoIndex = func() ([]isoEntry, map[string][]int) {
	var entries []isoEntry
	index := map[string][]int{}
	for _, line := range strings.Split(strings.TrimPrefix(iso639Data, "\ufeff"), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		var e isoEntry
		copy(e.fields[:], parts)
		i := len(entries)
		entries = append(entries, e)
		for _, f := range e.fields {
			d := strings.ToLower(f)
			words := strings.FieldsFunc(d, func(r rune) bool {
				return r == ' ' || r == '\t' || r == '(' || r == ')' || r == ',' || r == ';'
			})
			words = append(words, strings.Split(d, ";")...)
			for _, w := range words {
				if w != "" && (len(index[w]) == 0 || index[w][len(index[w])-1] != i) {
					index[w] = append(index[w], i)
				}
			}
		}
	}
	return entries, index
}()

// isoFindByCode is ISO_639.find_by_code.
func isoFindByCode(code string) *isoEntry {
	switch len(code) {
	case 3, 7:
		for i := range isoEntries {
			if isoEntries[i].fields[0] == code || isoEntries[i].fields[1] == code {
				return &isoEntries[i]
			}
		}
	case 2:
		for i := range isoEntries {
			if isoEntries[i].fields[2] != "" && isoEntries[i].fields[2] == code {
				return &isoEntries[i]
			}
		}
	}
	return nil
}

// isoCode is IsoLanguage::Methods#code: the bibliographic alpha-3 code for
// a code or English name ("" if none).
func isoCode(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	idx := isoIndex[v]
	switch {
	case len(idx) == 0:
		return ""
	case len(idx) == 1:
		return isoEntries[idx[0]].fields[0]
	}
	for _, i := range idx {
		e := isoEntries[i]
		if v == e.fields[0] {
			return e.fields[0]
		}
		for _, part := range strings.Split(strings.ToLower(e.fields[3]), ";") {
			if v == strings.TrimSpace(part) {
				return e.fields[0]
			}
		}
	}
	return ""
}

// Language is LanguageType cast with invalid: true: the normalized code, its
// label and whether it is a valid ISO 639 code.
func (e *Enums) Language(value string) (code, label string, valid bool) {
	code = strings.TrimSpace(value)
	if c := isoCode(code); c != "" {
		code = c
	}
	valid = isoFindByCode(code) != nil
	label, _ = e.Label("LanguageType", code)
	return code, label, valid
}
