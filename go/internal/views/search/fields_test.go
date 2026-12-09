package search

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/locales"
)

func testStore(t *testing.T) *i18n.Store {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// TestFieldsGolden compares the search field configuration with
// Model.configuration_fields(:search)[:index] recorded from Rails.
func TestFieldsGolden(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/golden/4/search_fields.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]map[string]struct {
		Label   string   `json:"label"`
		Type    string   `json:"type"`
		Array   bool     `json:"array"`
		Tooltip string   `json:"tooltip"`
		Help    []string `json:"help"`
		Ignored bool     `json:"ignored"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	fs := LoadFields(testStore(t))
	want := golden["index"]
	if len(fs.List) != len(want) {
		t.Fatalf("%d fields; want %d", len(fs.List), len(want))
	}
	for _, f := range fs.List {
		w, ok := want[f.Name]
		if !ok {
			t.Errorf("%s: unexpected field", f.Name)
			continue
		}
		if f.Label != w.Label || f.Type != w.Type || f.Array != w.Array || f.Tooltip != w.Tooltip ||
			f.Ignored != w.Ignored || !slices.Equal(f.Help, w.Help) {
			t.Errorf("%s = %+v; want %+v", f.Name, f, w)
		}
	}
}
