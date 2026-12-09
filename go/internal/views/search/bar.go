package search

import (
	"crypto/rand"
	"encoding/hex"
	"html/template"
	"slices"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/web"
)

// hexRand is HtmlHelper#hex_rand.
func hexRand() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

// searchType is one "search_type" entry (SearchTermsHelper::SEARCH_TYPE).
type searchType struct {
	Key, URLParam, Name, Label, Tooltip, Placeholder string
}

// SearchTypes returns the search input types of a controller in order.
func (b *Builder) SearchTypes(ctrl string) []searchType {
	base := "emma.page." + ctrl + ".search_type"
	var out []searchType
	for _, k := range b.Store.Keys(base) {
		if strings.HasPrefix(k, "_") {
			continue
		}
		v, _ := b.Store.Lookup(base + "." + k)
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		t := searchType{Key: k}
		t.URLParam, _ = m["url_param"].(string)
		if t.URLParam == "" {
			t.URLParam = k
		}
		t.Name, _ = m["name"].(string)
		if t.Name == "" {
			t.Name = camelize(k)
		}
		t.Label, _ = m["label"].(string)
		t.Tooltip, _ = m["tooltip"].(string)
		t.Placeholder, _ = m["placeholder"].(string)
		out = append(out, t)
	}
	return out
}

// QueryKeys is SearchTermsHelper#search_query_keys.
func (b *Builder) QueryKeys(ctrl string) []string {
	var out []string
	for _, t := range b.SearchTypes(ctrl) {
		out = append(out, t.URLParam)
	}
	return out
}

// barRows returns SEARCH_BAR min/max rows for the controller.
func (b *Builder) barRows(ctrl string) (int, int) {
	cfg := b.Store.ConfigPageSection(ctrl, "search_bar")
	lo, okMin := toInt(cfg["min_rows"])
	hi, okMax := toInt(cfg["max_rows"])
	_, hasMax := cfg["max_rows"]
	switch {
	case okMin && okMax:
		if lo > hi {
			lo = hi
		}
	case okMin && lo > 0:
		if !hasMax {
			hi = lo
		}
	default:
		if !okMax || hi < 1 {
			hi = 1
		}
		lo = hi
	}
	return lo, hi
}

// BarEnabled is LayoutHelper::SearchBar#show_search_bar? for a
// controller/action.
func (b *Builder) BarEnabled(ctrl, action string) bool {
	return b.enabled(b.Store.ConfigPageSection(ctrl, "search_bar")["enabled"], action)
}

// FiltersEnabled is LayoutHelper::SearchFilters#show_search_filters?
// (filters need the search bar target).
func (b *Builder) FiltersEnabled(ctrl, action string) bool {
	if !b.enabled(b.Store.ConfigPageSection(ctrl, "search_bar")["enabled"], "") {
		return false
	}
	return b.enabled(b.Store.ConfigPageSection(ctrl, "search_filters")["enabled"], action)
}

func (b *Builder) enabled(v any, action string) bool {
	switch x := v.(type) {
	case bool:
		return x
	case []any:
		if action == "" {
			return len(x) > 0
		}
		for _, e := range x {
			if s, ok := e.(string); ok && s == action {
				return true
			}
		}
		return false
	case string:
		return x != "" && x != "false"
	}
	return v != nil
}

// Header is the header search section (layouts/_search): the search bar
// and search filters, and the skip-nav entry for the search form.
type Header struct {
	HTML      template.HTML
	SkipLabel string
	SkipID    string
}

// HeaderInput holds the request state the header needs.
type HeaderInput struct {
	Ctrl, Action string
	// Path is the request path (reset link).
	Path      string
	Params    *web.Params
	Immediate bool
	// TitleResults disables the page size menu.
	TitleResults bool
	Guards       func(guard any) bool
}

