package i18n

import (
	"strings"
)

// ConfigRoot is the root of all I18n paths related to the project
// (Configuration::CONFIG_ROOT).
const ConfigRoot = "emma"

// configKeyFix adjusts a key element to match the actual keys in the
// configuration files (Configuration#config_key_fix). Controller paths like
// "user/sessions" become "user_sessions".
//
// The Ruby method also rewrites a trailing ".<yaml-boolean>"; since it is
// applied to single path elements (which never contain a dot) that branch has
// no effect and is not reproduced.
func configKeyFix(k string) string {
	if strings.Contains(k, "/") {
		return strings.ReplaceAll(underscore(k), "/", "_")
	}
	return k
}

// underscore is a reduced ActiveSupport String#underscore (CamelCase to
// snake_case, "::" to "/").
func underscore(s string) string {
	s = strings.ReplaceAll(s, "::", "/")
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 && s[i-1] != '/' && s[i-1] != '_' {
				b.WriteByte('_')
			}
			b.WriteRune(r + ('a' - 'A'))
			continue
		}
		if r == '-' {
			r = '_'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ConfigKey forms an I18n path from path elements (Configuration#config_key).
func ConfigKey(path ...string) string {
	var parts []string
	for _, p := range path {
		if p == "" {
			continue
		}
		for e := range strings.SplitSeq(p, ".") {
			parts = append(parts, configKeyFix(e))
		}
	}
	return strings.Join(parts, ".")
}

// keyPaths joins each base path with item into a list of keys.
func keyPaths(keys [][]string, item ...string) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, ConfigKey(append(append([]string{}, k...), item...)...))
	}
	return out
}

// ConfigPageKeys returns the configuration sections under "emma.page" that may
// hold values for item, most specific first (Configuration#config_page_keys).
func ConfigPageKeys(base []string, item string) []string {
	base = compact(base)
	if len(base) == 0 && item == "" {
		return nil
	}
	if len(base) == 0 && strings.HasPrefix(item, ConfigRoot) {
		return []string{item}
	}
	root := ConfigRoot
	var keys [][]string
	for len(base) > 0 {
		typ, sub := base[0], base[1:]
		switch {
		case len(sub) == 0:
			keys = append(keys,
				[]string{root, "page", typ, "action"},
				[]string{root, "page", typ},
				[]string{root, "page", "_generic", typ, "action"},
				[]string{root, "page", "_generic", typ})
		case sub[0] == "action":
			keys = append(keys,
				join(root, "page", typ, sub),
				join(root, "page", "_generic", typ, sub))
		default:
			keys = append(keys,
				join(root, "page", typ, "action", sub),
				join(root, "page", typ, sub),
				join(root, "page", sub),
				join(root, "page", "_generic", typ, "action", sub),
				join(root, "page", "_generic", typ, sub),
				join(root, "page", "_generic", sub))
		}
		base = base[:len(base)-1]
	}
	if item != "" {
		keys = append(keys, []string{root, "page", "_generic"}, []string{root, "page"})
	}
	return keyPaths(keys, item)
}

// ConfigTermKeys returns the configuration sections that may hold message
// values for item, most specific first (Configuration#config_term_keys).
func ConfigTermKeys(base []string, item string) []string {
	base = compact(base)
	if len(base) == 0 && item == "" {
		return nil
	}
	if len(base) == 0 && strings.HasPrefix(item, ConfigRoot) {
		return []string{item}
	}
	root := ConfigRoot
	var term, page [][]string
	for len(base) > 0 {
		typ, sub := base[0], base[1:]
		if len(sub) > 0 {
			term = append(term, join(root, "term", typ, "action", sub))
			page = append(page, join(root, "page", typ, "action", sub))
			term = append(term, join(root, "term", typ, sub))
			page = append(page, join(root, "page", typ, sub))
			term = append(term,
				join(root, "term", "_generic", "action", typ, sub),
				join(root, "term", "_generic", "action", sub),
				join(root, "term", "_generic", typ, sub),
				join(root, "term", "_generic", sub))
		} else {
			term = append(term,
				[]string{root, "term", "_generic", "action", typ},
				[]string{root, "term", "_generic", typ},
				[]string{root, "term", typ})
			page = append(page, []string{root, "page", typ})
		}
		base = base[:len(base)-1]
	}
	if item != "" {
		term = append(term, []string{root, "term", "_vocabulary"}, []string{root, "term", "_common"})
	}
	return keyPaths(append(term, page...), item)
}

