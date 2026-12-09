package search

import (
	"html/template"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/web"
)

// menuConfig is one LayoutHelper::SearchFilters menu configuration.
type menuConfig struct {
	Name, URLParam, Label, Tooltip, Placeholder, Default string
	LabelVisible                                         bool
	Multiple                                             bool
	MenuFormat                                           string
	Enabled                                              any
	// Pairs are (label, value) menu entries.
	Pairs [][2]string
}

// menu returns the configuration of a filter menu of a controller
// (search_menu_config over SEARCH_MENU_DEFAULT).
func (b *Builder) menu(ctrl, name string) (*menuConfig, bool) {
	root := b.Store.ConfigPageSection(ctrl, "search_filters")
	raw, ok := root[name].(map[string]any)
	if !ok {
		return nil, false
	}
	defaults := b.Store.ConfigPageSection("search", "search_filters", "_default")
	get := func(k string) any {
		if v, ok := raw[k]; ok {
			return v
		}
		return defaults[k]
	}
	c := &menuConfig{Name: name}
	c.URLParam = str(get("url_param"))
	if c.URLParam == "" {
		c.URLParam = name
	}
	c.Label, c.Tooltip = str(get("label")), str(get("tooltip"))
	c.Placeholder = str(get("placeholder"))
	c.LabelVisible = get("label_visible") != false
	c.Multiple = get("multiple") == true
	c.MenuFormat = str(get("menu_format"))
	c.Enabled = get("enabled")
	def := get("default")
	switch v := get("values").(type) {
	case string:
		c.Pairs = b.enumMenu(v)
		if def == nil {
			def = b.enumDefault(v)
		}
	case []any:
		for _, e := range v {
			s := scalar(e)
			c.Pairs = append(c.Pairs, [2]string{s, s})
		}
	}
	c.Default = scalar(def)
	return c, true
}

func scalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.Itoa(int(x))
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// enumMenu is EnumType.pairs_for(type).invert: labels to values, one entry
// per distinct label (the last value with a label wins, in the position of
// its first appearance).
func (b *Builder) enumMenu(typ string) [][2]string {
	var out [][2]string
	index := map[string]int{}
	for _, p := range b.Enums.Pairs(typ) {
		if i, ok := index[p[1]]; ok {
			out[i][1] = p[0]
			continue
		}
		index[p[1]] = len(out)
		out = append(out, [2]string{p[1], p[0]})
	}
	return out
}

// enumDefault is EnumType.default_for (only SearchSort has one).
func (b *Builder) enumDefault(typ string) string {
	for _, group := range b.Store.Keys("emma.type") {
		if d := b.Enums.DefaultOf(group, typ); d != "" {
			return d
		}
	}
	return ""
}

// layoutGrid returns the "layout" rows of the controller's filters.
func (b *Builder) layoutGrid(ctrl string) [][]string {
	v, _ := b.Store.Lookup("emma.page." + ctrl + ".search_filters.layout")
	rows, _ := v.([]any)
	var out [][]string
	for _, r := range rows {
		cols, _ := r.([]any)
		var row []string
		for _, c := range cols {
			row = append(row, scalar(c))
		}
		out = append(out, row)
	}
	return out
}

// gridClasses are GridHelper's cell classes.
func gridClasses(row, col, rowMax, colMax int, withColLast bool) []string {
	cs := []string{"row-" + strconv.Itoa(row), "col-" + strconv.Itoa(col)}
	if row == 1 {
		cs = append(cs, "row-first")
	}
	if col == 1 {
		cs = append(cs, "col-first")
	}
	if row == rowMax {
		cs = append(cs, "row-last")
	}
	if withColLast && col == colMax {
		cs = append(cs, "col-last")
	}
	return cs
}

// filterContainer is LayoutHelper::SearchFilters#search_filter_container.
func (b *Builder) filterContainer(in HeaderInput) template.HTML {
	grid := b.layoutGrid(in.Ctrl)
	if len(grid) == 0 {
		return ""
	}
	colMax := 0
	for _, r := range grid {
		colMax = max(colMax, len(r))
	}
	var cells []template.HTML
	for ri, r := range grid {
		for ci, name := range r {
			name = strings.TrimSuffix(name, "_menu")
			cells = append(cells, b.menuCell(in, name, ri+1, ci+1, len(grid), colMax))
		}
	}
	cls := "search-filter-container columns-" + strconv.Itoa(colMax)
	if b.filtersExpanded() {
		cls += " open"
	}
	return htmlx.El("div", htmlx.A("class", cls), htmlx.Join("\n", cells...))
}

