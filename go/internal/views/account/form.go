package account

import (
	"strconv"
	"time"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/views/layout"
)

// FormField is one label/control row of the model form
// (BaseDecorator::Form#render_form_pair).
type FormField struct {
	Name     string
	Base     string
	ID       string // value element id ("value-Email", "value-Id-0")
	LabelID  string
	Label    string
	Tooltip  string
	Row      int
	Kind     string // "input", "select", "password"
	Type     string // input type
	Value    string
	HasValue bool
	Statuses []string
	ReadOnly bool
	Required bool
	Fixed    bool
	Options  []Option
	// Marker is the status marker (nil when the field has no status).
	Marker *Marker
	// Password inputs.
	MinLength    int
	MaxLength    int
	Autocomplete string
	Placeholder  string
	Note         string
}

// Marker is the status marker inside a field label.
type Marker struct {
	Classes  string
	Icon     string
	Tooltip  string
	Disabled bool
}

// Form is BaseDecorator::Form#model_form for an account.
type Form struct {
	Action     string // "new" or "edit"
	URL        string
	Method     string // "put" for edit
	CSRFToken  string
	Redirect   string
	Welcome    string
	Submit     string
	SubmitTip  string
	Cancel     string
	CancelTip  string
	CancelURL  string
	Groups     []FieldGroup
	GroupLabel string
	Fields     []FormField
	NoFields   string
}

// FieldGroup is a field-filter radio button (page._generic.field_group).
type FieldGroup struct {
	Value       string
	Label       string
	LabelNarrow string
	Tooltip     string
}

// FormPage is app/views/account/{new,edit}.html.erb.
type FormPage struct {
	Heading Heading
	Texts   []Text
	Form    Form
}

// FormInput holds what the account form needs about the record.
type FormInput struct {
	Row      Row
	Orgs     []data.Org
	Edit     bool
	Own      bool // editing the viewer's own account
	Redirect string
	Welcome  string
	URL      string
	CSRF     string
}

func statusFor(f Field, hasValue bool) []string {
	var st []string
	if f.Required() {
		st = append(st, "required")
	}
	if f.ReadOnly() {
		st = append(st, "disabled")
	}
	switch {
	case hasValue:
		st = append(st, "valid")
	case f.Required():
		st = append(st, "invalid")
	}
	return st
}

func (b *Builder) marker(label string, st []string) *Marker {
	if len(st) == 0 {
		return nil
	}
	s := b.Config.Store
	cfg, _ := s.Lookup("emma.page._generic.status_marker")
	m, _ := cfg.(map[string]any)
	var pick string
	for _, k := range []string{"required", "invalid", "valid", "disabled"} {
		for _, x := range st {
			if x == k && pick == "" {
				pick = k
			}
		}
	}
	entry, _ := m[pick].(map[string]any)
	icon, _ := entry["label"].(string)
	tip, _ := entry["tooltip"].(string)
	tip = i18n.Interpolate(tip, map[string]any{"This": "'" + label + "'", "this": "'" + label + "'"})
	classes := "status-marker"
	for _, x := range st {
		classes += " " + x
	}
	return &Marker{Classes: classes, Icon: icon, Tooltip: tip, Disabled: pick == "disabled" || hasStatus(st, "disabled")}
}

func hasStatus(st []string, s string) bool {
	for _, x := range st {
		if x == s {
			return true
		}
	}
	return false
}

func formTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05")
}

func (r Row) formValue(name string) string {
	u := r.User
	switch name {
	case "created_at":
		if u.CreatedAt.IsZero() {
			return ""
		}
		return formTime(&u.CreatedAt)
	case "updated_at":
		if u.UpdatedAt.IsZero() {
			return ""
		}
		return formTime(&u.UpdatedAt)
	case "status_date":
		return formTime(u.StatusDate)
	case "current_sign_in_at":
		return formTime(u.CurrentSignInAt)
	case "last_sign_in_at":
		return formTime(u.LastSignInAt)
	case "remember_created_at":
		return formTime(u.RememberCreatedAt)
	case "reset_password_sent_at":
		return formTime(u.ResetPasswordSentAt)
	case "encrypted_password", "reset_password_token":
		// Never place credential material in a form.
		return ""
	}
	return r.RawValue(name)
}

