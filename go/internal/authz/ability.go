package authz

import (
	"maps"
	"slices"
)

// Model types (ApplicationRecord.model_types) used as rule subjects.
const (
	User         = "user"
	Org          = "org"
	Upload       = "upload"
	Download     = "download"
	Manifest     = "manifest"
	ManifestItem = "manifest_item"
	SearchCall   = "search_call"
	Enrollment   = "enrollment"
	About        = "about" // the :about symbol subject
	All          = "all"   // CanCan :all
)

// modelTypes are the model keys recognized by IdMethods#normalize_id_keys.
var modelTypes = []string{User, Org, Upload, Download, Manifest, ManifestItem, SearchCall, Enrollment}

// Ability action aliases (Ability::PREDEFINED_ALIAS plus
// Ability::LOCAL_ACTION_ALIAS, in definition order).
var actionAliases = []struct {
	name    string
	actions []string
}{
	{"read", []string{"index", "show"}},
	{"create", []string{"new"}},
	{"update", []string{"edit"}},
	{"dashboard", nil},
	{"admin", []string{"manage"}},
	{"backup", []string{"records"}},
	{"cancel", nil},
	{"check", nil},
	{"download", nil},
	{"reedit", nil},
	{"renew", nil},
	{"retrieval", nil},
	{"upload", nil},
	{"bulk_new", []string{"new", "create"}},
	{"bulk_edit", []string{"edit", "update"}},
	{"bulk_delete", []string{"destroy", "delete"}},
	{"bulk_create", []string{"bulk_new"}},
	{"bulk_update", []string{"bulk_edit"}},
	{"bulk_destroy", []string{"bulk_delete"}},
	{"show_current", nil},
	{"edit_current", nil},
	{"list", []string{"index"}},
	{"list_all", nil},
	{"list_org", nil},
	{"list_own", nil},
	{"view", []string{"show", "retrieval", "probe_retrieval"}},
	{"modify", []string{"edit", "update"}},
	{"remove", []string{"delete", "destroy"}},
	{"retrieve", []string{"download", "retrieval", "probe_retrieval"}},
}

// aliasFor returns the actions aliased to name (empty aliases are not
// registered, as `alias_action(...) unless actions.blank?`).
func aliasFor(name string) []string {
	for _, a := range actionAliases {
		if a.name == name {
			return a.actions
		}
	}
	return nil
}

// expandActions is CanCan::Ability::Actions#expand_actions.
func expandActions(actions []string, depth int) []string {
	var out []string
	for _, a := range actions {
		out = append(out, a)
		if depth < 8 {
			if al := aliasFor(a); len(al) > 0 {
				out = append(out, expandActions(al, depth+1)...)
			}
		}
	}
	return out
}

// aliasesForAction is CanCan::Ability::Actions#aliases_for_action.
func aliasesForAction(action string, depth int) []string {
	results := []string{action}
	if depth > 8 {
		return results
	}
	for _, a := range actionAliases {
		if slices.Contains(a.actions, action) {
			results = append(results, aliasesForAction(a.name, depth+1)...)
		}
	}
	return results
}

// Conditions are a rule's attribute constraints (attribute name to id).
type Conditions map[string]int64

// Rule is one `can` or `cannot` rule.
type Rule struct {
	Can        bool
	Actions    []string
	Subject    string
	Conditions Conditions
	expanded   []string
}

func (r *Rule) relevant(action, subject string) bool {
	if r.Subject != All && r.Subject != subject {
		return false
	}
	return slices.Contains(r.expanded, "manage") || slices.Contains(r.expanded, action)
}

// matches is CanCan::Rule#matches_conditions?: conditions are ignored for a
// model-type subject (the rule's base behavior decides), and compared with
// the record's attributes otherwise.
func (r *Rule) matches(rec Record) bool {
	if len(r.Conditions) == 0 {
		return true
	}
	if rec == nil {
		return r.Can
	}
	for attr, want := range r.Conditions {
		got, ok := rec.Attr(attr)
		if !ok || got == nil || *got != want {
			return false
		}
	}
	return true
}

// Record is a model instance that a rule's conditions are matched against.
type Record interface {
	// ModelType is the record's model key ("user", "org", ...).
	ModelType() string
	// Attr returns the value of an id attribute ("id", "org_id",
	// "user_id"); nil when the attribute is NULL.
	Attr(name string) (*int64, bool)
}

