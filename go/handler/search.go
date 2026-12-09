package handler

import (
	"context"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/records/pubid"
	rec "github.com/idsproject/emma/internal/records/search"
	searchsvc "github.com/idsproject/emma/internal/services/search"
	"github.com/idsproject/emma/internal/views/layout"
	searchview "github.com/idsproject/emma/internal/views/search"
	"github.com/idsproject/emma/internal/web"
)

// SearchDeps are the Search slice dependencies of the handlers.
type SearchDeps struct {
	Search *searchview.Builder
	Client *searchsvc.Client
	// ProductionHost is the PRODUCTION_URL host (TitleRecord canonical
	// filtering in production).
	ProductionHost string
}

// Session keys of SearchModesHelper and EngineConcern.
const (
	keySearchResults   = "app.search.results"
	keySearchStyle     = "app.search.style"
	keySearchImmediate = "app.search.immediate"
	keySearchEngine    = "app.search.engine"
)

// searchStyles / searchResults are SearchModesHelper::SEARCH_STYLES and
// ::SEARCH_RESULTS; resetKeys are ApiService::RESET_KEYS.
var (
	searchStyles  = []string{"compact", "grid", "aggregate"}
	searchResults = []string{"title", "file"}
	resetKeys     = []string{"normal", "default", "reset"}
)

// SearchHandler translates SearchController with SearchConcern.
type SearchHandler struct {
	*Deps
}

// NewSearchHandler returns the SearchController handler.
func NewSearchHandler(d *Deps) *SearchHandler { return &SearchHandler{Deps: d} }

// Routes registers the SearchController routes (config/routes.rb).
func (h *SearchHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("advanced")).Get("/search/advanced", h.Advanced)
	r.With(page("direct")).Get("/search/api", h.Direct)
	r.With(page("direct")).Get("/search/direct", h.Direct)
	r.With(page("validate")).Get("/search/validate", h.Validate)
	r.With(page("index")).Get("/search", h.Index)
	r.With(page("show")).Get("/search/{id}", h.Show)
}

// urlParameters is ParamsHelper#url_parameters for the query string.
func urlParameters(r *http.Request) *web.Params {
	return web.ParseParams(r.URL.RawQuery).Delete(searchview.IgnoredParams...)
}

// selfURL is url_for(params) for the current action: the path (with the
// explicit format suffix) and the parameters as a sorted, escaped query.
func selfURL(r *http.Request, prm *web.Params) string {
	path := r.URL.Path
	if f, ok := web.ExplicitFormat(r); ok && f != web.FormatHTML {
		path += "." + f
	}
	keys := prm.Keys()
	slices.Sort(keys)
	var parts []string
	for _, k := range keys {
		for _, v := range prm.Values(k) {
			name := k
			if prm.IsArray(k) {
				name += "[]"
			}
			parts = append(parts, url.QueryEscape(name)+"="+url.QueryEscape(v))
		}
	}
	if len(parts) > 0 {
		path += "?" + strings.Join(parts, "&")
	}
	return path
}

// redirect is `redirect_to opt` (302).
func (h *SearchHandler) redirect(w http.ResponseWriter, r *http.Request, prm *web.Params) {
	h.Redirector.Redirect(w, r, selfURL(r, prm), http.StatusFound)
}

// sessionString reads a string session value.
func (h *SearchHandler) sessionString(r *http.Request, key string) string {
	if h.Auth == nil || h.Auth.Sessions == nil {
		return ""
	}
	s, _ := h.Auth.Sessions.Get(r.Context(), key).(string)
	return s
}

func (h *SearchHandler) sessionPut(r *http.Request, key, value string) {
	if h.Auth == nil || h.Auth.Sessions == nil {
		return
	}
	if value == "" {
		h.Auth.Sessions.Remove(r.Context(), key)
		return
	}
	h.Auth.Sessions.Put(r.Context(), key, value)
}

// resultsType is SearchModesHelper#results_type.
func (h *SearchHandler) resultsType(r *http.Request) string {
	if v := h.sessionString(r, keySearchResults); v != "" {
		return v
	}
	return "title"
}

