package search

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/records/pubid"
)

// ===========================================================================
// Search::Record::TitleRecord::Methods
// ===========================================================================

// ignoredFields are TitleRecord::Methods::IGNORED_FIELDS.
var ignoredFields = map[string]bool{"emma_collection": true, "emma_webPageLink": true, "rem_complete": true}

// defaultLevelName is TitleRecord::Methods::DEFAULT_LEVEL_NAME.
const defaultLevelName = "v."

var (
	reNumberPattern     = regexp.MustCompile(`([[:alpha:].]+)\s*(\d[\d\s&,\x{2013}\x{2014}-]*)\s*`)
	reLeadingItemNumber = regexp.MustCompile(`^([[:alpha:].]+)\s*(\d[\d\s&,\x{2013}\x{2014}-]*)\s*`)
	// YEAR_PATTERN without the lookahead `(?=\W|$)`, which is checked by
	// yearMatch.
	reYearPattern   = regexp.MustCompile(`^(\s*(\d{4})|[^\d]*\W(\d{4}))`)
	reTrailNonDigit = regexp.MustCompile(`[^\d]+$`)
	reLeadingZeros  = regexp.MustCompile(`(^|\W)0+(\d+)`)
	reNonDigits     = regexp.MustCompile(`[^\d]+`)
	reIARepoNumber  = regexp.MustCompile(`(?i)^[a-z].*?[a-z_.]0(\d\d\d).*$`)
	rePunct         = regexp.MustCompile(`[[:punct:]]`)
)

// yearMatch is `value.match(YEAR_PATTERN) && ($2 || $3)`.
func yearMatch(v string) string {
	// Try every match end position allowed by the lazy/greedy alternatives,
	// honoring the `(?=\W|$)` lookahead.
	for _, re := range []*regexp.Regexp{regexp.MustCompile(`^\s*(\d{4})`), regexp.MustCompile(`^[^\d]*\W(\d{4})`)} {
		loc := re.FindStringSubmatchIndex(v)
		if loc == nil {
			continue
		}
		end := loc[1]
		if end == len(v) || isNonWord(v[end]) {
			return v[loc[2]:loc[3]]
		}
	}
	return ""
}

func isNonWord(c byte) bool {
	return !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c >= 0x80)
}

// singularize covers the level names found in item numbers ("vols",
// "parts", "books", "nos").
func singularize(s string) string {
	l := strings.ToLower(s)
	switch {
	case strings.HasSuffix(l, "ies") && len(s) > 3:
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(l, "ss"), strings.HasSuffix(l, "us"), strings.HasSuffix(l, "is"):
		return s
	case strings.HasSuffix(l, "s") && len(s) > 1:
		return s[:len(s)-1]
	}
	return s
}

// numberName is TitleRecord::Methods#number_name.
func numberName(name string) string {
	n := strings.TrimSuffix(strings.TrimSpace(name), ".")
	if n == "" {
		return defaultLevelName
	}
	n = singularize(n)
	if l := len([]rune(n)); l >= 1 && l <= 2 {
		n += "."
	}
	return strings.ToLower(n)
}

// Level is TitleRecord::Number::Level.
type Level struct {
	Name     string
	Min, Max int
	Range    string
}

func (l *Level) update(name string, minVal, maxVal *int, rng string) {
	var rMin, rMax *int
	if rng != "" {
		rng = reLeadingZeros.ReplaceAllString(rng, "$1$2")
		var nums []int
		for _, p := range reNonDigits.Split(rng, -1) {
			if p == "" {
				nums = append(nums, 0)
				continue
			}
			n, _ := strconv.Atoi(p)
			nums = append(nums, n)
		}
		if len(nums) > 0 {
			lo, hi := nums[0], nums[0]
			for _, n := range nums {
				lo, hi = min(lo, n), max(hi, n)
			}
			rMin, rMax = &lo, &hi
		}
	}
	mn := 0
	switch {
	case minVal != nil:
		mn = *minVal
	case rMin != nil:
		mn = *rMin
	case l.Range != "":
		mn = l.Min
	}
	mx := mn
	switch {
	case maxVal != nil:
		mx = *maxVal
	case rMax != nil:
		mx = *rMax
	case l.Range != "":
		mx = l.Max
	}
	if rng == "" {
		if mn == mx {
			rng = strconv.Itoa(mn)
		} else {
			rng = strconv.Itoa(mn) + "-" + strconv.Itoa(mx)
		}
	}
	l.Name = numberName(name)
	if l.Range == "" || mn < l.Min {
		l.Min = mn
	}
	if l.Range == "" || mx > l.Max {
		l.Max = mx
	}
	l.Range = rng
}