// Subject identifies what an action applies to: a model type (all records
// of that model) or a specific record.
type Subject struct {
	Model  string
	Record Record
}

// ModelSubject returns a subject for a model type.
func ModelSubject(model string) Subject { return Subject{Model: model} }

// RecordSubject returns a subject for a record.
func RecordSubject(rec Record) Subject { return Subject{Model: rec.ModelType(), Record: rec} }

// Principal is the user an Ability is built for.
type Principal struct {
	ID   int64
	Role string
	// OrgID is users.org_id (nil when NULL).
	OrgID *int64
	// OrgExists reports whether OrgID names an existing orgs row.
	OrgExists bool
}

// Ability holds the rules for one user (Ability.new(user)).
type Ability struct {
	roles *Roles
	role  string
	rules []*Rule
}

// cons is a Ruby keyword-argument hash of rule constraints. Values are
// int64 ids, *Principal (a User record) or orgRef (an Org record).
type cons map[string]any

type orgRef struct{ id int64 }

func (c cons) copy() cons { return maps.Clone(c) }

// New builds the Ability for user (nil for an anonymous session).
func New(roles *Roles, user *Principal) *Ability {
	a := &Ability{roles: roles}
	role := ""
	if user != nil {
		role = user.Role
	}
	a.role = roles.Effective(role)
	switch a.role {
	case RoleDeveloper:
		a.actAsDeveloper(user)
	case RoleAdministrator:
		a.actAsAdministrator(user)
	case RoleManager:
		a.actAsManager(user, cons{})
	case RoleStandard:
		a.actAsStandard(user, cons{})
	case RoleUploadOnly:
		a.actAsUploadOnly(user, cons{})
	case RoleObserver:
		a.actAsObserver(user, cons{})
	default:
		a.actAsAnonymous()
	}
	return a
}

// Role returns the role prototype the ability was built for.
func (a *Ability) Role() string { return a.role }

// Capabilities returns the role's capabilities.
func (a *Ability) Capabilities() []string { return a.roles.Capabilities[a.role] }

// Rules returns the defined rules in definition order.
func (a *Ability) Rules() []*Rule { return a.rules }

// add is Ability#can / #cannot with prep_conditions.
func (a *Ability) add(can bool, action, subject string, c cons) {
	r := &Rule{Can: can, Actions: []string{action}, Subject: subject}
	r.expanded = expandActions(r.Actions, 0)
	if c != nil {
		r.Conditions = normalizeIDKeys(c, subject)
	}
	a.rules = append(a.rules, r)
}

func (a *Ability) can(action, subject string, c ...cons) {
	var cc cons
	if len(c) > 0 {
		cc = c[0]
	}
	a.add(true, action, subject, cc)
}

func (a *Ability) cannot(action, subject string) {
	a.add(false, action, subject, nil)
}