// immediate is SearchModesHelper#immediate_search?.
func (h *SearchHandler) immediate(r *http.Request) bool {
	return h.sessionString(r, keySearchImmediate) == "true"
}

// beforeIndex runs the SearchController#index before_action callbacks in
// order; it returns false when one of them redirected.
func (h *SearchHandler) beforeIndex(w http.ResponseWriter, r *http.Request) bool {
	prm := urlParameters(r)
	b := h.Search.Search
	// identifier_alias_redirect
	var aliases []string
	for _, t := range pubid.Types {
		if prm.Has(string(t)) {
			aliases = append(aliases, string(t)+":"+strings.Join(prm.Values(string(t)), " "))
			prm.Delete(string(t))
		}
	}
	if len(aliases) > 0 {
		prm.Set("identifier", strings.Join(aliases, " "))
		h.redirect(w, r, prm)
		return false
	}
	// invalid_identifier_redirect
	if prm.Blank("q") {
		if id := strings.TrimSpace(prm.Get("identifier")); id != "" && pubid.Cast(id, false) == nil {
			_, rest, ok := strings.Cut(id, ":")
			if !ok {
				rest = id
			}
			prm.Set("q", rest).Delete("identifier")
			h.redirect(w, r, prm)
			return false
		}
	}
	// identifier_keyword_redirect
	for _, k := range b.QueryKeys("search") {
		if k == "identifier" || prm.Blank(k) {
			continue
		}
		if id := pubid.Cast(prm.Get(k), false); id != nil {
			prm.Set("identifier", id.String()).Delete(k)
			h.redirect(w, r, prm)
			return false
		}
	}
	// set_immediate_search
	if prm.Has("immediate_search") {
		if config.IsTrue(prm.Get("immediate_search")) {
			h.sessionPut(r, keySearchImmediate, "true")
		} else {
			h.sessionPut(r, keySearchImmediate, "")
		}
		prm.Delete("immediate_search")
		h.redirect(w, r, prm)
		return false
	}
	// set_search_engine: emma-index is the only engine; an "engine" value
	// never selects another host.
	if prm.Has("engine") {
		h.sessionPut(r, keySearchEngine, "")
		prm.Delete("engine")
		h.redirect(w, r, prm)
		return false
	}
	h.sessionPut(r, keySearchEngine, "")
	// set_search_results, set_search_style
	for _, f := range []struct {
		param, key string
		valid      []string
	}{{"results", keySearchResults, searchResults}, {"style", keySearchStyle, searchStyles}} {
		if !h.searchFeature(w, r, prm, f.param, f.key, f.valid) {
			return false
		}
	}
	return true
}

// searchFeature is SearchConcern#set_search_feature.
func (h *SearchHandler) searchFeature(w http.ResponseWriter, r *http.Request, prm *web.Params, param, key string, valid []string) bool {
	fromParams := prm.Has(param)
	value := h.sessionString(r, key)
	if fromParams {
		value = strings.TrimSpace(prm.Get(param))
		prm.Delete(param)
	}
	value = strings.ToLower(underscoreName(value))
	if value != "" {
		if slices.Contains(resetKeys, value) {
			value = ""
		} else if !slices.Contains(valid, value) {
			return true
		}
	}
	h.sessionPut(r, key, value)
	if fromParams && !config.IsFalse(prm.Get("redirect")) && r.URL.Query().Get("redirect") != "false" {
		h.redirect(w, r, prm)
		return false
	}
	return true
}

func underscoreName(s string) string {
	var b strings.Builder
	for i, c := range s {
		if c >= 'A' && c <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			c += 'a' - 'A'
		}
		b.WriteRune(c)
	}
	return b.String()
}

// pageSize is the configured search page size.
func (h *SearchHandler) pageSize() int {
	n, _ := strconv.Atoi(h.Store.ConfigPageString(nil, "search", "pagination", "page_size"))
	if n <= 0 {
		n = 100
	}
	return n
}

