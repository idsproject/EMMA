package search

import (
	"encoding/json"
	"html/template"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/assets"
	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/i18n"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/layout"
)

// Builder renders search pages.
type Builder struct {
	Store  *i18n.Store
	Layout *layout.Builder
	Assets *assets.Assets
	Repos  *rec.Repositories
	Hier   *rec.FieldHierarchy
	Fields *Fields
	Enums  *Enums
	// Test is Rails.env.test? (EMMA_TEST_SIGN_IN): pagination NEXT links
	// carry data-turbolinks="false" and search analysis is off.
	Test bool
	// NotDeployed is !application_deployed? (localhost port stripping of
	// EMMA retrieval links).
	NotDeployed bool
}

// NewBuilder loads the search configuration.
func NewBuilder(store *i18n.Store, lb *layout.Builder, a *assets.Assets, repos *rec.Repositories, test, notDeployed bool) *Builder {
	var names [][2]string
	seen := map[string]bool{}
	for _, r := range repos.All() {
		names = append(names, [2]string{r.Key, r.Name})
		seen[r.Key] = true
	}
	return &Builder{
		Store: store, Layout: lb, Assets: a, Repos: repos,
		Hier:   rec.LoadFieldHierarchy(store),
		Fields: LoadFields(store),
		Enums:  LoadEnums(store, names),
		Test:   test, NotDeployed: notDeployed,
	}
}

func (b *Builder) term(path ...string) string { return b.Store.ConfigTerm(nil, path...) }

func (b *Builder) termArgs(args map[string]any, path ...string) string {
	return b.Store.ConfigTerm(args, path...)
}

func (b *Builder) page(args map[string]any, path ...string) string {
	return b.Store.ConfigPageString(args, path...)
}

// View is the per-request rendering context.
type View struct {
	b      *Builder
	Viewer *auth.Identity
	Pager  *Paginator
	// BaseURL is the request base URL (absolute EMMA links).
	BaseURL string
}

// NewView returns the rendering context for a request.
func (b *Builder) NewView(viewer *auth.Identity, pager *Paginator, baseURL string) *View {
	return &View{b: b, Viewer: viewer, Pager: pager, BaseURL: baseURL}
}

var reHTMLID = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// itemID is BaseDecorator::List#model_item_id ("search-<record id>").
func itemID(recordID string) string {
	return "search-" + reHTMLID.ReplaceAllString(recordID, "-")
}

// newTab is LinkHelper::NEW_TAB.
func (b *Builder) newTab() string { return "(" + b.term("link", "new_tab") + ")" }

// iconButton is HtmlHelper#icon_button.
func iconButton(icon, tip, href, css string, enabled bool) template.HTML {
	content := htmlx.Cat(
		htmlx.El("span", htmlx.A("class", "text sr-only"), htmlx.Text(tip)),
		htmlx.El("span", htmlx.A("class", "symbol", "aria-hidden", "true"), htmlx.Text(icon)),
	)
	if enabled {
		return htmlx.El("a", htmlx.A("title", tip, "class", css, "href", href), content)
	}
	return htmlx.El("span", htmlx.A("aria-disabled", "true", "title", tip, "class", css), content)
}

// prevNext is SearchDecorator#prev_next_controls.
func (v *View) prevNext(index int) template.HTML {
	first, last := v.Pager.FirstIndex(), v.Pager.LastIndex()
	var prev, next template.HTML
	if index > first {
		prev = iconButton("\u25B2", v.b.term("search", "record", "prev_tooltip"), "#value-Title-"+strconv.Itoa(index-1), "prev", true)
	} else {
		prev = iconButton("\u25B3", v.b.term("search", "record", "first_tooltip"), "", "prev forbidden", false)
	}
	if index < last {
		next = iconButton("\u25BC", v.b.term("search", "record", "next_tooltip"), "#value-Title-"+strconv.Itoa(index+1), "next", true)
	} else {
		next = iconButton("\u25BD", v.b.term("search", "record", "last_tooltip"), "", "next forbidden", false)
	}
	return htmlx.El("div", htmlx.A("class", "prev-next"), prev, next)
}

// sourceLogo is LogoHelper#repository_source_logo.
func (v *View) sourceLogo(repo string) template.HTML {
	if repo == "" {
		repo = v.b.Repos.DefaultKey()
	}
	r := v.b.Repos.Get(repo)
	name := ""
	logo := ""
	if r != nil {
		name = r.Name
		logo = r.Logo["default"]
	}
	tip := i18n.Interpolate(v.b.term("repository", "general", "tooltip"), map[string]any{"name": name})
	if name == "" {
		tip = i18n.Interpolate(v.b.term("repository", "general", "tooltip"), map[string]any{"name": v.b.term("repository", "general", "name")})
	}
	if logo != "" {
		img := htmlx.El("img", htmlx.Attrs{{Key: "alt", Val: ""}}.Set("src", v.b.Assets.Path(logo)))
		return htmlx.El("span", htmlx.A("role", "presentation", "title", tip, "class", htmlx.Classes("repository logo", repo)), img)
	}
	if name == "" {
		return ""
	}
	return htmlx.El("div", htmlx.A("title", tip, "class", htmlx.Classes("repository name", repo)), htmlx.El("div", nil, htmlx.Text(name)))
}

