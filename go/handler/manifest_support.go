package handler

import (
	"context"
	"encoding/json"
	"html/template"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/data"
	rec "github.com/idsproject/emma/internal/records/search"
	manifestview "github.com/idsproject/emma/internal/views/manifest"
	"github.com/idsproject/emma/internal/views/search"
	wf "github.com/idsproject/emma/internal/workflow/upload"
)

// itemsBody is the item list body {items: {properties, list}}.
func itemsBody(list []any, total int) *rec.Map { return manifestview.ItemsJSON(list, total) }

// xmlItem converts an item's values for XML.
func xmlItem(v *rec.Map) *rec.Map { return manifestview.ItemXML(v) }

// xmlDoc is the XML document of a value.
func xmlDoc(v *rec.Map) string {
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + rec.MakeXML(v)
}

func itemListInput(name string, items []data.ManifestItem, pager *search.Paginator, actions template.HTML) manifestview.ItemListInput {
	return manifestview.ItemListInput{Name: name, Items: items, Pager: pager, Actions: actions}
}

// digJSON is the value at a "/"-separated path of a JSON document ("null"
// when absent).
func digJSON(raw []byte, path string) []byte {
	if len(raw) == 0 {
		return []byte("null")
	}
	path = strings.Trim(path, "/")
	if path == "" {
		return raw
	}
	cur := json.RawMessage(raw)
	for _, key := range strings.Split(path, "/") {
		var m map[string]json.RawMessage
		if json.Unmarshal(cur, &m) != nil {
			return []byte("null")
		}
		next, ok := m[key]
		if !ok {
			return []byte("null")
		}
		cur = next
	}
	return cur
}

// storeHeader stores an uploaded multipart file in the cache (as the
// Uppy endpoint does).
func (h *UploadHandler) storeHeader(ctx context.Context, fh *multipart.FileHeader) wf.UploadResult {
	f, err := fh.Open()
	if err != nil {
		return uploadError(400, "Upload Not Found")
	}
	defer func() { _ = f.Close() }()
	return h.storeReader(ctx, f, fh.Filename, fh.Header.Get("Content-Type"), h.Config.Upload.MaxSize)
}

// manifestRowLimit is the number of rows of the manifests table of the
// account and organization pages.
const manifestRowLimit = 10

// manifestsSection is the manifests table (manifest/_table) of an account
// or organization page.
func (d *Deps) manifestsSection(r *http.Request, ctrl string, q data.ManifestQuery, full string) templ.Component {
	if d.Manifests == nil || d.Models.DB == nil {
		return templ.NopComponent
	}
	ctx := r.Context()
	m := d.Models.Manifests
	total, err := m.Count(ctx, q)
	if err != nil {
		return templ.NopComponent
	}
	q.Limit = manifestRowLimit
	list, err := m.List(ctx, q)
	if err != nil {
		return templ.NopComponent
	}
	rows := make([]*manifestview.Row, 0, len(list))
	for i := range list {
		row := &manifestview.Row{M: &list[i]}
		if u, err := m.OwnerOf(ctx, d.Models.Users, &list[i]); err == nil && u != nil {
			row.Owner = emailAddress(u)
		}
		row.Counts, _ = m.Counts(ctx, &list[i])
		rows = append(rows, row)
	}
	heading := d.Manifests.Views.Title("manifest", "index", nil)
	body := d.Manifests.Views.Table(manifestview.TableInput{Rows: rows, Total: total, Path: full, Heading: heading})
	return templ.Raw(`<div class="` + ctrl + `-section manifests-section">` + string(body) + `</div>`)
}
