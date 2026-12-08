package data

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
)

// Org is a row of the "orgs" table (app/models/org.rb).
type Org = dbgen.Org

// OrgNoneID is Org::INTERNAL_ID: the pseudo-organization of users that
// belong to no member organization (administrators).
const OrgNoneID int64 = 0

// OrgLabel is Org#label (the long name).
func OrgLabel(o *Org) string {
	if o == nil || o.LongName == nil {
		return ""
	}
	return *o.LongName
}

// OrgAbbrev is Org#abbrev (the short name).
func OrgAbbrev(o *Org) string {
	if o == nil || o.ShortName == nil {
		return ""
	}
	return *o.ShortName
}

// OrgStatus returns the org's status ("" when unset).
func OrgStatus(o *Org) string {
	if o == nil || o.Status == nil {
		return ""
	}
	return *o.Status
}

// OrgContactIDs returns the non-NULL user ids of orgs.contact.
func OrgContactIDs(o *Org) []int64 {
	var out []int64
	for _, c := range o.Contact {
		if c != nil {
			out = append(out, *c)
		}
	}
	return out
}

// OrgAssignableFields are the columns that request parameters may set on
// an organization.
//
// Record::Assignable#allowed_keys permits every column except :id; the Go
// service only permits the fields that are user-editable in the org field
// configuration (config/locales/record/org.en.yml, fields without
// `origin: system`), so that system-managed columns (dates, info, history)
// cannot be mass-assigned. The IDS member mapping columns are assignable
// only when the caller allows them (administrators, section 4b.7).
var OrgAssignableFields = []string{"short_name", "long_name", "ip_domain", "provider", "contact", "status"}

// OrgIDSFields are the IDS Network member mapping columns.
var OrgIDSFields = []string{"ids_school_id", "ids_library_id"}

// ErrNotUnique is returned when a unique index is violated
// (ActiveRecord::RecordNotUnique).
var ErrNotUnique = errors.New("record not unique")

// SubmitError is Record::SubmitError: a record operation was rejected with
// a user-facing message.
type SubmitError struct{ Msg string }

// Error implements error.
func (e SubmitError) Error() string { return e.Msg }

// lineSplit is Record::Assignable::LINE_SPLIT.
var lineSplit = regexp.MustCompile(`[;\n]+`)

// LineJoin is Record::Assignable::LINE_JOIN.
const LineJoin = ";\n"

// SplitLines splits a multi-valued text value as
// Record::Assignable#normalize_fields does for array columns: on
// semicolons and newlines, with blank items removed.
func SplitLines(v string) []string {
	var out []string
	for _, part := range lineSplit.Split(strings.TrimSpace(v), -1) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Squish is Ruby String#squish.
func Squish(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func strPtr(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// OrgModel accesses the "orgs" table.
type OrgModel struct {
	DB *pgxpool.Pool
	// Now returns the current time (tests may replace it).
	Now func() time.Time
}

func (m OrgModel) q() (*dbgen.Queries, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	return dbgen.New(m.DB), nil
}

func (m OrgModel) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

// Get returns the organization with the given id.
func (m OrgModel) Get(ctx context.Context, id int64) (*Org, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	o, err := q.GetOrg(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get org %d: %w", id, notFound(err))
	}
	return &o, nil
}

// List returns every organization in record id order.
func (m OrgModel) List(ctx context.Context) ([]Org, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListOrgs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list orgs: %w", err)
	}
	return list, nil
}

// ListByName returns every organization in the implicit order of the
// model (long_name).
func (m OrgModel) ListByName(ctx context.Context) ([]Org, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListOrgsByName(ctx)
	if err != nil {
		return nil, fmt.Errorf("list orgs: %w", err)
	}
	return list, nil
}

// ListByIDs returns the organizations with the given ids (by long_name).
func (m OrgModel) ListByIDs(ctx context.Context, ids []int64) ([]Org, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListOrgsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list orgs: %w", err)
	}
	return list, nil
}

// MaxID returns the highest organization id (0 if none).
func (m OrgModel) MaxID(ctx context.Context) (int64, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	n, err := q.MaxOrgID(ctx)
	if err != nil {
		return 0, fmt.Errorf("max org id: %w", err)
	}
	return n, nil
}

// InstanceFor is Org.instance_for: a digit string is a record id (0 is
// Org.none, which is not persisted, so it is reported as not found),
// otherwise the value is matched against short_name or long_name.
func (m OrgModel) InstanceFor(ctx context.Context, v string) (*Org, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, ErrRecordNotFound
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		if n <= 0 {
			return nil, ErrRecordNotFound
		}
		return m.Get(ctx, n)
	}
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	o, err := q.GetOrgByName(ctx, v)
	if err != nil {
		return nil, fmt.Errorf("org instance for %q: %w", v, notFound(err))
	}
	return &o, nil
}

