package authz

import (
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// UnauthorizedMessage is CanCan::Ability#unauthorized_message: the first of
// "unauthorized.<action or alias>.<model>", "unauthorized.<...>.all"
// (config/locales/cancan.en.yml), interpolated with %{action} and
// %{subject}, else "unauthorized.default".
func UnauthorizedMessage(store *i18n.Store, action, model string) string {
	actions := append(aliasesForAction(action, 0), "manage")
	vars := map[string]any{
		"action":  action,
		"subject": strings.ReplaceAll(model, "_", " "),
	}
	for _, subj := range []string{model, All} {
		for _, a := range actions {
			if v, ok := store.Lookup("unauthorized." + a + "." + subj); ok {
				if s, ok := v.(string); ok && s != "" {
					return i18n.Interpolate(s, vars)
				}
			}
		}
	}
	if v, ok := store.Lookup("unauthorized.default"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return "You are not authorized to access this page."
}

// UserRecord adapts a users row for rule conditions.
type UserRecord struct {
	ID    int64
	OrgID *int64
}

// ModelType implements Record.
func (UserRecord) ModelType() string { return User }

// Attr implements Record.
func (u UserRecord) Attr(name string) (*int64, bool) {
	switch name {
	case "id":
		id := u.ID
		return &id, true
	case "org_id":
		return u.OrgID, true
	}
	return nil, false
}

// OrgRecord adapts an orgs row for rule conditions.
type OrgRecord struct {
	ID int64
}

// ModelType implements Record.
func (OrgRecord) ModelType() string { return Org }

// Attr implements Record.
func (o OrgRecord) Attr(name string) (*int64, bool) {
	if name == "id" {
		id := o.ID
		return &id, true
	}
	return nil, false
}

// UploadRecord is an Upload for rule conditions: its id, its user and the
// organization of that user (Upload has_one :org through :user).
type UploadRecord struct {
	ID     int64
	UserID *int64
	OrgID  *int64
}

// ModelType implements Record.
func (UploadRecord) ModelType() string { return Upload }

// Attr implements Record.
func (u UploadRecord) Attr(name string) (*int64, bool) {
	switch name {
	case "id":
		id := u.ID
		return &id, true
	case "user_id":
		return u.UserID, true
	case "org_id":
		return u.OrgID, true
	}
	return nil, false
}
