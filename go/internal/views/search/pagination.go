package search

import (
	"html/template"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/web"
)

// Paginator::PAGE_KEYS etc.
var (
	pageKeys       = []string{"limit", "page", "start", "offset"}
	pageOffsetKeys = []string{"prev_id", "prev_value", "page", "start", "offset"}
	paginationKeys = []string{"limit", "prev_id", "prev_value", "page", "start", "offset"}
	// NonSearchKeys are Paginator::NON_SEARCH_KEYS.
	NonSearchKeys = []string{"api_key", "format", "modal", "limit", "prev_id", "prev_value", "page", "start", "offset"}
	// formKeys are Paginator::FORM_KEYS.
	formKeys = []string{"selected", "field-group", "cancel"}
	// IgnoredParams are ParamsHelper::IGNORED_PARAMS (other than format,
	// which never reaches the parsed query).
	IgnoredParams = []string{"controller", "action", "format", "_method", "authenticity_token", "commit", "g-recaptcha-response", "modal", "redirect", "utf8"}
)

var reEscaped = regexp.MustCompile(`%[0-9a-fA-F]{2}`)

// historyBack is Paginator#page_history(:back).
const historyBack = "javascript:history.back();"

// Paginator is SearchPaginator: the page of the current request and the
// links to the first, previous and next pages.
type Paginator struct {
	Path        string
	PageNumber  int
	PageSize    int
	DefaultSize int
	PageOffset  int
	FirstPage   string
	PrevPage    string
	NextPage    string
	// TotalItems is the number of titles (or records) on the page (0 when
	// there are none, as `positive`).
	TotalItems int
	// PageCount is the number of items on the page (Paginator#size).
	PageCount int
	// Initial are Paginator#initial_parameters.
	Initial *web.Params
}

func positive(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		// Ruby to_i: leading digits.
		n = 0
		for _, c := range strings.TrimSpace(s) {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
	}
	if n < 0 {
		return 0
	}
	return n
}

// NewPaginator is Paginator#initialize for the request path and URL
// parameters (url_parameters, in request order).
func NewPaginator(path string, prm *web.Params, defaultSize int) *Paginator {
	p := &Paginator{Path: path, DefaultSize: defaultSize, PageNumber: 1}
	page := positive(prm.Get("page"))
	offset := positive(prm.Get("offset"))
	limit := positive(prm.Get("limit"))
	if limit == 0 {
		limit = defaultSize
	}
	if page == 0 && offset > 0 {
		page = offset/limit + 1
	}
	if offset == 0 && page > 0 {
		offset = (page - 1) * limit
	}
	current := web.MakePath(path, prm)
	first := path
	onFirst := current == first
	if !onFirst {
		first = web.MakePath(path, prm.Clone().Delete(pageOffsetKeys...))
		onFirst = current == first
	}
	if !onFirst {
		first = web.MakePath(path, prm.Clone().Delete(paginationKeys...))
		onFirst = current == first
	}
	if !onFirst {
		p.PageOffset = offset
		if page > 0 {
			p.PageNumber = page
		}
		p.FirstPage = first
		p.PrevPage = historyBack
	}
	p.PageSize = limit
	init := prm.Clone().Delete("page", "offset", "limit").Delete(formKeys...)
	if page > 0 {
		init.Set("page", strconv.Itoa(page))
	} else if offset > 0 {
		init.Set("offset", strconv.Itoa(offset))
	}
	if limit != defaultSize {
		init.Set("limit", strconv.Itoa(limit))
	}
	p.Initial = init
	return p
}

// FirstIndex is Paginator#first_index.
func (p *Paginator) FirstIndex() int {
	if p.PageOffset > 0 {
		return p.PageOffset
	}
	return (p.PageNumber - 1) * p.PageSize
}

// LastIndex is Paginator#last_index.
func (p *Paginator) LastIndex() int { return p.FirstIndex() + p.PageSize - 1 }

// urlEscape is Emma::Common::UrlMethods#url_escape.
func urlEscape(s string) string {
	if reEscaped.MatchString(s) {
		s = strings.ReplaceAll(s, " ", "+")
	} else {
		s = url.QueryEscape(s)
	}
	return strings.ReplaceAll(s, ".", "%2E")
}

// Finalize is SearchPaginator#finalize: the page items, totals and the next
// page link (computed from the last file-level record when the page is
// full).
func (p *Paginator) Finalize(records []*rec.Record, items int, prm *web.Params) {
	p.PageCount = items
	p.TotalItems = items
	p.NextPage = p.nextPagePath(records, prm)
}

func (p *Paginator) nextPagePath(records []*rec.Record, url *web.Params) string {
	if len(records) < p.PageSize || len(records) == 0 {
		return ""
	}
	last := records[len(records)-1]
	prm := url.Clone().Delete(IgnoredParams...)
	page := positive(prm.Get("page"))
	offset := positive(prm.Get("offset"))
	limit := positive(prm.Get("limit"))
	prm.Delete("page", "offset", "limit")
	size := limit
	if size == 0 {
		size = p.PageSize
	}
	switch {
	case offset > 0 && page > 0:
		if offset == (page-1)*size {
			offset = 0
		}
	case offset > 0:
		page = offset/size + 1
		offset = 0
	case page == 0:
		page = 1
	}
	if page > 0 {
		prm.Set("page", strconv.Itoa(page+1))
	}
	if offset > 0 {
		prm.Set("offset", strconv.Itoa(offset+size))
	}
	if limit > 0 && limit != p.DefaultSize {
		prm.Set("limit", strconv.Itoa(limit))
	}
	var title, date string
	switch prm.Get("sort") {
	case "title":
		title = last.Str("dc_title")
	case "sortDate":
		date = last.Str("emma_sortDate")
	case "publicationDate":
		date = last.Str("emma_publicationDate")
	case "lastRemediationDate":
		date = last.Str("rem_remediationDate")
	default:
		prm.Delete("prev_id", "prev_value")
	}
	if title != "" || date != "" {
		v := title
		if v == "" {
			v = rec.IsoDay(date)
		}
		prm.Set("prev_id", urlEscape(last.RecordID()))
		prm.Set("prev_value", urlEscape(v))
	}
	return web.MakePath(p.Path, prm)
}

