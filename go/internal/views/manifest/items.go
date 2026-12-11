package manifest

import (
	"html/template"
	"strconv"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/paths"
	recmanifest "github.com/idsproject/emma/internal/records/manifest"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/search"
)

func itemTypeClass(f *recmanifest.Field) string {
	switch f.Type {
	case "number":
		return "numeric"
	case "json":
		return "hierarchy"
	case "textarea":
		return "textbox"
	case "", "text":
		return "text"
	}
	if recmanifest.IsEnumType(f.Type) {
		if f.Array {
			return "multi array enum"
		}
		return "enum"
	}
	if f.Array {
		return "multi array"
	}
	return f.Type
}

// itemPairs is the details list of a manifest item (every database field).
func (b *Builder) itemPairs(it *data.ManifestItem, index string, row int) (template.HTML, int) {
	var parts []template.HTML
	n := 0
	for i, f := range b.ItemCfg.Fields {
		n++
		base := search.ModelHTMLID(f.Name)
		cls := htmlx.Classes("field-"+base, itemTypeClass(f), "pos-"+itoa(i+1), rowClass(row))
		id := func(kind string) string {
			if index == "" {
				return kind + "-" + base
			}
			return kind + "-" + base + "-" + index
		}
		text := displayValue(data.ItemValue(it, f.Name))
		parts = append(parts, htmlx.Cat(
			htmlx.El("div", htmlx.A("class", "label "+cls, "data-field", f.Name, "id", id("label"), "title", f.Tooltip),
				htmlx.El("span", htmlx.A("class", "text"), htmlx.Text(f.Label))),
			htmlx.El("div", htmlx.A("class", "value "+cls, "data-field", f.Name, "id", id("value"), "title", f.Tooltip,
				"aria-describedby", id("label")), htmlx.Text(text))))
	}
	return htmlx.Join("\n", parts...), n
}

// ItemListInput is the state of the manifest item list.
type ItemListInput struct {
	// Name is the manifest name.
	Name    string
	Items   []data.ManifestItem
	Pager   *search.Paginator
	Actions template.HTML
}

// ItemList is app/views/manifest_item/index.html.erb.
func (b *Builder) ItemList(in ItemListInput) template.HTML {
	if in.Name == "" {
		in.Name = "-"
	}
	title := b.Title("manifest_item", "index", map[string]any{"name": in.Name})
	unit := b.page("manifest_item", nil, "unit", "brief")
	controls, counts := search.PaginationParts(b.Store, "manifest_item", in.Pager, len(in.Items), unit+"s", b.Test)
	list := []template.HTML{htmlx.El("div", htmlx.A("class", "pagination-top row-1"), controls, counts)}
	for i := range in.Items {
		it := &in.Items[i]
		row := i + 2
		number := htmlx.El("div", htmlx.A("class", "number "+rowClass(row)),
			htmlx.El("h2", htmlx.A("class", "container"), htmlx.El("span", htmlx.A("class", "sr-only"), htmlx.Text(unit+" ")),
				htmlx.El("span", htmlx.A("class", "value"), htmlx.Text(itoa(i+1)))))
		pairs, cols := b.itemPairs(it, itoa(i), row)
		list = append(list, number, htmlx.El("div", htmlx.A("class", "manifest_item-list-item columns-"+itoa(cols)+" "+rowClass(row),
			"id", "manifest_item-"+strconv.FormatInt(it.ID, 10)), pairs))
	}
	list = append(list, htmlx.El("div", htmlx.A("class", "pagination-bottom"), controls))
	return htmlx.Join("\n", b.Heading("manifest_item", title, "index"),
		htmlx.El("div", htmlx.A("class", "manifest_item-list", "role", "region", "aria-label", title, "tabindex", "0"), htmlx.Join("\n", list...)), in.Actions)
}

// ItemShow is app/views/manifest_item/show.html.erb.
func (b *Builder) ItemShow(it *data.ManifestItem, actions template.HTML) template.HTML {
	title := b.Title("manifest_item", "show", nil)
	pairs, cols := b.itemPairs(it, "", 0)
	c := itoa(cols)
	return htmlx.Join("\n", PlainHeading(title),
		htmlx.El("div", htmlx.A("role", "article", "class", "manifest_item-container"),
			htmlx.El("div", htmlx.A("class", "manifest_item-details columns-"+c+" count-"+c), pairs)),
		actions)
}

// ItemNew is app/views/manifest_item/new.html.erb: the page heading and
// a link to the grid editor of the manifest, where rows are added.
func (b *Builder) ItemNew(m *data.Manifest, actions template.HTML) template.HTML {
	title := b.Title("manifest_item", "new", map[string]any{"name": data.ManifestLabel(m)})
	return htmlx.Join("\n", b.Heading("manifest_item", title, "new"),
		b.Texts("manifest_item", "new", nil, "description"),
		htmlx.El("p", nil, htmlx.El("a", htmlx.A("href", paths.EditManifest(data.ManifestID(m))), htmlx.Text(b.Title("manifest", "edit", map[string]any{"name": `"` + data.ManifestLabel(m) + `"`})))),
		actions)
}
