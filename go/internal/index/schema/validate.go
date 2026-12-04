package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type kind int

const (
	kindString kind = iota
	kindStrings
	kindDay
	kindYear
	kindBool
)

type fieldSpec struct {
	name     string
	kind     kind
	enum     string
	required bool
}

// ingestionFields are the IngestionRecord fields (the MetadataCommonRecord
// schema, app/records/search/record/metadata_common_record.rb) in schema
// order. Any other field of a submitted document is dropped silently.
//
// The required fields are the ones without which the index cannot identify
// or display a record; the Rails IngestionRecord always supplies them.
var ingestionFields = []fieldSpec{
	{name: "emma_repository", kind: kindString, enum: EnumEmmaRepository, required: true},
	{name: "emma_collection", kind: kindStrings},
	{name: "emma_repositoryRecordId", kind: kindString, required: true},
	{name: "emma_retrievalLink", kind: kindString},
	{name: "emma_webPageLink", kind: kindString},
	{name: "emma_lastRemediationDate", kind: kindDay},
	{name: "emma_sortDate", kind: kindDay},
	{name: "emma_repositoryUpdateDate", kind: kindDay},
	{name: "emma_repositoryMetadataUpdateDate", kind: kindDay},
	{name: "emma_publicationDate", kind: kindDay},
	{name: "emma_lastRemediationNote", kind: kindString},
	{name: "emma_version", kind: kindString},
	{name: "emma_formatVersion", kind: kindString},
	{name: "emma_formatFeature", kind: kindStrings, enum: EnumFormatFeature},

	{name: "dc_title", kind: kindString, required: true},
	{name: "dc_creator", kind: kindStrings},
	{name: "dc_identifier", kind: kindStrings},
	{name: "dc_publisher", kind: kindString},
	{name: "dc_relation", kind: kindStrings},
	{name: "dc_language", kind: kindStrings},
	{name: "dc_rights", kind: kindString, enum: EnumRights},
	{name: "dc_description", kind: kindString},
	{name: "dc_format", kind: kindString, enum: EnumDublinCoreFormat, required: true},
	{name: "dc_type", kind: kindString, enum: EnumDcmiType},
	{name: "dc_subject", kind: kindStrings},
	{name: "dcterms_dateAccepted", kind: kindDay},
	{name: "dcterms_dateCopyright", kind: kindYear},

	{name: "s_accessibilityFeature", kind: kindStrings, enum: EnumA11yFeature},
	{name: "s_accessibilityControl", kind: kindStrings, enum: EnumA11yControl},
	{name: "s_accessibilityHazard", kind: kindStrings, enum: EnumA11yHazard},
	{name: "s_accessibilityAPI", kind: kindStrings, enum: EnumA11yAPI},
	{name: "s_accessibilitySummary", kind: kindString},
	{name: "s_accessMode", kind: kindStrings, enum: EnumA11yAccessMode},
	{name: "s_accessModeSufficient", kind: kindStrings, enum: EnumA11ySufficient},

	{name: "rem_source", kind: kindString, enum: EnumSourceType},
	{name: "rem_metadataSource", kind: kindStrings},
	{name: "rem_remediatedBy", kind: kindStrings},
	{name: "rem_complete", kind: kindBool},
	{name: "rem_coverage", kind: kindString},
	{name: "rem_remediatedAspects", kind: kindStrings, enum: EnumRemediatedAspects},
	{name: "rem_textQuality", kind: kindString, enum: EnumTextQuality},
	{name: "rem_status", kind: kindString, enum: EnumRemediationStatus},
	{name: "rem_remediationDate", kind: kindDay},
	{name: "rem_comments", kind: kindString},
	{name: "rem_remediationComments", kind: kindString},
}

// identifierFields are the IdentifierRecord fields.
var identifierFields = []fieldSpec{
	{name: "emma_recordId", kind: kindString},
	{name: "emma_repository", kind: kindString, enum: EnumEmmaRepository},
	{name: "emma_repositoryRecordId", kind: kindString},
	{name: "emma_formatVersion", kind: kindString},
	{name: "dc_format", kind: kindString, enum: EnumDublinCoreFormat},
}

var (
	reDay      = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})`)
	reYear     = regexp.MustCompile(`^(\d{4})`)
	reIDSafe   = regexp.MustCompile(`^[^\s-]+$`)
	reIDSafeV  = regexp.MustCompile(`^[^\s]+$`)
	jsonQuoter = strings.NewReplacer(`\`, `\\`, `'`, `\'`)
)

// RequiredMessage is the error text for a missing required property, in
// the form IngestService::Error#parse_create_errors recognizes.
func RequiredMessage(field string) string {
	return fmt.Sprintf(" : '%s' is a required property", field)
}

// FieldMessage is the error text for an invalid value at position idx of a
// field ("FIELD,N : MESSAGE").
func FieldMessage(field string, idx int, msg string) string {
	return fmt.Sprintf("%s,%d : %s", field, idx, msg)
}

func quote(s string) string {
	return "'" + jsonQuoter.Replace(s) + "'"
}

// ParseDay normalizes an IsoDay value ("YYYY-MM-DD", optionally followed by
// a time) to "YYYY-MM-DD". ok is false if it is not a valid date.
func ParseDay(s string) (string, bool) {
	m := reDay.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", false
	}
	day := m[1] + "-" + m[2] + "-" + m[3]
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return "", false
	}
	return day, true
}