// searchOptions turns paginator parameters into get_records options:
// "page" becomes the paginator offset and limit (index_search).
func (h *SearchHandler) searchOptions(pager *searchview.Paginator, prm *web.Params) *web.Params {
	opt := prm.Clone()
	if positiveParam(opt.Get("page")) > 0 {
		opt.Delete("page")
		if !opt.Has("offset") {
			if off := pager.FirstIndex(); off > 0 {
				opt.Set("offset", strconv.Itoa(off))
			}
		}
		if !opt.Has("limit") {
			opt.Set("limit", strconv.Itoa(pager.PageSize))
		}
	}
	return opt
}

func positiveParam(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// activeRecords drops records of repositories that are not active (partner
// repositories whose flag is off; section 4c).
func (h *SearchHandler) activeRecords(recs []*rec.Record) []*rec.Record {
	out := recs[:0:0]
	for _, r := range recs {
		if h.Search.Search.Repos.Get(r.Str("emma_repository")) != nil {
			out = append(out, r)
		}
	}
	return out
}

// searchResult holds the outcome of index_search.
type searchResult struct {
	records []*rec.Record
	titles  []*rec.TitleRecord
	err     *searchsvc.Error
}

// indexSearch is SearchConcern#index_search.
func (h *SearchHandler) indexSearch(ctx context.Context, pager *searchview.Paginator, prm *web.Params, titles bool) searchResult {
	res := h.Search.Client.GetRecords(ctx, h.searchOptions(pager, prm))
	if res.Err != nil {
		return searchResult{err: res.Err}
	}
	out := searchResult{records: res.Records}
	recs := h.activeRecords(res.Records)
	if titles {
		out.titles = h.Search.Search.Repos.Aggregate(recs, h.Config.IsProduction(), h.Search.ProductionHost)
	}
	out.records = recs
	pager.Finalize(res.Records, len(recs), prm)
	if titles {
		pager.PageCount, pager.TotalItems = len(out.titles), len(out.titles)
	}
	return out
}

// saveSearch is SearchConcern#save_search (only with SEARCH_SAVE_SEARCHES).
func (h *SearchHandler) saveSearch(r *http.Request, prm *web.Params, total int) {
	if !h.Config.SearchSaveSearches {
		return
	}
	in := data.SearchCallInput{Total: total}
	if id := auth.IdentityOf(r); id != nil {
		uid := id.ID()
		in.UserID = &uid
	}
	for _, k := range prm.Keys() {
		in.Params = append(in.Params, data.SearchCallParam{Name: k, Values: prm.Values(k)})
	}
	if _, err := h.Models.SearchCalls.Create(context.WithoutCancel(r.Context()), in); err != nil {
		h.logger(r).Error("save search", "err", err)
	}
}

// Index is SearchController#index (GET /search).
func (h *SearchHandler) Index(w http.ResponseWriter, r *http.Request) {
	// PaginationConcern#cleanup_pagination: :offset is dropped unless still
	// paginating (no redirect, as in Rails).
	raw := urlParameters(r)
	if raw.Has("offset") && !raw.Has("start") && !raw.Has("prev_id") {
		raw.Delete("offset")
	}
	if !h.beforeIndex(w, r) {
		return
	}
	b := h.Search.Search
	pager := searchview.NewPaginator(r.URL.Path, raw, h.pageSize())
	prm := pager.Initial.Clone()
	playback := prm.Has("search_call")
	prm.Delete("search_call")
	sParams := prm.Clone().Delete(searchview.NonSearchKeys...)
	qKeys := b.QueryKeys("search")
	qParams := sParams.Slice(qKeys...).CompactBlank()
	sParams.Delete(qKeys...)
	if qParams.Len() == 0 {
		if sParams.Len() > 0 {
			h.redirect(w, r, prm.Set("q", "*"))
			return
		}
		h.advancedPage(w, r, http.StatusOK)
		return
	}
	prm = prm.Slice(searchview.NonSearchKeys...).Merge(sParams).Merge(qParams)
	titles := h.resultsType(r) == "title"
	res := h.indexSearch(r.Context(), pager, prm, titles)
	if !playback {
		h.saveSearch(r, prm, len(res.records))
	}
	h.respondIndex(w, r, "index", pager, prm, res, titles)
}

// Direct is SearchController#direct (GET /search/direct, /search/api).
func (h *SearchHandler) Direct(w http.ResponseWriter, r *http.Request) {
	pager := searchview.NewPaginator(r.URL.Path, urlParameters(r), h.pageSize())
	prm := pager.Initial.Clone()
	if prm.Slice(h.Search.Search.QueryKeys("search")...).CompactBlank().Len() == 0 {
		prm.Set("q", "*")
	}
	res := h.indexSearch(r.Context(), pager, prm, false)
	h.respondIndex(w, r, "direct", pager, prm, res, false)
}

// searchError writes the failure response for a failed index search.
func (h *SearchHandler) searchError(w http.ResponseWriter, r *http.Request, e *searchsvc.Error) {
	msg := e.Message(h.Store)
	status := http.StatusBadRequest
	if web.Format(r) == web.FormatXML {
		b := web.NewXMLBuilder()
		b.Tag("error", msg)
		_ = web.XML(w, status, b.Bytes())
		return
	}
	report := map[string]any{
		"parts": []any{map[string]any{
			"topic": msg, "details": []any{}, "info": map[string]any{"http_status": max(e.Status, status)},
			"render_html": false, "exception": msg,
		}},
		"render_html": false,
	}
	_ = web.JSON(w, status, rec.NewMap().Set("error", orderedReport(report)))
}

// orderedReport writes the ExecReport hash in the Rails key order.
func orderedReport(m map[string]any) *rec.Map {
	part := m["parts"].([]any)[0].(map[string]any)
	p := rec.NewMap().Set("topic", part["topic"]).Set("details", part["details"]).Set("info", part["info"]).
		Set("render_html", part["render_html"]).Set("exception", part["exception"])
	return rec.NewMap().Set("parts", []any{p}).Set("render_html", false)
}

// respondIndex renders the index/direct results (HTML, JSON or XML).
func (h *SearchHandler) respondIndex(w http.ResponseWriter, r *http.Request, action string, pager *searchview.Paginator, prm *web.Params, res searchResult, titles bool) {
	format, ok := requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
	if !ok {
		return
	}
	if res.err != nil && format != web.FormatHTML {
		h.searchError(w, r, res.err)
		return
	}
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, h.indexValues(r, res, titles, false))
		return
	case web.FormatXML:
		doc := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + rec.MakeXML(h.indexValues(r, res, titles, action == "index" && titles))
		_ = web.XML(w, http.StatusOK, []byte(doc))
		return
	}
	status := http.StatusOK
	if res.err != nil {
		if action == "direct" {
			// Rails answers a failed direct search page with an empty 204
			// (failure_status after the render fails).
			w.WriteHeader(http.StatusNoContent)
			return
		}
		status = http.StatusBadRequest
		web.FlashOf(r).Now(web.FlashAlert, web.FlashText(res.err.Message(h.Store)))
	}
	results := "title"
	if !titles {
		results = "file"
	}
	view := h.Search.Search.NewView(auth.IdentityOf(r), pager, "")
	in := searchview.IndexInput{
		Action: action, TitleResults: titles, Titles: res.titles, Records: res.records,
		Path: r.URL.Path, Params: urlParameters(r), Results: results,
	}
	content := view.Index(in)
	title := h.Store.ConfigPageString(nil, "search", "action", action, "label")
	if terms := h.listSearchTerms(urlParameters(r), pager); terms != "" {
		title += " - " + terms
	}
	opt := layout.Options{
		Title:       title,
		Description: h.Store.ConfigPageString(nil, "search", "action", "index", "title"),
		BodyClasses: searchview.ResultClasses(results),
	}
	h.searchHeader(r, &opt, action, titles)
	h.renderPage(w, r, status, opt, templ.Raw(string(content)))
}

