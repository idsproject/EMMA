package search

import (
	"html/template"
	"slices"

	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/web"
)

// IndexInput is the state of a search results page.
type IndexInput struct {
	// Action is "index" or "direct".
	Action       string
	TitleResults bool
	Titles       []*rec.TitleRecord
	Records      []*rec.Record
	// Path and Params are the request path and URL parameters.
	Path   string
	Params *web.Params
	// Results is the selected results type ("title" or "file").
	Results string
}

// Heading is LayoutHelper#page_heading: the h1 with its help popup and
// optional controls.
func (v *View) Heading(title, topic, sub string, ctrls ...template.HTML) template.HTML {
	help := renderTempl(layoutHelpPopup(v.b, topic, sub))
	heading := htmlx.El("div", htmlx.A("class", "heading and-help"), htmlx.El("h1", htmlx.A("class", "text"), htmlx.Text(title)), help)
	var parts []template.HTML
	for _, c := range ctrls {
		if c != "" {
			parts = append(parts, c)
		}
	}
	if len(parts) == 0 {
		return heading
	}
	return htmlx.El("div", htmlx.A("class", "heading-bar"), htmlx.Join("\n", append([]template.HTML{heading}, parts...)...))
}

// resultsMenu is SearchesDecorator#list_results.
func (v *View) resultsMenu(in IndexInput) template.HTML {
	prm := in.Params.Clone().Delete(IgnoredParams...).Delete(pageKeys...)
	selected := prm.Get("results")
	prm.Delete("results")
	if selected == "" {
		selected = in.Results
	}
	var opts []template.HTML
	def := ""
	for _, t := range []string{"title", "file"} {
		cfg := v.b.Store.ConfigPageSection("search", "results", t)
		if cfg == nil {
			continue
		}
		if d, _ := cfg["default"].(bool); d {
			def = t
		}
		a := htmlx.Attrs{}
		if t == selected {
			a = a.Set("selected", "selected")
		}
		opts = append(opts, htmlx.El("option", append(a, htmlx.Attr{Key: "value", Val: t}), htmlx.Text(str(cfg["label"]))))
	}
	tip := v.b.term("search", "mode", "tooltip")
	sel := htmlx.El("select", htmlx.A("name", "results", "id", "results-"+hexRand(), "title", tip, "aria-label", tip, "data-default", def), htmlx.Join("\n", opts...))
	return htmlx.El("div", htmlx.A("data-path", web.MakePath(in.Path, prm), "class", "results single menu-control"), sel)
}

// indexControls is BaseCollectionDecorator::List#index_controls.
func (v *View) indexControls(in IndexInput, count int, unit string, row int) (template.HTML, template.HTML) {
	pg := pagination{store: v.b.Store, ctrl: "search"}
	links := pg.Controls(v.Pager, v.b.Test)
	counts := pg.Counts(v.Pager, count, unit)
	cls := "pagination-top"
	bcls := "pagination-bottom"
	if row > 0 {
		cls = "pagination-top row-" + itoa(row)
	}
	top := htmlx.El("div", htmlx.A("class", cls), htmlx.Join("\n", links, counts, v.resultsMenu(in)))
	bottom := htmlx.El("div", htmlx.A("class", bcls), links)
	return top, bottom
}

func itoa(i int) string { return htmlx.ItoA(i) }

// Index is app/views/search/index.html.erb.
func (v *View) Index(in IndexInput) template.HTML {
	title := v.b.page(nil, "search", "action", "index", "title")
	sub := ""
	if in.Action != "index" {
		sub = in.Action
	}
	first := v.Pager.FirstIndex()
	if in.TitleResults {
		top, bottom := v.indexControls(in, len(in.Titles), "title", 0)
		heading := v.Heading(title, "search", sub, top, v.resultsMenu(in))
		var rows []template.HTML
		for i, t := range in.Titles {
			rows = append(rows, v.TitleItem(t, first+i, 1+first+i))
		}
		list := htmlx.El("div", htmlx.A("class", "search-list"), htmlx.Join("\n", rows...))
		return htmlx.Join("\n", heading, list, bottom)
	}
	top, bottom := v.indexControls(in, len(in.Records), "record", 1)
	heading := v.Heading(title, "search", sub, top, v.resultsMenu(in))
	listTop, _ := v.indexControls(in, len(in.Records), "record", 1)
	rows := []template.HTML{listTop}
	for i, r := range in.Records {
		rows = append(rows, v.FileItem(r, first+i, 2+first+i))
	}
	rows = append(rows, bottom)
	list := htmlx.El("div", htmlx.A("class", "search-list"), htmlx.Join("\n", rows...))
	return htmlx.Join("\n", heading, list)
}

// Advanced is app/views/search/advanced.html.erb.
func (v *View) Advanced() template.HTML {
	title := v.b.page(nil, "search", "action", "advanced", "title")
	text, _ := v.b.Store.Lookup("emma.page.search.action.advanced.text_html")
	s, _ := text.(string)
	desc := htmlx.El("div", htmlx.A("class", "page-text-section description"), template.HTML(s)) //nolint:gosec // locale HTML
	return htmlx.Join("\n", v.Heading(title, "search", ""), desc)
}

// AdvancedMeta returns the advanced page meta title and description.
func (b *Builder) AdvancedMeta() (string, string) {
	cfg := b.Store.ConfigPageSection("search", "action", "advanced")
	title := str(cfg["title"])
	label := str(cfg["label"])
	if label == "" {
		label = title
	}
	return label, title
}

// ResultClasses are SearchDecorator#result_classes / #style_classes for the
// body (debug styles are not used).
func ResultClasses(results string) []string {
	if results == "" || slices.Contains([]string{"normal", "default", "reset"}, results) {
		return nil
	}
	return []string{results + "_results"}
}
