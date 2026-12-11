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

// ErrNoProductionURL is returned when PRODUCTION_URL is unset outside local
// development: the Rails default (config/boot.rb) is UVA's host, which would
// appear in the deployment notice, the enrollment link and the retrieval
// links of new submissions.
var ErrNoProductionURL = fmt.Errorf("%w: PRODUCTION_URL must be set unless DEPLOYMENT=local", ErrConfig)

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
	// DefaultProductionURL is the Rails default (config/boot.rb
	// PRODUCTION_URL), UVA's host. It is not used as a default: outside
	// local development PRODUCTION_URL must be set, and DEPLOYMENT=local
	// uses the server's own address (http://localhost:SERVERPORT).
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
	"ACE_ENABLED":              "false",
	"BV_ENABLED":               "false",
	"CONTACT_EMAIL":            "", // replaces en.emma.contact.email (and HELP_EMAIL)
	"CROSSREF_ENABLED":         "false",
	"DB_URL":                   "",
	"EMMA_INDEX_URL":           "",
	"EMMA_TEST_SIGN_IN":        "false",
	"ENROLL_EMAIL":             "", // replaces en.emma.enroll.email
	"GATEWAY_SHARED_SECRET":    "",
	"GOOGLE_ENABLED":           "false",
	"IA_ENABLED":               "false", // replaces IA_DOWNLOADS_SUPPORTED
	"MAILING_LIST_EMAIL":       "",      // replaces en.emma.mailing_list.email (a UVA list)
	"MAILING_LIST_SITE":        "",      // replaces en.emma.mailing_list.site
	"MANIFEST_IMPORT_MAX_ROWS": "1000",
	"MANIFEST_IMPORT_MAX_SIZE": "10485760",
	"MD_ENABLED":               "false",
	"MIGRATIONS_DIR":           DefaultMigrationsDir,
	"OIDC_CLIENT_ID":           "",
	"OIDC_CLIENT_SECRET":       "",
	"OIDC_ENABLED":             "false", // replaces SHIBBOLETH
	"OIDC_ISSUER_URL":          DefaultOIDCIssuerURL,
	"PRODUCTION_URL":           "", // required unless DEPLOYMENT=local (ErrNoProductionURL)
	"PROJECT_SITE_URL":         "",
	"SERVERPORT":               DefaultServerPort,
	"STAGING_URL":              DefaultStagingURL,
	"UPLOAD_MAX_SIZE":          "1073741824",
	"WORLDCAT_ENABLED":         "false",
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

	// MailingListEmail and MailingListSite are MAILING_LIST_EMAIL and
	// MAILING_LIST_SITE (Emma::Project MAILING_LIST_EMAIL/SITE, which were
	// UVA's list). While unset the pages leave the mailing list out.
	MailingListEmail string
	MailingListSite  string

	// RecaptchaSiteKey and RecaptchaSecretKey are RECAPTCHA_SITE_KEY and
	// RECAPTCHA_SECRET_KEY; RecaptchaVersion is RECAPTCHA_VERSION.
	RecaptchaSiteKey   string
	RecaptchaSecretKey string
	RecaptchaVersion   int

	// ServiceUnavailable is SERVICE_UNAVAILABLE: start with RunState
	// unavailable.
	ServiceUnavailable bool

	Upload UploadConfig

	// Manifest holds the bulk submission (slice 6) settings.
	Manifest ManifestConfig
}

// ManifestConfig holds the manifest import limits (new in the Go service:
// imported CSV/JSON data is untrusted) and the job/cable debug switches.
type ManifestConfig struct {
	// ImportMaxSize is MANIFEST_IMPORT_MAX_SIZE: the largest import body
	// (bytes) of /manifest_item/bulk/create|update.
	ImportMaxSize int64
	// ImportMaxRows is MANIFEST_IMPORT_MAX_ROWS: the most rows one import
	// may add.
	ImportMaxRows int
	// DebugCable is DEBUG_CABLE; DebugJob is DEBUG_JOB.
	DebugCable bool
	DebugJob   bool
}

