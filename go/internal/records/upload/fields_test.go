package upload

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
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

const golden5 = "../../../testdata/golden/5/"

// TestConfigGolden compares the field configuration with
// Model.configuration_fields(:upload)[:all] recorded from Rails.
func TestConfigGolden(t *testing.T) {
	cfg := LoadConfig(testStore(t))
	raw, err := os.ReadFile(golden5 + "upload_fields.json")
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]map[string]any
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	all := g["all"]
	var names []string
	for _, f := range cfg.Fields {
		names = append(names, f.Name)
	}
	var want []string
	for _, k := range orderedJSONKeys(t, raw, "all") {
		want = append(want, k)
	}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("field order:\n got %v\nwant %v", names, want)
	}
	var check func(path string, f *Field, m map[string]any)
	check = func(path string, f *Field, m map[string]any) {
		str := func(k string) string { s, _ := m[k].(string); return s }
		if f.Label != str("label") || f.Type != str("type") || f.Tooltip != str("tooltip") ||
			f.Placeholder != str("placeholder") || f.Origin != str("origin") || f.Role != str("role") {
			t.Errorf("%s: got %+v\nwant %v", path, *f, m)
		}
		if mn, _ := m["min"].(float64); int(mn) != f.Min {
			t.Errorf("%s: min %d want %v", path, f.Min, m["min"])
		}
		if mx, ok := m["max"].(float64); ok != (f.Max != nil) || (ok && int(mx) != *f.Max) {
			t.Errorf("%s: max %v want %v", path, f.Max, m["max"])
		}
		for k, got := range map[string]bool{"ignored": f.Ignored, "required": f.Required, "readonly": f.ReadOnly, "array": f.Array} {
			if w, ok := m[k].(bool); ok && w != got {
				t.Errorf("%s: %s = %v want %v", path, k, got, w)
			}
		}
		for _, c := range f.Fields {
			sub, _ := m[c.Name].(map[string]any)
			if sub == nil {
				t.Errorf("%s.%s: not in Rails", path, c.Name)
				continue
			}
			check(path+"."+c.Name, c, sub)
		}
		n := 0
		for _, v := range m {
			if sm, ok := v.(map[string]any); ok && sm["field"] != nil {
				n++
			}
		}
		if n != len(f.Fields) {
			t.Errorf("%s: %d nested fields, Rails %d", path, len(f.Fields), n)
		}
	}
	for _, f := range cfg.Fields {
		m, _ := all[f.Name].(map[string]any)
		check(f.Name, f, m)
	}
	if ed := cfg.Field("emma_data"); !reflect.DeepEqual(ed.Only, []string{"index", "show"}) {
		t.Errorf("emma_data cond: %v", ed.Only)
	}
	var got []string
	for _, f := range cfg.EmmaFields() {
		got = append(got, f.Name)
	}
	ek := orderedJSONKeys(t, raw, "all", "emma_data")
	var wantE []string
	for _, k := range ek {
		if sm, ok := all["emma_data"].(map[string]any)[k].(map[string]any); ok && sm["field"] != nil {
			wantE = append(wantE, k)
		}
	}
	if !reflect.DeepEqual(got, wantE) {
		t.Errorf("emma_data order:\n got %v\nwant %v", got, wantE)
	}
}

// orderedJSONKeys returns the keys of a nested JSON object in order.
func orderedJSONKeys(t *testing.T, raw []byte, path ...string) []string {
	t.Helper()
	dec := json.NewDecoder(bytesReader(raw))
	var keys []string
	var walk func(depth int) error
	walk = func(depth int) error {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := tok.(json.Delim); ok && (d == '{' || d == '[') {
			for dec.More() {
				if d == '{' {
					kt, _ := dec.Token()
					k := kt.(string)
					if depth < len(path) && k == path[depth] {
						if depth == len(path)-1 {
							var m json.RawMessage
							_ = dec.Decode(&m)
							keys = objectKeys(m)
							continue
						}
						if err := walk(depth + 1); err != nil {
							return err
						}
						continue
					}
					var skip json.RawMessage
					_ = dec.Decode(&skip)
				} else {
					var skip json.RawMessage
					_ = dec.Decode(&skip)
				}
			}
			_, _ = dec.Token()
		}
		return nil
	}
	if err := walk(0); err != nil {
		t.Fatal(err)
	}
	return keys
}

func objectKeys(raw []byte) []string {
	dec := json.NewDecoder(bytesReader(raw))
	_, _ = dec.Token()
	var out []string
	for dec.More() {
		kt, _ := dec.Token()
		out = append(out, kt.(string))
		var skip json.RawMessage
		_ = dec.Decode(&skip)
	}
	return out
}

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }
