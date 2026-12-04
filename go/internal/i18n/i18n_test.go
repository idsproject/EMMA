package i18n_test

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/locales"
)

func loadStore(t *testing.T) *i18n.Store {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return store
}

// TestTreeMatchesRails compares the whole "en.emma" tree with the tree that
// Ruby's I18n builds from config/locales (recorded in the golden file with
// keys sorted, Regexp values as their #inspect text).
func TestTreeMatchesRails(t *testing.T) {
	store := loadStore(t)
	emma, ok := store.Lookup("emma")
	if !ok {
		t.Fatal("no en.emma tree")
	}
	got := roundTrip(t, emma)

	raw, err := os.ReadFile("../../testdata/golden/1/locales_emma.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var want any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse golden: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		diffs := diffTrees("emma", got, want, nil)
		if len(diffs) > 20 {
			diffs = diffs[:20]
		}
		t.Fatalf("locale tree differs from Rails (%d+ differences):\n%v", len(diffs), diffs)
	}
}

func roundTrip(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func diffTrees(path string, got, want any, out []string) []string {
	gm, gok := got.(map[string]any)
	wm, wok := want.(map[string]any)
	if gok && wok {
		keys := map[string]bool{}
		for k := range gm {
			keys[k] = true
		}
		for k := range wm {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			out = diffTrees(path+"."+k, gm[k], wm[k], out)
		}
		return out
	}
	if !reflect.DeepEqual(got, want) {
		out = append(out, fmt.Sprintf("%s: got %.120v want %.120v", path, got, want))
	}
	return out
}

func TestLookups(t *testing.T) {
	store := loadStore(t)
	tests := []struct {
		name string
		got  any
		want any
	}{
		{"T", store.T("emma.application.name", nil), "EMMA"},
		{"T missing", store.T("emma.no.such.key", nil), "Translation missing: en.emma.no.such.key"},
		{"health subsystem", store.ConfigItem(nil, "health", "subsystems", "database", "failed"), "Database connection error"},
		{"health merge", store.ConfigItem(nil, "health", "subsystems", "invalid", "restart"), false},
		{"config_page run_state title", store.ConfigPageString(nil, "health", "run_state", "title"), "System Run State"},
		{"config_term skip_nav main", store.ConfigTerm(nil, "layout", "skip_nav", "main"), "Main Content"},
		{"config_term fallback", store.ConfigTerm(nil, "no_such", "thing"), "no_such thing"},
		{"head title suffix", store.ConfigPageString(nil, "head", "title", "suffix"), "EMMA"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !reflect.DeepEqual(tt.got, tt.want) {
				t.Errorf("got %#v, want %#v", tt.got, tt.want)
			}
		})
	}
}

func TestInterpolate(t *testing.T) {
	tests := []struct {
		in   string
		args map[string]any
		want string
	}{
		{"Signed in as %{user}", map[string]any{"user": "x"}, "Signed in as x"},
		{"%{Items} and %{missing}", map[string]any{"Items": "Uploads"}, "Uploads and %{missing}"},
		{"%<n>s left", map[string]any{"n": 3}, "3 left"},
		{"plain", nil, "plain"},
	}
	for _, tt := range tests {
		if got := i18n.Interpolate(tt.in, tt.args); got != tt.want {
			t.Errorf("Interpolate(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestConfigPageKeys(t *testing.T) {
	got := i18n.ConfigPageKeys([]string{"health", "run_state"}, "exempt")
	want := []string{
		"emma.page.health.action.run_state.exempt",
		"emma.page.health.run_state.exempt",
		"emma.page.run_state.exempt",
		"emma.page._generic.health.action.run_state.exempt",
		"emma.page._generic.health.run_state.exempt",
		"emma.page._generic.run_state.exempt",
		"emma.page.health.action.exempt",
		"emma.page.health.exempt",
		"emma.page._generic.health.action.exempt",
		"emma.page._generic.health.exempt",
		"emma.page._generic.exempt",
		"emma.page.exempt",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ConfigPageKeys =\n%v\nwant\n%v", got, want)
	}
}