// NewForm builds the account form.
func (b *Builder) NewForm(viewer *auth.Identity, in FormInput) Form {
	s := b.Config.Store
	action := "new"
	if in.Edit {
		action = "edit"
	}
	f := Form{
		Action:    action,
		URL:       in.URL,
		CSRFToken: in.CSRF,
		Redirect:  in.Redirect,
		Welcome:   in.Welcome,
		Submit:    b.Config.ActionText(action, "submit", "label"),
		SubmitTip: b.Config.ActionText(action, "submit", "if_disabled", "tooltip"),
		Cancel:    b.Config.ActionText(action, "cancel", "label"),
		CancelTip: b.Config.ActionText(action, "cancel", "if_enabled", "tooltip"),
		CancelURL: "javascript:history.back();",
		NoFields:  s.ConfigTerm(nil, "_common", "form", "no_fields"),
	}
	if f.Cancel == "" {
		f.Cancel = "CANCEL"
	}
	if in.Edit {
		f.Method = "put"
	}
	f.GroupLabel = s.ConfigTerm(nil, "_common", "form", "filter")
	groups, _ := s.Lookup("emma.page._generic.field_group")
	gm, _ := groups.(map[string]any)
	for _, g := range s.Keys("emma.page._generic.field_group") {
		entry, _ := gm[g].(map[string]any)
		if role, _ := entry["role"].(string); role != "" && !viewer.HasRole(role) {
			continue
		}
		fg := FieldGroup{Value: g}
		fg.Label, _ = entry["label"].(string)
		fg.LabelNarrow, _ = entry["label_narrow"].(string)
		fg.Tooltip, _ = entry["tooltip"].(string)
		f.Groups = append(f.Groups, fg)
	}

	fields := b.Config.FormFields(viewer)
	row := 0
	for _, fc := range fields {
		row++
		value := in.Row.formValue(fc.Name)
		if fc.Name == "sign_in_count" && value == "" {
			value = "0"
		}
		ff := FormField{
			Name: fc.Name, Base: Base(fc.Name), Label: fc.Label, Tooltip: fc.Tooltip, Row: row,
			Value: value, HasValue: value != "", ReadOnly: fc.ReadOnly(), Required: fc.Required(),
			Kind: "input", Type: "text",
		}
		ff.ID, ff.LabelID = "value-"+ff.Base, "label-"+ff.Base
		if ff.ReadOnly {
			ff.ID += "-0"
			ff.LabelID += "-0"
			ff.Tooltip = s.ConfigTerm(nil, "_common", "form", "unmodifiable")
		}
		switch {
		case fc.Type == "number":
			ff.Type = "number"
		case fc.Type == "datetime":
			ff.Type = "datetime-local"
		case fc.Enum() || fc.Model():
			ff.Kind = "select"
		}
		switch fc.Name {
		case "email":
			ff.Fixed = in.Edit
		case "role":
			ff.Fixed = !viewer.Manager()
			ff.Options = RoleMenu(s, viewer)
		case "status":
			for _, v := range EnumValues(s, "MemberStatus") {
				ff.Options = append(ff.Options, Option{Value: v, Label: EnumLabel(s, "MemberStatus", v)})
			}
		case "org_id":
			if viewer.Administrator() {
				ff.Options = append(ff.Options, Option{Value: "0", Label: "NONE"})
			} else if viewer != nil && viewer.Org != nil {
				ff.Fixed = true
			}
			ff.Options = append(ff.Options, OrgMenu(in.Orgs)...)
		}
		if ff.Kind == "select" {
			ff.Options = append([]Option{{Value: "", Label: s.ConfigTerm(nil, "_common", "form", "unset")}}, ff.Options...)
			matched := false
			for i := range ff.Options {
				if ff.Options[i].Value == value && value != "" {
					ff.Options[i].Selected, matched = true, true
				}
			}
			if !matched {
				ff.Options[0].Selected = true
				ff.HasValue = false
			}
		}
		ff.Statuses = statusFor(fc, ff.HasValue)
		ff.Marker = b.marker(fc.Label, ff.Statuses)
		f.Fields = append(f.Fields, ff)
	}

	// Password rows (AccountDecorator#form_field_rows).
	base := len(b.dbFieldNames()) + 1
	minLen := b.minPasswordLength()
	maxLen := b.maxPasswordLength()
	placeholder := ""
	if in.Edit {
		placeholder = s.ConfigPageString(nil, "user", "action", "edit", "password")
	}
	pw := FormField{
		Name: "password", Base: "Password", ID: "value-Password", LabelID: "label-Password",
		Label: "Password", Row: base, Kind: "password", Type: "password",
		MinLength: minLen, MaxLength: maxLen, Autocomplete: "new-password", Placeholder: placeholder,
	}
	if minLen > 0 {
		pw.Note = "(" + s.ConfigTerm(map[string]any{"min": minLen}, "_common", "password", "length") + ")"
	}
	f.Fields = append(f.Fields, pw, FormField{
		Name: "password_confirmation", Base: "PasswordConfirmation", ID: "value-PasswordConfirmation",
		LabelID: "label-PasswordConfirmation", Label: "Password Confirmation", Row: base + 1,
		Kind: "password", Type: "password", Autocomplete: "new-password", Placeholder: placeholder,
	})
	if in.Edit && !viewer.Manager() {
		f.Fields = append(f.Fields, FormField{
			Name: "current_password", Base: "CurrentPassword", ID: "value-CurrentPassword",
			LabelID: "label-CurrentPassword", Label: "Current Password", Row: base + 2,
			Kind: "password", Type: "password", Autocomplete: "current-password",
			Note: "(" + s.ConfigPageString(nil, "user", "action", "edit", "current") + ")",
		})
	}
	return f
}

func (b *Builder) dbFieldNames() []string {
	var out []string
	for _, f := range b.Config.Fields {
		if !f.Synthetic {
			out = append(out, f.Name)
		}
	}
	return out
}

func (b *Builder) minPasswordLength() int { return b.MinPassword }
func (b *Builder) maxPasswordLength() int { return b.MaxPassword }

// MenuPage is app/views/account/*_select.html.erb (layouts/_menu_page).
type MenuPage struct {
	Heading Heading
	Texts   []Text
	Action  string // form action path
	MenuID  string
	Prompt  string
	Options []Option
	Actions []layout.Link
}

// SelectedItem is one account on the delete page (account/_selected).
type SelectedItem struct {
	Title   string
	PanelID string
	Row     int
	Pairs   []Pair
}

// DeletePage is app/views/account/delete.html.erb.
type DeletePage struct {
	Heading   Heading
	Texts     []Text
	Items     []SelectedItem
	Action    string
	CSRFToken string
	Submit    string
	SubmitTip string
	Forbidden bool
	Cancel    string
	CancelTip string
	CancelURL string
}

// MenuOptions builds the select menu entries (sorted by account name).
func MenuOptions(users []data.User) []Option {
	out := make([]Option, 0, len(users))
	for _, u := range users {
		out = append(out, Option{Value: strconv.FormatInt(u.ID, 10), Label: u.Email})
	}
	return out
}
