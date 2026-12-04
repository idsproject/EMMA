package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/idsproject/emma/internal/index/config"
)

func TestLoadValidate(t *testing.T) {
	tests := []struct {
		name    string
		env     []string
		wantErr error
	}{
		{"production without secret", []string{"INGEST_API_KEY=k"}, config.ErrNoGatewaySecret},
		{"staging without secret", []string{"DEPLOYMENT=staging", "INGEST_API_KEY=k"}, config.ErrNoGatewaySecret},
		{"production with secret", []string{"GATEWAY_SHARED_SECRET=s", "INGEST_API_KEY=k"}, nil},
		{"local without secret", []string{"DEPLOYMENT=local", "INGEST_API_KEY=k"}, nil},
		{"no ingest key", []string{"DEPLOYMENT=local"}, config.ErrNoIngestKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.Load(tt.env)
			if err != nil {
				t.Fatal(err)
			}
			if err := cfg.Validate(); !errors.Is(err, tt.wantErr) {
				t.Fatalf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := config.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ServerPort != config.DefaultServerPort || cfg.MigrationsDir != config.DefaultMigrationsDir {
		t.Fatalf("defaults: %+v", cfg)
	}
	if _, err := config.Load([]string{"DEPLOYMENT=bogus"}); err == nil {
		t.Fatal("bad DEPLOYMENT accepted")
	}
}

func TestMigrationDBURL(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"postgres://u@h/db?sslmode=disable", "search_path=index", false},
		{"postgres://u@h/db?search_path=index", "search_path=index", false},
		{"postgres://u@h/db?search_path=public", "", true},
	}
	for _, tt := range tests {
		got, err := config.MigrationDBURL(tt.in)
		if tt.wantErr {
			if !errors.Is(err, config.ErrSearchPath) {
				t.Errorf("%s: err = %v", tt.in, err)
			}
			continue
		}
		if err != nil || !strings.Contains(got, tt.want) {
			t.Errorf("%s: %q, %v", tt.in, got, err)
		}
	}
}
