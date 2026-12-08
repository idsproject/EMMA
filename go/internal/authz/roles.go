// Package authz translates the CanCanCan authorization rules of
// app/models/ability.rb and the role definitions of app/models/ability/role.rb
// (config/locales/type/ability.en.yml).
//
// An [Ability] is built for one user exactly as Ability#initialize does:
// every `can` / `cannot` rule is added in the same order with the same
// conditions, and [Ability.Can] evaluates them with CanCan semantics (later
// rules take precedence; conditions are ignored when the subject is a model
// type and compared with record attributes when it is a record).
package authz

import (
	"slices"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// Role prototype names (RolePrototype).
const (
	RoleAnonymous     = "anonymous"
	RoleObserver      = "observer"
	RoleUploadOnly    = "uploadOnly"
	RoleStandard      = "standard"
	RoleManager       = "manager"
	RoleAdministrator = "administrator"
	RoleDeveloper     = "developer"
)

// Roles holds the RolePrototype and RoleCapability configuration.
type Roles struct {
	// Order lists the role prototypes in configuration order.
	Order []string
	// Labels are the role labels ("Standard", "Manager", ...).
	Labels map[string]string
	// Capabilities lists each role's capabilities (Ability::CAPABILITIES).
	Capabilities map[string][]string
	// CapabilityRole maps a capability to its prototype role
	// (Ability::CAPABILITY_ROLE).
	CapabilityRole map[string]string
	// CapabilityOrder lists the capabilities in configuration order.
	CapabilityOrder []string
	// AboutPages are the About pages open to anonymous users
	// (AboutConcern::ANON_ABOUT_PAGES).
	AboutPages []string
}

// LoadRoles reads en.emma.type.ability from the locale files.
func LoadRoles(store *i18n.Store) *Roles {
	r := &Roles{
		Labels:         map[string]string{},
		Capabilities:   map[string][]string{},
		CapabilityRole: map[string]string{},
	}
	protoCfg, _ := store.Lookup("emma.type.ability.RolePrototype")
	capCfg, _ := store.Lookup("emma.type.ability.RoleCapability")
	r.Order = orderedKeys(store, "emma.type.ability.RolePrototype")
	r.CapabilityOrder = orderedKeys(store, "emma.type.ability.RoleCapability")
	protos, _ := protoCfg.(map[string]any)
	for name, v := range protos {
		entry, _ := v.(map[string]any)
		if l, ok := entry["label"].(string); ok {
			r.Labels[name] = l
		}
		switch c := entry["capability"].(type) {
		case []any:
			for _, x := range c {
				if s, ok := x.(string); ok && s != "" {
					r.Capabilities[name] = append(r.Capabilities[name], s)
				}
			}
		case string:
			r.Capabilities[name] = []string{c}
		}
	}
	for _, page := range store.Keys("emma.page.about.action") {
		entry, _ := store.Lookup("emma.page.about.action." + page)
		m, _ := entry.(map[string]any)
		if strings.HasPrefix(page, "_") || m["role"] != nil {
			continue
		}
		r.AboutPages = append(r.AboutPages, page)
	}
	caps, _ := capCfg.(map[string]any)
	for name, v := range caps {
		entry, _ := v.(map[string]any)
		role, _ := entry["prototype"].(string)
		if role == "" {
			role = RoleObserver
		}
		r.CapabilityRole[name] = role
	}
	return r
}

// orderedKeys returns the keys of a locale section in file order.
func orderedKeys(store *i18n.Store, key string) []string {
	return store.Keys(key)
}

// Valid reports whether role names a role prototype.
func (r *Roles) Valid(role string) bool {
	_, ok := r.Capabilities[role]
	return ok
}

// Cast returns role if valid, else "" (RolePrototype.cast(...).valid?).
func (r *Roles) Cast(role string) string {
	if r.Valid(role) {
		return role
	}
	return ""
}

// Label returns the role's display label.
func (r *Roles) Label(role string) string {
	if l, ok := r.Labels[role]; ok {
		return l
	}
	return role
}

// HasRole is User#has_role? for a user whose role prototype is role.
//
// A role prototype matches when it is the user's own role or the prototype
// of one of the user's capabilities (so an administrator is also a
// manager); a capability name matches when the user has it.
func (r *Roles) HasRole(role, value string) bool {
	if value == "" {
		return false
	}
	role = r.Effective(role)
	caps := r.Capabilities[role]
	if r.Valid(value) {
		if role == value {
			return true
		}
		for _, c := range caps {
			if r.CapabilityRole[c] == value {
				return true
			}
		}
		return false
	}
	if _, ok := r.CapabilityRole[value]; ok {
		return slices.Contains(caps, value)
	}
	return false
}

// Effective returns the role prototype applied for a stored role value:
// invalid or blank values act as "anonymous" (Ability#initialize).
func (r *Roles) Effective(role string) string {
	if r.Valid(role) {
		return role
	}
	return RoleAnonymous
}