// titleAndLogo is SearchDecorator#title_and_source_logo.
func (v *View) titleAndLogo(r *rec.Record, index int) template.HTML {
	source := r.Str("emma_repository")
	if v.b.Repos.Get(source) == nil {
		source = ""
	}
	title := htmlx.El("div", htmlx.A("class", htmlx.Classes("title", source)), sanitizedTitle(rec.FullTitle(r)))
	return htmlx.Cat(title, v.sourceLogo(source), v.prevNext(index))
}

var reAllowedTag = regexp.MustCompile(`(?i)</?(b|br|em|i|strong|sub|sup)\s*/?>`)

// sanitizedTitle is CommonMethods#sanitized with the allowed inline
// elements: text is escaped and only bare <b>, <br>, <em>, <i>, <strong>,
// <sub> and <sup> tags survive.
func sanitizedTitle(s string) template.HTML {
	esc := string(htmlx.Text(s))
	return template.HTML(reEscapedTag.ReplaceAllStringFunc(esc, func(m string) string { //nolint:gosec // only allowlisted bare tags restored
		raw := strings.NewReplacer("&lt;", "<", "&gt;", ">").Replace(m)
		if reAllowedTag.MatchString(raw) {
			return strings.ToLower(strings.ReplaceAll(raw, " ", ""))
		}
		return m
	}))
}

var reEscapedTag = regexp.MustCompile(`&lt;/?[A-Za-z]+\s*/?&gt;`)

// popup is PopupHelper#inline_popup for record and collection popups.
func (v *View) popup(css, title, text, path, frameID string) template.HTML {
	closeTip := v.b.term("popup", "close", "tooltip")
	attr, _ := json.Marshal(map[string]string{"id": frameID})
	toggle := htmlx.El("span", htmlx.A("tabindex", "0", "role", "button", "aria-haspopup", "dialog", "data-original-tabindex", "0", "class", "popup-toggle text"), htmlx.Text(text))
	closer := htmlx.El("span", htmlx.A("class", "closer icon", "tabindex", "0", "role", "button", "title", closeTip, "aria-label", closeTip),
		htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "symbol"), htmlx.Text(v.b.term("popup", "close", "icon"))))
	frame := htmlx.El("div", htmlx.A("class", "iframe deferred", "data-attr", string(attr), "data-path", path), htmlx.Text(v.b.term("search", "popup", "placeholder")))
	controls := htmlx.El("div", htmlx.A("class", "popup-controls"),
		htmlx.El("button", htmlx.A("type", "button", "class", "closer text", "title", closeTip), htmlx.Text(v.b.term("popup", "close", "label"))))
	panel := htmlx.El("div", htmlx.A("aria-hidden", "true", "class", "popup-panel hidden", "role", "dialog", "aria-modal", "true"), closer, frame, controls)
	return htmlx.El("span", htmlx.A("data-iframe", frameID, "title", title, "class", css), toggle, panel)
}

// uploadShowPath is UploadDecorator.show_path(id:, modal: true[, record:]).
func uploadShowPath(id string, record *rec.Map) string {
	q := []string{"modal=true"}
	if record != nil {
		q = append(q, toQuery("record", record)...)
	}
	return "/upload/show/" + url.PathEscape(id) + "?" + strings.Join(q, "&")
}

// toQuery is Hash#to_query for one nested hash: "name[key]=value" pairs in
// sorted key order, arrays as "name[key][]".
func toQuery(name string, m *rec.Map) []string {
	keys := append([]string{}, m.Keys()...)
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		v, _ := m.Get(k)
		key := name + "[" + k + "]"
		switch x := v.(type) {
		case string:
			out = append(out, url.QueryEscape(key)+"="+url.QueryEscape(x))
		case []string:
			for _, e := range x {
				out = append(out, url.QueryEscape(key+"[]")+"="+url.QueryEscape(e))
			}
		case bool:
			out = append(out, url.QueryEscape(key)+"="+strconv.FormatBool(x))
		}
	}
	return out
}