// decodeFields reads the known fields of one JSON object, checking types,
// enumerations and required fields. It returns the cleaned object and the
// error messages for the document.
func decodeFields(raw json.RawMessage, specs []fieldSpec, enums *Enums) (map[string]any, []string) {
	var obj map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, []string{" : document is not an object"}
	}
	out := map[string]any{}
	var errs []string
	for _, f := range specs {
		val, present := obj[f.name]
		if present && string(bytes.TrimSpace(val)) == "null" {
			present = false
		}
		if !present {
			if f.required {
				errs = append(errs, RequiredMessage(f.name))
			}
			continue
		}
		v, ferrs := decodeField(f, val, enums)
		errs = append(errs, ferrs...)
		if v != nil {
			out[f.name] = v
		} else if f.required && len(ferrs) == 0 {
			errs = append(errs, RequiredMessage(f.name))
		}
	}
	return out, errs
}

func decodeField(f fieldSpec, val json.RawMessage, enums *Enums) (any, []string) {
	switch f.kind {
	case kindStrings:
		var list []any
		if err := json.Unmarshal(val, &list); err != nil {
			return nil, []string{FieldMessage(f.name, 0, string(bytes.TrimSpace(val))+" is not of type 'array'")}
		}
		var vals []string
		var errs []string
		for i, item := range list {
			s, ok := item.(string)
			if !ok {
				errs = append(errs, FieldMessage(f.name, i, fmt.Sprintf("%v is not of type 'string'", item)))
				continue
			}
			if s = strings.TrimSpace(s); s == "" {
				continue
			}
			if f.enum != "" && !enums.Valid(f.enum, s) {
				errs = append(errs, FieldMessage(f.name, i, quote(s)+" is not one of the allowed values"))
				continue
			}
			vals = append(vals, s)
		}
		if len(vals) == 0 {
			return nil, errs
		}
		return vals, errs
	case kindBool:
		var b bool
		if err := json.Unmarshal(val, &b); err == nil {
			return b, nil
		}
		var s string
		if err := json.Unmarshal(val, &s); err == nil {
			switch strings.ToLower(strings.TrimSpace(s)) {
			case "true":
				return true, nil
			case "false":
				return false, nil
			case "":
				return nil, nil
			}
		}
		return nil, []string{FieldMessage(f.name, 0, string(bytes.TrimSpace(val))+" is not of type 'boolean'")}
	}

	var s string
	if err := json.Unmarshal(val, &s); err != nil {
		var n json.Number
		if f.kind != kindYear || json.Unmarshal(val, &n) != nil {
			return nil, []string{FieldMessage(f.name, 0, string(bytes.TrimSpace(val))+" is not of type 'string'")}
		}
		s = n.String()
	}
	if s = strings.TrimSpace(s); s == "" {
		return nil, nil
	}
	switch f.kind {
	case kindDay:
		day, ok := ParseDay(s)
		if !ok {
			return nil, []string{FieldMessage(f.name, 0, quote(s)+" is not a 'date'")}
		}
		return day, nil
	case kindYear:
		m := reYear.FindStringSubmatch(s)
		if m == nil {
			return nil, []string{FieldMessage(f.name, 0, quote(s)+" is not a 'year'")}
		}
		return m[1], nil
	}
	if f.enum != "" && !enums.Valid(f.enum, s) {
		return nil, []string{FieldMessage(f.name, 0, quote(s)+" is not one of the allowed values")}
	}
	return s, nil
}

// ParseIngestion validates one submitted IngestionRecord document and
// returns the record with its index-computed fields filled in, or the error
// messages for the document. Unknown fields are dropped silently.
func ParseIngestion(raw json.RawMessage, enums *Enums) (*Record, []string) {
	fields, errs := decodeFields(raw, ingestionFields, enums)
	if fields != nil {
		if rid, ok := fields["emma_repositoryRecordId"].(string); ok && !reIDSafe.MatchString(rid) {
			errs = append(errs, FieldMessage("emma_repositoryRecordId", 0, quote(rid)+" must not contain '-' or spaces"))
		}
		if v, ok := fields["emma_formatVersion"].(string); ok && !reIDSafeV.MatchString(v) {
			errs = append(errs, FieldMessage("emma_formatVersion", 0, quote(v)+" must not contain spaces"))
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	rec, err := recordFrom(fields)
	if err != nil {
		return nil, []string{" : " + err.Error()}
	}
	Complete(rec)
	return rec, nil
}

func recordFrom(fields map[string]any) (*Record, error) {
	b, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("encode record: %w", err)
	}
	var rec Record
	if err := json.Unmarshal(b, &rec); err != nil {
		return nil, fmt.Errorf("decode record: %w", err)
	}
	return &rec, nil
}

// ParseIdentifier validates one IdentifierRecord document. ok is false (with
// messages) when it does not identify a record: it needs emma_recordId, or
// emma_repository, emma_repositoryRecordId and dc_format.
func ParseIdentifier(raw json.RawMessage, enums *Enums) (Identifier, []string) {
	fields, errs := decodeFields(raw, identifierFields, enums)
	if len(errs) > 0 {
		return Identifier{}, errs
	}
	str := func(k string) string { s, _ := fields[k].(string); return s }
	id := Identifier{
		RecordID:           str("emma_recordId"),
		Repository:         str("emma_repository"),
		RepositoryRecordID: str("emma_repositoryRecordId"),
		FormatVersion:      str("emma_formatVersion"),
		Format:             str("dc_format"),
	}
	if id.Key() == "" {
		for _, f := range []string{"emma_repository", "emma_repositoryRecordId", "dc_format"} {
			if str(f) == "" {
				errs = append(errs, RequiredMessage(f))
			}
		}
	}
	return id, errs
}
