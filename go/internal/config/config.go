// Package config holds the EMMA service configuration.
//
// Every variable name and default of the Rails application
// (config/env_vars.rb, config/boot.rb and config/locales/env_var.en.yml) is
// preserved: values come from the environment first and otherwise from
// "en.emma.env_var.<deployment>" in the locale files, typed by the same rules
// as Configuration::EnvVar. Variables introduced by the Go service (gateway,
// OIDC, partner flags, emma-index) are defined here with their defaults.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// ErrConfig is the base error for invalid configuration.
var ErrConfig = errors.New("invalid configuration")

// ErrNoGatewaySecret is returned when the service would run outside local
// development without the gateway shared secret (section 4b.1).
var ErrNoGatewaySecret = fmt.Errorf("%w: GATEWAY_SHARED_SECRET must be set unless DEPLOYMENT=local", ErrConfig)

// ErrNoContactEmail is returned when CONTACT_EMAIL or ENROLL_EMAIL is unset
// outside local development: the Rails defaults were UVA addresses
// (config/locales/project.en.yml), which IDS Network must not use.
var ErrNoContactEmail = fmt.Errorf("%w: CONTACT_EMAIL and ENROLL_EMAIL must be set unless DEPLOYMENT=local", ErrConfig)

// ErrNoRecaptcha is returned when the reCAPTCHA keys are unset outside
// local development (the public enrollment form requires verification).
var ErrNoRecaptcha = fmt.Errorf("%w: RECAPTCHA_SITE_KEY and RECAPTCHA_SECRET_KEY must be set unless DEPLOYMENT=local", ErrConfig)

// ErrTestSignIn is returned when EMMA_TEST_SIGN_IN is enabled outside local
// development (section 8).
var ErrTestSignIn = fmt.Errorf("%w: EMMA_TEST_SIGN_IN=true is only allowed with DEPLOYMENT=local", ErrConfig)

// Deployment names (config/boot.rb #application_deployment).
const (
	Production = "production"
	Staging    = "staging"
	Local      = "local"
)

// Defaults for variables that the Rails application defined outside
// env_var.en.yml or that are new in the Go service.
const (
	DefaultProductionURL = "https://emma.lib.virginia.edu"     // config/boot.rb PRODUCTION_URL
	DefaultStagingURL    = "https://emma-dev.lib.virginia.edu" // config/boot.rb STAGING_URL
	DefaultServerPort    = "8080"
	DefaultMigrationsDir = "migrations"
	DefaultOIDCIssuerURL = "https://cilogon.org"
	UnknownBuildVersion  = "unknown"
	// LocalContactEmail and LocalEnrollEmail are the DEPLOYMENT=local
	// placeholders for CONTACT_EMAIL and ENROLL_EMAIL.
	LocalContactEmail = "emma-contact@example.org"
	LocalEnrollEmail  = "emma-enroll@example.org"
)

// NewVariables lists the environment variables introduced by the Go service,
// with their defaults (empty means unset).
var NewVariables = map[string]string{
	"ACE_ENABLED":           "false",
	"BV_ENABLED":            "false",
	"CONTACT_EMAIL":         "", // replaces en.emma.contact.email (and HELP_EMAIL)
	"CROSSREF_ENABLED":      "false",
	"DB_URL":                "",
	"EMMA_INDEX_URL":        "",
	"EMMA_TEST_SIGN_IN":     "false",
	"ENROLL_EMAIL":          "", // replaces en.emma.enroll.email
	"GATEWAY_SHARED_SECRET": "",
	"GOOGLE_ENABLED":        "false",
	"IA_ENABLED":            "false", // replaces IA_DOWNLOADS_SUPPORTED
	"MD_ENABLED":            "false",
	"MIGRATIONS_DIR":        DefaultMigrationsDir,
	"OIDC_CLIENT_ID":        "",
	"OIDC_CLIENT_SECRET":    "",
	"OIDC_ENABLED":          "false", // replaces SHIBBOLETH
	"OIDC_ISSUER_URL":       DefaultOIDCIssuerURL,
	"PRODUCTION_URL":        DefaultProductionURL,
	"PROJECT_SITE_URL":      "",
	"SERVERPORT":            DefaultServerPort,
	"STAGING_URL":           DefaultStagingURL,
	"WORLDCAT_ENABLED":      "false",
}

