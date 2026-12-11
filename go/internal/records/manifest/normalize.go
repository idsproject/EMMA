// Package manifest holds the ManifestItem record logic that is independent
// of the database: the field configuration (Model.database_fields
// (:manifest_item)), attribute normalization (Record::Assignable and
// ManifestItem::Assignable) and the status evaluation of
// ManifestItem::StatusMethods.
package manifest

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/records/upload"
)

// Field is the configuration of one manifest_items field.
type Field = upload.Field

// Config is the ManifestItem field configuration.
type Config struct {
	// Fields are Model.database_fields(:manifest_item) in order.
	Fields []*Field
	byName map[string]*Field
	// InvalidField is config_term(:record, :invalid_field).
	InvalidField string
	// DefaultRepository is EmmaRepository.default.
	DefaultRepository string
}

// LoadConfig reads en.emma.record.manifest_item.
func LoadConfig(store *i18n.Store) *Config {
	c := &Config{byName: map[string]*Field{}, DefaultRepository: "emma"}
	c.Fields = upload.LoadRecordFields(store, "manifest_item")
	for _, f := range c.Fields {
		c.byName[f.Name] = f
	}
	c.InvalidField = store.ConfigTerm(nil, "record", "invalid_field")
	if c.InvalidField == "" {
		c.InvalidField = "illegal value"
	}
	return c
}

// Field returns a field by name (nil if none).
func (c *Config) Field(name string) *Field { return c.byName[name] }

// Category returns the fields whose category starts with prefix ("bib",
// "rem").
func (c *Config) Category(prefix string) []*Field {
	var out []*Field
	for _, f := range c.Fields {
		if strings.HasPrefix(f.Category, prefix) {
			out = append(out, f)
		}
	}
	return out
}

// Enums resolves enumeration values (EnumType.cast with invalid: true).
type Enums interface {
	// Pairs returns the (value, label) pairs of an enumeration type.
	Pairs(typ string) [][2]string
	// Language is LanguageType.cast: the code and its validity.
	Language(v string) (code, label string, valid bool)
}

// IsEnumType reports a field type that is an EnumType class.
func IsEnumType(t string) bool {
	if t == "" || t == "User" {
		return false
	}
	return t[0] >= 'A' && t[0] <= 'Z'
}

// Comparable is EnumType.comparable: lowercase without "_" and non-word
// characters.
func Comparable(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r == '_' || !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// CastEnum is EnumType.cast(v, invalid: true): the normalized value and
// whether it is a member of the enumeration.
func CastEnum(enums Enums, typ, v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", false
	}
	if typ == "LanguageType" {
		code, _, valid := enums.Language(v)
		return code, valid
	}
	pairs := enums.Pairs(typ)
	for _, p := range pairs {
		if p[0] == v {
			return v, true
		}
	}
	c := Comparable(v)
	for _, p := range pairs {
		if Comparable(p[0]) == c {
			return p[0], true
		}
	}
	return v, false
}

// Values is an insertion-ordered attribute hash.
type Values struct {
	keys []string
	vals map[string]any
}

// NewValues returns an empty attribute hash.
func NewValues() *Values { return &Values{vals: map[string]any{}} }

// Set assigns a value (appending the key if new).
func (v *Values) Set(k string, x any) *Values {
	if _, ok := v.vals[k]; !ok {
		v.keys = append(v.keys, k)
	}
	v.vals[k] = x
	return v
}

// Get returns a value.
func (v *Values) Get(k string) (any, bool) {
	if v == nil {
		return nil, false
	}
	x, ok := v.vals[k]
	return x, ok
}

// Has reports a key.
func (v *Values) Has(k string) bool {
	_, ok := v.Get(k)
	return ok
}

// Delete removes a key.
func (v *Values) Delete(k string) {
	if _, ok := v.vals[k]; !ok {
		return
	}
	delete(v.vals, k)
	for i, x := range v.keys {
		if x == k {
			v.keys = append(v.keys[:i], v.keys[i+1:]...)
			break
		}
	}
}

// Keys returns the keys in order.
func (v *Values) Keys() []string {
	if v == nil {
		return nil
	}
	return append([]string{}, v.keys...)
}

// Len returns the number of entries.
func (v *Values) Len() int {
	if v == nil {
		return 0
	}
	return len(v.keys)
}