// String is Level#to_s.
func (l *Level) String() string { return l.Name + " " + l.Range }

// Number is TitleRecord::Number: an item (volume/part) number with one or
// more levels ("pt. 2, v. 4").
type Number struct {
	order []string
	level map[string]*Level
}

// NewNumberInt is Number.new(Integer).
func NewNumberInt(n int) *Number {
	num := &Number{level: map[string]*Level{}}
	num.addLevel("", &n, "")
	return num
}

// NewNumber is Number.new(String).
func NewNumber(term string) *Number {
	num := &Number{level: map[string]*Level{}}
	term = strings.TrimSpace(term)
	if yearMatch(term) != "" {
		return num
	}
	for _, m := range reNumberPattern.FindAllStringSubmatch(term, -1) {
		rng := reTrailNonDigit.ReplaceAllString(m[2], "")
		if rng == "" {
			continue
		}
		num.addLevel(m[1], nil, rng)
	}
	return num
}

func (n *Number) addLevel(name string, value *int, rng string) {
	nm := numberName(name)
	typ := nm[:1]
	if l := n.level[typ]; l != nil {
		l.update(nm, value, nil, rng)
		return
	}
	l := &Level{}
	l.update(nm, value, nil, rng)
	n.level[typ] = l
	n.order = append(n.order, typ)
}

// Value is Number#number_value.
func (n *Number) Value() float64 {
	result, factor := 0.0, 0.0
	for _, t := range n.order {
		if factor == 0 {
			factor = 1
		} else {
			factor *= 10
		}
		result += float64(n.level[t].Min) / factor
	}
	return result
}

// valueRange is Number#number_range.
func (n *Number) valueRange() (float64, float64) {
	lo, hi, factor := 0.0, 0.0, 0.0
	for _, t := range n.order {
		if factor == 0 {
			factor = 1
		} else {
			factor *= 10
		}
		l := n.level[t]
		lo += float64(l.Min) / factor
		hi += float64(l.Max) / factor
	}
	return lo, hi
}

// String is Number#to_s.
func (n *Number) String() string {
	parts := make([]string, 0, len(n.order))
	for _, t := range n.order {
		parts = append(parts, n.level[t].String())
	}
	return strings.Join(parts, ", ")
}

// equal is Number#== (Comparable via number_range).
func (n *Number) equal(o *Number) bool {
	a1, a2 := n.valueRange()
	b1, b2 := o.valueRange()
	return a1 == b1 && a2 == b2
}

// ItemNumber is TitleRecord::Methods#item_number: bib_seriesPosition, or for
// Internet Archive-hosted records the number embedded in the repository
// record id; nil unless the value is in 1...1000.
func (rs *Repositories) ItemNumber(r *Record) *Number {
	if r == nil {
		return nil
	}
	var num *Number
	if v := strings.TrimSpace(r.Str("bib_seriesPosition")); v != "" {
		num = NewNumber(v)
	} else if rs.IsIAHosted(strings.TrimSpace(r.Str("emma_repository"))) {
		rid := strings.TrimSpace(r.Str("emma_repositoryRecordId"))
		if rid != "" {
			s := reIARepoNumber.ReplaceAllString(rid, "$1")
			if n := positive(s); n > 0 {
				num = NewNumberInt(n)
			}
		}
	}
	if num == nil {
		return nil
	}
	if v := num.Value(); v >= 1 && v < 1000 {
		return num
	}
	return nil
}

