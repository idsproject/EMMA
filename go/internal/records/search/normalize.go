package search

import (
	"regexp"
	"slices"

	"github.com/idsproject/emma/internal/records/pubid"
)

// maxIdentifiers is Api::Shared::IdentifierMethods::MAX_IDENTIFIERS.
const maxIdentifiers = 4

var reIADownload = regexp.MustCompile(`^https?://archive\.org/download/`)

// setPresence is CommonMethods#set_field_value! on a record: a blank value
// clears the field.
func (r *Record) setPresence(name string, v Value) {
	if Blank(v) {
		v = nil
	}
	r.Set(name, v)
}

// Normalize is Search::Shared::TransformMethods#normalize_data_fields!:
// generated retrieval and title links, normalized identifiers, dc_relation
// without the standard identifiers, and copyright/publication dates filled
// from each other.
func (rs *Repositories) Normalize(r *Record) {
	// normalize_download_url!
	link := r.Str("emma_retrievalLink")
	if reIADownload.MatchString(link) {
		link = ""
	}
	if Blank(link) {
		gen, _ := rs.GenerateDownloadURL(r)
		r.setPresence("emma_retrievalLink", gen)
	}
	// normalize_title_url!
	if Blank(r.Get("emma_webPageLink")) {
		gen, _ := rs.GenerateTitleURL(r)
		r.setPresence("emma_webPageLink", gen)
	}
	// normalize_identifier_fields!
	for _, field := range []string{"dc_relation", "dc_identifier"} {
		values := r.List(field)
		if len(values) > maxIdentifiers {
			values = values[:maxIdentifiers]
		}
		r.setPresence(field, NormalizeIdentifiers(values))
	}
	// clean_dc_relation!
	var related []string
	std := r.List("dc_identifier")
	for _, v := range r.List("dc_relation") {
		if !slices.Contains(std, v) {
			related = append(related, v)
		}
	}
	r.setPresence("dc_relation", related)
	// normalize_title_dates!
	cpr, pub := r.Str("dcterms_dateCopyright"), r.Str("emma_publicationDate")
	switch {
	case cpr != "" && pub != "":
	case cpr != "":
		if day := IsoDay(cpr); day != "" {
			r.Set("emma_publicationDate", day)
		}
	case pub != "":
		if year := IsoYear(pub); year != "" {
			r.Set("dcterms_dateCopyright", year)
		}
	}
}

// NormalizeIdentifiers is IdentifierMethods#normalize_identifiers: every
// standard identifier in the values (valid or not) as "type:value", without
// duplicates.
func NormalizeIdentifiers(values []string) []string {
	out := []string{}
	for _, s := range pubid.Split(values...) {
		id := pubid.Cast(s, true)
		if id == nil {
			continue
		}
		if v := id.String(); !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