// Clone returns a shallow copy.
func (v *Values) Clone() *Values {
	out := NewValues()
	for _, k := range v.Keys() {
		out.Set(k, v.vals[k])
	}
	return out
}

// MarshalJSON writes the entries in order.
func (v *Values) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range v.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		vb, err := json.Marshal(jsonable(v.vals[k]))
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

func jsonable(x any) any {
	if t, ok := x.(time.Time); ok {
		return t.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	return x
}

// FieldErrors are the field_error values: field => (value => message).
type FieldErrors = *Values

// lineSplit is Record::Assignable::LINE_SPLIT.
var lineSplit = regexp.MustCompile(`[;\n]+`)

// LineJoin is Record::Assignable::LINE_JOIN.
const LineJoin = ";\n"

// ColumnInfo tells normalization which database columns exist and which
// are arrays (database_columns).
type ColumnInfo interface {
	// Column reports a column and whether it is an array column.
	Column(name string) (exists, array bool)
	// Names are the column names in database order.
	Names() []string
}

// Normalizer is ManifestItem.normalize_attributes.
type Normalizer struct {
	Cfg     *Config
	Enums   Enums
	Columns ColumnInfo
}

// Options are the normalize_attributes options used by the controllers.
type Options struct {
	// Revalidate computes field_error and the statuses (revalidate: true).
	Revalidate bool
	// Status are the update_status! options (file, data, ready,
	// overwrite); nil means all true.
	Status *StatusOptions
	// Force are keys allowed although not in allowed_keys (id).
	Force []string
}

// keyMapping is EnumType.comparable_map(database_columns.keys).
func (n *Normalizer) normalizeKey(k string) string {
	if ok, _ := n.Columns.Column(k); ok {
		return k
	}
	c := Comparable(k)
	for _, f := range n.Cfg.Fields {
		if Comparable(f.Name) == c {
			if ok, _ := n.Columns.Column(f.Name); ok {
				return f.Name
			}
		}
	}
	return k
}

// Normalize is ManifestItem.normalize_attributes(attr, revalidate:): keys
// normalized to column names, unknown columns and "id" dropped, values
// normalized per field type, repository set to the default, and (with
// Revalidate) field_error and the statuses added.
func (n *Normalizer) Normalize(attr *Values, opt Options) *Values {
	errs := NewValues()
	// Key normalization (delete_suffix('[]') then comparable mapping).
	in := NewValues()
	for _, k := range attr.Keys() {
		v, _ := attr.Get(k)
		k = strings.TrimSuffix(k, "[]")
		k = n.normalizeKey(k)
		in.Set(k, v)
	}
	// slice!(*allowed_keys + force) in allowed_keys order (all fields but
	// the id), dropping non-columns.
	allowed := map[string]bool{}
	for _, f := range opt.Force {
		allowed[f] = true
	}
	out := NewValues()
	for _, name := range n.Columns.Names() {
		if name == "id" && !allowed["id"] {
			continue
		}
		if !in.Has(name) || (opt.Revalidate && name == "field_error") {
			// (A given field_error is replaced when revalidating.)
			continue
		}
		v, _ := in.Get(name)
		f := n.Cfg.Field(name)
		if f == nil {
			f = &Field{Name: name, Type: "text"}
		}
		out.Set(name, n.normalizeField(f, v, errs))
	}
	// default_attributes! then the forced default repository.
	out.Set("repository", n.Cfg.DefaultRepository)
	if opt.Revalidate {
		out.Set("field_error", errs)
		st := opt.Status
		if st == nil {
			st = &StatusOptions{File: true, Data: true, Ready: true, Overwrite: true}
		}
		n.UpdateStatus(out, *st, nil)
	}
	return out
}

func blank(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []string:
		return len(x) == 0
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	case *Values:
		return x.Len() == 0
	case json.RawMessage:
		s := strings.TrimSpace(string(x))
		return s == "" || s == "null" || s == "{}" || s == "[]" || s == `""`
	}
	return false
}