// searchHeader adds the header search bar and filters to the layout.
func (h *SearchHandler) searchHeader(r *http.Request, opt *layout.Options, action string, titles bool) {
	hdr := h.Search.Search.HeaderSection(searchview.HeaderInput{
		Ctrl: "search", Action: action, Path: r.URL.Path, Params: urlParameters(r),
		Immediate: h.immediate(r), TitleResults: titles,
		Guards: func(guard any) bool { return h.permittedBy(r, guard, titles) },
	})
	if hdr == nil {
		return
	}
	opt.Search = template.HTML(hdr.HTML) //nolint:gosec // built from escaped fragments
	if hdr.SkipID != "" {
		opt.SkipNav = append(opt.SkipNav, layout.Link{Label: hdr.SkipLabel, Href: "#" + hdr.SkipID, Classes: "skip-nav-link"})
	}
}

// permittedBy is SearchModesHelper#permitted_by?.
func (h *SearchHandler) permittedBy(r *http.Request, guard any, titles bool) bool {
	var guards []string
	switch g := guard.(type) {
	case bool:
		return g
	case string:
		if g == "true" {
			return true
		}
		if g == "false" || g == "" {
			return false
		}
		guards = []string{g}
	case []any:
		for _, e := range g {
			if s, ok := e.(string); ok {
				guards = append(guards, s)
			}
		}
	}
	if len(guards) == 0 {
		return false
	}
	for _, g := range guards {
		var ok bool
		switch g {
		case "title_only":
			ok = titles
		case "file_only":
			ok = !titles
		case "debug_only", "dev_only":
			ok = false
		}
		if !ok {
			return false
		}
	}
	return true
}

