package schema

import (
	"regexp"
	"strings"
)

// RecordID forms the index record identifier "repo-rid-fmt[-version]"
// (Record::EmmaIdentification#record_id).
func RecordID(repository, repositoryRecordID, format, formatVersion string) string {
	id := repository + "-" + repositoryRecordID + "-" + format
	if formatVersion != "" {
		id += "-" + formatVersion
	}
	return id
}

// standardIDPrefixes are the PublicationIdentifier types that identify a
// title (app/types/{isbn,issn,oclc,lccn,doi}.rb), in title-id preference
// order.
var standardIDPrefixes = []string{"isbn", "issn", "oclc", "lccn", "doi"}

// identifierPrefixes are every PublicationIdentifier type
// (app/types/_publication_identifier.rb subclasses).
var identifierPrefixes = map[string]bool{
	"isbn": true, "issn": true, "oclc": true, "lccn": true, "doi": true, "upc": true,
}

var reLeadingZeros = regexp.MustCompile(`^0+`)

// NormalizeIdentifier returns the matching form of a "type:value"
// publication identifier and its bare value. The type prefix is
// lowercased; ISBN, ISSN and UPC values lose hyphens and spaces, OCLC values
// lose leading zeros (as SearchService::Common#get_parameters does) and the
// value is lowercased. prefix is empty when s has no known type prefix.
func NormalizeIdentifier(s string) (prefix, value string) {
	s = strings.TrimSpace(s)
	if p, v, ok := strings.Cut(s, ":"); ok && identifierPrefixes[strings.ToLower(strings.TrimSpace(p))] {
		prefix, s = strings.ToLower(strings.TrimSpace(p)), strings.TrimSpace(v)
	}
	value = strings.ToLower(s)
	switch prefix {
	case "isbn", "issn", "upc":
		value = strings.NewReplacer("-", "", " ", "").Replace(value)
	case "oclc":
		value = reLeadingZeros.ReplaceAllString(value, "")
	}
	return prefix, value
}

// IdentifierTerms returns the identifier match terms for a record: for each
// dc_identifier and dc_relation value, "type:value" (when typed) and the
// bare value.
func IdentifierTerms(r *Record) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, list := range [][]string{r.Identifier, r.Relation} {
		for _, id := range list {
			p, v := NormalizeIdentifier(id)
			if p != "" {
				add(p + ":" + v)
			}
			add(v)
		}
	}
	return out
}

// TitleID returns the title-level grouping identifier for a record: the
// first standard identifier (ISBN, ISSN, OCLC, LCCN, DOI order) in its
// normalized "type:value" form, or "repo-rid" when it has none.
func TitleID(r *Record) string {
	for _, want := range standardIDPrefixes {
		for _, id := range r.Identifier {
			if p, v := NormalizeIdentifier(id); p == want && v != "" {
				return p + ":" + v
			}
		}
	}
	return r.Repository + "-" + r.RepositoryRecordID
}

// DefaultSortDate is the value of emma_sortDate when the submitter did not
// give one: the first present of the remediation, repository update,
// publication and acceptance dates.
func DefaultSortDate(r *Record) string {
	for _, d := range []string{
		r.RemRemediationDate, r.LastRemediationDate, r.RepositoryUpdateDate,
		r.RepositoryMetadataUpdateDate, r.PublicationDate, r.DateAccepted,
	} {
		if d != "" {
			return d
		}
	}
	return ""
}

// LastRemediationDate is the date used by the lastRemediationDate filter
// and sort: rem_remediationDate (the value the Rails SearchPaginator sends
// as searchAfterValue), else emma_lastRemediationDate, which it replaces.
func LastRemediationDate(r *Record) string {
	if r.RemRemediationDate != "" {
		return r.RemRemediationDate
	}
	return r.LastRemediationDate
}

// Complete fills in the index-computed fields: emma_recordId, emma_titleId
// and (when absent) emma_sortDate.
func Complete(r *Record) {
	r.RecordID = RecordID(r.Repository, r.RepositoryRecordID, r.Format, r.FormatVersion)
	r.TitleID = TitleID(r)
	if r.SortDate == "" {
		r.SortDate = DefaultSortDate(r)
	}
}
