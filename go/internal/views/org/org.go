// Package org holds the view models of the "/org" pages (OrgDecorator /
// OrgsDecorator and app/views/org/**): the field values of an organization
// for the generic model pages, and the JSON and XML serializations.
package org

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/web"
)

// Controller is the controller (and locale) name of the org pages.
const Controller = "org"

// TimeFormat is how Rails renders a TimeWithZone (`2026-12-04 19:32:53 UTC`).
const TimeFormat = "2006-01-02 15:04:05 UTC"

// FormTimeFormat is the value format of a datetime-local input.
const FormTimeFormat = "2006-01-02T15:04:05"

// IDSFields are the administrator-only IDS Network member mapping fields
// (section 4b.7). Their labels are defined here because the locale files
// are copied verbatim from the Rails application.
//
// TODO(Q2): the keyed gateway routes that will authorize with
// X-School-Id / X-Library-Id against these columns are not decided yet.
var IDSFields = []model.Field{
	{Name: "ids_school_id", Label: "IDS School ID", Tooltip: "The IDS Network school identifier of this organization (for keyed IDS API calls)", Type: "text", Max: 1},
	{Name: "ids_library_id", Label: "IDS Library ID", Tooltip: "The IDS Network library identifier of this organization (for keyed IDS API calls)", Type: "text", Max: 1},
}

// NewBuilder returns the model page builder of the org pages.
func NewBuilder(store *i18n.Store) *model.Builder {
	return &model.Builder{
		Config: model.LoadConfig(store, Controller),
		Model:  authz.Org,
		Extra: func(viewer *auth.Identity) []model.Field {
			if viewer.Administrator() {
				return IDSFields
			}
			return nil
		},
	}
}

// Record is an organization with the values its pages show.
type Record struct {
	Org *data.Org
	// Contacts are the users listed in orgs.contact (Org#contacts).
	Contacts      []data.User
	UploadCount   int64
	ManifestCount int64
	Store         *i18n.Store
}

// ID implements model.Record.
func (r Record) ID() int64 { return r.Org.ID }