// listSearchTerms is SearchTermsHelper#list_search_terms for the page meta
// title: the query terms, then the filters, then the page number (if past
// the first page).
func (h *SearchHandler) listSearchTerms(prm *web.Params, pager *searchview.Paginator) string {
	b := h.Search.Search
	skip := []string{"api_key", "format", "modal", "limit", "prev_id", "prev_value", "start", "offset", "groups", "sort", "page", "search_call"}
	qKeys := b.QueryKeys("search")
	var queries, filters []string
	for _, k := range prm.Keys() {
		if slices.Contains(skip, k) || prm.Blank(k) {
			continue
		}
		var names []string
		for _, v := range prm.Values(k) {
			names = append(names, strconv.Quote(strings.Trim(v, `"'`)))
		}
		if slices.Contains(qKeys, k) {
			queries = append(queries, strings.Join(names, ", "))
		} else {
			filters = append(filters, b.FilterLabel("search", k)+": "+strings.Join(names, ", "))
		}
	}
	terms := append(queries, filters...)
	if pager.PageNumber > 1 {
		terms = append(terms, "Page: "+strconv.Quote(strconv.Itoa(pager.PageNumber)))
	}
	return strings.Join(terms, " | ")
}

// indexValues is SearchConcern#index_values (SerializationConcern).
func (h *SearchHandler) indexValues(r *http.Request, res searchResult, titles, item bool) *rec.Map {
	props := rec.NewMap()
	var list any
	name := "records"
	total := len(res.records)
	if titles {
		name = "titles"
		total = len(res.titles)
		var items []*rec.Map
		for _, t := range res.titles {
			th := t.TitleHash(h.Search.Search.Hier, item)
			if item {
				th = rec.NewMap().Set("record", th)
			}
			items = append(items, th)
		}
		if items == nil {
			items = []*rec.Map{}
		}
		list = items
	} else {
		items := []*rec.Map{}
		for _, rc := range res.records {
			items = append(items, rec.RecordHash(rc))
		}
		list = items
	}
	props.Set("total", total).Set("limit", nil).Set("links", nil)
	return rec.NewMap().Set("response", rec.NewMap().Set("properties", props).Set(name, list))
}

// Show is SearchController#show (GET /search/:id). As in Rails the Search
// API has no record lookup, so the record is searched for by keyword.
func (h *SearchHandler) Show(w http.ResponseWriter, r *http.Request) {
	format, ok := requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if v := r.URL.Query().Get("record_id"); v != "" {
		id = v
	} else if v := r.URL.Query().Get("recordId"); v != "" {
		id = v
	}
	item, err := h.Search.Client.GetRecord(r.Context(), id)
	switch {
	case err != nil && format != web.FormatHTML:
		h.searchError(w, r, err)
	case format == web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, rec.NewMap().Set("search_call", showValues(item)))
	case format == web.FormatXML:
		doc := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + rec.MakeXML(rec.NewMap().Set("search_call", showValues(item)))
		_ = web.XML(w, http.StatusOK, []byte(doc))
	default:
		// The Rails show page fails for every record (no index lookup).
		msg := h.Store.ConfigTerm(map[string]any{"item": id}, "_common", "not_found")
		web.FlashOf(r).Now(web.FlashAlert, web.FlashText(msg))
		h.renderPage(w, r, http.StatusNotFound, layout.Options{Title: msg}, templ.Raw(""))
	}
}

