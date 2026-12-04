// Package session configures server-side sessions (activerecord-session_store
// in the Rails application) with github.com/alexedwards/scs/v2 and the
// postgresstore backend over the "sessions" table.
//
// Session keys used by the Rails application are preserved as the constants
// below; values are stored JSON-encoded so that they stay plain data.
package session

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/alexedwards/scs/postgresstore"
	"github.com/alexedwards/scs/v2"
	"github.com/alexedwards/scs/v2/memstore"
)

// CookieName is the session cookie (config/application.rb:
// `key: "#{railtie_name.chomp('_application')}_session"`).
const CookieName = "emma_session"

// Lifetime bounds a session's age. The Rails application kept sessions until
// the daily SessionCleanupJob ran `db:sessions:trim`, which removes sessions
// not updated for 30 days.
const Lifetime = 30 * 24 * time.Hour

// Session keys from the Rails application (SessionConcern and helpers).
const (
	KeyFlash              = "flash"
	KeyCSRFToken          = "_csrf_token" //nolint:gosec // session key name, not a credential
	KeyTurbolinksLocation = "_turbolinks_location"
	KeyDebug              = "app.debug"
	KeyDevControls        = "app.dev_controls"
	KeyCurrentPath        = "app.current_path"
	KeyRedirect           = "app.redirect"
	KeyOrigin             = "app.origin"
	KeyTime               = "app.time"
	KeyUserReturnTo       = "user_return_to"
)

// Options configure the session manager.
type Options struct {
	// Secure marks the cookie Secure; true for anything served through the
	// gateway (https).
	Secure bool
}

// New returns a session manager storing data in db's "sessions" table. A nil
// db selects an in-memory store (tests).
func New(db *sql.DB, opt Options) *scs.SessionManager {
	sm := scs.New()
	if db != nil {
		sm.Store = postgresstore.New(db)
	} else {
		sm.Store = memstore.New()
	}
	sm.Codec = JSONCodec{}
	sm.Lifetime = Lifetime
	sm.Cookie.Name = CookieName
	sm.Cookie.Path = "/"
	sm.Cookie.HttpOnly = true
	sm.Cookie.Persist = false
	sm.Cookie.SameSite = http.SameSiteLaxMode
	sm.Cookie.Secure = opt.Secure
	return sm
}

// JSONCodec encodes session data as JSON instead of gob, so stored values are
// limited to plain data (strings, numbers, booleans, lists and maps).
type JSONCodec struct{}

type jsonEnvelope struct {
	Deadline time.Time      `json:"deadline"`
	Values   map[string]any `json:"values"`
}

// Encode implements scs.Codec.
func (JSONCodec) Encode(deadline time.Time, values map[string]any) ([]byte, error) {
	b, err := json.Marshal(jsonEnvelope{Deadline: deadline, Values: values})
	if err != nil {
		return nil, fmt.Errorf("session encode: %w", err)
	}
	return b, nil
}

// Decode implements scs.Codec.
func (JSONCodec) Decode(b []byte) (time.Time, map[string]any, error) {
	var env jsonEnvelope
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&env); err != nil {
		return time.Time{}, nil, fmt.Errorf("session decode: %w", err)
	}
	if env.Values == nil {
		env.Values = map[string]any{}
	}
	return env.Deadline, env.Values, nil
}