// menuCell renders one grid cell: a label and its menu control, or a
// spacer for a blank cell.
func (b *Builder) menuCell(in HeaderInput, name string, row, col, rowMax, colMax int) template.HTML {
	cfg, ok := b.menu(in.Ctrl, name)
	if name == "" || !ok {
		spacer := func() template.HTML {
			return htmlx.El("div", htmlx.A("class", strings.Join(append([]string{"menu-spacer"}, gridClasses(row, col, rowMax, colMax, false)...), " "), "aria-hidden", "true"), template.HTML("&nbsp;"))
		}
		return htmlx.Cat(spacer(), spacer())
	}
	disabled := cfg.Enabled != nil && in.Guards != nil && !in.Guards(cfg.Enabled)
	var extra []string
	selected := in.Params.Values(cfg.URLParam)
	def := cfg.Default
	switch name {
	case "sort":
		extra = append(extra, "non-search")
	case "size":
		extra = append(extra, "non-search")
		if len(selected) == 0 && def != "" {
			selected = []string{def}
		}
		if len(selected) > 0 && positiveOK(selected[0]) == 0 {
			selected = nil
		} else if len(selected) > 0 {
			selected = []string{strconv.Itoa(positiveOK(selected[0]))}
		}
	case "repository":
		def = ""
	}
	if disabled {
		extra = append(extra, "disabled")
	}
	labelID := name + "_label"
	tooltip := cfg.Tooltip
	mTooltip := tooltip
	if disabled {
		note := b.term("search_filters", "fixed_value")
		if mTooltip != "" {
			mTooltip += "\n" + note
		} else {
			mTooltip = note
		}
	}
	// Label.
	var label template.HTML
	if cfg.Label != "" {
		lcls := strings.Join(append(append([]string{"menu-label"}, gridClasses(row, col, rowMax, colMax, false)...), extra...), " ")
		la := htmlx.A("id", labelID, "class", lcls, "title", tooltip, "for", cfg.URLParam)
		text := htmlx.Text(cfg.Label)
		if cfg.LabelVisible {
			text = htmlx.NonBreaking(cfg.Label)
		} else {
			la = la.Set("class", lcls+" sr-only")
		}
		label = htmlx.El("label", la, text)
	}
	// Menu.
	pairs := append([][2]string{}, cfg.Pairs...)
	if len(selected) == 0 && def != "" {
		selected = []string{def}
	}
	var sel []string
	for _, s := range selected {
		if !slices.Contains(sel, s) {
			sel = append(sel, s)
		}
	}
	if len(sel) > 0 {
		values := map[string]bool{}
		for _, p := range pairs {
			values[p[1]] = true
		}
		sorted := sortedEntries(pairs)
		added := false
		for _, s := range sel {
			if !values[s] && s != "" {
				pairs = append(pairs, [2]string{s, s})
				added = true
			}
		}
		if added && sorted {
			sortEntries(pairs)
		}
	} else {
		sel = []string{""}
	}
	anyLabel := cfg.Placeholder
	if anyLabel == "" {
		anyLabel = b.term("search_filters", "placeholder")
	}
	hasAny := false
	for _, p := range pairs {
		if p[1] == "" {
			hasAny = true
		}
	}
	if def == "" && !hasAny && !cfg.Multiple {
		pairs = append([][2]string{{anyLabel, ""}}, pairs...)
	}
	var opts []template.HTML
	for _, p := range pairs {
		a := htmlx.Attrs{}
		if slices.Contains(sel, p[1]) {
			a = a.Set("selected", "selected")
		}
		a = append(a, htmlx.Attr{Key: "value", Val: p[1]})
		opts = append(opts, htmlx.El("option", a, htmlx.Text(p[0])))
	}
	nameAttr := cfg.URLParam
	if cfg.Multiple {
		nameAttr += "[]"
	}
	sa := htmlx.A("name", nameAttr, "id", cfg.URLParam, "data-unset", anyLabel, "data-default", def, "aria-labelledby", labelID)
	if cfg.Multiple {
		sa = sa.Set("multiple", "multiple")
	}
	if disabled {
		sa = sa.Set("disabled", "disabled")
	}
	if in.Immediate {
		sa = sa.Set("onchange", "this.form.submit();")
	}
	sel2 := htmlx.El("select", sa, htmlx.Join("\n", opts...))
	mode := "single"
	if cfg.Multiple {
		mode = "multiple"
	}
	ccls := strings.Join(append(append([]string{"menu-control", mode, "advanced"}, gridClasses(row, col, rowMax, colMax, true)...), extra...), " ")
	ca := htmlx.Attrs{}
	if disabled {
		ca = ca.Set("aria-disabled", "true")
	}
	ca = ca.Set("class", ccls).Set("title", mTooltip)
	var control template.HTML
	if in.Immediate {
		form := htmlx.El("form", htmlx.A("action", "/"+in.Ctrl, "accept-charset", "UTF-8", "method", "get"), sel2)
		control = htmlx.El("div", ca, form)
	} else {
		control = htmlx.El("div", ca, sel2)
	}
	return htmlx.Cat(label, control)
}