// showValues is SearchConcern#show_values: the record fields with keys
// downcased (sanitize_keys); single-element arrays are unwrapped and empty
// ones become null.
func showValues(r *rec.Record) *rec.Map {
	if r == nil {
		r = rec.NewEmptyRecord()
	}
	out := rec.NewMap()
	h := rec.RecordHash(r)
	for _, k := range h.Keys() {
		v, _ := h.Get(k)
		if l, ok := v.([]string); ok {
			switch len(l) {
			case 0:
				v = nil
			case 1:
				v = l[0]
			}
		}
		out.Set(strings.ToLower(k), v)
	}
	return out
}

// Advanced is SearchController#advanced (GET /search/advanced).
func (h *SearchHandler) Advanced(w http.ResponseWriter, r *http.Request) {
	if !htmlFormat(r) {
		// ActionController::MissingExactTemplate (404).
		mime := web.ContentType(web.Format(r))
		if i := strings.IndexByte(mime, ';'); i >= 0 {
			mime = mime[:i]
		}
		msg := "SearchController#advanced is missing a template for this request format and variant.\n\nrequest.formats: [" + strconv.Quote(mime) + "]\nrequest.variant: []"
		if web.Format(r) == web.FormatXML {
			w.Header().Set("Content-Type", web.ContentType(web.FormatXML))
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("<ERROR>" + template.HTMLEscapeString(msg) + "</ERROR>"))
			return
		}
		_ = web.JSON(w, http.StatusNotFound, map[string]string{"ERROR": msg})
		return
	}
	h.advancedPage(w, r, http.StatusOK)
}

// advancedPage renders app/views/search/advanced.html.erb (HTML only).
func (h *SearchHandler) advancedPage(w http.ResponseWriter, r *http.Request, status int) {
	if !htmlFormat(r) {
		name := "search/advanced"
		msg := "Missing template " + name + " with {locale: [:en], formats: [:" + web.Format(r) + "], variants: [], handlers: [:raw, :erb, :html, :builder, :ruby, :jbuilder]}."
		errorBody(w, r, http.StatusBadRequest, "error", msg)
		return
	}
	label, desc := h.Search.Search.AdvancedMeta()
	opt := layout.Options{Title: label, Description: desc}
	h.searchHeader(r, &opt, web.RouteOf(r).Action, h.resultsType(r) == "title")
	view := h.Search.Search.NewView(auth.IdentityOf(r), nil, "")
	h.renderPage(w, r, status, opt, templ.Raw(string(view.Advanced())))
}

// Validate is SearchController#validate (GET /search/validate): JSON
// {valid, ids, errors} for the identifier parameter; nothing (204) without
// one.
func (h *SearchHandler) Validate(w http.ResponseWriter, r *http.Request) {
	ids := r.URL.Query().Get("identifier")
	if strings.TrimSpace(ids) == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	valid := []string{}
	errs := []string{}
	for _, t := range pubid.ObjectMap(ids) {
		switch {
		case t.ID.Valid():
			valid = append(valid, t.ID.String())
		case t.ID != nil:
			errs = append(errs, h.Store.ConfigTerm(map[string]any{"id": strconv.Quote(t.ID.String()), "type": string(t.ID.Type), "TYPE": strings.ToUpper(string(t.ID.Type))}, "search", "invalid"))
		default:
			errs = append(errs, h.Store.ConfigTerm(map[string]any{"term": strconv.Quote(t.Term)}, "search", "not_standard"))
		}
	}
	body := rec.NewMap().Set("valid", len(errs) == 0).Set("ids", valid).Set("errors", errs)
	b, err := json.Marshal(body)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", web.ContentType(web.FormatJSON))
	_, _ = w.Write(b)
}
