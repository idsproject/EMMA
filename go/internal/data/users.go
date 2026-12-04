package data

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
)

// User is a row of the "users" table (app/models/user.rb).
type User = dbgen.User

// ErrRecordNotFound is returned when a requested record does not exist.
var ErrRecordNotFound = errors.New("record not found")

// ErrNoHasher is returned when a password is assigned without a hasher.
var ErrNoHasher = errors.New("no password hasher configured")

// ErrDuplicateEmail is returned when the unique index on users.email is
// violated.
var ErrDuplicateEmail = errors.New("account already exists")

// ValidationErrors are field-keyed validation failures (ActiveRecord
// errors); the "base" key holds record-level messages.
type ValidationErrors map[string][]string

// Error implements error.
func (v ValidationErrors) Error() string {
	var parts []string
	for _, k := range sortedKeys(v) {
		parts = append(parts, v[k]...)
	}
	return "Validation failed: " + strings.Join(parts, ", ")
}

// Messages returns every message, base messages first.
func (v ValidationErrors) Messages() []string {
	var out []string
	for _, k := range sortedKeys(v) {
		out = append(out, v[k]...)
	}
	return out
}

func sortedKeys(v ValidationErrors) []string {
	keys := make([]string, 0, len(v))
	if _, ok := v["base"]; ok {
		keys = append(keys, "base")
	}
	for k := range v {
		if k != "base" {
			keys = append(keys, k)
		}
	}
	return keys
}

// UserAssignableFields are the columns that request parameters may set.
//
// Record::Assignable#allowed_keys permits every column except :id; the Go
// service only permits the columns that are user-editable in the account
// field configuration (config/locales/record/account.en.yml, fields without
// `origin: system`), so that system-managed columns (encrypted_password,
// reset_password_token, sign-in tracking, ...) cannot be mass-assigned.
var UserAssignableFields = []string{
	"email", "first_name", "last_name", "preferred_email", "phone", "address",
	"status", "org_id", "role",
}

// UserPasswordFields are the virtual password attributes
// (User::Assignable::PASSWORD_KEYS).
var UserPasswordFields = []string{"password", "password_confirmation"}

// reAccount is the create-time validation of User (`account.match?(/^.+@.+$/)`).
var reAccount = regexp.MustCompile(`^.+@.+$`)

// NormalizeEmail applies Devise case_insensitive_keys / strip_whitespace_keys
// to an email address.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// UserModel accesses the "users" table.
type UserModel struct {
	DB *pgxpool.Pool
	// Hasher produces encrypted_password values from a password
	// (Devise::Models::DatabaseAuthenticatable#password=).
	Hasher func(password string) (string, error)
	// Now returns the current time (tests may replace it).
	Now func() time.Time
}

func (m UserModel) q() (*dbgen.Queries, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	return dbgen.New(m.DB), nil
}

func (m UserModel) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRecordNotFound
	}
	return err
}

// Get returns the user with the given id.
func (m UserModel) Get(ctx context.Context, id int64) (*User, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	u, err := q.GetUser(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get user %d: %w", id, notFound(err))
	}
	return &u, nil
}

// FindByEmail returns the user whose account (email) is email.
func (m UserModel) FindByEmail(ctx context.Context, email string) (*User, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	u, err := q.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("find user by email: %w", notFound(err))
	}
	return &u, nil
}

// InstanceFor is User.instance_for: a digit string is a record id,
// otherwise the value is matched against email or preferred_email.
func (m UserModel) InstanceFor(ctx context.Context, v string) (*User, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, ErrRecordNotFound
	}
	if id, ok := PositiveID(v); ok {
		return m.Get(ctx, id)
	}
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	u, err := q.GetUserByEmailOrPreferred(ctx, v)
	if err != nil {
		return nil, fmt.Errorf("user instance for %q: %w", v, notFound(err))
	}
	return &u, nil
}

// PositiveID parses a positive integer identifier (Emma::Common#positive).
func PositiveID(v string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// TestUsers is User.test_users: accounts whose email begins with "test_",
// which the test sign-in page offers.
func (m UserModel) TestUsers(ctx context.Context) ([]User, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListTestUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list test users: %w", err)
	}
	return list, nil
}

