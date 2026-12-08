package model

import (
	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/i18n"
)

// Control is one form control of a label/value row
// (BaseDecorator::Form#render_form_pair).
type Control struct {
	Name     string // form field name ("short_name", "org_users[email]")
	Field    string // data-field
	Subfield string // data-subfield
	Base     string
	ID       string // value element id ("value-ShortName", "value-Id-0")
	LabelID  string
	Label    string
	Tooltip  string
	Row      int
	// Kind is "input", "textarea" or "select".
	Kind     string
	Type     string // input type
	Value    string
	HasValue bool
	Statuses []string
	ReadOnly bool
	Required bool
	Options  []Option
	Marker   *Marker
}

// Marker is the status marker inside a field label.
type Marker struct {
	Classes  string
	Icon     string
	Tooltip  string
	Disabled bool
}

// FieldGroup is a field-filter radio button (page._generic.field_group).
type FieldGroup struct {
	Value       string
	Label       string
	LabelNarrow string
	Tooltip     string
}

// Hidden is a hidden form field.
type Hidden struct {
	Name  string
	Value string
}

// Form is BaseDecorator::Form#model_form.
type Form struct {
	Model      string
	Action     string // "new" or "edit"
	URL        string
	Method     string // "put" for edit
	CSRFToken  string
	Hidden     []Hidden
	Submit     string
	SubmitTip  string
	Cancel     string
	CancelTip  string
	CancelURL  string
	Groups     []FieldGroup
	GroupLabel string
	Controls   []Control
	NoFields   string
	// Recaptcha is the reCAPTCHA widget markup (empty when not in use).
	Recaptcha string
}

// FormPage is app/views/<ctrl>/{new,edit}.html.erb.
type FormPage struct {
	Heading Heading
	Texts   []Text
	Form    Form
	// After are sections rendered after the form (the enroll_production
	// alert of enrollment/new, page notes).
	After []Text
}

// FormInput holds what the model form needs about the record.
type FormInput struct {
	Record Record
	Edit   bool
	URL    string
	CSRF   string
	Hidden []Hidden
	// Options supplies the menu entries of a field (contact, status).
	Options func(f Field) []Option
	// Recaptcha is the reCAPTCHA widget markup ("" if not in use).
	Recaptcha string
}

// Subfield is one input of a compound field (EnrollmentDecorator
// USER_SUBFIELDS_TYPES for org_users).
type Subfield struct {
	Name string
	Type string
}

// UserSubfields are EnrollmentDecorator::USER_SUBFIELDS_TYPES.
var UserSubfields = []Subfield{{"email", "email"}, {"first_name", "text"}, {"last_name", "text"}}

// SubfieldValues returns the subfield values of a compound field.
type SubfieldValues func(f Field) map[string]string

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

// marker is BaseDecorator::Form#status_marker: the icon of the first
// status, with its tooltip (none for "disabled", which is aria-hidden).
func (b *Builder) marker(label string, st []string) *Marker {
	if len(st) == 0 {
		return nil
	}
	cfg, _ := b.Store().Lookup("emma.page._generic.status_marker")
	m, _ := cfg.(map[string]any)
	entry, _ := m[st[0]].(map[string]any)
	icon, _ := entry["label"].(string)
	tip, _ := entry["tooltip"].(string)
	tip = i18n.Interpolate(tip, map[string]any{"This": "'" + label + "'", "this": "'" + label + "'"})
	classes := "status-marker"
	for _, x := range st {
		classes += " " + x
	}
	return &Marker{Classes: classes, Icon: icon, Tooltip: tip, Disabled: hasStatus(st, "disabled")}
}