// HeaderSection renders layouts/_search for the request.
func (b *Builder) HeaderSection(in HeaderInput) *Header {
	sb, sf := b.BarEnabled(in.Ctrl, in.Action), b.FiltersEnabled(in.Ctrl, in.Action)
	if !sb && !sf {
		return nil
	}
	positions := []string{"top", "bottom"}
	h := &Header{}
	var parts []template.HTML
	if sb {
		pos := "complete"
		if sf {
			pos, positions = positions[0], positions[1:]
		}
		unique := hexRand()
		formID := "search-bar-" + unique
		h.SkipID = formID
		label := b.barLabel(in.Ctrl)
		h.SkipLabel = label
		bar := b.searchBarContainer(in, unique, formID)
		enc := htmlx.El("div", htmlx.A("class", "enclosure shadow "+pos), bar, b.searchControls(in, formID))
		parts = append(parts, htmlx.El("div", htmlx.A("class", "layout-section search bar", "data-target", in.Ctrl, "role", "search", "aria-label", label), enc))
	}
	if sf {
		pos := "complete"
		if sb {
			pos = positions[0]
		}
		panel := b.filterContainer(in)
		if panel != "" {
			var marker template.HTML
			if in.Immediate {
				marker = htmlx.El("div", htmlx.A("class", "immediate-search-marker hidden"), htmlx.Text("immediate"))
			}
			enc := htmlx.El("div", htmlx.A("class", "enclosure shadow "+pos), panel, b.searchControls(in, ""), marker)
			parts = append(parts, htmlx.El("div", htmlx.A("class", "layout-section search filters", "data-target", in.Ctrl), enc))
		}
	}
	h.HTML = htmlx.Join("\n", parts...)
	return h
}

// searchBarContainer is LayoutHelper::SearchBar#search_bar_container.
func (b *Builder) searchBarContainer(in HeaderInput, unique, formID string) template.HTML {
	types := b.SearchTypes(in.Ctrl)
	lo, hi := b.barRows(in.Ctrl)
	byParam := map[string]searchType{}
	var fields []string
	for _, t := range types {
		byParam[t.URLParam] = t
		fields = append(fields, t.Key)
	}
	typeOf := map[string]searchType{}
	for _, t := range types {
		typeOf[t.Key] = t
	}
	type row struct{ field, value string }
	var rows []row
	seen := map[string]bool{}
	for _, k := range in.Params.Keys() {
		if slices.Contains(NonSearchKeys, k) {
			continue
		}
		t, ok := byParam[k]
		if !ok || seen[t.Key] {
			continue
		}
		seen[t.Key] = true
		v := strings.Join(in.Params.Values(k), " ")
		if v == "*" {
			v = ""
		}
		rows = append(rows, row{t.Key, v})
	}
	for _, f := range fields {
		if !seen[f] {
			rows = append(rows, row{f, ""})
		}
	}
	if hi > 0 && len(rows) > hi && hi >= lo {
		if _, hasMax := b.Store.ConfigPageSection(in.Ctrl, "search_bar")["max_rows"]; hasMax {
			if mx, ok := toInt(b.Store.ConfigPageSection(in.Ctrl, "search_bar")["max_rows"]); ok {
				rows = rows[:mx]
			}
		}
	}
	for len(rows) < lo && len(fields) > 0 {
		rows = append(rows, row{fields[0], ""})
	}
	var out []template.HTML
	for i, r := range rows {
		n := strconv.Itoa(i + 1)
		first, last := i == 0, i == len(rows)-1
		t := typeOf[r.field]
		var menu template.HTML
		if len(types) > 1 {
			var opts []template.HTML
			for _, ty := range types {
				a := htmlx.Attrs{}
				if ty.Key == r.field {
					a = a.Set("selected", "selected")
				}
				opts = append(opts, htmlx.El("option", a.Set("value", ty.Key), htmlx.Text(ty.Name)))
			}
			tip := b.term("search_bar", "input_select", "tooltip")
			menu = htmlx.El("select", append(htmlx.Attrs{{Key: "name", Val: ""}}, htmlx.A("id", "search-input-select-"+unique+"-"+n, "class", "search-input-select", "title", tip, "aria-label", tip)...), htmlx.Join("\n", opts...))
		}
		labelID := "search-input-label-" + unique + "-" + n
		var label template.HTML
		if t.Label != "" {
			label = htmlx.El("span", htmlx.A("id", labelID, "class", "search-input-label"), htmlx.Text(t.Label))
		}
		input := htmlx.El("input", htmlx.Attrs{{Key: "type", Val: "search"}, {Key: "name", Val: t.URLParam}, {Key: "id", Val: "search-input-" + unique + "-" + n}, {Key: "value", Val: r.value}}.
			Set("aria-labelledby", labelID).Set("class", "search-input").Set("placeholder", t.Placeholder))
		clearTip := b.term("search_bar", "search_clear", "tooltip")
		clear := htmlx.El("a", htmlx.A("class", "search-clear", "title", clearTip, "id", "search-clear-"+unique+"-"+n, "href", "#"),
			htmlx.El("span", htmlx.A("class", "text sr-only"), htmlx.Text(clearTip)),
			htmlx.El("span", htmlx.A("class", "symbol", "aria-hidden", "true"), htmlx.Text("\u2716")))
		bar := htmlx.El("div", htmlx.A("class", "search-bar"), label, input, clear)
		var ctrl template.HTML
		if menu != "" {
			op, icon, tip := "remove", "\u2796", b.term("search_bar", "row_remove", "tooltip")
			if first {
				op, icon, tip = "add", "\u2795", b.term("search_bar", "row_add", "tooltip")
			}
			ctrl = htmlx.El("span", htmlx.A("title", tip, "id", "search-row-control-"+op+"-"+unique+"-"+n, "class", "search-row-control "+op, "tabindex", "0", "role", "button"),
				htmlx.El("span", htmlx.A("class", "text sr-only"), htmlx.Text(tip)),
				htmlx.El("span", htmlx.A("class", "symbol", "aria-hidden", "true"), htmlx.Text(icon)))
		}
		cls := []string{"search-bar-row"}
		if first {
			cls = append(cls, "first")
		}
		if last {
			cls = append(cls, "last")
		}
		ra := htmlx.Attrs{}
		if !first && r.value == "" {
			cls = append(cls, "hidden")
			ra = ra.Set("aria-hidden", "true")
		}
		ra = ra.Set("id", "search-bar-row-"+unique+"-"+n).Set("role", "group").Set("class", strings.Join(cls, " "))
		out = append(out, htmlx.El("div", ra, menu, bar, ctrl))
	}
	group := htmlx.El("div", htmlx.A("class", "search-bar-group", "role", "group", "aria-label", b.barLabel(in.Ctrl)), out...)
	action := "/" + in.Ctrl
	return htmlx.El("form", htmlx.A("id", formID, "class", "search-bar-container", "action", action, "accept-charset", "UTF-8", "method", "get"), group)
}