// OrgManagers is Org#managers: the users of org with the manager role.
func (m UserModel) OrgManagers(ctx context.Context, orgID int64) ([]User, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.ListOrgManagers(ctx, &orgID)
	if err != nil {
		return nil, fmt.Errorf("list org managers: %w", err)
	}
	return list, nil
}

// UploadCount is User#upload_count.
func (m UserModel) UploadCount(ctx context.Context, id int64) (int64, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	n, err := q.CountUserUploads(ctx, &id)
	if err != nil {
		return 0, fmt.Errorf("count uploads: %w", err)
	}
	return n, nil
}

// ManifestCount is User#manifest_count.
func (m UserModel) ManifestCount(ctx context.Context, id int64) (int64, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	n, err := q.CountUserManifests(ctx, &id)
	if err != nil {
		return 0, fmt.Errorf("count manifests: %w", err)
	}
	return n, nil
}

// Count returns the number of users.
func (m UserModel) Count(ctx context.Context) (int64, error) {
	q, err := m.q()
	if err != nil {
		return 0, err
	}
	n, err := q.CountUsers(ctx)
	if err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return n, nil
}

// Assign applies attribute values (field name to value, as from request
// parameters) to u, following Record::Assignable#normalize_attributes:
// unknown keys are dropped, blank values are ignored (so a field cannot be
// cleared), and setting :status also sets :status_date when not given.
// A non-blank "password" sets encrypted_password.
func (m UserModel) Assign(u *User, attr map[string]string) error {
	get := func(k string) (string, bool) {
		v, ok := attr[k]
		v = strings.TrimSpace(v)
		return v, ok && v != ""
	}
	str := func(dst **string, k string) {
		if v, ok := get(k); ok {
			*dst = &v
		}
	}
	if v, ok := get("email"); ok {
		u.Email = NormalizeEmail(v)
	}
	str(&u.FirstName, "first_name")
	str(&u.LastName, "last_name")
	str(&u.PreferredEmail, "preferred_email")
	str(&u.Phone, "phone")
	str(&u.Address, "address")
	str(&u.Role, "role")
	if v, ok := get("status"); ok {
		u.Status = &v
		now := m.now()
		u.StatusDate = &now
	}
	if v, ok := get("org_id"); ok {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			u.OrgID = &id
		}
	}
	if v, ok := attr["password"]; ok && v != "" {
		if m.Hasher == nil {
			return ErrNoHasher
		}
		hash, err := m.Hasher(v)
		if err != nil {
			return ValidationErrors{"password": {err.Error()}}
		}
		u.EncryptedPassword = hash
	}
	return nil
}

// ValidateCreate is the User `validate on: :create` block.
func ValidateCreate(u *User) error {
	if !reAccount.MatchString(u.Email) {
		return ValidationErrors{"base": {"User ID must be a valid email address"}}
	}
	return nil
}

func duplicate(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrDuplicateEmail
	}
	return err
}

// Create validates and inserts a new user (`User.new(attr).save!`).
func (m UserModel) Create(ctx context.Context, u *User) (*User, error) {
	u.Email = NormalizeEmail(u.Email)
	if err := ValidateCreate(u); err != nil {
		return nil, err
	}
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	row, err := q.CreateUser(ctx, dbgen.CreateUserParams{
		Email:             u.Email,
		EncryptedPassword: u.EncryptedPassword,
		FirstName:         u.FirstName,
		LastName:          u.LastName,
		PreferredEmail:    u.PreferredEmail,
		Phone:             u.Phone,
		Address:           u.Address,
		Status:            u.Status,
		StatusDate:        u.StatusDate,
		OrgID:             u.OrgID,
		Role:              u.Role,
		Provider:          u.Provider,
		CreatedAt:         m.now(),
	})
	if err != nil {
		return nil, fmt.Errorf("create user: %w", duplicate(err))
	}
	return &row, nil
}