// NewForm builds the model form.
func (b *Builder) NewForm(viewer *auth.Identity, in FormInput, sub SubfieldValues) Form {
	s := b.Store()
	cfg := b.Config
	action := "new"
	if in.Edit {
		action = "edit"
	}
	f := Form{
		Model:     cfg.Controller,
		Action:    action,
		URL:       in.URL,
		CSRFToken: in.CSRF,
		Hidden:    in.Hidden,
		Submit:    cfg.ActionText(action, "submit", "label"),
		SubmitTip: cfg.ActionText(action, "submit", "if_disabled", "tooltip"),
		Cancel:    cfg.ActionText(action, "cancel", "label"),
		CancelTip: cfg.ActionText(action, "cancel", "if_enabled", "tooltip"),
		CancelURL: "javascript:history.back();",
		NoFields:  s.ConfigTerm(nil, "_common", "form", "no_fields"),
		Recaptcha: in.Recaptcha,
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

	fields := cfg.FormFields(viewer)
	last := 0
	offset := 0
	for _, ff := range fields {
		row := ff.Row + offset
		if ff.Type == "json" && sub != nil {
			f.Controls = append(f.Controls, b.subfieldControls(ff.Field, row, in.Record.Value(ff.Field).Form != "", sub(ff.Field))...)
			offset += len(UserSubfields) - 1
			last = row + len(UserSubfields) - 1
			continue
		}
		f.Controls = append(f.Controls, b.control(ff.Field, row, in))
		last = row
	}
	if b.Extra != nil {
		for _, x := range b.Extra(viewer) {
			last++
			f.Controls = append(f.Controls, b.control(x, last, in))
		}
	}
	return f
}

func (b *Builder) control(fc Field, row int, in FormInput) Control {
	s := b.Store()
	value := in.Record.Value(fc).Form
	c := Control{
		Name: fc.Name, Field: fc.Name, Base: Base(fc.Name), Label: fc.Label, Tooltip: fc.Tooltip, Row: row,
		Value: value, HasValue: value != "", ReadOnly: fc.ReadOnly(), Required: fc.Required(),
		Kind: "input", Type: "text",
	}
	c.ID, c.LabelID = "value-"+c.Base, "label-"+c.Base
	if c.ReadOnly {
		c.ID += "-0"
		c.LabelID += "-0"
		c.Tooltip = s.ConfigTerm(nil, "_common", "form", "unmodifiable")
	}
	switch {
	case fc.Type == "number":
		c.Type = "number"
	case fc.Type == "datetime":
		c.Type = "datetime-local"
	case fc.Type == "textarea":
		c.Kind = "textarea"
	case fc.Enum() || fc.Model():
		c.Kind = "select"
	}
	if c.Kind == "select" {
		var opts []Option
		if in.Options != nil {
			opts = in.Options(fc)
		}
		c.Options = append([]Option{{Value: "", Label: s.ConfigTerm(nil, "_common", "form", "unset")}}, opts...)
		matched := false
		for i := range c.Options {
			if c.Options[i].Value == value && value != "" {
				c.Options[i].Selected, matched = true, true
			}
		}
		if !matched {
			c.Options[0].Selected = true
			c.HasValue = false
		}
	}
	c.Statuses = statusFor(fc, c.HasValue)
	c.Marker = b.marker(fc.Label, c.Statuses)
	return c
}

// subfieldControls is EnrollmentDecorator#render_form_user: one label and
// input per subfield, on consecutive rows.
func (b *Builder) subfieldControls(fc Field, row int, hasValue bool, values map[string]string) []Control {
	var out []Control
	st := statusFor(fc, hasValue)
	for i, sf := range UserSubfields {
		label := Titleize(sf.Name)
		c := Control{
			Name: fc.Name + "[" + sf.Name + "]", Field: fc.Name, Subfield: sf.Name, Base: Base(fc.Name),
			ID: "value-" + Base(fc.Name) + "-" + sf.Name, LabelID: "label-" + Base(fc.Name) + "-" + sf.Name,
			Label: label, Row: row + i, Kind: "input", Type: sf.Type, Value: values[sf.Name],
			Required: fc.Required(), Statuses: st,
		}
		c.HasValue = c.Value != ""
		c.Marker = b.marker(label, st)
		out = append(out, c)
	}
	return out
}
