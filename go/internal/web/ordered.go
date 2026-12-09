package web

import (
	"net/url"
	"slices"
	"strings"
)

// Params are request parameters in request order, as the Rails `params`
// Hash holds them: each name maps to one value or (for "name[]" pairs) an
// array of values.
type Params struct {
	keys []string
	vals map[string][]string
	arr  map[string]bool
}

// NewParams returns empty parameters.
func NewParams() *Params {
	return &Params{vals: map[string][]string{}, arr: map[string]bool{}}
}

// ParseParams parses a raw query string. "name[]" pairs collect into an
// array; repeated scalar names keep the last value (Rack behavior).
func ParseParams(raw string) *Params {
	p := NewParams()
	for pair := range strings.SplitSeq(raw, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(k)
		if err != nil || name == "" {
			continue
		}
		value, err := url.QueryUnescape(v)
		if err != nil {
			continue
		}
		if base, ok := strings.CutSuffix(name, "[]"); ok && base != "" {
			p.Append(base, value)
			continue
		}
		p.Set(name, value)
	}
	return p
}

// Clone returns a copy.
func (p *Params) Clone() *Params {
	c := NewParams()
	for _, k := range p.keys {
		c.keys = append(c.keys, k)
		c.vals[k] = append([]string{}, p.vals[k]...)
		c.arr[k] = p.arr[k]
	}
	return c
}

// Keys returns the parameter names in order.
func (p *Params) Keys() []string { return append([]string{}, p.keys...) }

// Has reports whether name is present.
func (p *Params) Has(name string) bool { _, ok := p.vals[name]; return ok }

// Get returns the (last) value of name.
func (p *Params) Get(name string) string {
	v := p.vals[name]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

// Values returns every value of name.
func (p *Params) Values(name string) []string { return p.vals[name] }

// IsArray reports whether name was given as "name[]".
func (p *Params) IsArray(name string) bool { return p.arr[name] }

// Set assigns a scalar value. An existing name keeps its position.
func (p *Params) Set(name, value string) *Params {
	if !p.Has(name) {
		p.keys = append(p.keys, name)
	}
	p.vals[name] = []string{value}
	p.arr[name] = false
	return p
}

// SetValues assigns an array value.
func (p *Params) SetValues(name string, values []string) *Params {
	if !p.Has(name) {
		p.keys = append(p.keys, name)
	}
	p.vals[name] = append([]string{}, values...)
	p.arr[name] = true
	return p
}

// Append adds a value to the array parameter name.
func (p *Params) Append(name, value string) *Params {
	if !p.Has(name) {
		p.keys = append(p.keys, name)
		p.vals[name] = nil
	}
	p.vals[name] = append(p.vals[name], value)
	p.arr[name] = true
	return p
}

// Delete removes names (Hash#except!).
func (p *Params) Delete(names ...string) *Params {
	for _, n := range names {
		if !p.Has(n) {
			continue
		}
		delete(p.vals, n)
		delete(p.arr, n)
		p.keys = slices.DeleteFunc(p.keys, func(k string) bool { return k == n })
	}
	return p
}

// Slice keeps only the given names (Hash#slice), in the original order.
func (p *Params) Slice(names ...string) *Params {
	c := NewParams()
	for _, k := range p.keys {
		if slices.Contains(names, k) {
			c.keys = append(c.keys, k)
			c.vals[k] = p.vals[k]
			c.arr[k] = p.arr[k]
		}
	}
	return c
}

// Merge adds or replaces the entries of o (Hash#merge!).
func (p *Params) Merge(o *Params) *Params {
	for _, k := range o.keys {
		if o.arr[k] {
			p.SetValues(k, o.vals[k])
		} else {
			p.Set(k, o.Get(k))
		}
	}
	return p
}

// Len returns the number of names.
func (p *Params) Len() int { return len(p.keys) }

// Blank reports a Ruby-blank value for name.
func (p *Params) Blank(name string) bool {
	for _, v := range p.vals[name] {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

// CompactBlank removes blank values (Hash#compact_blank).
func (p *Params) CompactBlank() *Params {
	for _, k := range p.Keys() {
		if p.Blank(k) {
			p.Delete(k)
		}
	}
	return p
}

// queryValue keeps a parameter value as Emma::Common#url_query writes it
// (unescaped) except for the characters that would change the structure of
// the query ("&", "#"). Values that are already escaped (prev_value) keep
// their "%" sequences.
var queryValue = strings.NewReplacer("&", "%26", "#", "%23")

// MakePath is Emma::Common::UrlMethods#make_path(path, **params): each
// non-blank parameter in order, array values sorted and de-duplicated,
// one-element arrays written as scalars and other arrays as "name[]".
func MakePath(path string, p *Params) string {
	var parts []string
	for _, k := range p.keys {
		var vals []string
		for _, v := range p.vals[k] {
			if strings.TrimSpace(v) != "" {
				vals = append(vals, v)
			}
		}
		if len(vals) == 0 {
			continue
		}
		slices.Sort(vals)
		vals = slices.Compact(vals)
		name := k
		if len(vals) > 1 {
			name += "[]"
		}
		for _, v := range vals {
			parts = append(parts, name+"="+queryValue.Replace(v))
		}
	}
	if len(parts) == 0 {
		return path
	}
	return path + "?" + strings.Join(parts, "&")
}
