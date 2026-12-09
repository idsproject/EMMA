// Package pubid translates PublicationIdentifier and its subclasses
// (app/types/_publication_identifier.rb, isbn.rb, issn.rb, oclc.rb, lccn.rb,
// doi.rb, upc.rb): recognition, normalization and validation of standard
// identifiers such as "isbn:9780756633905".
package pubid

import (
	"regexp"
	"strings"
)

// Type names a kind of standard identifier (the TYPE of each subclass).
type Type string

// The identifier types in PublicationIdentifier.identifier_classes order.
const (
	DOI  Type = "doi"
	ISBN Type = "isbn"
	ISSN Type = "issn"
	UPC  Type = "upc"
	OCLC Type = "oclc"
	LCCN Type = "lccn"
)

// Types is PublicationIdentifier.identifier_types.
var Types = []Type{DOI, ISBN, ISSN, UPC, OCLC, LCCN}

// ID is an instance of a PublicationIdentifier subclass: the type and the
// normalized identifier value.
type ID struct {
	Type  Type
	Value string
}

// String is PublicationIdentifier#to_s: "<prefix>:<value>".
func (id *ID) String() string {
	if id == nil {
		return ""
	}
	return string(id.Type) + ":" + id.Value
}

// Prefix is PublicationIdentifier#prefix (the type name).
func (id *ID) Prefix() string { return string(id.Type) }

// Valid is PublicationIdentifier#valid?.
func (id *ID) Valid() bool {
	if id == nil {
		return false
	}
	return kinds[id.Type].valid(id.Value)
}

// kind holds the class methods of one identifier subclass.
type kind struct {
	typ       Type
	removePfx func(string) string
	normalize func(string) string
	candidate func(string) bool
	valid     func(string) bool
}

var kinds = map[Type]*kind{}

const sep = `[\x20[:punct:]]`

var (
	reGenericPrefix = regexp.MustCompile(`(?i)^\s*[a-z]+[\x20:]\s*`)
	reSepChar       = regexp.MustCompile(sep)
	reTrailingSpace = regexp.MustCompile(`:?\s*$`)

	reISBNPrefix = regexp.MustCompile(`(?i)^\s*ISBN(:\s*|\s+)`)
	// As in Ruby, the alternation splits the anchors: a 10-character prefix
	// or a 13-digit suffix.
	reISBNIdentifier = regexp.MustCompile(`(?i)^(\d` + sep + `*){9}([\dX]` + sep + `*)|(\d` + sep + `*){13}$`)
	reISBNCandidate  = regexp.MustCompile(`(?i)^(\d` + sep + `*){8,13}[\dX]` + sep + `*$`)

	reISSNPrefix     = regexp.MustCompile(`(?i)^\s*ISSN(:\s*|\s+)`)
	reISSNIdentifier = regexp.MustCompile(`(?i)^(\d` + sep + `*){7}([\dX]` + sep + `*)$`)
	reISSNCandidate  = regexp.MustCompile(`(?i)^(\d` + sep + `*){6,8}[\dX]` + sep + `*$`)

	reUPCPrefix     = regexp.MustCompile(`(?i)^\s*UPC(:\s*|\s+)`)
	reUPCIdentifier = regexp.MustCompile(`^(\d` + sep + `*){12}$`)
	reUPCCandidate  = regexp.MustCompile(`^(\d` + sep + `*){11,13}$`)

	reOCLCPrefix     = regexp.MustCompile(`(?i)^\s*(ocn|ocm|on|OCLC|OCoLC|\(OCoLC\)):?\s*`)
	reOCLCIdentifier = regexp.MustCompile(`^(\d{8,10}|[1-9]\d{2,7})$`)
	reOCLCCandidate  = regexp.MustCompile(`^\d{3,11}$`)
	reOnPrefix       = regexp.MustCompile(`(?i)^on:?\s*`)
	reTenDigits      = regexp.MustCompile(`^\d{10}$`)

	reLCCNPrefix     = regexp.MustCompile(`(?i)^\s*LCCN(:\s*|\s+)`)
	reLCCNIdentifier = regexp.MustCompile(`(?i)^(([\x20_#a-z]{3})?\d{8}[\x20_#]?|([\x20_#a-z]{3})?\d{9}|([\x20_#a-z]{2})?\d{10})(/.*)?$`)
	reLCCNCandidate  = regexp.MustCompile(`(?i)^([\x20_#a-z]{2,3})?\d{7,11}[\x20_#]?(/.*)?$`)
	reSlashSuffix    = regexp.MustCompile(`/.*$`)

	reDOIPrefix     = regexp.MustCompile(`(?i)^\s*(doi(:\s*|\s+)|(https?:)?(//)?doi\.org/|(https?:)?(//)?dx\.doi\.org/)`)
	reDOIIdentifier = regexp.MustCompile(`^10\.\d{4,}(\.d+)*/.*$`)
	reDOICandidate  = regexp.MustCompile(`^10\.\d`)
)