// positive is Emma::Common#positive for a String (leading integer, else 0).
func positive(s string) int {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(s[:end])
	if n < 0 {
		return 0
	}
	return n
}

// ItemDate is TitleRecord::Methods#item_date.
func ItemDate(r *Record) string {
	if y := yearMatch(r.Str("dcterms_dateCopyright")); y != "" {
		return y
	}
	if y := yearMatch(r.Str("emma_publicationDate")); y != "" {
		return y
	}
	d := strings.TrimSpace(r.Str("dc_description"))
	if d == "" || reLeadingItemNumber.MatchString(d) {
		return ""
	}
	return yearMatch(d)
}

// comparable is TitleRecord::Methods#make_comparable for strings.
func comparable(v string) string {
	return strings.Join(strings.Fields(rePunct.ReplaceAllString(strings.ToLower(v), " ")), " ")
}

// identifierSortKey is TitleRecord::Methods#identifier_sort_key.
type idKey struct {
	prefix string
	length int
	value  string
}

func identifierSortKey(id string) idKey {
	p := pubid.Cast(id, true)
	value, prefix := p.String(), ""
	if p != nil {
		prefix = p.Prefix()
	}
	return idKey{prefix, -len(value), value}
}

func lessIDKey(a, b idKey) bool {
	if a.prefix != b.prefix {
		return a.prefix < b.prefix
	}
	if a.length != b.length {
		return a.length < b.length
	}
	return a.value < b.value
}

func idField(f string) bool { return f == "dc_relation" || f == "dc_identifier" }

// ===========================================================================
// Search::Record::TitleRecord
// ===========================================================================

// TitleRecord aggregates the file-level records of one title.
type TitleRecord struct {
	repos *Repositories
	// Records are the copied file-level records in sort order.
	Records []*Record
	// Exemplar holds the title-level field values (delegate_missing_to).
	Exemplar *Record
	parts    []*Number
}

// sortKey is TitleRecord::Methods#sort_values; elements are string, float64
// or int 0 (for nil).
func (rs *Repositories) sortKey(r *Record, lax bool) []any {
	zero := func() any {
		if lax {
			return ""
		}
		return 0
	}
	key := []any{strings.TrimSpace(r.Str("dc_title")), strings.TrimSpace(r.Str("emma_repository"))}
	if n := rs.ItemNumber(r); n != nil {
		key = append(key, n.Value())
	} else {
		key = append(key, zero())
	}
	key = append(key, strings.TrimSpace(r.Str("dc_format")))
	if d := ItemDate(r); d != "" {
		key = append(key, d)
	} else {
		key = append(key, zero())
	}
	return append(key, strings.TrimSpace(r.Str("emma_repositoryRecordId")))
}

// rubyCompare is Array#<=> over sort keys; ok is false when two elements
// are not comparable (Ruby raises ArgumentError).
func rubyCompare(a, b []any) (int, bool) {
	for i := 0; i < len(a) && i < len(b); i++ {
		switch x := a[i].(type) {
		case string:
			y, ok := b[i].(string)
			if !ok {
				return 0, false
			}
			if c := strings.Compare(x, y); c != 0 {
				return c, true
			}
		default:
			fx, okx := num(x)
			fy, oky := num(b[i])
			if !okx || !oky {
				return 0, false
			}
			if fx != fy {
				if fx < fy {
					return -1, true
				}
				return 1, true
			}
		}
	}
	return len(a) - len(b), true
}