// normalizeField is Record::Assignable#normalize_fields for one key.
func (n *Normalizer) normalizeField(f *Field, v any, errs *Values) any {
	if b, ok := v.(bool); ok && !b {
		// false is kept (present or false)
		return n.normalizeSingle(f, "false", errs)
	}
	if blank(v) {
		return nil
	}
	_, arrayCol := n.Columns.Column(f.Name)
	if arrayCol || f.Array || f.Type == "textarea" {
		var list []any
		switch x := v.(type) {
		case []string:
			for _, s := range x {
				list = append(list, s)
			}
		case []any:
			list = x
		case string:
			for _, s := range lineSplit.Split(strings.TrimSpace(x), -1) {
				list = append(list, s)
			}
		default:
			list = []any{x}
		}
		var vals []string
		seen := map[string]bool{}
		enum := IsEnumType(f.Type)
		for _, e := range list {
			r := n.normalizeSingle(f, e, errs)
			if r == nil {
				continue
			}
			s := fmt.Sprint(r)
			if enum {
				if seen[s] {
					continue
				}
				seen[s] = true
			}
			vals = append(vals, s)
		}
		if arrayCol {
			if vals == nil {
				vals = []string{}
			}
			return vals
		}
		return strings.Join(vals, LineJoin)
	}
	return n.normalizeSingle(f, v, errs)
}

// normalizeSingle is Record::Assignable#normalize_field for one value: the
// normalized value (string, int64, time.Time, JSON value), recording an
// error for an invalid value.
func (n *Normalizer) normalizeSingle(f *Field, v any, errs *Values) any {
	raw := v
	var result any
	valid := true
	switch {
	case f.Name == "dcterms_dateCopyright":
		result = normalizeCopyright(v)
		valid = result != nil
	case f.Name == "file_data":
		result = NormalizeFile(v)
		valid = result != nil
	case IsEnumType(f.Type):
		s := strings.TrimSpace(toString(v))
		switch {
		case s == "":
			result, valid = nil, false
		case slices.Contains(StatusColumns, f.Name):
			// FileStatus / DataStatus / ReadyStatus values.
			result, valid = s, slices.Contains(allStatus, s)
		default:
			result, valid = CastEnum(n.Enums, f.Type, s)
		}
	case f.Type == "json":
		result = parseJSON(v)
		_, isMap := result.(map[string]any)
		_, isValues := result.(*Values)
		valid = isMap || isValues
	case f.Type == "date":
		d, ok := ParseRubyDate(toString(v))
		if ok {
			result = d
		} else {
			result = strings.TrimSpace(toString(v))
		}
		valid = ok
	case f.Type == "datetime":
		if t, ok := v.(time.Time); ok {
			result = t
		} else if t, ok := ParseRubyDateTime(toString(v)); ok {
			result = t
		} else {
			result, valid = strings.TrimSpace(toString(v)), false
		}
	case f.Type == "number":
		result = toNumber(v)
	default:
		switch x := v.(type) {
		case string:
			result = strings.TrimSpace(x)
		default:
			result = toString(x)
		}
		valid = result != nil
	}
	if !valid {
		addFieldError(errs, f.Name, toString(raw), n.Cfg.InvalidField)
	}
	if s, ok := result.(string); ok && strings.TrimSpace(s) == "" {
		return nil
	}
	return result
}

func addFieldError(errs *Values, field, value, msg string) {
	m, _ := errs.Get(field)
	vm, ok := m.(*Values)
	if !ok {
		vm = NewValues()
		errs.Set(field, vm)
	}
	if !vm.Has(value) {
		vm.Set(value, msg)
	}
}

func toString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.RawMessage:
		return string(x)
	case time.Time:
		return x.UTC().Format(time.RFC3339)
	}
	return fmt.Sprint(v)
}

// toNumber is normalize_number: String#to_i (leading digits) or a number.
func toNumber(v any) any {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case int64:
		return x
	case float64:
		return int64(x)
	case string:
		s := strings.TrimSpace(x)
		end := 0
		for end < len(s) && (s[end] >= '0' && s[end] <= '9' || end == 0 && (s[0] == '-' || s[0] == '+')) {
			end++
		}
		n, _ := strconv.ParseInt(s[:end], 10, 64)
		return n
	}
	return nil
}

func parseJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case *Values:
		return x
	case json.RawMessage:
		var out any
		if json.Unmarshal(x, &out) == nil {
			return out
		}
	case string:
		var out any
		if json.Unmarshal([]byte(strings.TrimSpace(x)), &out) == nil {
			return out
		}
	}
	return nil
}