// OCLC_FORMAT minimum/maximum digits per prefix (0 = no maximum).
var oclcFormat = []struct {
	prefix   string
	min, max int
}{
	{"ocn", 8, 8}, {"ocm", 9, 9}, {"on", 10, 0}, {"OCLC", 8, 0}, {"OCoLC", 8, 0}, {"(OCoLC)", 8, 0},
}

func digitsOnly(s string, extra string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || strings.ContainsRune(extra, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// subPrefix is Ruby `v.sub!(re, ”)`: the remainder and whether a
// substitution happened.
func subPrefix(re *regexp.Regexp, v string) (string, bool) {
	loc := re.FindStringIndex(v)
	if loc == nil {
		return v, false
	}
	return v[:loc[0]] + v[loc[1]:], true
}

// prefixedCandidate is the common `v.sub!(PREFIX, ”).present? ||
// v.match?(CANDIDATE)` test.
func prefixedCandidate(pfx, cand *regexp.Regexp) func(string) bool {
	return func(v string) bool {
		v = strings.TrimSpace(v)
		rest, ok := subPrefix(pfx, v)
		if ok && strings.TrimSpace(rest) != "" {
			return true
		}
		return cand.MatchString(rest)
	}
}

func remover(pfx *regexp.Regexp) func(string) string {
	return func(v string) string { r, _ := subPrefix(pfx, v); return r }
}

func last(s string) string {
	if s == "" {
		return ""
	}
	return s[len(s)-1:]
}

func init() {
	// --- ISBN ---
	isbnRemove := remover(reISBNPrefix)
	isbnIdent := func(v string) string {
		v = strings.TrimRight(isbnRemove(v), " \t\r\n\f\v\x00")
		if reISBNIdentifier.MatchString(v) {
			return v
		}
		return ""
	}
	kinds[ISBN] = &kind{
		typ:       ISBN,
		removePfx: isbnRemove,
		normalize: func(v string) string { return reSepChar.ReplaceAllString(isbnRemove(v), "") },
		candidate: prefixedCandidate(reISBNPrefix, reISBNCandidate),
		valid: func(v string) bool {
			isbn := isbnIdent(v)
			if isbn == "" {
				return false
			}
			return isbnChecksum(isbn) == last(isbn)
		},
	}

	// --- ISSN ---
	issnRemove := remover(reISSNPrefix)
	kinds[ISSN] = &kind{
		typ:       ISSN,
		removePfx: issnRemove,
		normalize: func(v string) string { return reSepChar.ReplaceAllString(issnRemove(v), "") },
		candidate: prefixedCandidate(reISSNPrefix, reISSNCandidate),
		valid: func(v string) bool {
			id := strings.TrimRight(issnRemove(v), " \t\r\n\f\v\x00")
			if !reISSNIdentifier.MatchString(id) {
				return false
			}
			digits := digitsOnly(id, "xX")
			if len(digits) != 8 {
				return false
			}
			final := strings.ToUpper(last(digits))
			return issnChecksum(digits[:7]) == final
		},
	}

	// --- UPC ---
	upcRemove := remover(reUPCPrefix)
	kinds[UPC] = &kind{
		typ:       UPC,
		removePfx: upcRemove,
		normalize: func(v string) string { return reSepChar.ReplaceAllString(upcRemove(v), "") },
		candidate: prefixedCandidate(reUPCPrefix, reUPCCandidate),
		valid: func(v string) bool {
			id := strings.TrimRight(upcRemove(v), " \t\r\n\f\v\x00")
			if !reUPCIdentifier.MatchString(id) {
				return false
			}
			upc := digitsOnly(id, "")
			if len(upc) < 12 {
				return false
			}
			return upcChecksum(upc[:11]) == upc[11:12]
		},
	}

	// --- OCLC ---
	oclcRemove := remover(reOCLCPrefix)
	toOCLC := func(v string) string {
		v = strings.TrimSpace(v)
		prefix := ""
		if m := reOCLCPrefix.FindStringSubmatch(v); m != nil {
			prefix = m[1]
		}
		lo, hi := 8, 0
		for _, f := range oclcFormat {
			if strings.EqualFold(f.prefix, prefix) {
				lo, hi = f.min, f.max
				break
			}
		}
		id := strings.TrimRight(oclcRemove(v), " \t\r\n\f\v\x00")
		if !reOCLCIdentifier.MatchString(id) {
			return ""
		}
		digits := digitsOnly(id, "")
		if digits == "" {
			return ""
		}
		if fill := lo - len(digits); fill > 0 {
			digits = strings.Repeat("0", fill) + digits
		}
		if len(digits) >= lo && (hi == 0 || len(digits) <= hi) {
			return digits
		}
		return ""
	}
	kinds[OCLC] = &kind{
		typ:       OCLC,
		removePfx: oclcRemove,
		normalize: func(v string) string {
			if d := toOCLC(v); d != "" {
				return d
			}
			return digitsOnly(oclcRemove(v), "")
		},
		candidate: func(v string) bool {
			v = strings.TrimSpace(v)
			if rest, ok := subPrefix(reOnPrefix, v); ok {
				return reTenDigits.MatchString(rest)
			}
			return prefixedCandidate(reOCLCPrefix, reOCLCCandidate)(v)
		},
		valid: func(v string) bool { return toOCLC(v) != "" },
	}

	// --- LCCN ---
	lccnRemove := remover(reLCCNPrefix)
	kinds[LCCN] = &kind{
		typ:       LCCN,
		removePfx: lccnRemove,
		normalize: func(v string) string { return strings.TrimRight(lccnRemove(v), " \t\r\n\f\v\x00") },
		candidate: prefixedCandidate(reLCCNPrefix, reLCCNCandidate),
		valid: func(v string) bool {
			id := strings.TrimRight(lccnRemove(v), " \t\r\n\f\v\x00")
			if !reLCCNIdentifier.MatchString(id) {
				return false
			}
			n := len(digitsOnly(reSlashSuffix.ReplaceAllString(id, ""), ""))
			return n >= 8 && n <= 10
		},
	}

	// --- DOI ---
	doiRemove := func(v string) string {
		r, _ := subPrefix(reDOIPrefix, v)
		r, _ = subPrefix(reDOIPrefix, r)
		return r
	}
	kinds[DOI] = &kind{
		typ:       DOI,
		removePfx: doiRemove,
		normalize: func(v string) string { return strings.TrimRight(doiRemove(v), " \t\r\n\f\v\x00") },
		candidate: prefixedCandidate(reDOIPrefix, reDOICandidate),
		valid: func(v string) bool {
			return reDOIIdentifier.MatchString(strings.TrimRight(doiRemove(v), " \t\r\n\f\v\x00"))
		},
	}
}

func isbnChecksum(isbn string) string {
	digits := digitsOnly(isbn, "xX")
	switch len(digits) {
	case 13:
		return isbn13Checksum(digits[:12])
	case 12:
		return isbn13Checksum(digits)
	case 10:
		return isbn10Checksum(digits[:9])
	case 9:
		return isbn10Checksum(digits)
	}
	return "\x00"
}

func digitAt(s string, i int) int {
	if i < len(s) && s[i] >= '0' && s[i] <= '9' {
		return int(s[i] - '0')
	}
	return 0
}

func isbn13Checksum(digits string) string {
	total := 0
	for i := 0; i <= 11; i++ {
		w := 1
		if i%2 == 1 {
			w = 3
		}
		total += digitAt(digits, i) * w
	}
	return string(rune('0' + (10-total%10)%10))
}

func isbn10Checksum(digits string) string {
	total := 0
	for i := 0; i <= 8; i++ {
		total += digitAt(digits, i) * (i + 1)
	}
	r := total % 11
	if r == 10 {
		return "X"
	}
	return string(rune('0' + r))
}

func issnChecksum(digits string) string {
	total := 0
	for i := 0; i <= 6; i++ {
		total += digitAt(digits, i) * (8 - i)
	}
	r := 11 - total%11
	switch r {
	case 10:
		return "X"
	case 11:
		// Ruby `remainder.to_s` gives "11", which never equals a digit.
		return "11"
	}
	return string(rune('0' + r))
}

func upcChecksum(digits string) string {
	total := 0
	for i := 0; i <= 10; i++ {
		w := 3
		if i%2 == 1 {
			w = 1
		}
		total += digitAt(digits, i) * w
	}
	return string(rune('0' + (10-total%10)%10))
}

// genericParts is PublicationIdentifier.parts: the type prefix (if any) and
// the rest.
func genericParts(v string) (string, string) {
	s := strings.TrimSpace(v)
	n, _ := subPrefix(reGenericPrefix, s)
	if strings.TrimSpace(n) == "" || n == s {
		return "", n
	}
	p := strings.TrimSuffix(s, n)
	p = reTrailingSpace.ReplaceAllString(p, "")
	return p, n
}

// newID is `Subclass.new(value)` (ScalarType#set via
// PublicationIdentifier#set).
func newID(k *kind, v string) *ID {
	value := ""
	if strings.TrimSpace(v) != "" {
		prefixed := k.removePfx(v) != v
		if prefixed || !strings.Contains(v, ":") {
			value = k.normalize(v)
		}
	}
	return &ID{Type: k.typ, Value: value}
}

// Create is PublicationIdentifier.create: the identifier subclass instance
// for v (with an optional explicit type), or nil if v is not a candidate
// for any type.
func Create(v string, typ string) *ID {
	prefix, value := typ, v
	if typ == "" {
		prefix, value = genericParts(v)
	}
	if strings.TrimSpace(value) == "" {
		return nil
	}
	if prefix != "" {
		value = prefix + ":" + value
	}
	var candidates []*kind
	hasOCLC, hasLCCN := false, false
	for _, t := range Types {
		k := kinds[t]
		if k.candidate(value) {
			candidates = append(candidates, k)
			hasOCLC = hasOCLC || t == OCLC
			hasLCCN = hasLCCN || t == LCCN
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	ambiguous := prefix == "" && hasOCLC && hasLCCN
	ids := make([]*ID, len(candidates))
	var valid []*ID
	for i, k := range candidates {
		ids[i] = newID(k, value)
		if ids[i].Valid() {
			valid = append(valid, ids[i])
		}
	}
	if ambiguous {
		for _, id := range valid {
			if id.Type != LCCN {
				continue
			}
			n := id.Value
			if len(n) == 10 && (strings.HasPrefix(n, "1") || strings.HasPrefix(n, "20")) {
				valid = []*ID{id}
			}
			break
		}
	}
	if len(valid) > 0 {
		return valid[0]
	}
	return ids[0]
}

// Cast is PublicationIdentifier.cast: the identifier for v if it is valid
// (or, with invalid, if it is a candidate at all).
func Cast(v string, invalid bool) *ID {
	id := Create(v, "")
	if id == nil || (!invalid && !id.Valid()) {
		return nil
	}
	return id
}

var reSplit = regexp.MustCompile(` *[,;|\t\n] *`)

// Split is PublicationIdentifier.split.
func Split(values ...string) []string {
	var out []string
	for _, s := range reSplit.Split(strings.Join(values, "\n"), -1) {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// Term pairs an input term with its identifier (nil when the term is not a
// standard identifier).
type Term struct {
	Term string
	ID   *ID
}

// ObjectMap is PublicationIdentifier.object_map(value, invalid: true): each
// distinct term with its (possibly invalid) identifier, in input order.
func ObjectMap(values ...string) []Term {
	var out []Term
	seen := map[string]int{}
	for _, s := range Split(values...) {
		id := Cast(s, true)
		if i, ok := seen[s]; ok {
			out[i].ID = id
			continue
		}
		seen[s] = len(out)
		out = append(out, Term{Term: s, ID: id})
	}
	return out
}

// IsType reports whether name is one of the identifier types.
func IsType(name string) bool {
	for _, t := range Types {
		if string(t) == name {
			return true
		}
	}
	return false
}
