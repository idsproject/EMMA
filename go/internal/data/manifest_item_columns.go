package data

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/idsproject/emma/internal/data/dbgen"
	rec "github.com/idsproject/emma/internal/records/search"
)

// ManifestItem is a row of the "manifest_items" table
// (app/models/manifest_item.rb).
type ManifestItem = dbgen.ManifestItem

// ColumnKind is the value kind of a manifest_items column.
type ColumnKind int

// Column kinds.
const (
	KindID ColumnKind = iota
	KindUUID
	KindInt
	KindBool
	KindTime
	KindText
	KindStrings
	KindDate
	KindJSON
)

// itemColumn describes one manifest_items column.
type itemColumn struct {
	name  string
	field string
	kind  ColumnKind
}

// itemColumns are the manifest_items columns in database order.
var itemColumns = []itemColumn{
	{"id", "ID", KindID},
	{"manifest_id", "ManifestID", KindUUID},
	{"row", "Row", KindInt},
	{"delta", "Delta", KindInt},
	{"editing", "Editing", KindBool},
	{"deleting", "Deleting", KindBool},
	{"last_saved", "LastSaved", KindTime},
	{"last_lookup", "LastLookup", KindTime},
	{"last_submit", "LastSubmit", KindTime},
	{"created_at", "CreatedAt", KindTime},
	{"updated_at", "UpdatedAt", KindTime},
	{"data_status", "DataStatus", KindText},
	{"file_status", "FileStatus", KindText},
	{"ready_status", "ReadyStatus", KindText},
	{"file_data", "FileData", KindJSON},
	{"repository", "Repository", KindText},
	{"emma_publicationDate", "EmmaPublicationDate", KindDate},
	{"dc_title", "DcTitle", KindText},
	{"emma_version", "EmmaVersion", KindText},
	{"bib_seriesType", "BibSeriesType", KindText},
	{"bib_series", "BibSeries", KindText},
	{"bib_seriesPosition", "BibSeriesPosition", KindText},
	{"dc_publisher", "DcPublisher", KindText},
	{"dc_creator", "DcCreator", KindText},
	{"dc_identifier", "DcIdentifier", KindText},
	{"dc_relation", "DcRelation", KindText},
	{"dc_language", "DcLanguage", KindStrings},
	{"dc_rights", "DcRights", KindText},
	{"dc_description", "DcDescription", KindText},
	{"dc_subject", "DcSubject", KindText},
	{"dc_type", "DcType", KindText},
	{"dc_format", "DcFormat", KindText},
	{"emma_formatFeature", "EmmaFormatFeature", KindStrings},
	{"dcterms_dateAccepted", "DctermsDateAccepted", KindDate},
	{"dcterms_dateCopyright", "DctermsDateCopyright", KindText},
	{"rem_source", "RemSource", KindText},
	{"rem_metadataSource", "RemMetadataSource", KindText},
	{"rem_remediatedBy", "RemRemediatedBy", KindText},
	{"rem_complete", "RemComplete", KindBool},
	{"rem_coverage", "RemCoverage", KindText},
	{"rem_remediatedAspects", "RemRemediatedAspects", KindStrings},
	{"rem_textQuality", "RemTextQuality", KindText},
	{"rem_status", "RemStatus", KindText},
	{"rem_remediationDate", "RemRemediationDate", KindDate},
	{"rem_comments", "RemComments", KindText},
	{"s_accessibilityFeature", "SAccessibilityFeature", KindStrings},
	{"s_accessibilityControl", "SAccessibilityControl", KindStrings},
	{"s_accessibilityHazard", "SAccessibilityHazard", KindStrings},
	{"s_accessMode", "SAccessMode", KindStrings},
	{"s_accessModeSufficient", "SAccessModeSufficient", KindStrings},
	{"s_accessibilitySummary", "SAccessibilitySummary", KindText},
	{"backup", "Backup", KindJSON},
	{"last_indexed", "LastIndexed", KindTime},
	{"submission_id", "SubmissionID", KindText},
	{"field_error", "FieldError", KindJSON},
}

var itemColumnIndex = func() map[string]int {
	m := map[string]int{}
	for i, c := range itemColumns {
		m[c.name] = i
	}
	return m
}()

// ManifestItem column groups (ManifestItem::FieldMethods).
var (
	// ItemClientCols is CLIENT_COLS.
	ItemClientCols = []string{"editing", "deleting", "last_lookup", "last_submit"}
	// ItemDateCols is DATE_COLS.
	ItemDateCols = []string{"last_saved", "last_lookup", "last_submit", "created_at", "last_indexed"}
	// ItemGridCols is GRID_COLS.
	ItemGridCols = []string{"row", "delta"}
	// ItemIDCols is ID_COLS.
	ItemIDCols = []string{"id", "manifest_id", "submission_id"}
	// ItemStatusCols is STATUS_COLS.
	ItemStatusCols = []string{"data_status", "file_status", "ready_status"}
	// ItemTransientCols is TRANSIENT_COLS.
	ItemTransientCols = []string{"editing", "deleting", "backup", "field_error"}
	// ItemNoShowCols is NO_SHOW_COLS.
	ItemNoShowCols = []string{
		"id", "manifest_id", "row", "delta", "editing", "deleting", "last_lookup", "created_at", "backup",
		"last_indexed", "submission_id", "field_error",
	}
)