func positiveOK(s string) int { return positive(s) }

func sortedEntries(pairs [][2]string) bool {
	c := append([][2]string{}, pairs...)
	sortEntries(c)
	return slices.Equal(c, pairs)
}

func sortEntries(pairs [][2]string) {
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i][0] < pairs[j][0] })
}

// resetButton is LayoutHelper::SearchFilters#reset_button: a link to the
// page with the filter parameters and pagination removed.
func (b *Builder) resetButton(in HeaderInput) template.HTML {
	prm := in.Params.Clone()
	var keys []string
	for _, row := range b.layoutGrid(in.Ctrl) {
		for _, name := range row {
			if cfg, ok := b.menu(in.Ctrl, name); ok {
				keys = append(keys, cfg.URLParam)
			}
		}
	}
	for _, k := range []string{"repository", "fmt", "formatFeature", "accessibilityFeature", "sort", "limit"} {
		if cfg, ok := b.menu(in.Ctrl, k); ok {
			keys = append(keys, cfg.URLParam)
		}
	}
	query := b.QueryKeys(in.Ctrl)
	for _, k := range keys {
		if !slices.Contains(query, k) {
			prm.Delete(k)
		}
	}
	prm.Delete(NonSearchKeys...)
	path := in.Path
	if path == "/search/direct" {
		// url_for(action: :direct) resolves to the first route, /search/api.
		path = "/search/api"
	}
	href := toQueryURL(path, prm)
	reset := b.Store.ConfigPageSection("search", "search_filters", "_reset")
	return htmlx.El("a", htmlx.A("title", str(reset["tooltip"]), "class", "menu-button reset preserve-width", "href", href), htmlx.NonBreaking(str(reset["label"])))
}

// toQueryURL is url_for(params): the path with the parameters as a sorted,
// escaped query (Hash#to_query).
func toQueryURL(path string, p *web.Params) string {
	keys := p.Keys()
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		for _, v := range p.Values(k) {
			name := k
			if p.IsArray(k) {
				name += "[]"
			}
			parts = append(parts, queryEscape(name)+"="+queryEscape(v))
		}
	}
	if len(parts) == 0 {
		return path
	}
	return path + "?" + strings.Join(parts, "&")
}

func queryEscape(s string) string { return url.QueryEscape(s) }

// FilterLabel is the SearchTerm label of a URL parameter: the filter menu
// label, else the labelized parameter name.
func (b *Builder) FilterLabel(ctrl, param string) string {
	for _, row := range b.layoutGrid(ctrl) {
		for _, name := range row {
			if cfg, ok := b.menu(ctrl, name); ok && cfg.URLParam == param && cfg.Label != "" {
				return cfg.Label
			}
		}
	}
	if param == "" {
		return param
	}
	return strings.ToUpper(param[:1]) + strings.ReplaceAll(param[1:], "_", " ")
}