// normalizeIDKeys is prep_conditions: drop :meth/:no_bulk, map model keys to
// id keys (:id for the rule's own model), and records to their ids.
func normalizeIDKeys(c cons, subject string) Conditions {
	out := Conditions{}
	set := func(k string, v any) {
		switch x := v.(type) {
		case int64:
			out[k] = x
		case *Principal:
			if x != nil {
				out[k] = x.ID
			}
		case orgRef:
			out[k] = x.id
		}
	}
	for k, v := range c {
		if k == "meth" || k == "no_bulk" || slices.Contains(modelTypes, k) {
			continue
		}
		set(k, v)
	}
	for _, model := range modelTypes {
		v, ok := c[model]
		if !ok {
			continue
		}
		key := model + "_id"
		if model == subject {
			key = "id"
		}
		set(key, v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Can is Ability#can?(action, subject).
func (a *Ability) Can(action string, subject Subject) bool {
	if action == "" {
		return false
	}
	for i := len(a.rules) - 1; i >= 0; i-- {
		r := a.rules[i]
		if !r.relevant(action, subject.Model) {
			continue
		}
		if subject.Record == nil {
			if len(r.Conditions) == 0 || r.Can {
				return r.Can
			}
			continue
		}
		if r.matches(subject.Record) {
			return r.Can
		}
	}
	return false
}

// Cannot is Ability#cannot?.
func (a *Ability) Cannot(action string, subject Subject) bool {
	return !a.Can(action, subject)
}

// ConstrainedBy is Ability#constrained_by: the conditions of the rule that
// grants action on subject (nil if unconditional or not granted).
func (a *Ability) ConstrainedBy(action string, subject Subject) Conditions {
	for i := len(a.rules) - 1; i >= 0; i-- {
		r := a.rules[i]
		if !r.relevant(action, subject.Model) {
			continue
		}
		if subject.Record == nil {
			if len(r.Conditions) == 0 || r.Can {
				return r.Conditions
			}
			continue
		}
		if r.matches(subject.Record) {
			return r.Conditions
		}
	}
	return nil
}

// ===========================================================================
// Role rule sets (Ability#act_as_*), in the order Ability#initialize adds
// them.
// ===========================================================================

func (a *Ability) actAsDeveloper(user *Principal) {
	a.actAsAdministrator(user)
}

func (a *Ability) actAsAdministrator(_ *Principal) {
	a.can("manage", All)
	a.cannot("show_current", Org)
	a.cannot("edit_current", Org)
	a.cannot("list_org", All)
}

func (a *Ability) actAsManager(user *Principal, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "act_as_manager"
	}
	if !setOrg(c, user) {
		return
	}
	a.actAsStandard(user, c.copy())
	a.canManageUser(nil, c.copy())
	a.canManageOrg(c.copy())
	a.cannot("edit_select", Org)
	a.cannot("delete_select", Org)
}

func (a *Ability) actAsStandard(user *Principal, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "act_as_standard"
	}
	a.actAsUploadOnly(user, c.copy())
	a.can("download", Upload)
	a.can("retrieve", Upload)
}

func (a *Ability) actAsUploadOnly(user *Principal, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "act_as_upload_only"
	}
	a.actAsObserver(user, c.copy())
	a.canManageAccount(user, c.copy())
	a.canManageUserSubmissions(user, c.copy())
	a.canManageGroupSubmissions(user, c.copy())
}

func (a *Ability) actAsObserver(user *Principal, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "act_as_observer"
	}
	a.actAsAnonymous()
	a.actAsOrgUser(user, c.copy())
	a.can("dashboard", All)
}

func (a *Ability) actAsAnonymous() {
	for _, action := range a.roles.AboutPages {
		a.can(action, About)
	}
	a.can("show", Upload)
	a.can("backup", Upload)
	a.can("create", Enrollment)
}

func (a *Ability) actAsOrgUser(user *Principal, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "act_as_org_user"
	}
	if !setOrg(c, user) {
		return
	}
	a.canViewContent(Org, c.copy())
	a.canViewContent(User, c.copy())
	a.canViewGroupSubmissions(user, c.copy())
	a.can("register", Download)
}

func (a *Ability) canManageAccount(user *Principal, c cons) {
	if user != nil {
		a.canManageUser(user, c.copy())
	}
}

// identityKeys is Ability.identity_keys(model).
func identityKeys(model string) []string {
	return []string{"id", model, model + "_id"}
}

// extract is Hash#extract!(*keys): remove and return the values present.
func extract(c cons, keys ...string) []any {
	var out []any
	for _, k := range keys {
		if v, ok := c[k]; ok {
			delete(c, k)
			out = append(out, v)
		}
	}
	return out
}

func firstNonNil(vals []any) any {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return nil
}

// userOrg is `user&.org` (the associated Org record, if it exists).
func userOrg(v any) any {
	if p, ok := v.(*Principal); ok && p != nil && p.OrgExists && p.OrgID != nil {
		return orgRef{id: *p.OrgID}
	}
	return nil
}

func (a *Ability) canManageUser(user *Principal, c cons) {
	c = c.copy()
	if user != nil {
		c["user"] = user
	}
	a.canManageIdentity(User, c.copy())
	u := firstNonNil(extract(c, identityKeys(User)...))
	org := firstNonNil(extract(c, identityKeys(Org)...))
	if org == nil {
		org = userOrg(u)
	}
	if existing, ok := c["org"]; !ok || existing == nil {
		if org == nil {
			org = userOrg(u)
		}
		if org == nil {
			return
		}
		c["org"] = org
	}
	a.can("index", User, c.copy())
	a.can("list", User, c.copy())
	a.can("list_org", User, c.copy())
}

func (a *Ability) canManageOrg(c cons) {
	a.canManageIdentity(Org, c.copy())
}

func (a *Ability) canManageIdentity(model string, c cons) {
	c = c.copy()
	obj := firstNonNil(extract(c, identityKeys(model)...))
	if obj != nil {
		c[model] = obj
		a.canManageContent(model, c.copy())
	} else {
		a.canManageRecords(model, c.copy())
	}
}