// UploadConfig holds the upload (slice 5) settings: Shrine storage, file
// validation, ingest batching and the UploadWorkflow defaults.
type UploadConfig struct {
	// CloudStorage selects S3 storage (SHRINE_CLOUD_STORAGE). Deployed
	// instances always use S3; a local instance uses the file system
	// (StorageDir) unless SHRINE_CLOUD_STORAGE=true is set explicitly.
	CloudStorage bool
	// StorageDir is SHRINE_STORAGE_DIR (file system storage root).
	StorageDir string

	// AWSBucket, AWSRegion, AWSAccessKeyID and AWSSecretKey are the S3
	// settings (AWS_BUCKET, AWS_REGION, AWS_ACCESS_KEY_ID, AWS_SECRET_KEY);
	// without keys the default AWS credential chain applies.
	AWSBucket      string
	AWSRegion      string
	AWSAccessKeyID string
	AWSSecretKey   string
	// AWSConsoleURL is AWS_CONSOLE_URL (links on the admin page).
	AWSConsoleURL string
	// S3PrefixLimit is S3_PREFIX_LIMIT.
	S3PrefixLimit int

	// MinSize is FILE_UPLOAD_MIN_SIZE (bytes).
	MinSize int64
	// MaxSize is UPLOAD_MAX_SIZE (bytes; new in the Go service).
	MaxSize int64
	// StrictFormats is STRICT_FORMATS.
	StrictFormats bool
	// DownloadExpiration is DOWNLOAD_EXPIRATION (seconds).
	DownloadExpiration int

	// IngestMaxSize is INGEST_MAX_SIZE; ReindexBatchSize is
	// REINDEX_BATCH_SIZE; BatchSize is BATCH_SIZE.
	IngestMaxSize    int
	ReindexBatchSize int
	BatchSize        int
	// DisableIndexUpdate is DISABLE_UPLOAD_INDEX_UPDATE.
	DisableIndexUpdate bool

	// UploadWorkflow::Properties defaults.
	ForceDelete     bool // UPLOAD_FORCE_DELETE
	EmergencyDelete bool // UPLOAD_EMERGENCY_DELETE
	TruncateDelete  bool // UPLOAD_TRUNCATE_DELETE
	RepoCreate      bool // UPLOAD_REPO_CREATE
	RepoEdit        bool // UPLOAD_REPO_EDIT
	RepoRemove      bool // UPLOAD_REPO_REMOVE
	// DevTitlePrefix is UPLOAD_DEV_TITLE_PREFIX (TITLE_PREFIX applies only
	// to a local instance).
	DevTitlePrefix string
}

// DefaultUploadMaxSize is the UPLOAD_MAX_SIZE default (1 GiB).
const DefaultUploadMaxSize = 1 << 30

// ErrNoBucket is returned when a deployed instance has no S3 bucket or
// region configured: the Rails defaults named UVA buckets.
var ErrNoBucket = fmt.Errorf("%w: AWS_BUCKET and AWS_REGION must be set unless DEPLOYMENT=local", ErrConfig)