// Update saves the assignable columns of u (`record.update!(attr)`).
func (m UserModel) Update(ctx context.Context, u *User) (*User, error) {
	u.Email = NormalizeEmail(u.Email)
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	row, err := q.UpdateUser(ctx, dbgen.UpdateUserParams{
		ID:                u.ID,
		Email:             u.Email,
		EncryptedPassword: u.EncryptedPassword,
		FirstName:         u.FirstName,
		LastName:          u.LastName,
		PreferredEmail:    u.PreferredEmail,
		Phone:             u.Phone,
		Address:           u.Address,
		Status:            u.Status,
		StatusDate:        u.StatusDate,
		OrgID:             u.OrgID,
		Role:              u.Role,
		Provider:          u.Provider,
		UpdatedAt:         m.now(),
	})
	if err != nil {
		return nil, fmt.Errorf("update user %d: %w", u.ID, duplicate(notFound(err)))
	}
	return &row, nil
}

// Delete removes the user record; it reports whether a row was deleted.
func (m UserModel) Delete(ctx context.Context, id int64) (bool, error) {
	q, err := m.q()
	if err != nil {
		return false, err
	}
	n, err := q.DeleteUser(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delete user %d: %w", id, err)
	}
	return n > 0, nil
}

// RecordSignIn is Devise::Models::Trackable#update_tracked_fields!: the
// previous current sign-in becomes the last sign-in and the count goes up.
func (m UserModel) RecordSignIn(ctx context.Context, u *User, ip string) error {
	q, err := m.q()
	if err != nil {
		return err
	}
	now := m.now()
	last := u.CurrentSignInAt
	if last == nil {
		last = &now
	}
	lastIP := u.CurrentSignInIp
	if lastIP == nil {
		lastIP = &ip
	}
	u.LastSignInAt, u.CurrentSignInAt = last, &now
	u.LastSignInIp, u.CurrentSignInIp = lastIP, &ip
	u.SignInCount++
	u.UpdatedAt = now
	if err := q.UpdateUserTracking(ctx, dbgen.UpdateUserTrackingParams{
		ID:              u.ID,
		SignInCount:     u.SignInCount,
		LastSignInAt:    u.LastSignInAt,
		CurrentSignInAt: u.CurrentSignInAt,
		LastSignInIp:    u.LastSignInIp,
		CurrentSignInIp: u.CurrentSignInIp,
		UpdatedAt:       now,
	}); err != nil {
		return fmt.Errorf("update tracked fields: %w", err)
	}
	return nil
}

// SetResetPasswordToken stores the digest of a new password reset token.
func (m UserModel) SetResetPasswordToken(ctx context.Context, id int64, digest string) error {
	q, err := m.q()
	if err != nil {
		return err
	}
	now := m.now()
	if err := q.SetUserResetPasswordToken(ctx, dbgen.SetUserResetPasswordTokenParams{
		ID: id, ResetPasswordToken: &digest, ResetPasswordSentAt: &now, UpdatedAt: now,
	}); err != nil {
		return fmt.Errorf("set reset password token: %w", err)
	}
	return nil
}

// FindByResetPasswordToken returns the user holding the given token digest.
func (m UserModel) FindByResetPasswordToken(ctx context.Context, digest string) (*User, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	u, err := q.GetUserByResetPasswordToken(ctx, &digest)
	if err != nil {
		return nil, fmt.Errorf("find by reset token: %w", notFound(err))
	}
	return &u, nil
}

// ResetPassword stores a new password hash and clears the reset token.
func (m UserModel) ResetPassword(ctx context.Context, id int64, encrypted string) error {
	q, err := m.q()
	if err != nil {
		return err
	}
	if err := q.ResetUserPassword(ctx, dbgen.ResetUserPasswordParams{
		ID: id, EncryptedPassword: encrypted, UpdatedAt: m.now(),
	}); err != nil {
		return fmt.Errorf("reset password: %w", err)
	}
	return nil
}

// SetRememberCreatedAt sets (or, with nil, clears) remember_created_at.
func (m UserModel) SetRememberCreatedAt(ctx context.Context, id int64, at *time.Time) error {
	q, err := m.q()
	if err != nil {
		return err
	}
	if err := q.SetUserRememberCreatedAt(ctx, dbgen.SetUserRememberCreatedAtParams{
		ID: id, RememberCreatedAt: at, UpdatedAt: m.now(),
	}); err != nil {
		return fmt.Errorf("set remember_created_at: %w", err)
	}
	return nil
}
