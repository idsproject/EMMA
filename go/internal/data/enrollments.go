package data

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
)

// Enrollment is a row of the "enrollments" table (app/models/enrollment.rb):
// an EMMA enrollment request holding the fields needed to create a new Org
// record and at least one new User record (the new organization's manager).
type Enrollment = dbgen.Enrollment

// EnrollmentLabel is Enrollment#label (the long name).
func EnrollmentLabel(e *Enrollment) string {
	if e == nil || e.LongName == nil {
		return ""
	}
	return *e.LongName
}

// EnrollmentAssignableFields are the columns that request parameters may
// set on an enrollment request (Record::Assignable#allowed_keys without the
// system-managed timestamps). "admin_notes" is assignable only when the
// caller allows it (administrators).
var EnrollmentAssignableFields = []string{"short_name", "long_name", "ip_domain", "org_users", "request_notes"}

// OrgUser is one entry of enrollments.org_users: a JSON object whose key
// order is kept, as a Ruby Hash keeps it.
type OrgUser struct {
	keys   []string
	values map[string]any
}

// NewOrgUser returns an empty entry.
func NewOrgUser() *OrgUser { return &OrgUser{values: map[string]any{}} }

// Set adds or replaces a value (new keys go last).
func (u *OrgUser) Set(k string, v any) *OrgUser {
	if _, ok := u.values[k]; !ok {
		u.keys = append(u.keys, k)
	}
	u.values[k] = v
	return u
}

// Keys returns the keys in order.
func (u *OrgUser) Keys() []string { return u.keys }

// Value returns a raw value.
func (u *OrgUser) Value(k string) (any, bool) {
	v, ok := u.values[k]
	return v, ok
}

// Get returns a value as a string ("" if missing or not a string).
func (u *OrgUser) Get(k string) string {
	s, _ := u.values[k].(string)
	return s
}

// Empty reports an entry without keys.
func (u *OrgUser) Empty() bool { return len(u.keys) == 0 }

