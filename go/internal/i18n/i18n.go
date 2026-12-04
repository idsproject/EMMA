// Package i18n loads the EMMA locale files (config/locales/**, copied
// verbatim to go/locales) into a nested map at startup and provides the
// lookups the Rails application performs through I18n and lib/_configuration.rb.
//
// EMMA uses its locale files as configuration, not just translations, so the
// YAML is kept as data: nothing is converted to Go code.
package i18n

import (
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// DefaultLocale is the only locale EMMA defines.
const DefaultLocale = "en"

// Store holds the merged translation tree for every locale.
type Store struct {
	tree map[string]any
}

// Load reads every "*.yml" file below fsys (sorted by path, as Rails' load
// path glob is) and deep-merges them into one tree, later files overriding
// earlier ones the way I18n::Backend::Simple#store_translations does.
func Load(fsys fs.FS) (*Store, error) {
	var files []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && path.Ext(p) == ".yml" {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("i18n: walk locales: %w", err)
	}
	sort.Strings(files)

	store := &Store{tree: map[string]any{}}
	for _, f := range files {
		src, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, fmt.Errorf("i18n: read %s: %w", f, err)
		}
		data, err := parseYAML(src)
		if err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", f, err)
		}
		DeepMerge(store.tree, data)
	}
	return store, nil
}

// NewStore returns a Store over an already-built tree (used by tests).
func NewStore(tree map[string]any) *Store {
	return &Store{tree: tree}
}

// DeepMerge recursively merges src into dst; values from src win, nested
// maps are merged (ActiveSupport's Hash#deep_merge!).
func DeepMerge(dst, src map[string]any) map[string]any {
	for k, sv := range src {
		if sm, ok := sv.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				DeepMerge(dm, sm)
				continue
			}
			dst[k] = DeepMerge(map[string]any{}, sm)
			continue
		}
		dst[k] = sv
	}
	return dst
}

// Tree returns the whole tree for a locale (e.g. "en").
func (s *Store) Tree(locale string) map[string]any {
	m, _ := s.tree[locale].(map[string]any)
	return m
}

// Lookup returns the value at the dotted key within the default locale,
// e.g. "emma.page.health.action.run_state.title".
func (s *Store) Lookup(key string) (any, bool) {
	var cur any = s.Tree(DefaultLocale)
	for part := range strings.SplitSeq(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// T translates key, interpolating %{name} placeholders from args.
// Like I18n.t, it returns "Translation missing: en.<key>" when absent.
func (s *Store) T(key string, args map[string]any) string {
	v, ok := s.Lookup(key)
	if !ok || v == nil {
		return "Translation missing: " + DefaultLocale + "." + key
	}
	if str, ok := v.(string); ok {
		return Interpolate(str, args)
	}
	return fmt.Sprint(v)
}

// HTML is like T but returns the value as trusted HTML. Use only for keys
// ending in "_html", which Rails marks html_safe.
func (s *Store) HTML(key string, args map[string]any) template.HTML {
	return template.HTML(s.T(key, args)) //nolint:gosec // locale *_html values are trusted configuration
}

var reInterpolation = regexp.MustCompile(`%\{([A-Za-z_][A-Za-z0-9_]*)\}|%<([A-Za-z_][A-Za-z0-9_]*)>s`)

// Interpolate replaces %{name} (and %<name>s) placeholders with values from
// args. Placeholders with no matching argument are left unchanged.
func Interpolate(str string, args map[string]any) string {
	if len(args) == 0 || !strings.Contains(str, "%") {
		return str
	}
	return reInterpolation.ReplaceAllStringFunc(str, func(m string) string {
		sub := reInterpolation.FindStringSubmatch(m)
		name := sub[1]
		if name == "" {
			name = sub[2]
		}
		if v, ok := args[name]; ok {
			return fmt.Sprint(v)
		}
		return m
	})
}

// DeepInterpolate applies [Interpolate] to every string within item
// (Emma::Common::FormatMethods.deep_interpolate).
func DeepInterpolate(item any, args map[string]any) any {
	if len(args) == 0 {
		return item
	}
	switch v := item.(type) {
	case string:
		return Interpolate(v, args)
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = DeepInterpolate(e, args)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = DeepInterpolate(e, args)
		}
		return out
	}
	return item
}