func loadUpload(ev *EnvVar, envMap map[string]string, deployment string) UploadConfig {
	u := UploadConfig{
		CloudStorage:       deployment != Local || IsTrue(envMap["SHRINE_CLOUD_STORAGE"]),
		StorageDir:         ev.String("SHRINE_STORAGE_DIR"),
		AWSBucket:          ev.EnvString("AWS_BUCKET"),
		AWSRegion:          ev.EnvString("AWS_REGION"),
		AWSAccessKeyID:     ev.EnvString("AWS_ACCESS_KEY_ID"),
		AWSSecretKey:       ev.EnvString("AWS_SECRET_KEY"),
		AWSConsoleURL:      ev.String("AWS_CONSOLE_URL"),
		S3PrefixLimit:      ev.Int("S3_PREFIX_LIMIT", 10),
		MinSize:            int64(ev.Int("FILE_UPLOAD_MIN_SIZE", 100)),
		MaxSize:            int64(ev.Int("UPLOAD_MAX_SIZE", DefaultUploadMaxSize)),
		StrictFormats:      ev.Bool("STRICT_FORMATS", false),
		DownloadExpiration: ev.Int("DOWNLOAD_EXPIRATION", 3600),
		IngestMaxSize:      ev.Int("INGEST_MAX_SIZE", 1000),
		ReindexBatchSize:   ev.Int("REINDEX_BATCH_SIZE", 100),
		BatchSize:          ev.Int("BATCH_SIZE", 10),
		DisableIndexUpdate: ev.Bool("DISABLE_UPLOAD_INDEX_UPDATE", false),
		ForceDelete:        ev.Bool("UPLOAD_FORCE_DELETE", false),
		EmergencyDelete:    ev.Bool("UPLOAD_EMERGENCY_DELETE", false),
		TruncateDelete:     ev.Bool("UPLOAD_TRUNCATE_DELETE", false),
		RepoCreate:         ev.Bool("UPLOAD_REPO_CREATE", false),
		RepoEdit:           ev.Bool("UPLOAD_REPO_EDIT", false),
		RepoRemove:         ev.Bool("UPLOAD_REPO_REMOVE", false),
		DevTitlePrefix:     ev.String("UPLOAD_DEV_TITLE_PREFIX"),
	}
	if u.StorageDir == "" {
		u.StorageDir = "storage"
	}
	if u.AWSRegion == "" && deployment == Local {
		u.AWSRegion = ev.String("AWS_REGION")
	}
	if u.MaxSize <= 0 {
		u.MaxSize = DefaultUploadMaxSize
	}
	return u
}

// TitlePrefix is UploadWorkflow::Properties::TITLE_PREFIX: the dev title
// prefix on a local (not deployed) instance only.
func (u UploadConfig) TitlePrefix(deployed bool) string {
	if deployed {
		return ""
	}
	return u.DevTitlePrefix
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
		MailingListEmail:    str("MAILING_LIST_EMAIL"),
		MailingListSite:     str("MAILING_LIST_SITE"),
		RecaptchaSiteKey:    envMap["RECAPTCHA_SITE_KEY"],
		RecaptchaSecretKey:  envMap["RECAPTCHA_SECRET_KEY"],
		RecaptchaVersion:    ev.Int("RECAPTCHA_VERSION", 0),
		Upload:              loadUpload(ev, envMap, deployment),
		Manifest: ManifestConfig{
			ImportMaxSize: int64(ev.Int("MANIFEST_IMPORT_MAX_SIZE", 10485760)),
			ImportMaxRows: ev.Int("MANIFEST_IMPORT_MAX_ROWS", 1000),
			DebugCable:    ev.Bool("DEBUG_CABLE", false),
			DebugJob:      ev.Bool("DEBUG_JOB", false),
		},
	}
	if cfg.Manifest.ImportMaxSize <= 0 {
		cfg.Manifest.ImportMaxSize = 10485760
	}
	if cfg.Manifest.ImportMaxRows <= 0 {
		cfg.Manifest.ImportMaxRows = 1000
	}
	if cfg.Deployment == Local {
		if cfg.ContactEmail == "" {
			cfg.ContactEmail = LocalContactEmail
		}
		if cfg.EnrollEmail == "" {
			cfg.EnrollEmail = LocalEnrollEmail
		}
		if cfg.ProductionURL == "" {
			cfg.ProductionURL = "http://localhost:" + cfg.ServerPort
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
	if !cfg.IsLocal() && cfg.ProductionURL == "" {
		return ErrNoProductionURL
	}
	if !cfg.IsLocal() && (cfg.RecaptchaSiteKey == "" || cfg.RecaptchaSecretKey == "") {
		return ErrNoRecaptcha
	}
	if !cfg.IsLocal() && (cfg.Upload.AWSBucket == "" || cfg.Upload.AWSRegion == "") {
		return ErrNoBucket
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