// ItemNonDataCols is NON_DATA_COLS (CLIENT_COLS + TRANSIENT_COLS).
var ItemNonDataCols = union(ItemClientCols, ItemTransientCols)

// ItemNonEditCols is NON_EDIT_COLS (ID_COLS + DATE_COLS + TRANSIENT_COLS).
var ItemNonEditCols = union(ItemIDCols, ItemDateCols, ItemTransientCols)

// ItemNonBackupCols is NON_BACKUP_COLS (GRID + ID + DATE + TRANSIENT).
var ItemNonBackupCols = union(ItemGridCols, ItemIDCols, ItemDateCols, ItemTransientCols)

// ItemNonDataKeys is ManifestItemConcern::NON_DATA_KEYS (NON_DATA_COLS
// without field_error).
var ItemNonDataKeys = without(ItemNonDataCols, "field_error")

// ItemRecordKeys is ManifestItemConcern::RECORD_KEYS: the columns that are
// not EMMA data (RECORD_COLUMNS without repository).
var ItemRecordKeys = []string{
	"id", "manifest_id", "row", "delta", "editing", "deleting", "last_saved", "last_lookup", "last_submit",
	"created_at", "updated_at", "data_status", "file_status", "ready_status", "file_data", "backup",
	"last_indexed", "submission_id", "field_error",
}

func union(lists ...[]string) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range lists {
		for _, s := range l {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func without(list []string, drop ...string) []string {
	var out []string
outer:
	for _, s := range list {
		for _, d := range drop {
			if s == d {
				continue outer
			}
		}
		out = append(out, s)
	}
	return out
}

// ItemColumns returns the manifest_items column names in database order.
func ItemColumns() []string {
	out := make([]string, len(itemColumns))
	for i, c := range itemColumns {
		out[i] = c.name
	}
	return out
}

// ItemColumnKind returns the kind of a column (ok false for a non-column).
func ItemColumnKind(name string) (ColumnKind, bool) {
	i, ok := itemColumnIndex[name]
	if !ok {
		return 0, false
	}
	return itemColumns[i].kind, true
}

func itemField(it *ManifestItem, name string) (reflect.Value, itemColumn, bool) {
	i, ok := itemColumnIndex[name]
	if !ok {
		return reflect.Value{}, itemColumn{}, false
	}
	c := itemColumns[i]
	return reflect.ValueOf(it).Elem().FieldByName(c.field), c, true
}

// DateString is the ISO date of a date column ("" when NULL).
func DateString(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}

// ParseDate is the date column value of an ISO date ("" is NULL).
func ParseDate(s string) (pgtype.Date, bool) {
	if s == "" {
		return pgtype.Date{}, true
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return pgtype.Date{}, false
	}
	return pgtype.Date{Time: t, Valid: true}, true
}

// UUIDString is the canonical text of a uuid column ("" when NULL).
func UUIDString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ParseUUID parses a manifest id (Manifest::EmmaIdentification#valid_id?).
func ParseUUID(s string) (pgtype.UUID, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !ValidUUID(s) {
		return pgtype.UUID{}, false
	}
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return pgtype.UUID{}, false
	}
	return u, true
}

// ValidUUID is the manifest id pattern /^\h{8}-\h{4}-\h{4}-\h{4}-\h{12}$/.
func ValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return false
			}
		}
	}
	return true
}

