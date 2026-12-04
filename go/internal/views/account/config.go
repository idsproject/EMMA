// Package account renders the EMMA user account pages (app/views/account/**
// with AccountDecorator / AccountsDecorator and the BaseDecorator parts they
// use): the account table, details list, model form, select menus and
// delete page.
//
// Element ids, classes, data-* attributes, field names and nesting listed in
// go/docs/selectors/2.md are kept; other details follow WCAG 2.2 AA.
package account

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
)

// Field is the configuration of one account field
// (en.emma.record.account.<field>, adjusted by
// en.emma.page.account.display_fields).
type Field struct {
	Name    string
	Label   string
	Tooltip string
	// Type is "text", "number", "datetime", "Org", "RolePrototype" or
	// "MemberStatus".
	Type   string
	Min    int
	Max    int
	Origin string
	Role   string
	// Ignored fields are never displayed (max: 0 or `ignored: true`).
	Ignored bool
	// Synthetic fields are computed (upload_count, manifest_count).
	Synthetic bool
}

// Required is `min > 0`.
func (f Field) Required() bool { return f.Min > 0 }

// ReadOnly is `origin` other than "user".
func (f Field) ReadOnly() bool { return f.Origin != "" && f.Origin != "user" }

// Enum reports a menu-valued field.
func (f Field) Enum() bool { return f.Type == "RolePrototype" || f.Type == "MemberStatus" }

// Model reports a record-valued field (org_id).
func (f Field) Model() bool { return f.Type == "Org" }

// TypeClass is the CSS class of the field's value type.
func (f Field) TypeClass() string {
	switch {
	case f.Type == "number":
		return "numeric"
	case f.Enum():
		return "enum"
	case f.Model():
		return "model"
	case f.Type == "":
		return "text"
	}
	return f.Type
}