func num(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// sortRecords is TitleRecord#sort_records!: sort_by sort_values, retried
// with lax values; when neither can compare (Ruby would raise), the order
// is left unchanged.
func (rs *Repositories) sortRecords(recs []*Record) {
	for _, lax := range []bool{false, true} {
		keys := make([][]any, len(recs))
		for i, r := range recs {
			keys[i] = rs.sortKey(r, lax)
		}
		idx := make([]int, len(recs))
		for i := range idx {
			idx[i] = i
		}
		failed := false
		sort.SliceStable(idx, func(i, j int) bool {
			c, ok := rubyCompare(keys[idx[i]], keys[idx[j]])
			if !ok {
				failed = true
			}
			return c < 0
		})
		if failed {
			continue
		}
		sorted := make([]*Record, len(recs))
		for i, k := range idx {
			sorted[i] = recs[k]
		}
		copy(recs, sorted)
		return
	}
}

// matchValues are TitleRecord::Methods#match_fields (MATCH_FIELDS without
// the ignored fields) as comparable strings.
func (rs *Repositories) matchValues(r *Record) []string {
	creators := append([]string{}, r.List("dc_creator")...)
	for i := range creators {
		creators[i] = comparable(creators[i])
	}
	sort.Strings(creators)
	return []string{
		comparable(NormalizedTitle(r)),
		comparable(r.Str("emma_repository")),
		strings.Join(compactStrings(creators), "\x00"),
		comparable(r.Str("dc_publisher")),
		comparable(r.Str("emma_publicationDate")),
	}
}

func compactStrings(in []string) []string {
	out := in[:0]
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// NewTitleRecord is TitleRecord.new(src, canonical:).
func (rs *Repositories) NewTitleRecord(src []*Record, canonical bool, productionHost string) *TitleRecord {
	t := &TitleRecord{repos: rs}
	var exemplarMatch []string
	for _, rec := range src {
		if rec == nil {
			continue
		}
		if canonical && !rs.Canonical(rec, productionHost) {
			continue
		}
		mv := rs.matchValues(rec)
		if exemplarMatch != nil && mismatch(mv, exemplarMatch) {
			continue
		}
		c := rs.copyRecord(rec)
		if exemplarMatch == nil {
			exemplarMatch = rs.matchValues(c)
		}
		t.Records = append(t.Records, c)
	}
	if len(t.Records) > 1 {
		rs.sortRecords(t.Records)
	}
	t.Exemplar = t.makeExemplar()
	return t
}

// mismatch is TitleRecord#problems: a non-blank match field differing from
// the exemplar's non-blank value.
func mismatch(rec, exemplar []string) bool {
	for i := range exemplar {
		if exemplar[i] != "" && rec[i] != "" && rec[i] != exemplar[i] {
			return true
		}
	}
	return false
}

// copyRecord is TitleRecord#copy_record.
func (rs *Repositories) copyRecord(rec *Record) *Record {
	c := rec.Clone()
	if Blank(c.Get("bib_seriesPosition")) {
		if n := rs.ItemNumber(c); n != nil {
			c.Set("bib_seriesPosition", n.String())
		} else {
			c.Set("bib_seriesPosition", nil)
		}
	}
	for _, f := range []string{"dc_identifier", "dc_relation"} {
		if ids := c.List(f); len(ids) > 1 {
			sorted := append([]string{}, ids...)
			sort.SliceStable(sorted, func(i, j int) bool { return lessIDKey(identifierSortKey(sorted[i]), identifierSortKey(sorted[j])) })
			c.Set(f, sorted)
		}
	}
	return c
}

// unionFields are TitleRecord::UNION_FIELDS (dc_related is not a field).
var unionFields = []string{"dc_creator", "dc_description", "dc_identifier", "dc_rights", "dcterms_dateCopyright", "emma_titleId"}

// exclusiveFields are TitleRecord::EXCLUSIVE_FIELDS without ignored fields.
var exclusiveFields = []string{"emma_titleId"}

// makeExemplar is TitleRecord#make_exemplar.
func (t *TitleRecord) makeExemplar() *Record {
	recs := t.Records
	if len(recs) == 0 {
		return NewRecord()
	}
	result := recs[0].Clone()
	if len(recs) > 1 {
		for _, f := range unionFields {
			if v, ok := fieldUnion(recs, f); ok {
				result.Set(f, v)
			}
		}
	}
	fileOnly := titleFieldExclusive(recs)
	for _, f := range exclusiveFields {
		if fileOnly[f] {
			result.Set(f, nil)
		} else {
			for _, r := range recs {
				r.Set(f, nil)
			}
		}
	}
	return result
}

// fieldUnion is TitleRecord::Methods#field_union for one field.
func fieldUnion(recs []*Record, field string) (Value, bool) {
	isArray := false
	var values []string
	for _, r := range recs {
		v := r.Get(field)
		switch x := v.(type) {
		case nil:
			continue
		case []string:
			isArray = true
			values = append(values, x...)
		case string:
			values = append(values, x)
		case bool:
			values = append(values, strconv.FormatBool(x))
		}
	}
	if len(values) == 0 {
		return nil, false
	}
	if len(values) > 1 {
		if idField(field) {
			sort.SliceStable(values, func(i, j int) bool { return lessIDKey(identifierSortKey(values[i]), identifierSortKey(values[j])) })
			values = uniq(values, func(s string) string { return s })
		} else {
			sort.SliceStable(values, func(i, j int) bool { return comparable(values[i]) < comparable(values[j]) })
			values = uniq(values, comparable)
		}
	}
	if !isArray {
		return strings.Join(values, " / "), true
	}
	return values, true
}

func uniq(values []string, key func(string) string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		k := key(v)
		if !seen[k] {
			seen[k] = true
			out = append(out, v)
		}
	}
	return out
}

// titleFieldExclusive is TitleRecord#title_field_exclusive: fields whose
// non-blank values differ between records.
func titleFieldExclusive(recs []*Record) map[string]bool {
	out := map[string]bool{}
	if len(recs) < 2 {
		return out
	}
	for _, f := range exclusiveFields {
		first, set := "", false
		for _, r := range recs {
			v := r.Get(f)
			if Blank(v) {
				continue
			}
			c := comparable(r.Str(f))
			if !set {
				first, set = c, true
				continue
			}
			if first != c {
				out[f] = true
				break
			}
		}
	}
	return out
}

// NormalizedTitle is TitleMethods#normalized_title.
func NormalizedTitle(r *Record) string { return Normalized(FullTitle(r)) }

var (
	reLeadSpacePunct  = regexp.MustCompile(`^[[:space:][:punct:]]+`)
	reTrailSpacePunct = regexp.MustCompile(`[[:space:][:punct:]]+$`)
	reSpacePunct      = regexp.MustCompile(`[[:space:][:punct:]]+`)
)

// Normalized is CommonMethods#normalized (lowercase).
func Normalized(v string) string {
	v = strings.ToLower(v)
	v = reLeadSpacePunct.ReplaceAllString(v, "")
	v = reTrailSpacePunct.ReplaceAllString(v, "")
	return reSpacePunct.ReplaceAllString(v, " ")
}

// FullTitle is TitleMethods#full_title for search records (dc_title, no
// subtitle fields), sanitized to the allowed inline elements.
func FullTitle(r *Record) string {
	t := r.Str("dc_title")
	if strings.TrimSpace(t) == "" {
		return "???"
	}
	return t
}

// Parts is the item numbers of the parts (nil for an unnumbered part) in
// TitleRecord#get_part_fields order.
type partGroup struct {
	number *Number
	recs   []*Record
}

func (t *TitleRecord) partGroups() []partGroup {
	var groups []partGroup
	for _, r := range t.Records {
		n := t.repos.ItemNumber(r)
		found := false
		for i := range groups {
			g := &groups[i]
			if (g.number == nil && n == nil) || (g.number != nil && n != nil && math.Abs(g.number.Value()-n.Value()) == 0 && g.number.equal(n)) {
				g.recs = append(g.recs, r)
				found = true
				break
			}
		}
		if !found {
			groups = append(groups, partGroup{number: n, recs: []*Record{r}})
		}
	}
	return groups
}