// Config is the resolved service configuration.
type Config struct {
	// Env holds every Rails configuration value (ENV over YAML defaults).
	Env *EnvVar

	// Deployment is "production", "staging" or "local".
	Deployment string
	// Deployed is config/boot.rb #application_deployed?: true unless this is
	// a desktop (local) instance.
	Deployed bool
	// BuildVersion is config/boot.rb BUILD_VERSION.
	BuildVersion string

	ServerPort          string
	DBURL               string
	MigrationsDir       string
	GatewaySharedSecret string

	ProductionURL  string
	StagingURL     string
	ProjectSiteURL string

	OIDCEnabled      bool
	OIDCIssuerURL    string
	OIDCClientID     string
	OIDCClientSecret string

	IAEnabled       bool
	ACEEnabled      bool
	BVEnabled       bool
	WorldcatEnabled bool
	GoogleEnabled   bool
	CrossrefEnabled bool
	MDEnabled       bool

	EmmaTestSignIn bool
	EmmaIndexURL   string
	// IngestAPIKey is INGEST_API_KEY, sent as X-API-Key to emma-index.
	IngestAPIKey string

	// SearchSaveSearches is SEARCH_SAVE_SEARCHES. The Rails default was
	// true; the Go service records searches (search terms linked to the
	// user) only when the variable is set to true explicitly.
	SearchSaveSearches bool

	// ContactEmail is CONTACT_EMAIL (Emma::Project CONTACT_EMAIL and
	// HELP_EMAIL); EnrollEmail is ENROLL_EMAIL (ENROLL_EMAIL). With
	// DEPLOYMENT=local they default to example.org placeholders.
	ContactEmail string
	EnrollEmail  string

	// RecaptchaSiteKey and RecaptchaSecretKey are RECAPTCHA_SITE_KEY and
	// RECAPTCHA_SECRET_KEY; RecaptchaVersion is RECAPTCHA_VERSION.
	RecaptchaSiteKey   string
	RecaptchaSecretKey string
	RecaptchaVersion   int

	// ServiceUnavailable is SERVICE_UNAVAILABLE: start with RunState
	// unavailable.
	ServiceUnavailable bool
}

// Load builds the configuration from environ (as returned by os.Environ) and
// the locale store. buildVersion, when non-empty, is the version stamped in
// at link time; otherwise BUILD_VERSION is derived from "buildtag.*" files in
// the working directory, as config/boot.rb does.
func Load(store *i18n.Store, environ []string, buildVersion string) (*Config, error) {
	envMap := map[string]string{}
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			envMap[k] = strings.TrimSpace(v)
		}
	}
	deployment, err := ParseDeployment(envMap["DEPLOYMENT"])
	if err != nil {
		return nil, err
	}
	ev, err := NewEnvVar(store, deployment, environ)
	if err != nil {
		return nil, err
	}

	str := func(name string) string {
		if v := ev.String(name); v != "" {
			return v
		}
		return NewVariables[name]
	}
	flag := func(name string) bool {
		return ev.Bool(name, IsTrue(NewVariables[name]))
	}

	cfg := &Config{
		Env:                 ev,
		Deployment:          deployment,
		Deployed:            envMap["AWS_DEFAULT_REGION"] != "" || !strings.EqualFold(envMap["DEPLOYMENT"], Local),
		BuildVersion:        buildVersion,
		ServerPort:          str("SERVERPORT"),
		DBURL:               str("DB_URL"),
		MigrationsDir:       str("MIGRATIONS_DIR"),
		GatewaySharedSecret: envMap["GATEWAY_SHARED_SECRET"],
		ProductionURL:       str("PRODUCTION_URL"),
		StagingURL:          str("STAGING_URL"),
		ProjectSiteURL:      str("PROJECT_SITE_URL"),
		OIDCEnabled:         flag("OIDC_ENABLED"),
		OIDCIssuerURL:       str("OIDC_ISSUER_URL"),
		OIDCClientID:        str("OIDC_CLIENT_ID"),
		OIDCClientSecret:    envMap["OIDC_CLIENT_SECRET"],
		IAEnabled:           flag("IA_ENABLED"),
		ACEEnabled:          flag("ACE_ENABLED"),
		BVEnabled:           flag("BV_ENABLED"),
		WorldcatEnabled:     flag("WORLDCAT_ENABLED"),
		GoogleEnabled:       flag("GOOGLE_ENABLED"),
		CrossrefEnabled:     flag("CROSSREF_ENABLED"),
		MDEnabled:           flag("MD_ENABLED"),
		EmmaTestSignIn:      flag("EMMA_TEST_SIGN_IN"),
		EmmaIndexURL:        strings.TrimSuffix(str("EMMA_INDEX_URL"), "/"),
		IngestAPIKey:        envMap["INGEST_API_KEY"],
		SearchSaveSearches:  IsTrue(envMap["SEARCH_SAVE_SEARCHES"]),
		ServiceUnavailable:  ev.Bool("SERVICE_UNAVAILABLE", false),
		ContactEmail:        str("CONTACT_EMAIL"),
		EnrollEmail:         str("ENROLL_EMAIL"),
		RecaptchaSiteKey:    envMap["RECAPTCHA_SITE_KEY"],
		RecaptchaSecretKey:  envMap["RECAPTCHA_SECRET_KEY"],
		RecaptchaVersion:    ev.Int("RECAPTCHA_VERSION", 0),
	}
	if cfg.Deployment == Local {
		if cfg.ContactEmail == "" {
			cfg.ContactEmail = LocalContactEmail
		}
		if cfg.EnrollEmail == "" {
			cfg.EnrollEmail = LocalEnrollEmail
		}
	}
	if cfg.BuildVersion == "" {
		cfg.BuildVersion = BuildVersionFromTags(".")
	}
	return cfg, nil
}

