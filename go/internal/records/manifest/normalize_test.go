package manifest_test

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/records/manifest"
	"github.com/idsproject/emma/internal/views/search"
	"github.com/idsproject/emma/locales"
)

const golden6 = "../../../testdata/golden/6/"

func normalizer(t *testing.T) *manifest.Normalizer {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	repos := [][2]string{{"emma", "EMMA"}}
	return &manifest.Normalizer{
		Cfg: manifest.LoadConfig(store), Enums: search.LoadEnums(store, repos), Columns: data.ItemColumnInfo,
	}
}

// orderedKeys returns the top-level keys of a JSON object in order.
func orderedKeys(t *testing.T, raw []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tok.(string)) //nolint:forcetypeassert // object keys
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

// TestFieldConfig compares the field configuration with
// Model.database_fields(:manifest_item) recorded from Rails.
func TestFieldConfig(t *testing.T) {
	n := normalizer(t)
	raw, err := os.ReadFile(golden6 + "item_config.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		DatabaseFields map[string]struct {
			Label    string  `json:"label"`
			Type     string  `json:"type"`
			Min      int     `json:"min"`
			Max      *int    `json:"max"`
			Required bool    `json:"required"`
			Readonly bool    `json:"readonly"`
			Array    bool    `json:"array"`
			Category *string `json:"category"`
		} `json:"database_fields"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(n.Cfg.Fields) != len(g.DatabaseFields) {
		t.Errorf("fields: %d, want %d", len(n.Cfg.Fields), len(g.DatabaseFields))
	}
	for name, w := range g.DatabaseFields {
		f := n.Cfg.Field(name)
		if f == nil {
			t.Errorf("%s: missing", name)
			continue
		}
		cat := ""
		if w.Category != nil {
			cat = *w.Category
		}
		if f.Label != w.Label || f.Type != w.Type || f.Required != w.Required || f.ReadOnly != w.Readonly ||
			f.Array != w.Array || f.Category != cat || f.Min != w.Min {
			t.Errorf("%s: got %+v, want %+v", name, *f, w)
		}
	}
}

// TestNormalize replays ManifestItem.normalize_attributes(attr,
// revalidate: true) results recorded from the Rails application.
func TestNormalize(t *testing.T) {
	n := normalizer(t)
	raw, err := os.ReadFile(golden6 + "normalize.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Input  json.RawMessage `json:"input"`
		Output json.RawMessage `json:"output"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		in := manifest.NewValues()
		var m map[string]any
		if err := json.Unmarshal(c.Input, &m); err != nil {
			t.Fatal(err)
		}
		for _, k := range orderedKeys(t, c.Input) {
			v := m[k]
			if l, ok := v.([]any); ok {
				var s []string
				for _, e := range l {
					s = append(s, e.(string)) //nolint:forcetypeassert // test data
				}
				v = s
			}
			if f, ok := v.(float64); ok {
				v = int64(f)
			}
			in.Set(k, v)
		}
		got := n.Normalize(in, manifest.Options{Revalidate: true})
		gb, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var gv, wv any
		_ = json.Unmarshal(gb, &gv)
		_ = json.Unmarshal(c.Output, &wv)
		if !reflect.DeepEqual(gv, wv) {
			t.Errorf("case %d %s:\n got %s\nwant %s", i, c.Input, gb, c.Output)
			continue
		}
		if gk, wk := orderedKeys(t, gb), orderedKeys(t, c.Output); !reflect.DeepEqual(gk, wk) {
			t.Errorf("case %d key order:\n got %v\nwant %v", i, gk, wk)
		}
	}
}
