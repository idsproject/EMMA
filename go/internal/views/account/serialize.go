package account

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/web"
)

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

func jsonInt(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// OrgJSON is Org#as_json (columns in database order). The IDS member
// columns (ids_school_id, ids_library_id) are not part of the account
// serialization.
func OrgJSON(o *data.Org) any {
	if o == nil {
		return nil
	}
	domains := make([]any, 0, len(o.IpDomain))
	for _, d := range o.IpDomain {
		domains = append(domains, jsonStr(d))
	}
	contact := make([]any, 0, len(o.Contact))
	for _, c := range o.Contact {
		contact = append(contact, jsonInt(c))
	}
	m := web.NewOrderedMap().
		Set("id", o.ID).
		Set("short_name", jsonStr(o.ShortName)).
		Set("long_name", jsonStr(o.LongName)).
		Set("ip_domain", domains).
		Set("provider", jsonStr(o.Provider)).
		Set("contact", contact).
		Set("start_date", jsonTime(o.StartDate)).
		Set("status", jsonStr(o.Status)).
		Set("status_date", jsonTime(o.StatusDate)).
		Set("info", rawJSON(o.Info)).
		Set("history", rawJSON(o.History)).
		Set("created_at", jsonTime(&o.CreatedAt)).
		Set("updated_at", jsonTime(&o.UpdatedAt))
	return m
}

func rawJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}

// UserJSON is app/views/account/_details.json.jbuilder: every column whose
// name does not contain "password" in sorted order, then "org" and "url".
func UserJSON(r Row, baseURL string) *web.OrderedMap {
	u := r.User
	return web.NewOrderedMap().
		Set("access_token", jsonStr(u.AccessToken)).
		Set("address", jsonStr(u.Address)).
		Set("created_at", jsonTime(&u.CreatedAt)).
		Set("current_sign_in_at", jsonTime(u.CurrentSignInAt)).
		Set("current_sign_in_ip", jsonStr(u.CurrentSignInIp)).
		Set("effective_id", jsonInt(u.EffectiveID)).
		Set("email", u.Email).
		Set("first_name", jsonStr(u.FirstName)).
		Set("id", u.ID).
		Set("last_name", jsonStr(u.LastName)).
		Set("last_sign_in_at", jsonTime(u.LastSignInAt)).
		Set("last_sign_in_ip", jsonStr(u.LastSignInIp)).
		Set("org_id", jsonInt(u.OrgID)).
		Set("phone", jsonStr(u.Phone)).
		Set("preferred_email", jsonStr(u.PreferredEmail)).
		Set("provider", jsonStr(u.Provider)).
		Set("refresh_token", jsonStr(u.RefreshToken)).
		Set("remember_created_at", jsonTime(u.RememberCreatedAt)).
		Set("role", jsonStr(u.Role)).
		Set("sign_in_count", u.SignInCount).
		Set("status", jsonStr(u.Status)).
		Set("status_date", jsonTime(u.StatusDate)).
		Set("updated_at", jsonTime(&u.UpdatedAt)).
		Set("org", OrgJSON(r.Org)).
		Set("url", baseURL+"/account/show/"+strconv.FormatInt(u.ID, 10)+".json")
}

// xmlTime renders a time as TimeWithZone#to_s ("2026-12-04 19:32:53 UTC").
func xmlTime(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := t.UTC().Format(TimeFormat)
	return &s
}

func xmlInt(p *int64) *string {
	if p == nil {
		return nil
	}
	s := strconv.FormatInt(*p, 10)
	return &s
}

// WriteUserXML is app/views/account/_details.xml.builder: <user id="N">
// with every other column as an element in database order (nil values as
// empty elements). Credential columns are never exposed: encrypted_password
// is always empty and reset_password_token always nil.
func WriteUserXML(b *web.XMLBuilder, u *data.User) {
	empty := ""
	signIn := strconv.Itoa(int(u.SignInCount))
	created, updated := xmlTime(&u.CreatedAt), xmlTime(&u.UpdatedAt)
	fields := []struct {
		name  string
		value *string
	}{
		{"email", &u.Email},
		{"encrypted_password", &empty},
		{"reset_password_token", nil},
		{"reset_password_sent_at", xmlTime(u.ResetPasswordSentAt)},
		{"remember_created_at", xmlTime(u.RememberCreatedAt)},
		{"created_at", created},
		{"updated_at", updated},
		{"first_name", u.FirstName},
		{"last_name", u.LastName},
		{"access_token", u.AccessToken},
		{"refresh_token", u.RefreshToken},
		{"sign_in_count", &signIn},
		{"current_sign_in_at", xmlTime(u.CurrentSignInAt)},
		{"last_sign_in_at", xmlTime(u.LastSignInAt)},
		{"current_sign_in_ip", u.CurrentSignInIp},
		{"last_sign_in_ip", u.LastSignInIp},
		{"effective_id", xmlInt(u.EffectiveID)},
		{"provider", u.Provider},
		{"preferred_email", u.PreferredEmail},
		{"phone", u.Phone},
		{"address", u.Address},
		{"status", u.Status},
		{"status_date", xmlTime(u.StatusDate)},
		{"org_id", xmlInt(u.OrgID)},
		{"role", u.Role},
	}
	b.Raw(`<user id="` + strconv.FormatInt(u.ID, 10) + `">` + "\n")
	for _, f := range fields {
		if f.value == nil {
			b.Raw("  <" + f.name + "/>\n")
		} else {
			b.Raw("  ")
			b.Raw("<" + f.name + ">" + web.XMLText(*f.value) + "</" + f.name + ">\n")
		}
	}
	b.Raw("</user>\n")
}