func (a *Ability) canManageUserSubmissions(user *Principal, c cons) {
	c = c.copy()
	c["user"] = user
	a.canManageSubmissions(Upload, c.copy())
	a.canManageBulkSubmissions(c.copy())
}

func (a *Ability) canManageGroupSubmissions(user *Principal, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "can_manage_group_submissions"
	}
	if !setOrg(c, user) {
		return
	}
	a.canManageSubmissions(Upload, c.copy())
	a.canManageBulkSubmissions(c.copy())
}

func (a *Ability) canManageBulkSubmissions(c cons) {
	a.canManageSubmissions(Manifest, c.copy())
	a.canManageSubmissions(ManifestItem, c.copy())
}

func (a *Ability) canManageSubmissions(model string, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "can_manage_submissions"
	}
	a.canManageRecords(model, c.copy())
	a.can("start_edit", model, c.copy())
	a.can("finish_edit", model, c.copy())
	a.can("row_update", model, c.copy())
	a.can("reedit", model, c.copy())
}

func (a *Ability) canViewGroupSubmissions(user *Principal, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "can_view_group_submissions"
	}
	if !setOrg(c, user) {
		return
	}
	a.canViewContent(Upload, c.copy())
	a.canViewContent(Manifest, c.copy())
	a.canViewContent(ManifestItem, c.copy())
}

func (a *Ability) canManageRecords(model string, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "can_manage_records"
	}
	noBulk := setNoBulk(c, model)
	a.canManageContent(model, c.copy())
	a.can("new", model)
	a.can("create", model)
	a.can("renew", model)
	a.can("bulk_new", model)
	a.can("bulk_create", model)
	a.can("delete_select", model, c.copy())
	a.can("delete", model, c.copy())
	a.can("destroy", model, c.copy())
	a.can("remove", model, c.copy())
	if !noBulk {
		a.can("bulk_delete", model, c.copy())
		a.can("bulk_destroy", model, c.copy())
	}
	a.can("remit_select", model, c.copy())
	a.can("remit", model, c.copy())
	a.can("start", model)
	a.can("stop", model)
	a.can("pause", model)
	a.can("resume", model)
	a.can("upload", model)
	a.can("check", model)
}

func (a *Ability) canManageContent(model string, c cons) {
	c = c.copy()
	if _, ok := c["meth"]; !ok {
		c["meth"] = "can_manage_content"
	}
	noBulk := setNoBulk(c, model)
	a.canViewContent(model, c.copy())
	a.can("edit_current", model, c.copy())
	a.can("edit_select", model, c.copy())
	a.can("edit", model, c.copy())
	a.can("update", model, c.copy())
	a.can("modify", model, c.copy())
	if !noBulk {
		a.can("bulk_edit", model, c.copy())
		a.can("bulk_update", model, c.copy())
		a.can("bulk_fields", model, c.copy())
	}
	a.can("save", model)
	a.can("cancel", model)
	a.can("get_job_result", model)
}

func (a *Ability) canViewContent(model string, c cons) {
	a.can("index", model, c.copy())
	a.can("list", model, c.copy())
	a.can("list_org", model, c.copy())
	a.can("list_own", model)
	a.can("show_current", model, c.copy())
	a.can("show_select", model, c.copy())
	a.can("show", model)
	a.can("view", model)
}

// setOrg is Ability#set_org!: ensure constraints hold the user's org; false
// if the user has none.
func setOrg(c cons, user *Principal) bool {
	org, ok := c["org"]
	if !ok || org == nil {
		id, found := orgFor(user)
		if !found {
			return false
		}
		c["org"] = id
	}
	return true
}

// orgFor is Ability.org_for(user): the id of the user's organization,
// including the internal pseudo-organization (id 0).
func orgFor(user *Principal) (int64, bool) {
	if user == nil || user.OrgID == nil {
		return 0, false
	}
	if user.OrgExists || *user.OrgID == 0 {
		return *user.OrgID, true
	}
	return 0, false
}

// setNoBulk is Ability#set_no_bulk!.
func setNoBulk(c cons, model string) bool {
	if v, ok := c["no_bulk"]; ok {
		b, _ := v.(bool)
		return b
	}
	noBulk := false
	for k := range c {
		if k == "meth" {
			continue
		}
		if slices.Contains(identityKeys(model), k) {
			noBulk = true
		}
	}
	c["no_bulk"] = noBulk
	return noBulk
}