// blank is Object#blank? for an entry: no key has a present value.
func (u *OrgUser) blank() bool {
	for _, k := range u.keys {
		switch v := u.values[k].(type) {
		case nil:
		case string:
			if strings.TrimSpace(v) != "" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// MarshalJSON implements json.Marshaler (keys in order).
func (u *OrgUser) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range u.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		val, err := json.Marshal(u.values[k])
		if err != nil {
			return nil, err
		}
		b.Write(val)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// decodeOrgUser reads one JSON object, keeping key order. Nested values are
// decoded generically.
func decodeOrgUser(dec *json.Decoder) (*OrgUser, error) {
	u := NewOrgUser()
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, _ := t.(string)
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		u.Set(k, v)
	}
	if _, err := dec.Token(); err != nil { // '}'
		return nil, err
	}
	return u, nil
}

// errNotJSON is returned for values that are not a JSON object or array.
var errNotJSON = errors.New("not a JSON object or array")

// parseOrgUsersJSON is Emma::Json#json_parse for an org_users value: a JSON
// object or an array of objects (nil, errNotJSON otherwise).
func parseOrgUsersJSON(src []byte) ([]*OrgUser, error) {
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		u, err := decodeOrgUser(dec)
		if err != nil {
			return nil, err
		}
		return []*OrgUser{u}, nil
	case json.Delim('['):
		var out []*OrgUser
		for dec.More() {
			t, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if t != json.Delim('{') {
				return nil, errNotJSON
			}
			u, err := decodeOrgUser(dec)
			if err != nil {
				return nil, err
			}
			out = append(out, u)
		}
		return out, nil
	}
	return nil, errNotJSON
}

// OrgUsersOf decodes enrollments.org_users.
func OrgUsersOf(e *Enrollment) []*OrgUser {
	if e == nil || len(e.OrgUsers) == 0 {
		return nil
	}
	list, err := parseOrgUsersJSON(e.OrgUsers)
	if err != nil {
		return nil
	}
	return list
}

// EncodeOrgUsers encodes org_users for storage (nil for none).
func EncodeOrgUsers(list []*OrgUser) []byte {
	if len(list) == 0 {
		return nil
	}
	b, err := json.Marshal(list)
	if err != nil {
		return nil
	}
	return b
}

// NormalizeUsersText is Enrollment::Assignable#normalize_users for a String
// value: a JSON object/array, or lines (separated by newlines or
// semicolons) each holding an email address, "Last, First" or
// "First Middle Last".
func NormalizeUsersText(arg string) []*OrgUser {
	if list, err := parseOrgUsersJSON([]byte(arg)); err == nil {
		return compactUsers(list)
	}
	var lines []string
	switch {
	case strings.Contains(arg, "\n"):
		lines = strings.Split(arg, "\n")
	case strings.Contains(arg, ";"):
		lines = strings.Split(arg, ";")
	default:
		lines = []string{arg}
	}
	var out []*OrgUser
	for _, line := range lines {
		v := Squish(line)
		if v == "" {
			continue
		}
		var email, last, first string
		switch {
		case strings.Contains(v, "@"):
			email = v
		case strings.Contains(v, ", "):
			last, first, _ = strings.Cut(v, ", ")
		case strings.Contains(v, " "):
			parts := strings.Split(v, " ")
			last, first = parts[len(parts)-1], strings.Join(parts[:len(parts)-1], " ")
		default:
			last = v
		}
		u := NewOrgUser()
		if email != "" {
			u.Set("email", email)
		}
		if last != "" {
			u.Set("last_name", last)
		}
		if first != "" {
			u.Set("first_name", first)
		}
		out = append(out, u)
	}
	return compactUsers(out)
}

// NormalizeUserFields is Enrollment::Assignable#normalize_users for a Hash
// value (form subfields "org_users[email]" etc.): string values squished.
func NormalizeUserFields(u *OrgUser) []*OrgUser {
	out := NewOrgUser()
	for _, k := range u.Keys() {
		v, _ := u.Value(k)
		if s, ok := v.(string); ok {
			v = Squish(s)
		}
		out.Set(k, v)
	}
	return compactUsers([]*OrgUser{out})
}

func compactUsers(list []*OrgUser) []*OrgUser {
	var out []*OrgUser
	for _, u := range list {
		if u != nil && !u.blank() {
			out = append(out, u)
		}
	}
	return out
}

// NormalizeNotes is Enrollment::Assignable#normalize_notes as applied by
// Record::Assignable#normalize_fields to a textarea field: the value is
// split on semicolons and newlines, each part squished, blank parts
// removed, and the parts joined with LINE_JOIN.
func NormalizeNotes(v string) *string {
	var parts []string
	for _, part := range lineSplit.Split(strings.TrimSpace(v), -1) {
		for line := range strings.SplitSeq(strings.TrimSpace(part), "\n") {
			if s := Squish(line); s != "" {
				parts = append(parts, s)
			}
		}
	}
	if len(parts) == 0 {
		return nil
	}
	s := strings.Join(parts, LineJoin)
	return &s
}

// PrepareUserList is Enrollment#prepare_user_list: each entry gets the
// "standard" role unless it has one, and the first entry becomes the
// manager if no entry is.
func PrepareUserList(users []*OrgUser) []*OrgUser {
	if len(users) == 0 {
		return []*OrgUser{NewOrgUser()}
	}
	out := make([]*OrgUser, 0, len(users))
	manager := false
	for _, u := range users {
		c := NewOrgUser()
		for _, k := range u.Keys() {
			v, _ := u.Value(k)
			c.Set(k, v)
		}
		if _, ok := c.Value("role"); !ok {
			c.Set("role", "standard")
		}
		if c.Get("role") == "manager" {
			manager = true
		}
		out = append(out, c)
	}
	if !manager {
		out[0].Set("role", "manager")
	}
	return out
}

// RequestingUser is Enrollment#requesting_user (the first of user_list).
func RequestingUser(e *Enrollment) *OrgUser {
	return PrepareUserList(OrgUsersOf(e))[0]
}

// EnrollmentModel accesses the "enrollments" table.
type EnrollmentModel struct {
	DB *pgxpool.Pool
	// Now returns the current time (tests may replace it).
	Now func() time.Time
}

func (m EnrollmentModel) q() (*dbgen.Queries, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	return dbgen.New(m.DB), nil
}

func (m EnrollmentModel) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

// Get returns the enrollment request with the given id.
func (m EnrollmentModel) Get(ctx context.Context, id int64) (*Enrollment, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	e, err := q.GetEnrollment(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get enrollment %d: %w", id, notFound(err))
	}
	return &e, nil
}

// InstanceFor is Enrollment.instance_for: a digit string is a record id,
// otherwise the value is matched against short_name or long_name.
func (m EnrollmentModel) InstanceFor(ctx context.Context, v string) (*Enrollment, error) {
	v = strings.TrimSpace(v)
	if id, ok := PositiveID(v); ok {
		return m.Get(ctx, id)
	}
	if v == "" || reDigitsOnly(v) {
		return nil, ErrRecordNotFound
	}
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	e, err := q.GetEnrollmentByName(ctx, v)
	if err != nil {
		return nil, fmt.Errorf("enrollment instance for %q: %w", v, notFound(err))
	}
	return &e, nil
}

func reDigitsOnly(v string) bool {
	return strings.Trim(v, "0123456789") == ""
}

// List returns every enrollment request in the implicit order of the
// model (created_at).
func (m EnrollmentModel) List(ctx context.Context) ([]Enrollment, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListEnrollments(ctx)
	if err != nil {
		return nil, fmt.Errorf("list enrollments: %w", err)
	}
	return list, nil
}

// ListByName returns every enrollment request ordered by long_name.
func (m EnrollmentModel) ListByName(ctx context.Context) ([]Enrollment, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListEnrollmentsByName(ctx)
	if err != nil {
		return nil, fmt.Errorf("list enrollments: %w", err)
	}
	return list, nil
}

// ListByIDs returns the enrollment requests with the given ids.
func (m EnrollmentModel) ListByIDs(ctx context.Context, ids []int64) ([]Enrollment, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListEnrollmentsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list enrollments: %w", err)
	}
	return list, nil
}

