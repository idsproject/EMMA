package web

import (
	"net/url"
	"strings"
)

// ParseNestedQuery parses an application/x-www-form-urlencoded string (query
// or form body) into nested parameters the way Rack::QueryParser
// #parse_nested_query / #normalize_params does, preserving the order of the
// pairs:
//
//	upload[file_data]=x      -> {"upload": {"file_data": "x"}}
//	ids[]=1&ids[]=2          -> {"ids": ["1", "2"]}
//	items[][name]=a          -> {"items": [{"name": "a"}]}
//
// Values are string, []any or map[string]any.
func ParseNestedQuery(raw string) map[string]any {
	out := map[string]any{}
	for pair := range strings.SplitSeq(raw, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(k)
		if err != nil {
			continue
		}
		value, err := url.QueryUnescape(v)
		if err != nil {
			continue
		}
		normalizeParam(out, name, value)
	}
	return out
}

// normalizeParam inserts one name/value pair into params.
func normalizeParam(params map[string]any, name, value string) {
	key, after := name, ""
	if i := strings.IndexByte(name, '['); i > 0 {
		key, after = name[:i], name[i:]
	} else if i == 0 {
		if end := strings.IndexByte(name, ']'); end > 0 {
			key, after = name[1:end], name[end+1:]
		}
	}
	if key == "" {
		return
	}
	switch {
	case after == "":
		params[key] = value
	case after == "[]":
		list, _ := params[key].([]any)
		params[key] = append(list, value)
	case strings.HasPrefix(after, "[]"):
		child := after[2:] // "[name]" or "[a][b]"
		list, _ := params[key].([]any)
		if n := len(list); n > 0 {
			if last, ok := list[n-1].(map[string]any); ok && !hasKeyPath(last, child) {
				normalizeParam(last, topName(child), value)
				params[key] = list
				return
			}
		}
		h := map[string]any{}
		normalizeParam(h, topName(child), value)
		params[key] = append(list, h)
	case strings.HasPrefix(after, "["):
		h, _ := params[key].(map[string]any)
		if h == nil {
			h = map[string]any{}
		}
		normalizeParam(h, topName(after), value)
		params[key] = h
	default:
		params[name] = value
	}
}

// topName turns "[a][b]" into "a[b]".
func topName(s string) string {
	if !strings.HasPrefix(s, "[") {
		return s
	}
	end := strings.IndexByte(s, ']')
	if end < 0 {
		return s
	}
	return s[1:end] + s[end+1:]
}

// hasKeyPath is Rack's params_hash_has_key?: every element of the bracketed
// path already exists.
func hasKeyPath(h map[string]any, path string) bool {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '[' || r == ']' })
	var cur any = h
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		if cur, ok = m[p]; !ok {
			return false
		}
	}
	return len(parts) > 0
}
