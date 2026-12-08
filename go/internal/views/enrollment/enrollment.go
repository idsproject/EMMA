// Package enrollment holds the view models of the "/enrollment" pages
// (EnrollmentDecorator / EnrollmentsDecorator, EnrollmentHelper and
// app/views/enrollment/**): the field values of an enrollment request for
// the generic model pages, and the JSON and XML serializations.
package enrollment

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/views/org"
	"github.com/idsproject/emma/internal/web"
)

// Controller is the controller (and locale) name of the enrollment pages.
const Controller = "enrollment"

// NewBuilder returns the model page builder of the enrollment pages.
func NewBuilder(store *i18n.Store) *model.Builder {
	return &model.Builder{
		Config: model.LoadConfig(store, Controller),
		Model:  authz.Enrollment,
		Blank:  model.EmptyValue,
	}
}

// Record is an enrollment request.
type Record struct {
	Enrollment *data.Enrollment
}

// ID implements model.Record.
func (r Record) ID() int64 { return r.Enrollment.ID }

// Subject implements model.Record. Enrollment rules have no conditions,
// so the model type is the subject.
func (r Record) Subject() authz.Subject { return authz.ModelSubject(authz.Enrollment) }

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func text(s string) model.Value { return model.Value{Text: s, Form: s} }

func timeValue(t time.Time) model.Value {
	if t.IsZero() {
		return model.Value{}
	}
	return model.Value{Text: t.UTC().Format(org.TimeFormat), Form: t.UTC().Format(org.FormTimeFormat)}
}

// UsersText is EnrollmentDecorator#table_org_users_value: one line per user,
// "First Last (email)".
func UsersText(users []*data.OrgUser) string {
	var lines []string
	for _, u := range users {
		name := strings.Join(nonBlank(u.Get("first_name"), u.Get("last_name")), " ")
		email := u.Get("email")
		if email != "" && name != "" {
			email = "(" + email + ")"
		}
		if line := strings.Join(nonBlank(name, email), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func nonBlank(values ...string) []string {
	var out []string
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Value implements model.Record.
func (r Record) Value(f model.Field) model.Value {
	e := r.Enrollment
	switch f.Name {
	case "id":
		if e.ID == 0 {
			return model.Value{}
		}
		return text(strconv.FormatInt(e.ID, 10))
	case "short_name":
		return text(str(e.ShortName))
	case "long_name":
		return text(str(e.LongName))
	case "ip_domain":
		var items []string
		for _, d := range e.IpDomain {
			if d != nil {
				items = append(items, *d)
			}
		}
		return model.Value{Items: items, Form: strings.Join(items, "; ")}
	case "org_users":
		users := data.OrgUsersOf(e)
		v := model.Value{Text: UsersText(users)}
		if len(users) > 0 {
			v.Form = string(e.OrgUsers)
		}
		return v
	case "request_notes":
		return text(str(e.RequestNotes))
	case "admin_notes":
		return text(str(e.AdminNotes))
	case "created_at":
		return timeValue(e.CreatedAt)
	case "updated_at":
		return timeValue(e.UpdatedAt)
	}
	return model.Value{}
}

// Subfields returns the form subfield values of org_users (the first
// user, as EnrollmentDecorator#render_form_user shows).
func (r Record) Subfields(model.Field) map[string]string {
	users := data.OrgUsersOf(r.Enrollment)
	out := map[string]string{}
	if len(users) > 0 {
		for _, sf := range model.UserSubfields {
			out[sf.Name] = users[0].Get(sf.Name)
		}
	}
	return out
}

func jsonStr(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func jsonTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// JSON is app/views/enrollment/_details.json.jbuilder: the columns (sorted
// by name) and the url.
func JSON(e *data.Enrollment, baseURL string) *web.OrderedMap {
	var domains any
	if e.IpDomain != nil {
		list := []any{}
		for _, d := range e.IpDomain {
			list = append(list, jsonStr(d))
		}
		domains = list
	}
	var users any
	if len(e.OrgUsers) > 0 {
		users = json.RawMessage(e.OrgUsers)
	}
	return web.NewOrderedMap().
		Set("admin_notes", jsonStr(e.AdminNotes)).
		Set("created_at", jsonTime(e.CreatedAt)).
		Set("id", e.ID).
		Set("ip_domain", domains).
		Set("long_name", jsonStr(e.LongName)).
		Set("org_users", users).
		Set("request_notes", jsonStr(e.RequestNotes)).
		Set("short_name", jsonStr(e.ShortName)).
		Set("updated_at", jsonTime(e.UpdatedAt)).
		Set("url", baseURL+"/enrollment/show/"+strconv.FormatInt(e.ID, 10)+".json")
}

func xmlTime(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(org.TimeFormat)
	return &s
}

// XML is app/views/enrollment/_details.xml.builder.
func XML(b *web.XMLBuilder, e *data.Enrollment) {
	org.WriteXML(b, "enrollment", e.ID, []org.XMLField{
		{Name: "short_name", Value: e.ShortName},
		{Name: "long_name", Value: e.LongName},
		{Name: "ip_domain", Value: org.RubyStrings(e.IpDomain)},
		{Name: "org_users", Value: org.RubyJSON(e.OrgUsers)},
		{Name: "request_notes", Value: e.RequestNotes},
		{Name: "admin_notes", Value: e.AdminNotes},
		{Name: "created_at", Value: xmlTime(e.CreatedAt)},
		{Name: "updated_at", Value: xmlTime(e.UpdatedAt)},
	})
}
