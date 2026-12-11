package config_test

import (
	"errors"
	"os"
	"regexp"
	"testing"

	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/locales"
)

func store(t *testing.T) *i18n.Store {
	t.Helper()
	s, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestValidate(t *testing.T) {
	s := store(t)
	tests := []struct {
		name    string
		env     []string
		wantErr error
	}{
		{"production without secret refuses to start", []string{"DEPLOYMENT=production"}, config.ErrNoGatewaySecret},
		{"staging without secret refuses to start", []string{"DEPLOYMENT=staging"}, config.ErrNoGatewaySecret},
		{"missing DEPLOYMENT is production", nil, config.ErrNoGatewaySecret},
		{"blank secret is empty", []string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=  "}, config.ErrNoGatewaySecret},
		{"production with secret", []string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=s3cret", "PRODUCTION_URL=https://emma.example.org", "CONTACT_EMAIL=c@x.org", "ENROLL_EMAIL=e@x.org", "RECAPTCHA_SITE_KEY=s", "RECAPTCHA_SECRET_KEY=k", "AWS_BUCKET=b", "AWS_REGION=us-east-1"}, nil},
		{"production without S3 bucket refuses to start", []string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=s3cret", "PRODUCTION_URL=https://emma.example.org", "CONTACT_EMAIL=c@x.org", "ENROLL_EMAIL=e@x.org", "RECAPTCHA_SITE_KEY=s", "RECAPTCHA_SECRET_KEY=k", "AWS_REGION=us-east-1"}, config.ErrNoBucket},
		{"staging without S3 region refuses to start", []string{"DEPLOYMENT=staging", "GATEWAY_SHARED_SECRET=s3cret", "PRODUCTION_URL=https://emma.example.org", "CONTACT_EMAIL=c@x.org", "ENROLL_EMAIL=e@x.org", "RECAPTCHA_SITE_KEY=s", "RECAPTCHA_SECRET_KEY=k", "AWS_BUCKET=b"}, config.ErrNoBucket},
		{"production without contact emails refuses to start", []string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=s3cret", "RECAPTCHA_SITE_KEY=s", "RECAPTCHA_SECRET_KEY=k"}, config.ErrNoContactEmail},
		{"staging without enroll email refuses to start", []string{"DEPLOYMENT=staging", "GATEWAY_SHARED_SECRET=s3cret", "PRODUCTION_URL=https://emma.example.org", "CONTACT_EMAIL=c@x.org", "RECAPTCHA_SITE_KEY=s", "RECAPTCHA_SECRET_KEY=k"}, config.ErrNoContactEmail},
		{"production without reCAPTCHA keys refuses to start", []string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=s3cret", "PRODUCTION_URL=https://emma.example.org", "CONTACT_EMAIL=c@x.org", "ENROLL_EMAIL=e@x.org"}, config.ErrNoRecaptcha},
		{"staging without reCAPTCHA secret refuses to start", []string{"DEPLOYMENT=staging", "GATEWAY_SHARED_SECRET=s3cret", "PRODUCTION_URL=https://emma.example.org", "CONTACT_EMAIL=c@x.org", "ENROLL_EMAIL=e@x.org", "RECAPTCHA_SITE_KEY=s"}, config.ErrNoRecaptcha},
		{"production without PRODUCTION_URL refuses to start", []string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=s3cret", "CONTACT_EMAIL=c@x.org", "ENROLL_EMAIL=e@x.org", "RECAPTCHA_SITE_KEY=s", "RECAPTCHA_SECRET_KEY=k", "AWS_BUCKET=b", "AWS_REGION=us-east-1"}, config.ErrNoProductionURL},
		{"staging without PRODUCTION_URL refuses to start", []string{"DEPLOYMENT=staging", "GATEWAY_SHARED_SECRET=s3cret", "CONTACT_EMAIL=c@x.org", "ENROLL_EMAIL=e@x.org", "RECAPTCHA_SITE_KEY=s", "RECAPTCHA_SECRET_KEY=k", "AWS_BUCKET=b", "AWS_REGION=us-east-1"}, config.ErrNoProductionURL},
		{"local without contact emails or reCAPTCHA", []string{"DEPLOYMENT=local"}, nil},
		{"local without secret", []string{"DEPLOYMENT=local"}, nil},
		{"test sign-in local", []string{"DEPLOYMENT=local", "EMMA_TEST_SIGN_IN=true"}, nil},
		{"test sign-in staging refused", []string{"DEPLOYMENT=staging", "GATEWAY_SHARED_SECRET=x", "EMMA_TEST_SIGN_IN=true"}, config.ErrTestSignIn},
		{"test sign-in production refused", []string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=x", "EMMA_TEST_SIGN_IN=true"}, config.ErrTestSignIn},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.Load(s, tt.env, "")
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if err := cfg.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestParseDeployment(t *testing.T) {
	for in, want := range map[string]string{"": "production", "Production": "production", "stag": "staging", "local": "local"} {
		got, err := config.ParseDeployment(in)
		if err != nil || got != want {
			t.Errorf("ParseDeployment(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := config.ParseDeployment("bogus"); err == nil {
		t.Error("ParseDeployment(bogus) should fail")
	}
}

// TestDefaults checks values and types coming from env_var.en.yml for each
// deployment, and that ENV overrides them.
func TestDefaults(t *testing.T) {
	s := store(t)
	tests := []struct {
		env  []string
		name string
		want any
	}{
		{[]string{"DEPLOYMENT=local"}, "ANALYTICS_ENABLED", false},
		{[]string{"DEPLOYMENT=production", "GATEWAY_SHARED_SECRET=x"}, "ANALYTICS_ENABLED", true},
		{[]string{"DEPLOYMENT=production"}, "AWS_BUCKET", "emma-storage-production"},
		{[]string{"DEPLOYMENT=staging"}, "AWS_BUCKET", "emma-storage-staging"},
		{[]string{"DEPLOYMENT=local"}, "PUMA_PORT", 3000},
		{[]string{"DEPLOYMENT=local"}, "BULK_THROTTLE_PAUSE", 0.01},
		{[]string{"DEPLOYMENT=local"}, "MAILER_SENDER", "emmahelp@virginia.edu"},
		{[]string{"DEPLOYMENT=local", "ROW_PAGE_SIZE=50"}, "ROW_PAGE_SIZE", 50},
		{[]string{"DEPLOYMENT=local", "SERVICE_UNAVAILABLE=yes"}, "SERVICE_UNAVAILABLE", true},
		{[]string{"DEPLOYMENT=local", "SERVICE_UNAVAILABLE="}, "SERVICE_UNAVAILABLE", false},
	}
	for _, tt := range tests {
		cfg, err := config.Load(s, tt.env, "")
		if err != nil {
			t.Fatal(err)
		}
		got, _ := cfg.Env.Get(tt.name)
		if got != tt.want {
			t.Errorf("%v %s = %#v, want %#v", tt.env, tt.name, got, tt.want)
		}
	}
}

// TestEveryRailsVariableIsKnown asserts that every variable named in
// env_var.en.yml (all sections) is known to the Go configuration.
func TestEveryRailsVariableIsKnown(t *testing.T) {
	src, err := os.ReadFile("../../locales/env_var.en.yml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(store(t), []string{"DEPLOYMENT=local"}, "")
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, k := range cfg.Env.YAMLKeys() {
		known[k] = true
	}
	re := regexp.MustCompile(`(?m)^\s+([A-Z][A-Z0-9_]+):`)
	for _, m := range re.FindAllStringSubmatch(string(src), -1) {
		if !known[m[1]] {
			t.Errorf("env var %s from env_var.en.yml is not known", m[1])
		}
	}
	for _, name := range []string{"PRODUCTION_URL", "STAGING_URL", "GATEWAY_SHARED_SECRET", "OIDC_ENABLED", "IA_ENABLED", "PROJECT_SITE_URL"} {
		if _, ok := config.NewVariables[name]; !ok {
			t.Errorf("%s missing from NewVariables", name)
		}
	}
}

func TestEnvValue(t *testing.T) {
	tests := []struct {
		in   string
		want any
	}{
		{"true", true}, {"OFF", false}, {"42", 42}, {"1_000", 1000}, {"0.5", 0.5},
		{`"quoted"`, "quoted"}, {"text", "text"}, {"(?i)re", "(?i)re"},
	}
	for _, tt := range tests {
		if got := config.EnvValue(tt.in); got != tt.want {
			t.Errorf("EnvValue(%q) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
	list, ok := config.EnvValue("[a, 2,true]").([]any)
	if !ok || len(list) != 3 || list[0] != "a" || list[1] != 2 || list[2] != true {
		t.Errorf("EnvValue list = %#v", list)
	}
}

func TestBuildVersion(t *testing.T) {
	dir := t.TempDir()
	if got := config.BuildVersionFromTags(dir); got != "unknown" {
		t.Errorf("no tags = %q", got)
	}
	if err := os.WriteFile(dir+"/buildtag.1.2.3", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := config.BuildVersionFromTags(dir); got != "1.2.3" {
		t.Errorf("tag = %q", got)
	}
}

// TestUploadSettings covers the slice 5 storage selection and defaults.
func TestUploadSettings(t *testing.T) {
	s := store(t)
	tests := []struct {
		name  string
		env   []string
		cloud bool
		check func(t *testing.T, u config.UploadConfig)
	}{
		{"local uses the file system", []string{"DEPLOYMENT=local"}, false, func(t *testing.T, u config.UploadConfig) {
			if u.StorageDir != "storage" || u.MinSize != 100 || u.MaxSize != config.DefaultUploadMaxSize || u.DownloadExpiration != 3600 {
				t.Errorf("defaults: %+v", u)
			}
			if u.IngestMaxSize != 1000 || u.ReindexBatchSize != 100 || u.BatchSize != 10 || u.DevTitlePrefix != "RWL" {
				t.Errorf("defaults: %+v", u)
			}
		}},
		{"local S3 only when explicit", []string{"DEPLOYMENT=local", "SHRINE_CLOUD_STORAGE=true"}, true, nil},
		{"deployed always S3", []string{"DEPLOYMENT=production", "SHRINE_CLOUD_STORAGE=false"}, true, nil},
		{"bucket only from the environment", []string{"DEPLOYMENT=production"}, true, func(t *testing.T, u config.UploadConfig) {
			if u.AWSBucket != "" {
				t.Errorf("AWS_BUCKET default %q used", u.AWSBucket)
			}
		}},
		{"max size", []string{"DEPLOYMENT=local", "UPLOAD_MAX_SIZE=2048"}, false, func(t *testing.T, u config.UploadConfig) {
			if u.MaxSize != 2048 {
				t.Errorf("MaxSize = %d", u.MaxSize)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.Load(s, tt.env, "")
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Upload.CloudStorage != tt.cloud {
				t.Errorf("CloudStorage = %v", cfg.Upload.CloudStorage)
			}
			if tt.check != nil {
				tt.check(t, cfg.Upload)
			}
		})
	}
}

// TestNoUVADefaults checks that UVA's host is not a default: PRODUCTION_URL
// is the server's own address with DEPLOYMENT=local and empty elsewhere
// (Validate refuses to start), and the mailing list is unset.
func TestNoUVADefaults(t *testing.T) {
	s := store(t)
	local, err := config.Load(s, []string{"DEPLOYMENT=local", "SERVERPORT=8097"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if local.ProductionURL != "http://localhost:8097" {
		t.Errorf("local PRODUCTION_URL = %q", local.ProductionURL)
	}
	prod, err := config.Load(s, []string{"DEPLOYMENT=production"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if prod.ProductionURL != "" || prod.MailingListEmail != "" || prod.MailingListSite != "" {
		t.Errorf("production defaults: PRODUCTION_URL %q, mailing list %q %q", prod.ProductionURL, prod.MailingListEmail, prod.MailingListSite)
	}
	set, err := config.Load(s, []string{"DEPLOYMENT=production", "PRODUCTION_URL=https://emma.example.org", "MAILING_LIST_EMAIL=list@example.org"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if set.ProductionURL != "https://emma.example.org" || set.MailingListEmail != "list@example.org" {
		t.Errorf("explicit values: %q %q", set.ProductionURL, set.MailingListEmail)
	}
}