// ParseDeployment normalizes DEPLOYMENT. As in config/boot.rb, a missing
// value means a deployed (production) instance.
func ParseDeployment(value string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(value))
	switch {
	case d == "":
		return Production, nil
	case strings.HasPrefix(d, "prod"):
		return Production, nil
	case strings.HasPrefix(d, "stag"):
		return Staging, nil
	case strings.HasPrefix(d, "local"):
		return Local, nil
	}
	return "", fmt.Errorf("%w: DEPLOYMENT %q not in [production staging local]", ErrConfig, value)
}

// Validate reports configuration that must prevent the service from starting.
func (cfg *Config) Validate() error {
	if cfg.GatewaySharedSecret == "" && !cfg.IsLocal() {
		return ErrNoGatewaySecret
	}
	if cfg.EmmaTestSignIn && !cfg.IsLocal() {
		return ErrTestSignIn
	}
	if !cfg.IsLocal() && (cfg.ContactEmail == "" || cfg.EnrollEmail == "") {
		return ErrNoContactEmail
	}
	if !cfg.IsLocal() && (cfg.RecaptchaSiteKey == "" || cfg.RecaptchaSecretKey == "") {
		return ErrNoRecaptcha
	}
	return nil
}

// IsLocal indicates a desktop development instance (DEPLOYMENT=local).
func (cfg *Config) IsLocal() bool {
	return cfg.Deployment == Local
}

// IsProduction indicates the production deployment
// (config/boot.rb #production_deployment?).
func (cfg *Config) IsProduction() bool {
	return cfg.Deployment == Production
}

// GatewayCheckDisabled indicates local development without a gateway secret:
// the X-Gateway-Auth check is skipped and gateway headers are not trusted.
func (cfg *Config) GatewayCheckDisabled() bool {
	return cfg.IsLocal() && cfg.GatewaySharedSecret == ""
}

// BuildVersionFromTags returns the comma-joined suffixes of "buildtag.*"
// files in dir, or "unknown" (config/boot.rb BUILD_VERSION).
func BuildVersionFromTags(dir string) string {
	matches, err := filepath.Glob(filepath.Join(dir, "buildtag.*"))
	if err != nil || len(matches) == 0 {
		return UnknownBuildVersion
	}
	sort.Strings(matches)
	tags := make([]string, 0, len(matches))
	for _, m := range matches {
		tags = append(tags, strings.TrimPrefix(filepath.Base(m), "buildtag."))
	}
	return strings.Join(tags, ",")
}

// FromEnvironment is [Load] with the process environment.
func FromEnvironment(store *i18n.Store, buildVersion string) (*Config, error) {
	return Load(store, os.Environ(), buildVersion)
}