// pagination renders BaseDecorator::Pagination output.
type pagination struct {
	store *i18n.Store
	ctrl  string
}

func (pg pagination) cfg(path ...string) string {
	return pg.store.ConfigPageString(nil, append([]string{pg.ctrl, "pagination"}, path...)...)
}

// control is #pagination_control.
func (pg pagination) control(key, href, css string, prefix, suffix template.HTML, rel string, test bool) template.HTML {
	label := htmlx.El("span", htmlx.A("class", "label"), htmlx.Text(pg.cfg(key, "label")))
	content := htmlx.Cat(prefix, label, suffix)
	a := htmlx.A("class", "link "+css)
	if test && key == "next_page" {
		a = a.Set("data-turbolinks", "false")
	}
	a = a.Set("rel", rel)
	if href != "" {
		a = a.Set("title", pg.cfg(key, "tooltip"))
		return htmlx.El("a", a.Set("href", href), content)
	}
	a = a.Set("title", pg.cfg(key, "no_link", "tooltip"))
	a = a.Set("class", "link "+css+" disabled")
	return htmlx.El("span", append(htmlx.Attrs{{Key: "aria-disabled", Val: "true"}}, a...), content)
}

func icon(css string) template.HTML {
	return htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "icon "+css))
}

// Controls is #pagination_controls (FIRST | PREV | NEXT).
func (pg pagination) Controls(p *Paginator, test bool) template.HTML {
	sep := htmlx.El("span", htmlx.A("class", "separator"), htmlx.Text(pg.cfg("separator")))
	first := pg.control("first_page", p.FirstPage, "first", icon("square-icon"), "", "", test)
	prev := pg.control("prev_page", p.PrevPage, "prev", icon("left-triangle-icon"), "", "prev", test)
	next := pg.control("next_page", p.NextPage, "next", "", icon("right-triangle-icon"), "next", test)
	return htmlx.El("nav", htmlx.A("class", "pagination-controls"), htmlx.Join("", first, sep, prev, sep, next))
}

// numberWithDelimiter is ActionView's number_with_delimiter.
func numberWithDelimiter(n int) string {
	s := strconv.Itoa(n)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// Counts is #page_count_and_number.
func (pg pagination) Counts(p *Paginator, count int, unit string) template.HTML {
	total := p.TotalItems
	records := p.PageCount
	size := p.PageSize
	page := p.PageNumber
	more := page > 1 || total == 0
	more = more || (count < total && total == size)
	more = more || count == size || records == size
	showTotal := total
	if total == size {
		showTotal = 0
	}
	var parts []template.HTML
	if more && page > 0 {
		label := pg.pageLabel(page)
		parts = append(parts, htmlx.El("div", htmlx.A("class", "page-count"), htmlx.Text(label+" "+strconv.Itoa(page))))
	}
	parts = append(parts, pg.count(count, showTotal, unit))
	return htmlx.El("div", htmlx.A("class", "counts"), parts...)
}

func (pg pagination) pageLabel(page int) string {
	l := pg.cfg("page")
	if l == "" {
		l = "page"
	}
	return strings.ToUpper(l[:1]) + l[1:]
}

// count is #pagination_count.
func (pg pagination) count(count, total int, unit string) template.HTML {
	if total == 0 {
		total = count
	}
	units := unit + "s"
	form := "many"
	if total == 1 {
		form = "one"
	}
	found := i18n.Interpolate(pg.cfg("count", form), map[string]any{"item": unit, "items": units})
	if count != 1 && !strings.HasSuffix(found, "s") {
		found += "s"
	}
	txt := func(t string, cs ...string) template.HTML {
		return htmlx.El("span", htmlx.A("class", strings.Join(cs, " ")), htmlx.Text(t))
	}
	label := htmlx.Cat(
		txt("(", "left-side", "single-page"),
		txt(numberWithDelimiter(count), "page-items", "multi-page"),
		txt(" of ", "text", "multi-page"),
		txt(numberWithDelimiter(total), "total-items", "multi-page", "single-page"),
		txt(" "+found, "text", "multi-page", "single-page"),
		txt(")", "right-side", "single-page"),
	)
	mode := "single-page"
	if total > count {
		mode = "multi-page"
	}
	return htmlx.El("div", htmlx.A("class", "search-count "+mode), label)
}

// PaginationParts renders the pagination controls and the item counts of
// another controller's paginated list (UploadsDecorator uses the same
// BaseDecorator::Pagination output with the page.<ctrl>.pagination terms).
func PaginationParts(store *i18n.Store, ctrl string, p *Paginator, count int, unit string, test bool) (template.HTML, template.HTML) {
	pg := pagination{store: store, ctrl: ctrl}
	return pg.Controls(p, test), pg.Counts(p, count, unit)
}