// NameTaken reports whether an organization has exactly the given value of
// "short_name" or "long_name" (`Org.where(k => v).present?`).
func (m OrgModel) NameTaken(ctx context.Context, field, value string) (bool, error) {
	q, err := m.q()
	if err != nil {
		return false, err
	}
	var n int64
	switch field {
	case "short_name":
		n, err = q.CountOrgsByShortName(ctx, &value)
	case "long_name":
		n, err = q.CountOrgsByLongName(ctx, &value)
	default:
		return false, fmt.Errorf("org name field %q: %w", field, ErrRecordNotFound)
	}
	if err != nil {
		return false, fmt.Errorf("check org %s: %w", field, err)
	}
	return n > 0, nil
}

// UserIDs is Org#user_ids.
func (m OrgModel) UserIDs(ctx context.Context, id int64) ([]int64, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	ids, err := q.ListOrgUserIDs(ctx, &id)
	if err != nil {
		return nil, fmt.Errorf("org user ids: %w", err)
	}
	return ids, nil
}

// Contacts is Org#contacts: the users listed in orgs.contact.
func (m OrgModel) Contacts(ctx context.Context, o *Org) ([]User, error) {
	ids := OrgContactIDs(o)
	if len(ids) == 0 {
		return nil, nil
	}
	return m.Users(ctx, ids)
}

// Users returns the users with the given ids (in id order).
func (m OrgModel) Users(ctx context.Context, ids []int64) ([]User, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListUsersByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return list, nil
}

// UploadCount is Org#upload_count.
func (m OrgModel) UploadCount(ctx context.Context, id int64) (int64, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	n, err := q.CountOrgUploads(ctx, &id)
	if err != nil {
		return 0, fmt.Errorf("count org uploads: %w", err)
	}
	return n, nil
}

// ManifestCount is Org#manifest_count.
func (m OrgModel) ManifestCount(ctx context.Context, id int64) (int64, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	n, err := q.CountOrgManifests(ctx, &id)
	if err != nil {
		return 0, fmt.Errorf("count org manifests: %w", err)
	}
	return n, nil
}

// OrgAttr holds attribute values from request parameters for an Org or an
// Enrollment: a present key with a blank value clears the field, as
// Org::Assignable / Enrollment::Assignable (compact: false) do.
type OrgAttr map[string]string

// Has reports whether the attribute was given.
func (a OrgAttr) Has(k string) bool {
	_, ok := a[k]
	return ok
}

// ContactResolver resolves a contact value (user id or account name) to a
// user id (User.instance_for).
type ContactResolver func(ctx context.Context, v string) (int64, bool)

// Assign applies attr to o (Org::Assignable#normalize_attributes):
// unknown keys are dropped, blank values clear the field, "ip_domain" and
// "contact" are split on semicolons/newlines, contacts are resolved to user
// ids, and setting "status" also sets "status_date". The IDS member columns
// are assigned only when ids is true.
func (m OrgModel) Assign(ctx context.Context, o *Org, attr OrgAttr, ids bool, resolve ContactResolver) {
	set := func(dst **string, k string) {
		if v, ok := attr[k]; ok {
			*dst = strPtr(strings.TrimSpace(v))
		}
	}
	set(&o.ShortName, "short_name")
	set(&o.LongName, "long_name")
	set(&o.Provider, "provider")
	if v, ok := attr["ip_domain"]; ok {
		o.IpDomain = nil
		for _, d := range SplitLines(v) {
			o.IpDomain = append(o.IpDomain, &d)
		}
	}
	if v, ok := attr["contact"]; ok {
		o.Contact = nil
		var seen []int64
		for _, c := range SplitLines(v) {
			id, found := resolve(ctx, c)
			if !found || slices.Contains(seen, id) {
				continue
			}
			seen = append(seen, id)
			o.Contact = append(o.Contact, &id)
		}
	}
	if v, ok := attr["status"]; ok {
		o.Status = strPtr(strings.TrimSpace(v))
		if o.Status != nil {
			now := m.now()
			o.StatusDate = &now
		}
	}
	if ids {
		set(&o.IdsSchoolID, "ids_school_id")
		set(&o.IdsLibraryID, "ids_library_id")
	}
}

// NormalizeLongName is Org.normalize_long_name: squished, first letter
// upper-cased; an error for a missing name.
func NormalizeLongName(value string) (string, error) {
	v := Squish(value)
	if v == "" {
		return "", SubmitError{Msg: "Missing organization name"}
	}
	r := []rune(v)
	r[0] = unicode.ToUpper(r[0])
	return string(r), nil
}

var reNonAlnum = regexp.MustCompile(`[^\p{L}\p{N}]`)

// NormalizeShortName is Org.normalize_short_name: letters and digits only,
// beginning with a letter.
func NormalizeShortName(value string) (string, error) {
	v := Squish(value)
	switch {
	case v == "":
		return "", SubmitError{Msg: "Missing abbreviation"}
	case reNonAlnum.ReplaceAllString(v, "") == "":
		return "", SubmitError{Msg: "Please use only letters or numbers for abbreviation"}
	}
	v = reNonAlnum.ReplaceAllString(v, "")
	if unicode.IsDigit([]rune(v)[0]) {
		return "", SubmitError{Msg: "Please begin abbreviation with a letter"}
	}
	return v, nil
}