// Subject implements model.Record.
func (r Record) Subject() authz.Subject {
	return authz.RecordSubject(authz.OrgRecord{ID: r.Org.ID})
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func timeValue(t *time.Time) model.Value {
	if t == nil || t.IsZero() {
		return model.Value{}
	}
	return model.Value{Text: t.UTC().Format(TimeFormat), Form: t.UTC().Format(FormTimeFormat)}
}

func text(s string) model.Value { return model.Value{Text: s, Form: s} }

// Value implements model.Record.
func (r Record) Value(f model.Field) model.Value {
	o := r.Org
	switch f.Name {
	case "id":
		if o.ID == 0 {
			return model.Value{}
		}
		return text(strconv.FormatInt(o.ID, 10))
	case "short_name":
		return text(str(o.ShortName))
	case "long_name":
		return text(str(o.LongName))
	case "provider":
		return text(str(o.Provider))
	case "ids_school_id":
		return text(str(o.IdsSchoolID))
	case "ids_library_id":
		return text(str(o.IdsLibraryID))
	case "ip_domain":
		var items []string
		for _, d := range o.IpDomain {
			if d != nil {
				items = append(items, *d)
			}
		}
		return model.Value{Items: items, Form: strings.Join(items, "; ")}
	case "contact":
		var ids, names []string
		for _, u := range r.Contacts {
			ids = append(ids, strconv.FormatInt(u.ID, 10))
			names = append(names, u.Email)
		}
		v := model.Value{Text: strings.Join(names, ", "), Raw: strings.Join(ids, "|"), HasRaw: true}
		if len(ids) > 0 {
			v.Form = ids[0]
		}
		return v
	case "upload_count":
		return text(strconv.FormatInt(r.UploadCount, 10))
	case "manifest_count":
		return text(strconv.FormatInt(r.ManifestCount, 10))
	case "status":
		s := str(o.Status)
		return model.Value{Text: model.EnumLabel(r.Store, "MemberStatus", s), Raw: s, HasRaw: true, Form: s}
	case "status_date":
		return timeValue(o.StatusDate)
	case "start_date":
		return timeValue(o.StartDate)
	case "created_at":
		return timeValue(&o.CreatedAt)
	case "updated_at":
		return timeValue(&o.UpdatedAt)
	}
	return model.Value{}
}

// jsonTime renders a time as ActiveSupport::JSON does (ISO 8601, UTC,
// milliseconds).
func jsonTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func jsonStr(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

// JSONRaw returns a json column value for embedding (nil for NULL).
func JSONRaw(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}

// JSON is app/views/org/_details.json.jbuilder: the columns (sorted by
// name), the synthetic upload_count and manifest_count, and the url. The
// IDS member columns are not part of the serialization.
func JSON(r Record, baseURL string) *web.OrderedMap {
	o := r.Org
	domains := []any{}
	for _, d := range o.IpDomain {
		domains = append(domains, jsonStr(d))
	}
	var contact any
	if o.Contact != nil {
		list := []any{}
		for _, c := range o.Contact {
			if c == nil {
				list = append(list, nil)
			} else {
				list = append(list, *c)
			}
		}
		contact = list
	}
	var ipDomain any
	if o.IpDomain != nil {
		ipDomain = domains
	}
	return web.NewOrderedMap().
		Set("contact", contact).
		Set("created_at", jsonTime(&o.CreatedAt)).
		Set("history", JSONRaw(o.History)).
		Set("id", o.ID).
		Set("info", JSONRaw(o.Info)).
		Set("ip_domain", ipDomain).
		Set("long_name", jsonStr(o.LongName)).
		Set("provider", jsonStr(o.Provider)).
		Set("short_name", jsonStr(o.ShortName)).
		Set("start_date", jsonTime(o.StartDate)).
		Set("status", jsonStr(o.Status)).
		Set("status_date", jsonTime(o.StatusDate)).
		Set("updated_at", jsonTime(&o.UpdatedAt)).
		Set("upload_count", r.UploadCount).
		Set("manifest_count", r.ManifestCount).
		Set("url", baseURL+"/org/show/"+strconv.FormatInt(o.ID, 10)+".json")
}

// xmlTime renders a time as TimeWithZone#to_s.
func xmlTime(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := t.UTC().Format(TimeFormat)
	return &s
}

// RubyStrings is Array#inspect for strings (nil elements as "nil").
func RubyStrings(list []*string) *string {
	if list == nil {
		return nil
	}
	parts := make([]string, 0, len(list))
	for _, s := range list {
		if s == nil {
			parts = append(parts, "nil")
		} else {
			parts = append(parts, strconv.Quote(*s))
		}
	}
	out := "[" + strings.Join(parts, ", ") + "]"
	return &out
}

// RubyInts is Array#inspect for integers (nil elements as "nil").
func RubyInts(list []*int64) *string {
	if list == nil {
		return nil
	}
	parts := make([]string, 0, len(list))
	for _, n := range list {
		if n == nil {
			parts = append(parts, "nil")
		} else {
			parts = append(parts, strconv.FormatInt(*n, 10))
		}
	}
	out := "[" + strings.Join(parts, ", ") + "]"
	return &out
}

// XMLField is one element of a record's XML serialization (nil value:
// empty element).
type XMLField struct {
	Name  string
	Value *string
}

// WriteXML writes `<tag id="N">` with one element per field
// (app/views/<ctrl>/_details.xml.builder).
func WriteXML(b *web.XMLBuilder, tag string, id int64, fields []XMLField) {
	b.Raw(`<` + tag + ` id="` + strconv.FormatInt(id, 10) + `">` + "\n")
	for _, f := range fields {
		if f.Value == nil {
			b.Raw("  <" + f.Name + "/>\n")
		} else {
			b.Raw("  <" + f.Name + ">" + web.XMLText(*f.Value) + "</" + f.Name + ">\n")
		}
	}
	b.Raw("</" + tag + ">\n")
}

// XML is app/views/org/_details.xml.builder: <org id="N"> with every other
// column (database order) except the IDS member columns.
func XML(b *web.XMLBuilder, o *data.Org) {
	WriteXML(b, "org", o.ID, []XMLField{
		{"short_name", o.ShortName},
		{"long_name", o.LongName},
		{"ip_domain", RubyStrings(o.IpDomain)},
		{"provider", o.Provider},
		{"contact", RubyInts(o.Contact)},
		{"start_date", xmlTime(o.StartDate)},
		{"status", o.Status},
		{"status_date", xmlTime(o.StatusDate)},
		{"info", RubyJSON(o.Info)},
		{"history", RubyJSON(o.History)},
		{"created_at", xmlTime(&o.CreatedAt)},
		{"updated_at", xmlTime(&o.UpdatedAt)},
	})
}

// RubyJSON is Object#inspect for a json column value as ActiveRecord
// decodes it (Ruby 3.4 Hash#inspect: `{"key" => "value"}`); nil for NULL.
func RubyJSON(b []byte) *string {
	if len(b) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var sb strings.Builder
	if err := rubyValue(dec, &sb); err != nil {
		s := string(b)
		return &s
	}
	s := sb.String()
	return &s
}

func rubyValue(dec *json.Decoder, sb *strings.Builder) error {
	t, err := dec.Token()
	if err != nil {
		return err
	}
	switch v := t.(type) {
	case json.Delim:
		closing, open := "]", "["
		if v == '{' {
			closing, open = "}", "{"
		}
		sb.WriteString(open)
		first := true
		for dec.More() {
			if !first {
				sb.WriteString(", ")
			}
			first = false
			if v == '{' {
				k, err := dec.Token()
				if err != nil {
					return err
				}
				key, _ := k.(string)
				sb.WriteString(strconv.Quote(key) + " => ")
			}
			if err := rubyValue(dec, sb); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return err
		}
		sb.WriteString(closing)
	case string:
		sb.WriteString(strconv.Quote(v))
	case json.Number:
		sb.WriteString(v.String())
	case bool:
		sb.WriteString(strconv.FormatBool(v))
	case nil:
		sb.WriteString("nil")
	}
	return nil
}