// Base is BaseDecorator::Fields#model_html_id: the CamelCase field name
// ("first_name" -> "FirstName").
func Base(name string) string {
	var b strings.Builder
	for p := range strings.SplitSeq(name, "_") {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

// Config is the account field configuration.
type Config struct {
	Store  *i18n.Store
	Fields []Field
	byName map[string]Field
}

func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

func fieldFrom(name string, m map[string]any) Field {
	f := Field{Name: name}
	f.Label, _ = m["label"].(string)
	f.Tooltip, _ = m["tooltip"].(string)
	f.Type, _ = m["type"].(string)
	f.Origin, _ = m["origin"].(string)
	f.Role, _ = m["role"].(string)
	f.Min = toInt(m["min"])
	f.Max = toInt(m["max"])
	if _, ok := m["max"]; ok && f.Max == 0 {
		f.Ignored = true
	}
	if b, ok := m["ignored"].(bool); ok && b {
		f.Ignored = true
	}
	return f
}

// LoadConfig reads the account field configuration from the locale files.
func LoadConfig(store *i18n.Store) *Config {
	c := &Config{Store: store, byName: map[string]Field{}}
	record, _ := store.Lookup("emma.record.account")
	rec, _ := record.(map[string]any)
	synth, _ := rec["_synthetic"].(map[string]any)
	display, _ := store.Lookup("emma.page.account.display_fields")
	list, _ := display.([]any)
	for _, item := range list {
		var name string
		var override map[string]any
		switch v := item.(type) {
		case string:
			name = v
		case map[string]any:
			for k, o := range v {
				name = k
				override, _ = o.(map[string]any)
			}
		}
		if name == "" {
			continue
		}
		base, _ := rec[name].(map[string]any)
		synthetic := false
		if base == nil {
			base, _ = synth[name].(map[string]any)
			synthetic = base != nil
		}
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range override {
			m[k] = v
		}
		f := fieldFrom(name, m)
		f.Synthetic = synthetic
		c.Fields = append(c.Fields, f)
		c.byName[name] = f
	}
	return c
}

// Field returns the configuration of a field.
func (c *Config) Field(name string) (Field, bool) {
	f, ok := c.byName[name]
	return f, ok
}

// visible reports whether the viewer may see the field
// (IdentityHelper#user_has_role? for the field's :role).
func visible(f Field, viewer *auth.Identity) bool {
	if f.Ignored {
		return false
	}
	if f.Role == "" {
		return true
	}
	return viewer.HasRole(f.Role)
}

// secretField is AccountDecorator#list_field_values' exclusion of
// /token|password|remember/ fields for non-developers.
func secretField(name string) bool {
	for _, s := range []string{"token", "password", "remember"} {
		if strings.Contains(name, s) {
			return true
		}
	}
	return false
}

// ShowFields are the fields of the details list and table for viewer.
func (c *Config) ShowFields(viewer *auth.Identity) []Field {
	var out []Field
	for _, f := range c.Fields {
		if !visible(f, viewer) {
			continue
		}
		if !viewer.Developer() && secretField(f.Name) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// FormFields are the database fields of the model form for viewer.
func (c *Config) FormFields(viewer *auth.Identity) []Field {
	var out []Field
	for _, f := range c.Fields {
		if f.Synthetic || !visible(f, viewer) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// Row holds the values of one account for display.
type Row struct {
	User          *data.User
	Org           *data.Org
	UploadCount   int64
	ManifestCount int64
}

// TimeFormat is how Rails renders a TimeWithZone (`2026-12-04 19:32:53 UTC`).
const TimeFormat = "2006-01-02 15:04:05 UTC"

func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(TimeFormat)
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// RawValue returns the stored value of a field as a string.
func (r Row) RawValue(name string) string {
	u := r.User
	switch name {
	case "id":
		if u.ID == 0 {
			return ""
		}
		return strconv.FormatInt(u.ID, 10)
	case "email":
		return u.Email
	case "encrypted_password":
		return u.EncryptedPassword
	case "reset_password_token":
		return str(u.ResetPasswordToken)
	case "reset_password_sent_at":
		return formatTime(u.ResetPasswordSentAt)
	case "remember_created_at":
		return formatTime(u.RememberCreatedAt)
	case "created_at":
		if u.CreatedAt.IsZero() {
			return ""
		}
		return formatTime(&u.CreatedAt)
	case "updated_at":
		if u.UpdatedAt.IsZero() {
			return ""
		}
		return formatTime(&u.UpdatedAt)
	case "first_name":
		return str(u.FirstName)
	case "last_name":
		return str(u.LastName)
	case "access_token":
		return str(u.AccessToken)
	case "refresh_token":
		return str(u.RefreshToken)
	case "sign_in_count":
		return strconv.Itoa(int(u.SignInCount))
	case "current_sign_in_at":
		return formatTime(u.CurrentSignInAt)
	case "last_sign_in_at":
		return formatTime(u.LastSignInAt)
	case "current_sign_in_ip":
		return str(u.CurrentSignInIp)
	case "last_sign_in_ip":
		return str(u.LastSignInIp)
	case "effective_id":
		if u.EffectiveID == nil {
			return ""
		}
		return strconv.FormatInt(*u.EffectiveID, 10)
	case "provider":
		return str(u.Provider)
	case "preferred_email":
		return str(u.PreferredEmail)
	case "phone":
		return str(u.Phone)
	case "address":
		return str(u.Address)
	case "status":
		return str(u.Status)
	case "status_date":
		return formatTime(u.StatusDate)
	case "org_id":
		if u.OrgID == nil {
			return ""
		}
		return strconv.FormatInt(*u.OrgID, 10)
	case "role":
		return str(u.Role)
	case "upload_count":
		return strconv.FormatInt(r.UploadCount, 10)
	case "manifest_count":
		return strconv.FormatInt(r.ManifestCount, 10)
	}
	return ""
}

// EnumLabel returns the label of an enumeration value (EnumType#label).
func EnumLabel(store *i18n.Store, typ, value string) string {
	if value == "" {
		return ""
	}
	section := "emma.type.account." + typ
	if typ == "RolePrototype" {
		section = "emma.type.ability.RolePrototype"
	}
	if v, ok := store.Lookup(section + "." + value + ".label"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return value
}

// EnumValues lists an enumeration's values in configuration order.
func EnumValues(store *i18n.Store, typ string) []string {
	section := "emma.type.account." + typ
	if typ == "RolePrototype" {
		section = "emma.type.ability.RolePrototype"
	}
	var out []string
	for _, k := range store.Keys(section) {
		if !strings.HasPrefix(k, "_") {
			out = append(out, k)
		}
	}
	return out
}

// DisplayValue returns the rendered text of a field: enumeration labels,
// the organization name for org_id, formatted times.
func (c *Config) DisplayValue(r Row, f Field) string {
	raw := r.RawValue(f.Name)
	switch {
	case f.Enum():
		return EnumLabel(c.Store, f.Type, raw)
	case f.Model():
		if r.Org != nil {
			return str(r.Org.ShortName)
		}
		return ""
	}
	return raw
}

// Label is User#label (the account name).
func Label(u *data.User) string { return u.Email }

// Quoted is Ruby String#inspect for a label in page titles.
func Quoted(s string) string { return strconv.Quote(s) }

// ControlIcon is one of the row control icons (page._generic.control_icons).
type ControlIcon struct {
	Action    string
	Icon      string
	Tooltip   string
	Href      string
	Invisible bool
}

// ControlIcons returns the show/edit/delete icons for a row; icons the
// viewer is not authorized to use are marked invisible.
func (c *Config) ControlIcons(id int64, allowed func(action string) bool) []ControlIcon {
	cfg, _ := c.Store.Lookup("emma.page._generic.control_icons")
	icons, _ := cfg.(map[string]any)
	unit := c.Store.ConfigPageString(nil, "account", "unit", "brief")
	sid := strconv.FormatInt(id, 10)
	var out []ControlIcon
	for _, action := range []string{"show", "edit", "delete"} {
		m, _ := icons[action].(map[string]any)
		icon, _ := m["icon"].(string)
		tip, _ := m["tooltip"].(string)
		out = append(out, ControlIcon{
			Action:    action,
			Icon:      icon,
			Tooltip:   i18n.Interpolate(tip, map[string]any{"item": unit}),
			Href:      "/account/" + action + "/" + sid,
			Invisible: !allowed(action),
		})
	}
	return out
}

// PageTitle returns en.emma.page.account.action.<action>.title with %{name}.
func (c *Config) PageTitle(action, name string) string {
	return c.Store.ConfigPageString(map[string]any{"name": name}, "account", "action", action, "title")
}

// ActionText returns a string entry of en.emma.page.account.action.<action>.
func (c *Config) ActionText(action string, key ...string) string {
	path := append([]string{"account", "action", action}, key...)
	return c.Store.ConfigPageString(nil, path...)
}

// RoleMenu returns the role options for a form (BaseDecorator::Form role
// constraints): "anonymous" is never offered, and "administrator" and
// "developer" only to administrators.
func RoleMenu(store *i18n.Store, viewer *auth.Identity) []Option {
	var out []Option
	for _, r := range EnumValues(store, "RolePrototype") {
		if r == "anonymous" {
			continue
		}
		if (r == "administrator" || r == "developer") && !viewer.Administrator() {
			continue
		}
		out = append(out, Option{Value: r, Label: EnumLabel(store, "RolePrototype", r)})
	}
	return out
}

// Option is a menu entry.
type Option struct {
	Value    string
	Label    string
	Selected bool
}

// OrgMenu returns organizations as menu options (in record id order).
func OrgMenu(orgs []data.Org) []Option {
	out := make([]Option, 0, len(orgs))
	for _, o := range orgs {
		out = append(out, Option{Value: strconv.FormatInt(o.ID, 10), Label: data.OrgLabel(&o)})
	}
	return out
}

func itoa(i int) string { return strconv.Itoa(i) }

func cls(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

func rowCls(n int) string { return fmt.Sprintf("row-%d", n) }

// cellClass returns the classes of a table cell ("email row-2 col-3").
func cellClass(field string, row, col, ncols int, firstRow bool) string {
	parts := []string{field}
	if row == 1 {
		parts = append(parts, "sortable")
	}
	if firstRow {
		parts = append(parts, "row-first")
	}
	parts = append(parts, rowCls(row), fmt.Sprintf("col-%d", col))
	if col == 1 {
		parts = append(parts, "col-first")
	}
	if col == ncols {
		parts = append(parts, "col-last")
	}
	return strings.Join(parts, " ")
}

// rowLast returns " row-last" for the last body row.
func rowLast(r, n int) string {
	if r == n-1 {
		return " row-last"
	}
	return ""
}