var reWordSplit = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// AbbreviateOrg is Org::Assignable#abbreviate_org: the initials of the
// words of name that do not begin with a digit, skipping articles and "of".
func AbbreviateOrg(name string) string {
	var words []string
	for _, w := range reWordSplit.Split(name, -1) {
		if w == "" || unicode.IsDigit([]rune(w)[0]) {
			continue
		}
		words = append(words, w)
	}
	var nouns []string
	for _, w := range words {
		if !slices.Contains([]string{"a", "an", "the", "of"}, strings.ToLower(w)) {
			nouns = append(nouns, w)
		}
	}
	if len(nouns) == 0 {
		nouns = words
	}
	var b strings.Builder
	for _, w := range nouns {
		b.WriteRune([]rune(w)[0])
	}
	return b.String()
}

// NormalizeNames is Org.normalize_names!(attr, fatal: Record::SubmitError):
// long_name must be present; short_name is validated or derived from it.
func NormalizeNames(attr OrgAttr) error {
	long, err := NormalizeLongName(attr["long_name"])
	if err != nil {
		return err
	}
	short, given := attr["short_name"]
	if !given {
		short = AbbreviateOrg(long)
	}
	short, err = NormalizeShortName(short)
	if err != nil {
		return err
	}
	attr["long_name"], attr["short_name"] = long, short
	return nil
}

func unique(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("%w: %s", ErrNotUnique, pgErr.Message)
	}
	return err
}

// Create inserts a new organization (`Org.new(attr).save!`).
func (m OrgModel) Create(ctx context.Context, o *Org) (*Org, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	return createOrg(ctx, q, o, m.now())
}

func createOrg(ctx context.Context, q *dbgen.Queries, o *Org, now time.Time) (*Org, error) {
	created := o.CreatedAt
	if created.IsZero() {
		created = now
	}
	updated := o.UpdatedAt
	if updated.IsZero() {
		updated = created
	}
	row, err := q.CreateOrg(ctx, dbgen.CreateOrgParams{
		ShortName:    o.ShortName,
		LongName:     o.LongName,
		IpDomain:     o.IpDomain,
		Provider:     o.Provider,
		Contact:      o.Contact,
		StartDate:    o.StartDate,
		Status:       o.Status,
		StatusDate:   o.StatusDate,
		Info:         o.Info,
		History:      o.History,
		IdsSchoolID:  o.IdsSchoolID,
		IdsLibraryID: o.IdsLibraryID,
		CreatedAt:    created,
		UpdatedAt:    updated,
	})
	if err != nil {
		return nil, fmt.Errorf("create org: %w", unique(err))
	}
	return &row, nil
}

// Update saves o (`record.update!(attr)`), running the before_update
// callback Org#update_users: when the status changes to "inactive", or
// from "inactive" to "active", every user of the organization gets the
// same status.
func (m OrgModel) Update(ctx context.Context, o *Org) (*Org, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	var row dbgen.Org
	err := pgx.BeginFunc(ctx, m.DB, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		old, err := q.GetOrg(ctx, o.ID)
		if err != nil {
			return notFound(err)
		}
		if status, ok := usersStatus(OrgStatus(&old), OrgStatus(o)); ok {
			if err := q.SetOrgUsersStatus(ctx, dbgen.SetOrgUsersStatusParams{OrgID: &o.ID, Status: &status}); err != nil {
				return err
			}
		}
		row, err = q.UpdateOrg(ctx, dbgen.UpdateOrgParams{
			ID:           o.ID,
			ShortName:    o.ShortName,
			LongName:     o.LongName,
			IpDomain:     o.IpDomain,
			Provider:     o.Provider,
			Contact:      o.Contact,
			StartDate:    o.StartDate,
			Status:       o.Status,
			StatusDate:   o.StatusDate,
			Info:         o.Info,
			History:      o.History,
			IdsSchoolID:  o.IdsSchoolID,
			IdsLibraryID: o.IdsLibraryID,
			UpdatedAt:    m.now(),
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("update org %d: %w", o.ID, unique(notFound(err)))
	}
	return &row, nil
}

// usersStatus is the transition rule of Org#update_users.
func usersStatus(old, updated string) (string, bool) {
	switch updated {
	case "active":
		return updated, old == "inactive"
	case "inactive":
		return updated, old != "inactive"
	}
	return "", false
}

// Delete removes the organization record; it reports whether a row was
// deleted.
func (m OrgModel) Delete(ctx context.Context, id int64) (bool, error) {
	q, err := m.q()
	if err != nil {
		return false, err
	}
	n, err := q.DeleteOrg(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delete org %d: %w", id, err)
	}
	return n > 0, nil
}
