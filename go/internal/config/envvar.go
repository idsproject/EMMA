package config

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// EnvVar holds appropriately-typed configuration values taken from the
// environment or from the "en.emma.env_var.<deployment>" YAML configuration
// (Configuration::EnvVar in lib/_configuration.rb).
//
// The Rails application also consulted `Rails.application.credentials`; the
// Go service takes secrets only from the environment.
type EnvVar struct {
	values map[string]any
	env    map[string]string
	yaml   map[string]any
}

// NewEnvVar combines configuration values from sources in this order of
// precedence:
//
//  1. From the environment (blank values ignored, as config/env_vars.rb
//     deletes them).
//  2. From YAML configuration ("en.emma.env_var.<deployment>").
func NewEnvVar(store *i18n.Store, deployment string, environ []string) (*EnvVar, error) {
	ev := &EnvVar{
		values: map[string]any{},
		env:    map[string]string{},
		yaml:   map[string]any{},
	}
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		ev.env[k] = v
	}
	if store != nil {
		section, ok := store.Lookup("emma.env_var." + deployment)
		if !ok {
			return nil, fmt.Errorf("%w: no en.emma.env_var.%s configuration", ErrConfig, deployment)
		}
		m, _ := section.(map[string]any)
		for k, v := range m {
			ev.yaml[strings.ToUpper(k)] = v
		}
	}
	for k, v := range ev.yaml {
		if v != nil {
			ev.values[k] = v
		}
	}
	for k, v := range ev.env {
		if tv := EnvValue(v); tv != nil {
			ev.values[k] = tv
		}
	}
	return ev, nil
}

// Get returns the typed value of the named variable.
func (ev *EnvVar) Get(name string) (any, bool) {
	v, ok := ev.values[name]
	return v, ok
}

// String returns the named value as a string ("" if unset). Non-string
// values are rendered the way Rails writes them back into ENV (JSON for
// structures).
func (ev *EnvVar) String(name string) string {
	v, ok := ev.values[name]
	if !ok || v == nil {
		return ""
	}
	if raw, ok := ev.env[name]; ok {
		return strings.Trim(raw, `"`)
	}
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}

// EnvString returns the value only if it was set in the environment (not a
// YAML default).
func (ev *EnvVar) EnvString(name string) string {
	return strings.Trim(ev.env[name], `"`)
}

// Bool returns the named value as a boolean, or def if unset.
func (ev *EnvVar) Bool(name string, def bool) bool {
	switch t := ev.values[name].(type) {
	case bool:
		return t
	case string:
		if IsTrue(t) {
			return true
		}
		if IsFalse(t) {
			return false
		}
	}
	return def
}

// Int returns the named value as an integer, or def if unset or not numeric.
func (ev *EnvVar) Int(name string, def int) int {
	switch t := ev.values[name].(type) {
	case int:
		return t
	case float64:
		return int(t)
	case string:
		if i, err := strconv.Atoi(t); err == nil {
			return i
		}
	}
	return def
}

// KnownKeys returns all environment variable names known from the YAML
// configuration or the environment, whether or not they have a value.
func (ev *EnvVar) KnownKeys() []string {
	seen := map[string]bool{}
	for k := range ev.yaml {
		seen[k] = true
	}
	for k := range ev.env {
		seen[k] = true
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// YAMLKeys returns the variable names defined in the YAML configuration.
func (ev *EnvVar) YAMLKeys() []string {
	keys := make([]string, 0, len(ev.yaml))
	for k := range ev.yaml {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TrueValues are the text values which represent true (config/boot.rb).
var TrueValues = []string{"true", "yes", "on"}

// FalseValues are the text values which represent false (config/boot.rb).
var FalseValues = []string{"false", "off", "no"}

// IsTrue indicates whether s is an explicit true value.
func IsTrue(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, v := range TrueValues {
		if s == v {
			return true
		}
	}
	return false
}

// IsFalse indicates whether s is an explicit false value.
func IsFalse(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, v := range FalseValues {
		if s == v {
			return true
		}
	}
	return false
}

var (
	reEnvInt    = regexp.MustCompile(`^[-+]?\d+(_\d+)*$`)
	reEnvFloat1 = regexp.MustCompile(`^[-+]?\.0+(_0+)*$`)
	reEnvFloat2 = regexp.MustCompile(`^[-+]?0+(_0+)*\.0*$`)
	reEnvFloat3 = regexp.MustCompile(`^[-+]?\.\d+(_\d+)*(e[-+]?\d+)?$`)
	reEnvFloat4 = regexp.MustCompile(`^[-+]?\d+(_\d+)*\.(\d+(_\d+)*)?(e[-+]?\d+)?$`)
	reEnvSplit  = regexp.MustCompile(`[;,|\t\n]`)
	reQuoted    = regexp.MustCompile(`^"(.*)"$`)
	reBracketed = regexp.MustCompile(`^\[(.*)\]$`)
)

// EnvValue parses an entry from the environment into a typed value
// (Configuration::EnvVar#env_value): booleans, integers, floats, JSON
// objects, and "[a,b]" lists. Regexp literals "(?...)" are kept as strings.
func EnvValue(value string) any {
	value = reQuoted.ReplaceAllString(strings.TrimSpace(value), "$1")
	switch {
	case strings.HasPrefix(value, "(?"):
		return value
	case strings.HasPrefix(value, "{"):
		var obj map[string]any
		if err := json.Unmarshal([]byte(value), &obj); err == nil {
			return obj
		}
		return value
	case reBracketed.MatchString(value):
		inner := reBracketed.ReplaceAllString(value, "$1")
		var out []any
		for part := range strings.SplitSeq(reEnvSplit.ReplaceAllString(inner, "\x00"), "\x00") {
			if v := EnvValue(part); v != nil && v != "" {
				out = append(out, v)
			}
		}
		return out
	case value == "":
		return nil
	}
	lower := strings.ToLower(value)
	switch {
	case IsTrue(lower):
		return true
	case IsFalse(lower):
		return false
	case reEnvInt.MatchString(lower):
		if i, err := strconv.Atoi(strings.ReplaceAll(lower, "_", "")); err == nil {
			return i
		}
	case reEnvFloat1.MatchString(lower), reEnvFloat2.MatchString(lower),
		reEnvFloat3.MatchString(lower), reEnvFloat4.MatchString(lower):
		if f, err := strconv.ParseFloat(strings.ReplaceAll(lower, "_", ""), 64); err == nil {
			return f
		}
	}
	return value
}
