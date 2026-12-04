// Package auth translates the Devise/Warden authentication used by the Rails
// application (database_authenticatable, recoverable, rememberable,
// trackable) together with AuthConcern, SessionConcern and UserConcern:
// the signed-in user kept in the server-side session, password hashing,
// password reset tokens, the remember-me cookie and the authentication
// guards that controllers apply.
//
// The signed-in user comes only from the session (or the signed
// remember-me cookie, which re-establishes a session); request headers never
// identify a user (transformation-definition section 4 item 9).
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// BcryptCost is config.stretches (11) in config/initializers/devise.rb.
const BcryptCost = 11

// RememberFor is Devise.remember_for (2 weeks).
const RememberFor = 14 * 24 * time.Hour

// ResetPasswordWithin is config.reset_password_within (6 hours).
const ResetPasswordWithin = 6 * time.Hour

// RememberCookie is the Devise rememberable cookie name for the user scope.
const RememberCookie = "remember_user_token"

// ErrPasswordTooLong is returned for passwords bcrypt cannot hash (more
// than 72 bytes).
var ErrPasswordTooLong = errors.New("is too long (maximum is 72 bytes)")

// HashPassword returns the bcrypt hash of password
// (Devise::Encryptor.digest).
func HashPassword(password string, cost int) (string, error) {
	if len(password) > 72 {
		return "", ErrPasswordTooLong
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("bcrypt: %w", err)
	}
	return string(h), nil
}

// ValidPassword is DatabaseAuthenticatable#valid_password?.
func ValidPassword(encrypted, password string) bool {
	if encrypted == "" || password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(encrypted), []byte(password)) == nil
}

// AuthenticatableSalt is DatabaseAuthenticatable#authenticatable_salt: the
// bcrypt salt prefix of the stored hash. It is stored in the session with
// the user id so that a password change invalidates other sessions.
func AuthenticatableSalt(encrypted string) string {
	if len(encrypted) < 29 {
		return encrypted
	}
	return encrypted[:29]
}

// Keys derives the secrets used for tokens and cookies from
// SECRET_KEY_BASE.
type Keys struct {
	reset    []byte
	remember []byte
}

// NewKeys derives the token keys from secret.
func NewKeys(secret []byte) Keys {
	derive := func(purpose string) []byte {
		m := hmac.New(sha256.New, secret)
		m.Write([]byte(purpose))
		return m.Sum(nil)
	}
	return Keys{
		reset:    derive("Devise reset_password_token"),
		remember: derive("signed cookie remember_user_token"),
	}
}

// FriendlyToken is Devise.friendly_token (20 URL-safe characters).
func FriendlyToken() (string, error) {
	b := make([]byte, 15)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ResetTokenDigest is Devise::TokenGenerator#digest for
// :reset_password_token: the value stored in users.reset_password_token for
// the raw token sent by email.
func (k Keys) ResetTokenDigest(raw string) string {
	m := hmac.New(sha256.New, k.reset)
	m.Write([]byte(raw))
	return hex.EncodeToString(m.Sum(nil))
}

// NewResetToken is Devise::TokenGenerator#generate: a raw token for the
// email and its digest for the database.
func (k Keys) NewResetToken() (raw, digest string, err error) {
	raw, err = FriendlyToken()
	if err != nil {
		return "", "", err
	}
	return raw, k.ResetTokenDigest(raw), nil
}

// ResetPeriodValid is Recoverable#reset_password_period_valid?.
func ResetPeriodValid(sentAt *time.Time, now time.Time) bool {
	return sentAt != nil && !sentAt.Before(now.Add(-ResetPasswordWithin))
}

// rememberValue is the remember-me cookie payload
// (Rememberable.serialize_into_cookie: [[id], token, generated_at]).
type rememberValue struct {
	ID    int64   `json:"id"`
	Token string  `json:"token"`
	At    float64 `json:"at"`
}

// RememberCookieValue builds the signed remember-me cookie value.
func (k Keys) RememberCookieValue(id int64, salt string, at time.Time) (string, error) {
	b, err := json.Marshal(rememberValue{ID: id, Token: salt, At: float64(at.UnixNano()) / 1e9})
	if err != nil {
		return "", fmt.Errorf("remember cookie: %w", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(b)
	m := hmac.New(sha256.New, k.remember)
	m.Write([]byte(payload))
	return payload + "--" + hex.EncodeToString(m.Sum(nil)), nil
}

// ParseRememberCookie verifies a remember-me cookie, returning the user id,
// token and generation time.
func (k Keys) ParseRememberCookie(value string) (int64, string, time.Time, bool) {
	payload, sig, ok := strings.Cut(value, "--")
	if !ok {
		return 0, "", time.Time{}, false
	}
	m := hmac.New(sha256.New, k.remember)
	m.Write([]byte(payload))
	want := hex.EncodeToString(m.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(sig), []byte(want)) != 1 {
		return 0, "", time.Time{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return 0, "", time.Time{}, false
	}
	var rv rememberValue
	if err := json.Unmarshal(b, &rv); err != nil {
		return 0, "", time.Time{}, false
	}
	sec := int64(rv.At)
	at := time.Unix(sec, int64((rv.At-float64(sec))*1e9)).UTC()
	return rv.ID, rv.Token, at, true
}

// RememberValid is Rememberable#remember_me?(token, generated_at).
func RememberValid(rememberCreatedAt *time.Time, salt, token string, generatedAt, now time.Time) bool {
	if rememberCreatedAt == nil || salt == "" {
		return false
	}
	if !generatedAt.After(now.Add(-RememberFor)) {
		return false
	}
	// Allow for the sub-second rounding of the stored timestamp.
	if generatedAt.Before(rememberCreatedAt.Add(-time.Second)) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(salt), []byte(token)) == 1
}