// ConfigEntry returns the value of the first of keys that is present in the
// configuration (Configuration#config_entry with an Array key). When args are
// given, strings within the result are interpolated.
func (s *Store) ConfigEntry(keys []string, args map[string]any) (any, bool) {
	for _, k := range keys {
		if !strings.HasPrefix(k, ConfigRoot+".") {
			k = ConfigRoot + "." + k
		}
		if v, ok := s.Lookup(k); ok {
			if v == nil {
				return nil, true
			}
			return DeepInterpolate(v, args), true
		}
	}
	return nil, false
}

// ConfigItem returns the configuration item at path (Configuration#config_item).
func (s *Store) ConfigItem(args map[string]any, path ...string) any {
	v, _ := s.ConfigEntry([]string{ConfigKey(path...)}, args)
	return v
}

// ConfigSection returns the configuration section at path, or an empty map
// (Configuration#config_section).
func (s *Store) ConfigSection(path ...string) map[string]any {
	v, _ := s.ConfigEntry([]string{ConfigKey(path...)}, nil)
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// ConfigTerm returns the text value from the most specific match found for
// item within the locations under [ConfigTermKeys]; if none is found the path
// words joined by spaces are returned (Configuration#config_term).
func (s *Store) ConfigTerm(args map[string]any, path ...string) string {
	base, item := splitItem(path)
	if v, ok := s.ConfigEntry(ConfigTermKeys(base, item), args); ok && v != nil {
		if str, ok := v.(string); ok {
			return str
		}
	}
	return strings.Join(compact(path), " ")
}

// ConfigPage returns the value from the most specific match found for item
// within the locations under [ConfigPageKeys] (Configuration#config_page).
func (s *Store) ConfigPage(args map[string]any, path ...string) any {
	base, item := splitItem(path)
	v, _ := s.ConfigEntry(ConfigPageKeys(base, item), args)
	return v
}

// ConfigPageString is [Store.ConfigPage] for string values.
func (s *Store) ConfigPageString(args map[string]any, path ...string) string {
	str, _ := s.ConfigPage(args, path...).(string)
	return str
}

// ConfigPageSection builds a configuration section from all of the matches
// found within the locations under [ConfigPageKeys], the most specific values
// winning (Configuration#config_page_section).
func (s *Store) ConfigPageSection(path ...string) map[string]any {
	base, item := splitItem(path)
	return s.mergeSections(ConfigPageKeys(base, item))
}

// ConfigTermSection builds a configuration text section from all of the
// matches found within the locations under [ConfigTermKeys]
// (Configuration#config_term_section).
func (s *Store) ConfigTermSection(path ...string) map[string]any {
	base, item := splitItem(path)
	if len(base) == 0 {
		base, item = []string{item}, ""
	}
	return s.mergeSections(ConfigTermKeys(base, item))
}

func (s *Store) mergeSections(keys []string) map[string]any {
	out := map[string]any{}
	for i := len(keys) - 1; i >= 0; i-- {
		v, _ := s.ConfigEntry(keys[i:i+1], nil)
		if m, ok := v.(map[string]any); ok && len(m) > 0 {
			DeepMerge(out, deepCopy(m))
		}
	}
	return out
}

func deepCopy(m map[string]any) map[string]any {
	return DeepMerge(map[string]any{}, m)
}

func splitItem(path []string) ([]string, string) {
	if len(path) == 0 {
		return nil, ""
	}
	return path[:len(path)-1], path[len(path)-1]
}

func compact(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func join(parts ...any) []string {
	var out []string
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			out = append(out, v)
		case []string:
			out = append(out, v...)
		}
	}
	return out
}