// MaxID returns the highest enrollment id (0 if none).
func (m EnrollmentModel) MaxID(ctx context.Context) (int64, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	n, err := q.MaxEnrollmentID(ctx)
	if err != nil {
		return 0, fmt.Errorf("max enrollment id: %w", err)
	}
	return n, nil
}

// NameTaken reports whether an enrollment request has exactly the given
// value of "short_name" or "long_name".
func (m EnrollmentModel) NameTaken(ctx context.Context, field, value string) (bool, error) {
	q, err := m.q()
	if err != nil {
		return false, err
	}
	var n int64
	switch field {
	case "short_name":
		n, err = q.CountEnrollmentsByShortName(ctx, &value)
	case "long_name":
		n, err = q.CountEnrollmentsByLongName(ctx, &value)
	default:
		return false, fmt.Errorf("enrollment name field %q: %w", field, ErrRecordNotFound)
	}
	if err != nil {
		return false, fmt.Errorf("check enrollment %s: %w", field, err)
	}
	return n > 0, nil
}

// EnrollmentInput holds normalized attribute values for an enrollment
// request; a nil pointer leaves the field unchanged.
type EnrollmentInput struct {
	ShortName    *string
	LongName     *string
	IPDomain     *string
	OrgUsers     []*OrgUser
	HasOrgUsers  bool
	RequestNotes *string
	AdminNotes   *string
}

// Assign applies in to e (Enrollment::Assignable#normalize_attributes).
func (m EnrollmentModel) Assign(e *Enrollment, in EnrollmentInput) {
	if in.ShortName != nil {
		e.ShortName = strPtr(strings.TrimSpace(*in.ShortName))
	}
	if in.LongName != nil {
		e.LongName = strPtr(strings.TrimSpace(*in.LongName))
	}
	if in.IPDomain != nil {
		e.IpDomain = nil
		for _, d := range SplitLines(*in.IPDomain) {
			e.IpDomain = append(e.IpDomain, &d)
		}
	}
	if in.HasOrgUsers {
		e.OrgUsers = EncodeOrgUsers(in.OrgUsers)
	}
	if in.RequestNotes != nil {
		e.RequestNotes = NormalizeNotes(*in.RequestNotes)
	}
	if in.AdminNotes != nil {
		e.AdminNotes = NormalizeNotes(*in.AdminNotes)
	}
}

// Create inserts a new enrollment request.
func (m EnrollmentModel) Create(ctx context.Context, e *Enrollment) (*Enrollment, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	row, err := q.CreateEnrollment(ctx, dbgen.CreateEnrollmentParams{
		ShortName:    e.ShortName,
		LongName:     e.LongName,
		IpDomain:     e.IpDomain,
		OrgUsers:     e.OrgUsers,
		RequestNotes: e.RequestNotes,
		AdminNotes:   e.AdminNotes,
		CreatedAt:    m.now(),
	})
	if err != nil {
		return nil, fmt.Errorf("create enrollment: %w", unique(err))
	}
	return &row, nil
}