// ItemValue returns a column value in plain form: nil, string, []string,
// bool, int64, time.Time, a date as "YYYY-MM-DD", or the raw JSON
// (json.RawMessage) of a JSON column.
func ItemValue(it *ManifestItem, name string) any {
	v, c, ok := itemField(it, name)
	if !ok {
		return nil
	}
	switch c.kind {
	case KindID:
		return v.Int()
	case KindUUID:
		if s := UUIDString(it.ManifestID); s != "" {
			return s
		}
		return nil
	case KindDate:
		d, _ := v.Interface().(pgtype.Date)
		if s := DateString(d); s != "" {
			return s
		}
		return nil
	case KindStrings:
		s, _ := v.Interface().([]string)
		if s == nil {
			return nil
		}
		return s
	case KindJSON:
		b, _ := v.Interface().([]byte)
		if len(b) == 0 || string(b) == "null" {
			return nil
		}
		return json.RawMessage(b)
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	switch x := v.Interface().(type) {
	case int32:
		return int64(x)
	case time.Time:
		if x.IsZero() {
			return nil
		}
		return x
	default:
		return x
	}
}

// SetItemValue assigns a column from a plain value (see ItemValue); strings
// are converted for numeric, boolean, date and time columns.
func SetItemValue(it *ManifestItem, name string, val any) error {
	v, c, ok := itemField(it, name)
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownColumn, name)
	}
	if val == nil {
		v.Set(reflect.Zero(v.Type()))
		return nil
	}
	switch c.kind {
	case KindID:
		n, ok := toInt64(val)
		if !ok {
			return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
		}
		v.SetInt(n)
	case KindUUID:
		u, ok := ParseUUID(fmt.Sprint(val))
		if !ok {
			return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
		}
		it.ManifestID = u
	case KindInt:
		n, ok := toInt64(val)
		if !ok {
			return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
		}
		i := int32(n) //nolint:gosec // row numbers
		v.Set(reflect.ValueOf(&i))
	case KindBool:
		var b bool
		switch x := val.(type) {
		case bool:
			b = x
		case string:
			switch strings.ToLower(strings.TrimSpace(x)) {
			case "true", "t", "1", "yes", "on":
				b = true
			case "false", "f", "0", "no", "off":
				b = false
			case "":
				v.Set(reflect.Zero(v.Type()))
				return nil
			default:
				return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
			}
		default:
			return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
		}
		v.Set(reflect.ValueOf(&b))
	case KindTime:
		t, ok := val.(time.Time)
		if !ok {
			if s, isStr := val.(string); isStr {
				var err error
				if t, err = time.Parse(time.RFC3339Nano, s); err != nil {
					return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
				}
			} else {
				return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
			}
		}
		t = t.UTC()
		if v.Kind() == reflect.Pointer {
			v.Set(reflect.ValueOf(&t))
		} else {
			v.Set(reflect.ValueOf(t))
		}
	case KindText:
		s := fmt.Sprint(val)
		if l, ok := val.([]string); ok {
			s = strings.Join(l, ";\n")
		}
		v.Set(reflect.ValueOf(&s))
	case KindStrings:
		var l []string
		switch x := val.(type) {
		case []string:
			l = append([]string{}, x...)
		case string:
			l = []string{x}
		default:
			return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
		}
		v.Set(reflect.ValueOf(l))
	case KindDate:
		d, ok := ParseDate(fmt.Sprint(val))
		if !ok {
			return fmt.Errorf("%w: %s %v", ErrInvalidValue, name, val)
		}
		v.Set(reflect.ValueOf(d))
	case KindJSON:
		var b []byte
		switch x := val.(type) {
		case json.RawMessage:
			b = append([]byte{}, x...)
		case []byte:
			b = append([]byte{}, x...)
		default:
			var err error
			if b, err = json.Marshal(x); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		v.Set(reflect.ValueOf(b))
	}
	return nil
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

// jsonValue is the JSON form of a plain column value (times in the
// ActiveSupport format).
func jsonValue(v any) any {
	if t, ok := v.(time.Time); ok {
		return t.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	return v
}

// ItemFields is ManifestItem#fields as JSON: every column in database
// order, the JSON columns decoded, except the given columns.
func ItemFields(it *ManifestItem, except ...string) *rec.Map {
	m := rec.NewMap()
	skip := map[string]bool{}
	for _, e := range except {
		skip[e] = true
	}
	for _, c := range itemColumns {
		if skip[c.name] {
			continue
		}
		m.Set(c.name, jsonValue(ItemValue(it, c.name)))
	}
	return m
}

// ItemShowValues is SerializationConcern#show_values for a manifest item:
// the fields with file_data (decoded) moved to the end.
func ItemShowValues(it *ManifestItem) *rec.Map {
	m := ItemFields(it, "file_data")
	m.Set("file_data", jsonValue(ItemValue(it, "file_data")))
	return m
}

// ItemFileData decodes the file_data column (nil when blank).
func ItemFileData(it *ManifestItem) map[string]any {
	return decodeObject(it.FileData)
}

// ItemFieldError decodes the field_error column (nil when blank).
func ItemFieldError(it *ManifestItem) map[string]any {
	return decodeObject(it.FieldError)
}

// ItemBackup decodes the backup column (nil when blank).
func ItemBackup(it *ManifestItem) map[string]any {
	return decodeObject(it.Backup)
}

func decodeObject(b []byte) map[string]any {
	if len(b) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil
	}
	return m
}

// copyItemParams fills a sqlc parameter struct from an item by field name.
func copyItemParams(dst any, it *ManifestItem) {
	d := reflect.ValueOf(dst).Elem()
	s := reflect.ValueOf(it).Elem()
	for i := range d.NumField() {
		name := d.Type().Field(i).Name
		if f := s.FieldByName(name); f.IsValid() {
			d.Field(i).Set(f)
		}
	}
}

type itemColumnInfo struct{}

func (itemColumnInfo) Column(name string) (bool, bool) {
	k, ok := ItemColumnKind(name)
	return ok, k == KindStrings
}

func (itemColumnInfo) Names() []string { return ItemColumns() }

// ItemColumnInfo describes the manifest_items columns for attribute
// normalization (database_columns).
var ItemColumnInfo = itemColumnInfo{}