// NormalizeFile is Record::Assignable#normalize_file: a JSON object, else
// {url:} for an http(s) string, else {name:}.
func NormalizeFile(v any) any {
	if blank(v) {
		return nil
	}
	if m, ok := parseJSON(v).(map[string]any); ok {
		return m
	}
	s, ok := v.(string)
	if !ok {
		return nil
	}
	s = strings.TrimSpace(s)
	l := strings.ToLower(s)
	if strings.HasPrefix(l, "http:") || strings.HasPrefix(l, "https:") {
		return map[string]any{"url": s}
	}
	return map[string]any{"name": s}
}

// normalizeCopyright is normalize_copyright: the year of a date, else the
// string itself.
func normalizeCopyright(v any) any {
	s := strings.TrimSpace(toString(v))
	if s == "" {
		return nil
	}
	if d, ok := ParseRubyDate(s); ok {
		return d[:4]
	}
	return s
}

var monthNames = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10,
	"nov": 11, "dec": 12,
}

var (
	reISODate   = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})(?:[T ].*)?$`)
	reYMDSlash  = regexp.MustCompile(`^(\d{4})/(\d{1,2})/(\d{1,2})$`)
	reDMY       = regexp.MustCompile(`^(\d{1,2})[/.-](\d{1,2})[/.-](\d{4})$`)
	reCompact   = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})$`)
	reMonDY     = regexp.MustCompile(`(?i)^([a-z]{3,})\.?\s+(\d{1,2})(?:st|nd|rd|th)?,?\s+(\d{4})$`)
	reDMonY     = regexp.MustCompile(`(?i)^(\d{1,2})(?:st|nd|rd|th)?\s+([a-z]{3,})\.?,?\s+(\d{4})$`)
	reMonY      = regexp.MustCompile(`(?i)^([a-z]{3,})\.?,?\s+(\d{4})$`)
	reDateTimeT = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})[T ](\d{2}):(\d{2})(?::(\d{2}))?`)
)

func month(name string) int {
	name = strings.ToLower(name)
	if len(name) < 3 {
		return 0
	}
	m := monthNames[name[:3]]
	return m
}

func mkDate(y, m, d int) (string, bool) {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// ParseRubyDate is String#to_date for the forms Date.parse accepts in
// EMMA data: ISO dates, YYYY/MM/DD, DD/MM/YYYY, YYYYMMDD, "Jan 02, 2010",
// "2 January 2010" and "Jan 2010". A bare year is not a date.
func ParseRubyDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if m := reISODate.FindStringSubmatch(s); m != nil {
		return mkDate(atoi(m[1]), atoi(m[2]), atoi(m[3]))
	}
	if m := reYMDSlash.FindStringSubmatch(s); m != nil {
		return mkDate(atoi(m[1]), atoi(m[2]), atoi(m[3]))
	}
	if m := reDMY.FindStringSubmatch(s); m != nil {
		return mkDate(atoi(m[3]), atoi(m[2]), atoi(m[1]))
	}
	if m := reCompact.FindStringSubmatch(s); m != nil {
		return mkDate(atoi(m[1]), atoi(m[2]), atoi(m[3]))
	}
	if m := reMonDY.FindStringSubmatch(s); m != nil {
		if mo := month(m[1]); mo > 0 {
			return mkDate(atoi(m[3]), mo, atoi(m[2]))
		}
	}
	if m := reDMonY.FindStringSubmatch(s); m != nil {
		if mo := month(m[2]); mo > 0 {
			return mkDate(atoi(m[3]), mo, atoi(m[1]))
		}
	}
	if m := reMonY.FindStringSubmatch(s); m != nil {
		if mo := month(m[1]); mo > 0 {
			return mkDate(atoi(m[2]), mo, 1)
		}
	}
	return "", false
}

// ParseRubyDateTime is String#to_datetime for ISO date-times and the date
// forms of ParseRubyDate (at midnight UTC).
func ParseRubyDateTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), true
	}
	if m := reDateTimeT.FindStringSubmatch(s); m != nil {
		t := time.Date(atoi(m[1]), time.Month(atoi(m[2])), atoi(m[3]), atoi(m[4]), atoi(m[5]), atoi(m[6]), 0, time.UTC)
		return t, true
	}
	if d, ok := ParseRubyDate(s); ok {
		t, err := time.Parse("2006-01-02", d)
		return t, err == nil
	}
	return time.Time{}, false
}