// barLabel is the search bar label with the controller's unit names
// interpolated ("Record Search").
func (b *Builder) barLabel(ctrl string) string {
	unit := b.Store.ConfigPageString(nil, ctrl, "unit", "brief")
	args := map[string]any{"item": unit, "Item": capitalize(unit)}
	return b.Store.ConfigPageString(args, ctrl, "search_bar", "label")
}

// searchControls is LayoutHelper::SearchBar#search_controls (reset, search
// button, advanced toggle).
func (b *Builder) searchControls(in HeaderInput, formID string) template.HTML {
	reset := b.resetButton(in)
	label := b.Store.ConfigPageString(nil, in.Ctrl, "search_bar", "button", "label")
	btn := htmlx.Attrs{{Key: "type", Val: "submit"}, {Key: "name", Val: "commit"}, {Key: "value", Val: label}}.
		Set("form", formID)
	btn = append(btn, htmlx.Attr{Key: "data-ready", Val: b.term("search_bar", "search_button", "ready", "tooltip")})
	btn = btn.Set("data-not-ready", b.term("search_bar", "search_button", "not_ready", "tooltip")).
		Set("class", "search-button").Set("data-disable-with", label)
	adv := b.Store.ConfigPageSection("search_bar", "advanced")
	expanded := b.filtersExpanded()
	lbl, tip := str(adv["label"]), str(adv["tooltip"])
	if expanded {
		if open, ok := adv["open"].(map[string]any); ok {
			lbl, tip = str(open["label"]), str(open["tooltip"])
		}
	}
	toggle := htmlx.El("button", htmlx.A("type", "button", "title", tip, "class", "advanced-search-toggle"), hideSymbols(lbl))
	return htmlx.El("div", htmlx.A("class", "search-controls"), htmlx.Join("\n", reset, htmlx.El("input", btn), toggle))
}

func str(v any) string { s, _ := v.(string); return s }

// hideSymbols is HtmlHelper#hide_symbols: trailing symbol characters are
// wrapped as aria-hidden.
func hideSymbols(s string) template.HTML {
	fields := strings.Fields(s)
	if len(fields) < 2 {
		return htmlx.Text(s)
	}
	last := fields[len(fields)-1]
	r := []rune(last)
	if len(r) == 1 && r[0] > 0x2000 {
		return htmlx.Cat(htmlx.Text(strings.Join(fields[:len(fields)-1], " ")+" "), htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text(last)))
	}
	return htmlx.Text(s)
}

func (b *Builder) filtersExpanded() bool {
	v, _ := b.Store.Lookup("emma.page.search.search_filters.expanded")
	t, _ := v.(bool)
	return t
}