// sourceRecordLink is SearchDecorator#source_record_link.
func (v *View) sourceRecordLink(r *rec.Record) template.HTML {
	link := r.Str("emma_webPageLink")
	if link == "" {
		link, _ = v.b.Repos.GenerateTitleURL(r)
	}
	repo := r.Str("emma_repository")
	rid := r.Str("emma_repositoryRecordId")
	frameID := "record-frame-" + rid
	switch {
	case v.b.Repos.IsDefault(repo):
		return v.popup("inline-popup record-popup", v.b.term("search", "popup", "tooltip"), rid, uploadShowPath(rid, nil), frameID)
	case v.b.Repos.IsCollection(repo):
		data := rec.NewMap()
		h := rec.RecordHash(r)
		for _, k := range h.Keys() {
			val, _ := h.Get(k)
			if !rec.Blank(val) {
				data.Set(k, val)
			}
		}
		return v.popup("inline-popup record-popup collection", v.b.term("search", "popup", "collection"), rid, uploadShowPath(rid, data), frameID)
	}
	label, err := url.QueryUnescape(rid)
	if err != nil {
		label = rid
	}
	if link == "" {
		return htmlx.Text(label)
	}
	src := ""
	if cfg := v.b.Repos.Get(repo); cfg != nil {
		src = cfg.RecordSrc
	}
	tip := v.b.termArgs(map[string]any{"repo": src}, "search", "source", "link_tooltip") + "\n" + v.b.newTab()
	a := htmlx.A("title", tip, "target", "_blank")
	if strings.HasPrefix(link, "http") {
		a = a.Set("rel", "noopener")
	}
	return htmlx.El("a", a.Set("href", link), htmlx.Text(label))
}

// downloadFormat is BaseDecorator::Retrieval#download_format.
func (b *Builder) downloadFormat(f string) string {
	if f == "" {
		return b.page(nil, "image", "placeholder", "format")
	}
	if strings.ContainsAny(f, " \t") {
		return `"` + f + `"`
	}
	return f
}

// retrievalLink is SearchDecorator#source_retrieval_link.
func (v *View) retrievalLink(r *rec.Record) template.HTML {
	link := r.Str("emma_retrievalLink")
	if link == "" {
		link, _ = v.b.Repos.GenerateDownloadURL(r)
	}
	if link == "" {
		return ""
	}
	repo := r.Str("emma_repository")
	format := r.Str("dc_format")
	allowed := v.Viewer.Can("download", authz.ModelSubject(authz.Upload))
	isUser := !allowed && v.Viewer != nil
	failure := ""
	if !allowed {
		failure = "sign-in-required"
		if isUser {
			failure = "role-failure"
		}
	}
	repoName := repo
	if repoName == "" {
		repoName = v.b.Repos.DefaultKey()
	}
	var tooltip string
	switch {
	case allowed:
		fmtName := strings.ToUpper(strings.ReplaceAll(underscore(format), "_", " "))
		src := ""
		if cfg := v.b.Repos.Get(repo); cfg != nil {
			src = cfg.DownloadSrc
		}
		tooltip = v.b.termArgs(map[string]any{"fmt": fmtName, "repo": src}, "search", "source", "retrieval_tip")
	case isUser:
		tooltip = v.b.page(map[string]any{"fmt": rec.FullTitle(r), "repo": repoName, "role": capitalize(v.Viewer.Role())}, "download", "link", "role_failure", "tooltip")
	default:
		tooltip = v.b.page(map[string]any{"fmt": rec.FullTitle(r), "repo": repoName}, "download", "link", "sign_in", "tooltip")
	}
	dl := htmlx.A(
		"data-dl-src", r.Str("emma_repository"),
		"data-dl-rec", r.Str("emma_repositoryRecordId"),
		"data-dl-fmt", format,
		"data-dl-pub", r.Str("dc_publisher"),
		"data-dl-lnk", link,
	)
	forbid := ""
	if !allowed {
		forbid = tooltip
	}
	switch {
	case repo == "emma" || repo == "openAlex":
		return v.plainRetrieval(link, tooltip, forbid, failure, dl, repo == "emma")
	case repo == "ace" || repo == "internetArchive":
		return v.downloadControl(r, link, "", false, tooltip, forbid, failure, dl, allowed)
	case strings.HasPrefix(strings.ToLower(repo), "bibliovault"):
		file := link[strings.LastIndex(link, "/")+1:]
		return v.downloadControl(r, "/retrieval?url="+urlEscape(link), file, true, tooltip, forbid, failure, dl, allowed)
	}
	return ""
}