// Update saves e.
func (m EnrollmentModel) Update(ctx context.Context, e *Enrollment) (*Enrollment, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	row, err := q.UpdateEnrollment(ctx, dbgen.UpdateEnrollmentParams{
		ID:           e.ID,
		ShortName:    e.ShortName,
		LongName:     e.LongName,
		IpDomain:     e.IpDomain,
		OrgUsers:     e.OrgUsers,
		RequestNotes: e.RequestNotes,
		AdminNotes:   e.AdminNotes,
		UpdatedAt:    m.now(),
	})
	if err != nil {
		return nil, fmt.Errorf("update enrollment %d: %w", e.ID, notFound(err))
	}
	return &row, nil
}

// Delete removes the enrollment request; it reports whether a row was
// deleted.
func (m EnrollmentModel) Delete(ctx context.Context, id int64) (bool, error) {
	q, err := m.q()
	if err != nil {
		return false, err
	}
	n, err := q.DeleteEnrollment(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delete enrollment %d: %w", id, err)
	}
	return n > 0, nil
}

// Completed is the result of [EnrollmentModel.Complete]: the new
// organization and its users.
type Completed struct {
	Org   *Org
	Users []User
}

// Complete is Enrollment#complete_enrollment followed by `record.destroy`
// (EnrollmentConcern#finalize_enrollment): in one transaction it creates an
// active Org from the request, a User for each entry of the user list
// (the first becomes the manager if none is), sets the org's contact to
// the managers, and removes the enrollment request. On a unique-key
// violation the orgs/users sequences are reset and the operation retried
// once.
//
// As with `User.create`, an entry whose email is not a valid account name
// is skipped (and logged by the caller from Skipped).
func (m EnrollmentModel) Complete(ctx context.Context, e *Enrollment) (*Completed, []string, error) {
	if m.DB == nil {
		return nil, nil, ErrNoDatabase
	}
	res, skipped, err := m.complete(ctx, e)
	if errors.Is(err, ErrNotUnique) {
		q := dbgen.New(m.DB)
		if rerr := q.ResetOrgsSequence(ctx); rerr != nil {
			return nil, nil, fmt.Errorf("reset orgs sequence: %w", rerr)
		}
		if rerr := q.ResetUsersSequence(ctx); rerr != nil {
			return nil, nil, fmt.Errorf("reset users sequence: %w", rerr)
		}
		res, skipped, err = m.complete(ctx, e)
	}
	return res, skipped, err
}

func (m EnrollmentModel) complete(ctx context.Context, e *Enrollment) (*Completed, []string, error) {
	now := m.now()
	active := "active"
	res := &Completed{}
	var skipped []string
	err := pgx.BeginFunc(ctx, m.DB, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		org, err := createOrg(ctx, q, &Org{
			ShortName:  e.ShortName,
			LongName:   e.LongName,
			IpDomain:   e.IpDomain,
			Status:     &active,
			StatusDate: &now,
			StartDate:  &now,
			CreatedAt:  now,
			UpdatedAt:  now,
		}, now)
		if err != nil {
			return err
		}
		res.Org = org
		var contact []*int64
		for _, info := range PrepareUserList(OrgUsersOf(e)) {
			u := User{Email: NormalizeEmail(info.Get("email")), OrgID: &org.ID, Status: &active, StatusDate: &now}
			u.FirstName = strPtr(info.Get("first_name"))
			u.LastName = strPtr(info.Get("last_name"))
			u.Role = strPtr(info.Get("role"))
			if err := ValidateCreate(&u); err != nil {
				skipped = append(skipped, fmt.Sprintf("%s: %v", info.Get("email"), err))
				continue
			}
			row, err := q.CreateUser(ctx, dbgen.CreateUserParams{
				Email: u.Email, FirstName: u.FirstName, LastName: u.LastName, Status: u.Status,
				StatusDate: u.StatusDate, OrgID: u.OrgID, Role: u.Role, CreatedAt: now,
			})
			if err != nil {
				return fmt.Errorf("create user: %w", unique(err))
			}
			res.Users = append(res.Users, row)
			if row.Role != nil && *row.Role == "manager" {
				id := row.ID
				contact = append(contact, &id)
			}
		}
		if contact == nil {
			contact = []*int64{}
		}
		if err := q.SetOrgContact(ctx, dbgen.SetOrgContactParams{ID: org.ID, Contact: contact}); err != nil {
			return fmt.Errorf("set org contact: %w", err)
		}
		org.Contact = contact
		if _, err := q.DeleteEnrollment(ctx, e.ID); err != nil {
			return fmt.Errorf("delete enrollment: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("complete enrollment %d: %w", e.ID, err)
	}
	return res, skipped, nil
}
