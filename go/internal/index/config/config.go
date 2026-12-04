// Package config holds the emma-index service configuration
// (transformation-definition section 4d).
//
// emma-index is a companion service, not a translation of Rails code, so it
// reads only the variables it needs, using the IDS gateway stack names:
// DEPLOYMENT, SERVERPORT, DB_URL, MIGRATIONS_DIR and GATEWAY_SHARED_SECRET,
// plus INGEST_API_KEY, the key the Rails IngestService sends in X-API-Key
// (config/locales/env_var.en.yml).
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	emmaconfig "github.com/idsproject/emma/internal/config"
)

// ErrConfig is the base error for invalid configuration.
var ErrConfig = errors.New("invalid configuration")

// ErrNoGatewaySecret is returned when the service would run outside local
// development without the gateway shared secret (section 4b.1).
var ErrNoGatewaySecret = fmt.Errorf("%w: GATEWAY_SHARED_SECRET must be set unless DEPLOYMENT=local", ErrConfig)

// ErrNoIngestKey is returned when INGEST_API_KEY is empty: the Ingest API
// would otherwise accept writes from anyone who can reach it.
var ErrNoIngestKey = fmt.Errorf("%w: INGEST_API_KEY must be set", ErrConfig)

// ErrSearchPath is returned when DB_URL selects a schema other than
// [Schema] through search_path.
var ErrSearchPath = fmt.Errorf("%w: DB_URL search_path must be %q (or unset) for emma-index", ErrConfig, Schema)

// Schema is the PostgreSQL schema that holds every emma-index object.
const Schema = "index"

// Defaults.
const (
	DefaultServerPort    = "8082"
	DefaultMigrationsDir = "index-migrations"
)

// Config is the resolved emma-index configuration.
type Config struct {
	// Deployment is "production", "staging" or "local".
	Deployment          string
	ServerPort          string
	DBURL               string
	MigrationsDir       string
	GatewaySharedSecret string
	// IngestAPIKey is the value the X-API-Key header must carry on the
	// Ingest API routes.
	IngestAPIKey string
}

// Load builds the configuration from environ (as returned by os.Environ).
func Load(environ []string) (*Config, error) {
	env := map[string]string{}
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = strings.TrimSpace(v)
		}
	}
	deployment, err := emmaconfig.ParseDeployment(env["DEPLOYMENT"])
	if err != nil {
		return nil, err
	}
	str := func(name, def string) string {
		if v := env[name]; v != "" {
			return v
		}
		return def
	}
	return &Config{
		Deployment:          deployment,
		ServerPort:          str("SERVERPORT", DefaultServerPort),
		DBURL:               env["DB_URL"],
		MigrationsDir:       str("MIGRATIONS_DIR", DefaultMigrationsDir),
		GatewaySharedSecret: env["GATEWAY_SHARED_SECRET"],
		IngestAPIKey:        env["INGEST_API_KEY"],
	}, nil
}

// Validate reports configuration that must prevent the service from starting.
func (cfg *Config) Validate() error {
	if cfg.GatewaySharedSecret == "" && !cfg.IsLocal() {
		return ErrNoGatewaySecret
	}
	if cfg.IngestAPIKey == "" {
		return ErrNoIngestKey
	}
	return nil
}

// IsLocal indicates a desktop development instance (DEPLOYMENT=local).
func (cfg *Config) IsLocal() bool {
	return cfg.Deployment == emmaconfig.Local
}

// MigrationDBURL returns dbURL with search_path set to [Schema], so that
// golang-migrate keeps its go_schema_migrations table inside the "index"
// schema. It returns [ErrSearchPath] if dbURL names any other search_path.
func MigrationDBURL(dbURL string) (string, error) {
	u, err := url.Parse(dbURL)
	if err != nil {
		return "", fmt.Errorf("unable to parse DB_URL: %w", err)
	}
	q := u.Query()
	switch sp := strings.Trim(strings.TrimSpace(q.Get("search_path")), `"`); sp {
	case "":
		q.Set("search_path", Schema)
	case Schema:
	default:
		return "", fmt.Errorf("%w (got %q)", ErrSearchPath, sp)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