func underscore(s string) string {
	var b strings.Builder
	for i, c := range s {
		if c >= 'A' && c <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(c + 'a' - 'A')
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

var reLocalhostPort = regexp.MustCompile(`localhost:\d+`)

// plainRetrieval is RepositoryHelper#emma_retrieval_link /
// #oa_retrieval_link (#retrieval_link with #download_link).
func (v *View) plainRetrieval(link, tooltip, forbid, failure string, dl htmlx.Attrs, emma bool) template.HTML {
	if emma && v.b.NotDeployed {
		link = reLocalhostPort.ReplaceAllString(link, "localhost")
	}
	a := htmlx.A("class", htmlx.Classes("download", failure), "data-forbid", forbid)
	title := tooltip
	if failure == "" {
		title += "\n" + v.b.newTab()
	}
	a = a.Set("title", title)
	a = append(a, dl...)
	a = a.Set("target", "_blank")
	if strings.HasPrefix(link, "http") {
		a = a.Set("rel", "noopener")
	}
	a = a.Set("href", link)
	return htmlx.El("div", htmlx.A("class", "retrieval"),
		htmlx.El("a", a, htmlx.Text(link)),
		htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "failure hidden")))
}

// downloadControl is BaseDecorator::Retrieval#download_control.
func (v *View) downloadControl(r *rec.Record, link, file string, plain bool, tooltip, forbid, failure string, dl htmlx.Attrs, allowed bool) template.HTML {
	id := r.Str("emma_repositoryRecordId")
	repo := r.Str("emma_repository")
	if repo == "" {
		repo = v.b.Repos.DefaultKey()
	}
	f := r.Str("dc_format")
	if file == "" {
		file = id + "." + f
		if f == "daisy" {
			file += ".zip"
		}
	}
	fmtName := ""
	if cfg := v.b.Repos.Get(repo); cfg != nil {
		fmtName = cfg.DownloadFmt[f]
	}
	if fmtName == "" {
		fmtName = rec.FullTitle(r)
	}
	if allowed {
		repoName := ""
		if cfg := v.b.Repos.Get(repo); cfg != nil {
			repoName = cfg.Name
		}
		tooltip = v.b.page(map[string]any{"repo": repoName, "fmt": v.b.downloadFormat(fmtName)}, "download", "link", "tooltip")
	}
	complete := v.b.page(map[string]any{"button": v.b.page(nil, "download", "button", "label")}, "download", "link", "complete", "tooltip")
	common := func(css string) htmlx.Attrs {
		a := htmlx.A("class", css, "data-forbid", forbid, "title", tooltip)
		a = append(a, dl...)
		return a.Set("data-complete-tooltip", complete)
	}
	failureSpan := htmlx.El("span", htmlx.A("aria-hidden", "true", "class", "failure hidden"))
	buttonLabel := v.b.page(nil, "download", "button", "label")
	if plain {
		a := htmlx.A("href", link)
		a = append(a, common(htmlx.Classes("download", failure))...)
		a = a.Set("role", "button").Set("download", file)
		return htmlx.El("div", htmlx.A("class", "retrieval"), htmlx.Join("\n", htmlx.El("a", a, htmlx.Text(file)), failureSpan))
	}
	probe := htmlx.A("path", link)
	probe = append(probe, common(htmlx.Classes("probe", failure))...)
	probe = probe.Set("data-path", "probe_"+strings.TrimPrefix(link, "probe_"))
	if strings.HasPrefix(link, "probe_") {
		probe = probe.Set("data-path", link)
	}
	progress := htmlx.El("img", htmlx.A(
		"class", "progress hidden",
		"title", v.b.page(nil, "download", "progress", "tooltip"),
		"alt", v.b.page(nil, "download", "progress", "image", "alt"),
		"role", "button",
		"src", v.b.Assets.Path(v.b.page(nil, "download", "progress", "image", "asset")),
	))
	btn := htmlx.A("aria-hidden", "true", "href", link)
	btn = append(btn, common(htmlx.Classes("button download", failure, "hidden"))...)
	btn = btn.Set("role", "button").Set("download", file).Set("tabindex", "-1")
	return htmlx.El("div", htmlx.A("class", "retrieval inline-popup"), htmlx.Join("\n",
		htmlx.El("span", probe, htmlx.Text(file)),
		progress,
		htmlx.El("a", btn, htmlx.Text(buttonLabel)),
		failureSpan,
	))
}

// fieldDisplay is SearchDecorator#list_field_value for a record field.
func (v *View) fieldDisplay(r *rec.Record, field string, value any, index int) any {
	switch field {
	case "dc_title":
		return v.titleAndLogo(r, index)
	case "emma_repositoryRecordId":
		if blankValue(value) {
			return nil
		}
		return v.sourceRecordLink(r)
	case "emma_retrievalLink":
		return v.retrievalLink(r)
	}
	if b, ok := value.(bool); ok {
		// A false value is blank (not rendered), as in Rails.
		if !b {
			return nil
		}
		return strconv.FormatBool(b)
	}
	return value
}
