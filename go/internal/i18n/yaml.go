package i18n

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ErrYAML is returned for YAML constructs that the locale loader cannot
// interpret.
var ErrYAML = errors.New("unsupported YAML construct")

// parseYAML decodes a locale YAML document into nested Go values using the
// semantics of Ruby's Psych parser (which Rails I18n uses), rather than
// gopkg.in/yaml.v3's YAML 1.2 rules:
//
//   - Several "<<" merge keys may appear in one mapping; each merge is applied
//     in order and overrides earlier entries, like Psych's `Hash#merge!`.
//   - Plain scalars resolve like Psych's ScalarScanner (YAML 1.1 booleans
//     yes/no/on/off, integers with underscores, floats, "~"/null).
//   - Ruby-specific tags (!ruby/regexp, !ruby/symbol) yield their text.
//
// Mappings become map[string]any, sequences []any.
func parseYAML(src []byte) (map[string]any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, fmt.Errorf("yaml parse: %w", err)
	}
	if len(doc.Content) == 0 {
		return map[string]any{}, nil
	}
	v, err := convertNode(doc.Content[0])
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: top level is not a mapping", ErrYAML)
	}
	return m, nil
}

func convertNode(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return convertNode(n.Content[0])
	case yaml.AliasNode:
		return convertNode(n.Alias)
	case yaml.ScalarNode:
		return convertScalar(n), nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := convertNode(c)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		return convertMapping(n)
	}
	return nil, fmt.Errorf("%w: node kind %d", ErrYAML, n.Kind)
}

func convertMapping(n *yaml.Node) (map[string]any, error) {
	out := make(map[string]any, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, vn := n.Content[i], n.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
			if err := mergeInto(out, vn); err != nil {
				return nil, err
			}
			continue
		}
		key, err := convertNode(k)
		if err != nil {
			return nil, err
		}
		v, err := convertNode(vn)
		if err != nil {
			return nil, err
		}
		out[keyString(key)] = v
	}
	return out, nil
}

// mergeInto applies a "<<" merge value (a mapping or a sequence of mappings).
func mergeInto(dst map[string]any, vn *yaml.Node) error {
	v, err := convertNode(vn)
	if err != nil {
		return err
	}
	switch src := v.(type) {
	case map[string]any:
		maps.Copy(dst, src)
	case []any:
		for _, item := range src {
			m, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("%w: merge of non-mapping", ErrYAML)
			}
			maps.Copy(dst, m)
		}
	case nil:
	default:
		return fmt.Errorf("%w: merge of %T", ErrYAML, v)
	}
	return nil
}

func keyString(k any) string {
	switch v := k.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

var (
	reInt   = regexp.MustCompile(`^[-+]?(0|[1-9][0-9_,]*)$`)
	reHex   = regexp.MustCompile(`^[-+]?0x[0-9a-fA-F_,]+$`)
	reOct   = regexp.MustCompile(`^[-+]?0[0-7_,]+$`)
	reBin   = regexp.MustCompile(`^[-+]?0b[01_,]+$`)
	reFloat = regexp.MustCompile(`^[-+]?([0-9][0-9_,]*)?\.[0-9]*([eE][-+][0-9]+)?$`)
)

// convertScalar resolves a scalar the way Psych::ScalarScanner#tokenize does.
func convertScalar(n *yaml.Node) any {
	switch n.Tag {
	case "!ruby/regexp", "!ruby/symbol", "!ruby/sym", "!!str", "!!binary", "!!timestamp":
		return n.Value
	}
	if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return n.Value
	}
	s := n.Value
	switch strings.ToLower(s) {
	case "", "~", "null":
		return nil
	case "yes", "true", "on":
		return true
	case "no", "false", "off":
		return false
	case ".inf", "+.inf":
		return math.Inf(1)
	case "-.inf":
		return math.Inf(-1)
	case ".nan":
		return math.NaN()
	}
	if strings.HasPrefix(s, ":") && len(s) > 1 && !strings.ContainsAny(s, " ") {
		return strings.Trim(s[1:], `"'`)
	}
	clean := strings.NewReplacer("_", "", ",", "").Replace(s)
	switch {
	case reInt.MatchString(s):
		if i, err := strconv.ParseInt(clean, 10, 64); err == nil {
			return int(i)
		}
	case reHex.MatchString(s), reBin.MatchString(s):
		if i, err := strconv.ParseInt(clean, 0, 64); err == nil {
			return int(i)
		}
	case reOct.MatchString(s):
		if i, err := strconv.ParseInt(clean, 8, 64); err == nil {
			return int(i)
		}
	case reFloat.MatchString(s):
		if f, err := strconv.ParseFloat(clean, 64); err == nil {
			return f
		}
	}
	return s
}

// recordKeyOrder records, for every mapping in the document, the order in
// which its keys first appear (merged keys at the position of the "<<").
func recordKeyOrder(src []byte, order map[string][]string) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil || len(doc.Content) == 0 {
		return
	}
	walkKeyOrder(doc.Content[0], "", order, 0)
}

func walkKeyOrder(n *yaml.Node, path string, order map[string][]string, depth int) {
	if depth > 64 {
		return
	}
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n == nil || n.Kind != yaml.MappingNode {
		return
	}
	add := func(k string) {
		for _, e := range order[path] {
			if e == k {
				return
			}
		}
		order[path] = append(order[path], k)
	}
	// The final value of each key (later merges and explicit keys replace
	// earlier values, as Hash#merge! does) determines the order of its
	// nested keys; the key keeps the position of its first appearance.
	var keys []string
	final := map[string]*yaml.Node{}
	set := func(k string, v *yaml.Node) {
		if _, ok := final[k]; !ok {
			keys = append(keys, k)
		}
		final[k] = v
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, vn := n.Content[i], n.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
			targets := []*yaml.Node{vn}
			if vn.Kind == yaml.SequenceNode {
				targets = vn.Content
			}
			for _, t := range targets {
				for _, e := range mergedEntries(t, depth) {
					set(e.key, e.node)
				}
			}
			continue
		}
		set(keyString(convertScalar(k)), vn)
	}
	for _, key := range keys {
		add(key)
		child := key
		if path != "" {
			child = path + "." + key
		}
		walkKeyOrder(final[key], child, order, depth+1)
	}
}

type mergedEntry struct {
	key  string
	node *yaml.Node
}

// mergedEntries returns the effective entries of a merged mapping (its own
// merges applied first, in order).
func mergedEntries(t *yaml.Node, depth int) []mergedEntry {
	if t.Kind == yaml.AliasNode {
		t = t.Alias
	}
	if t == nil || t.Kind != yaml.MappingNode || depth > 64 {
		return nil
	}
	var out []mergedEntry
	index := map[string]int{}
	put := func(k string, v *yaml.Node) {
		if i, ok := index[k]; ok {
			out[i].node = v
			return
		}
		index[k] = len(out)
		out = append(out, mergedEntry{k, v})
	}
	for j := 0; j+1 < len(t.Content); j += 2 {
		k, vn := t.Content[j], t.Content[j+1]
		if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
			targets := []*yaml.Node{vn}
			if vn.Kind == yaml.SequenceNode {
				targets = vn.Content
			}
			for _, tt := range targets {
				for _, e := range mergedEntries(tt, depth+1) {
					put(e.key, e.node)
				}
			}
			continue
		}
		put(keyString(convertScalar(k)), vn)
	}
	return out
}
