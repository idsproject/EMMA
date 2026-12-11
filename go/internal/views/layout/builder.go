package layout

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/alexedwards/scs/v2"

	"github.com/idsproject/emma/internal/assets"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/runstate"
	"github.com/idsproject/emma/internal/session"
	"github.com/idsproject/emma/internal/web"
)

// Viewer is the signed-in user as the layout needs it. Slice 2 (Auth)
// supplies it through [Builder.CurrentUser]; until then every request is
// signed out.
type Viewer struct {
	Name          string
	Administrator bool
	Developer     bool
}

// Builder computes the layout view model for a request.
type Builder struct {
	Store    *i18n.Store
	Config   *config.Config
	Assets   *assets.Assets
	CSRF     web.CSRF
	Sessions *scs.SessionManager
	RunState *runstate.Holder

	// CurrentUser returns the signed-in user, or nil.
	CurrentUser func(r *http.Request) *Viewer
}

// Options are the per-page settings a view supplies (the values the Rails
// views set with set_page_meta_title, set_page_description, etc.).
type Options struct {
	Title       string
	Description string
	// Modal selects the modal (<iframe>) layout.
	Modal bool
	// PageControls are the controller/action page controls
	// (layouts/_page_controls), if any.
	PageControls *PageControls
	// Scripts are external scripts added to <head> (async, deferred), as
	// HeadHelper#append_page_javascripts does (the reCAPTCHA API script).
	Scripts []string
	// Search is the header search bar and filters (layouts/_search).
	Search template.HTML
	// SkipNav are entries appended to the skip-navigation menu
	// (LayoutHelper::SkipNav#skip_nav_append).
	SkipNav []Link
	// BodyClasses are classes appended to the page classes
	// (LayoutHelper::PageClasses#append_page_classes).
	BodyClasses []string
	// Modals are page modal popups (the lookup and submission monitor
	// dialogs), rendered after the footer.
	Modals template.HTML
}

// Build returns the page model for content rendered within the layout.
func (b *Builder) Build(r *http.Request, opt Options, content templ.Component) *Page {
	rt := web.RouteOf(r)
	var user *Viewer
	if b.CurrentUser != nil {
		user = b.CurrentUser(r)
	}
	t := func(path ...string) string { return b.Store.ConfigTerm(nil, path...) }
	page := &Page{
		Lang:    i18n.DefaultLocale,
		Modal:   opt.Modal,
		Content: content,
		Modals:  opt.Modals,
	}
	debug := b.sessionDebug(r, user)
	extra := []string{}
	if debug && !opt.Modal {
		extra = append(extra, "debug")
	}
	page.BodyClasses = PageClasses(rt, opt.Modal, append(opt.BodyClasses, extra...)...)
	page.Head = b.head(r, opt, user)
	page.Flash = b.flash(r, opt.Modal)
	if opt.Modal {
		return page
	}
	page.FirstOperation = b.Sessions == nil || b.Sessions.Get(r.Context(), session.KeyTime) == nil
	page.Banner = b.banner(user)
	page.NavLinks = b.navLinks(r, user)
	if b.showDevControls(r, user) {
		page.DevControls = b.devControls(r, rt, debug)
	}
	page.Footer = b.footer()
	if opt.PageControls != nil && len(opt.PageControls.Links) > 0 {
		pc := *opt.PageControls
		if pc.LabelID == "" {
			pc.LabelID = randomID("page-controls")
		}
		page.PageControls = &pc
	}
	if debug {
		page.Debug = b.debugSection(r)
	}
	page.ScrollTitle = t("scroll_to_top", "top", "tooltip")
	page.ScrollSymbol = "▲"
	page.SkipNav = SkipNav{
		Label: strings.TrimSuffix(t("layout", "skip_nav", "label"), ":") + ":",
	}
	page.SkipNav.Links = append(page.SkipNav.Links, Link{Label: t("layout", "skip_nav", "main"), Href: "#main", Classes: "skip-nav-link"})
	if page.PageControls != nil {
		// LayoutHelper::PageControls#render_page_controls (skip_nav_prepend).
		page.SkipNav.Links = append(page.SkipNav.Links, Link{
			Label: page.PageControls.Label, Href: "#" + page.PageControls.Anchor, Classes: "skip-nav-link",
		})
	}
	page.SkipNav.Links = append(page.SkipNav.Links, opt.SkipNav...)
	page.Search = opt.Search
	page.Analytics = b.analytics()
	return page
}

func (b *Builder) head(r *http.Request, opt Options, user *Viewer) Head {
	cfg := b.Store
	title := opt.Title
	if opt.Modal {
		title = "Modal Dialog"
	}
	h := Head{
		Title: MetaTitle(title,
			cfg.ConfigPageString(nil, "head", "title", "prefix"),
			cfg.ConfigPageString(nil, "head", "title", "suffix")),
		Favicon: b.Assets.Path(cfg.ConfigPageString(nil, "head", "favicon", "asset")),
		AppCSS:  b.Assets.Path("application.css"),
		AppJS:   b.Assets.Path("application.js"),
	}
	if opt.Description != "" {
		h.Description = MetaDescription(opt.Description, cfg.ConfigPageString(nil, "head", "description", "prefix"))
	}
	if list, ok := cfg.ConfigPage(nil, "head", "stylesheets").([]any); ok {
		for _, s := range list {
			if str, ok := s.(string); ok && str != "" {
				h.Stylesheets = append(h.Stylesheets, str)
			}
		}
	}
	if !opt.Modal {
		h.CSRFParam = web.CSRFParam
		h.CSRFToken = b.CSRF.Token(r)
	}
	h.AssetsScript = b.assetOverrides(r, user, opt.Modal)
	h.Scripts = opt.Scripts
	return h
}

// assetOverrides renders `window.ASSET_OVERRIDES = {...}`
// (HeadHelper::Scripts#page_script_settings).
func (b *Builder) assetOverrides(r *http.Request, user *Viewer, modal bool) string {
	railsEnv := "production"
	if b.Config.EmmaTestSignIn {
		railsEnv = "test"
	}
	settings := web.NewOrderedMap().
		Set("RAILS_ENV", railsEnv).
		Set("DEPLOYED", b.Config.Deployed).
		Set("SEARCH_ANALYSIS", railsEnv != "test").
		Set("APP_DEBUG", !b.Config.Deployed && railsEnv != "test")
	if !modal && b.Sessions != nil {
		settings.Set("SESSION_ID", SessionPublicID(b.Sessions.Token(r.Context())))
	}
	overrides := web.NewOrderedMap().
		Set("OverrideScriptSettings", settings).
		Set("Image_placeholder_asset", b.Assets.Path("loading-balls.gif"))
	js, err := web.EncodeJSON(overrides)
	if err != nil {
		js = []byte("{}")
	}
	return "window.ASSET_OVERRIDES = " + string(js) + ";"
}

func (b *Builder) flash(r *http.Request, modal bool) FlashView {
	f := web.FlashOf(r)
	forceInline := modal
	if !modal && !f.Present() && b.RunState != nil && b.RunState.Unavailable() {
		f.Now(web.FlashAlert, b.RunState.Current().Text())
		forceInline = true
	}
	classes := []string{"flash-messages"}
	if forceInline {
		classes = append(classes, "inline")
	}
	view := FlashView{Classes: strings.Join(classes, " "), CloserLabel: b.Store.ConfigTerm(nil, "popup", "close", "label")}
	for _, typ := range web.FlashTypes {
		for _, msg := range f.Messages(typ) {
			// Flash messages are application-generated and may carry markup
			// (flash_alert/flash_notice produce HTML-safe strings).
			view.Messages = append(view.Messages, FlashMessage{Type: typ, Text: template.HTML(msg)}) //nolint:gosec // application messages
		}
	}
	return view
}

func (b *Builder) banner(user *Viewer) Banner {
	s := b.Store
	tip := s.ConfigPageString(nil, "logo", "link", "label")
	bn := Banner{
		LogoHref: paths.Root(),
		LogoTip:  tip,
		LogoSrc:  b.Assets.Path(s.ConfigPageString(nil, "logo", "image", "asset")),
		LogoAlt:  tip,
		Tagline:  s.T("emma.application.tagline", nil),
		Notice:   b.notice(),
	}
	if user != nil {
		bn.UserName = user.Name
		bn.SignedIn = true
		bn.SessionLink = Link{
			Label:   s.ConfigPageString(nil, "user_sessions", "destroy", "label"),
			Href:    paths.DestroyUserSession(),
			Title:   s.ConfigPageString(nil, "user_sessions", "destroy", "tooltip"),
			Classes: "session-link session-logout",
			Method:  "delete",
		}
	} else {
		bn.HelpPopup = b.helpPopup("sign_in", true)
		bn.SessionLink = Link{
			Label:   s.ConfigPageString(nil, "user_sessions", "new", "label"),
			Href:    paths.NewUserSession(),
			Title:   s.ConfigPageString(nil, "user_sessions", "new", "tooltip"),
			Classes: "session-link session-login",
		}
	}
	bn.UserTip = s.ConfigPageString(map[string]any{"user": bn.UserName}, "user", "tooltip")
	return bn
}

// notice is the non-production deployment notice of layouts/_banner. (The
// Rails banner currently shows UVA's service shutdown notice instead; that
// notice does not apply to the IDS Network relaunch and is not reproduced.)
func (b *Builder) notice() *Notice {
	if b.Config.IsProduction() {
		return nil
	}
	d := b.Config.Deployment
	return &Notice{
		Title:    strings.ToUpper(d[:1]) + d[1:] + " system",
		Text:     "This system is for development and deployment staging.",
		Before:   "Switch to the ",
		LinkText: "production EMMA system",
		LinkHref: b.Config.ProductionURL,
		After:    ".",
	}
}

// HelpPopup is HelpHelper#help_popup for a page heading: the help topic of
// the page (e.g. "account") and the sub-topic (the action), which selects
// the help section (data-topic "<topic>_<sub>_help").
func (b *Builder) HelpPopup(topic, sub string) *HelpPopup {
	h := b.helpPopup(topic, false)
	if sub != "" {
		h.Topic = topic + "_" + sub + "_help"
	}
	return h
}

// helpPopup is HelpHelper#help_popup for a topic.
func (b *Builder) helpPopup(topic string, leftGrab bool) *HelpPopup {
	s := b.Store
	names := map[string]any{"topic": topic, "Topic": topic}
	if v, ok := s.Lookup("emma.help.topic." + topic + ".topic"); ok {
		names["topic"] = v
	}
	if v, ok := s.Lookup("emma.help.topic." + topic + ".Topic"); ok {
		names["Topic"] = v
	}
	tooltip := ""
	if v, ok := s.Lookup("emma.help.topic." + topic + ".tooltip"); ok {
		if str, ok := v.(string); ok {
			tooltip = i18n.Interpolate(str, names)
		}
	}
	id := randomID("help-" + topic)
	attr, _ := json.Marshal(map[string]string{"id": id})
	return &HelpPopup{
		ID:          id,
		ToggleTitle: tooltip,
		Symbol:      "❔",
		PanelLabel:  s.ConfigTerm(nil, "help", "contents"),
		CloseTitle:  s.ConfigTerm(nil, "popup", "close", "tooltip"),
		CloseIcon:   s.ConfigTerm(nil, "popup", "close", "icon"),
		CloseLabel:  s.ConfigTerm(nil, "popup", "close", "label"),
		Path:        paths.Help(topic) + "?modal=true",
		AttrJSON:    string(attr),
		Topic:       topic + "_help",
		Placeholder: s.ConfigTerm(nil, "help", "placeholder"),
		LeftGrab:    leftGrab,
	}
}

func stringList(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, e := range list {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// navLinks is LayoutHelper::NavBar#nav_bar_links.
func (b *Builder) navLinks(r *http.Request, user *Viewer) []NavLink {
	s := b.Store
	navCfg := s.ConfigPageSection("nav_bar")
	controllers := stringList(navCfg["controllers"])
	primary := map[string]bool{}
	for _, c := range stringList(navCfg["primary"]) {
		primary[c] = true
	}
	if b.Config.IsProduction() {
		for _, c := range stringList(navCfg["unreleased"]) {
			delete(primary, c)
		}
	}
	dashboard := s.ConfigPageSection("home", "dashboard")

	currPath := r.URL.Path
	basePath := currPath
	if i := strings.Index(strings.TrimPrefix(currPath, "/"), "/"); i >= 0 {
		basePath = currPath[:i+1]
	}
	q := r.URL.Query()
	q.Del("limit")
	if enc := q.Encode(); enc != "" {
		currPath += "?" + enc
	}

	out := make([]NavLink, 0, len(controllers))
	init := true
	for _, ctrl := range controllers {
		var path, label, tip string
		var base, hidden bool
		if ctrl == "home" {
			path = paths.Dashboard()
			base = basePath == "/account"
			label, _ = dashboard["label"].(string)
			tip, _ = dashboard["tooltip"].(string)
			hidden = user == nil
		} else {
			path = paths.ControllerIndex(ctrl)
			base = basePath == path
			label = s.ConfigPageString(nil, ctrl, "label")
			if label == "" {
				label = strings.ToUpper(ctrl[:1]) + ctrl[1:]
			}
			tip = s.ConfigPageString(nil, ctrl, "tooltip")
			switch ctrl {
			case "org":
				hidden = user == nil
			case "sys", "enrollment":
				hidden = user == nil || !user.Administrator
			}
		}
		current := path == currPath
		var classes []string
		if !primary[ctrl] {
			classes = append(classes, "secondary")
		}
		if current || base {
			classes = append(classes, "active")
		}
		if current {
			classes = append(classes, "disabled")
			tip = strings.TrimSpace(tip + "\n(" + s.ConfigTerm(nil, "layout", "nav_bar", "current_page") + ")")
		}
		if hidden {
			classes = append(classes, "hidden")
		}
		sep := append(append([]string{}, classes...), "separator")
		if init {
			sep = append(sep, "hidden")
		}
		link := Link{Label: label, Title: tip, Classes: strings.Join(classes, " "), Hidden: hidden}
		if !current {
			link.Href = path
		}
		out = append(out, NavLink{
			Link:             link,
			SeparatorClasses: strings.Join(sep, " "),
			SeparatorHidden:  hidden || init,
			Current:          current,
		})
		if !hidden {
			init = false
		}
	}
	return out
}

// showDevControls is LayoutHelper::DevControls#show_dev_controls?.
func (b *Builder) showDevControls(r *http.Request, user *Viewer) bool {
	developer := user != nil && user.Developer
	if !developer && b.Config.Deployed {
		return false
	}
	if b.Sessions == nil {
		return true
	}
	v, ok := b.Sessions.Get(r.Context(), session.KeyDevControls).(bool)
	return !ok || v
}

// controllerDebug is SessionDebugHelper#session_debug?(controller)
// ("app.<controller>.debug", off by default).
func (b *Builder) controllerDebug(r *http.Request, ctrl string) bool {
	if b.Sessions == nil {
		return false
	}
	v, _ := b.Sessions.Get(r.Context(), "app."+ctrl+".debug").(bool)
	return v
}

// sessionDebug is SessionDebugHelper#session_debug? (debugging off by
// default).
func (b *Builder) sessionDebug(r *http.Request, user *Viewer) bool {
	if b.Sessions == nil {
		return false
	}
	developer := user != nil && user.Developer
	if b.Config.Deployed && !developer {
		return false
	}
	v, _ := b.Sessions.Get(r.Context(), session.KeyDebug).(bool)
	return v
}

func (b *Builder) devControls(r *http.Request, rt web.Route, debug bool) *DevControls {
	s := b.Store
	label := s.ConfigPageString(nil, rt.Controller, "dev_controls", "label")
	if label == "" {
		label = "DEV"
	}
	hide := s.ConfigTermSection("dev", "hide_dev_controls")
	hideTip := strings.Join(stringList(i18n.DeepInterpolate(hide["tooltip"], map[string]any{"param": "dev_controls"})), "\n")
	hideLabel, _ := hide["label"].(string)

	on, off := s.ConfigTerm(nil, "_on"), s.ConfigTerm(nil, "_off")
	state, next := strings.ToUpper(off), on
	if debug {
		state, next = strings.ToUpper(on), off
	}
	toggleLabel := s.ConfigTerm(map[string]any{"state": state}, "dev", "toggle_debug", "label")
	toggleTip := s.ConfigTerm(map[string]any{"state": next}, "dev", "toggle_debug", "tooltip")

	controls := []Link{
		{Label: hideLabel, Title: hideTip, Href: withQuery(r, "dev_controls", "false"), Classes: "control"},
		{Label: toggleLabel, Title: toggleTip, Href: withQuery(r, "app.debug", strconv.FormatBool(!debug)), Classes: "control"},
	}
	// LayoutHelper::DevControls#dev_toggle_controller_debug
	// (ParamsConcern::SPECIAL_DEBUG_CONTROLLERS).
	if rt.Controller == "search" {
		param := "app.search.debug"
		cdebug := b.controllerDebug(r, rt.Controller)
		state, next := strings.ToUpper(off), on
		if cdebug {
			state, next = strings.ToUpper(on), off
		}
		args := map[string]any{"state": state, "ctrlr": "Search"}
		controls = append(controls, Link{
			Label:   s.ConfigTerm(args, "dev", "toggle_debug", "ctrlr_label"),
			Title:   s.ConfigTerm(map[string]any{"state": next, "ctrlr": "Search"}, "dev", "toggle_debug", "tooltip"),
			Href:    withQuery(r, param, strconv.FormatBool(!cdebug)),
			Classes: "control",
		})
	}
	return &DevControls{
		LabelID:  randomID("dev-controls"),
		Label:    label,
		Controls: controls,
	}
}

// footer is LayoutHelper::Footer#footer_items. The project website entry
// points at PROJECT_SITE_URL (section 4f) and is omitted while unset; the
// contact entry is CONTACT_EMAIL (the locale value is a UVA address).
func (b *Builder) footer() []FooterItem {
	s := b.Store
	var items []FooterItem
	for _, key := range []string{"website", "contact", "version"} {
		entry, ok := s.ConfigPageSection("foot")[key].(map[string]any)
		if !ok {
			continue
		}
		label, _ := entry["label"].(string)
		if label == "" {
			label = strings.ToUpper(key[:1]) + key[1:]
		}
		item := FooterItem{Key: label, Label: label + ":"}
		link, _ := entry["link"].(string)
		content, _ := entry["content"].(string)
		switch {
		case key == "website":
			if b.Config.ProjectSiteURL == "" {
				continue
			}
			item.Link = &Link{
				Label: b.Config.ProjectSiteURL, Href: b.Config.ProjectSiteURL, External: true,
				Title: "(" + s.ConfigTerm(nil, "link", "new_tab") + ")",
			}
		case key == "contact":
			if b.Config.ContactEmail == "" {
				continue
			}
			item.Link = &Link{Label: b.Config.ContactEmail, Href: "mailto:" + b.Config.ContactEmail}
		case link != "" && strings.Contains(link, "@"):
			item.Link = &Link{Label: link, Href: "mailto:" + link}
		case link != "":
			item.Link = &Link{Label: link, Href: link, External: true,
				Title: "(" + s.ConfigTerm(nil, "link", "new_tab") + ")"}
		case strings.EqualFold(content, "BUILD_VERSION"):
			item.Content = b.Config.BuildVersion
		default:
			item.Content = content
		}
		items = append(items, item)
	}
	cols := 2
	rows := (len(items) + cols - 1) / cols
	for i := range items {
		row, col := i/cols+1, i%cols+1
		cls := []string{"entry", fmt.Sprintf("row-%d", row), fmt.Sprintf("col-%d", col)}
		if row == 1 {
			cls = append(cls, "row-first")
		}
		if col == 1 {
			cls = append(cls, "col-first")
		}
		if row == rows {
			cls = append(cls, "row-last")
		}
		if col == cols {
			cls = append(cls, "col-last")
		}
		items[i].Classes = strings.Join(cls, " ")
	}
	return items
}

// debugSection is layouts/_debug: the restore-availability link and the
// session/client debug tables.
func (b *Builder) debugSection(r *http.Request) *Debug {
	d := &Debug{}
	if !runstate.STATIC && b.RunState != nil && !b.RunState.Current().IsAvailable() {
		d.RestoreAvailability = &Link{
			Label:   b.Store.ConfigPageString(nil, "health", "run_state", "restore"),
			Href:    paths.SetRunStateHealth() + "?state=available",
			Classes: "restore-availability",
			Method:  "put",
		}
	}
	if b.Sessions != nil {
		d.Session = append(d.Session, DebugRow{Key: "SESSION", Value: "VALUE"})
		for _, k := range b.Sessions.Keys(r.Context()) {
			if k == session.KeyCSRFToken {
				continue
			}
			v, _ := json.Marshal(b.Sessions.Get(r.Context(), k))
			d.Session = append(d.Session, DebugRow{Key: k, Value: string(v)})
		}
	}
	if b.Config.Env.Bool("SESSION_DEBUG_DATA_ATTR", false) || b.Config.Env.Bool("SESSION_DEBUG_CSS_CLASS", false) {
		d.Client = append(d.Client, DebugRow{Key: "CLIENT", Value: "VALUE"})
		if b.Config.Env.Bool("SESSION_DEBUG_DATA_ATTR", false) {
			d.Client = append(d.Client, DebugRow{Key: "data-*"})
		}
		if b.Config.Env.Bool("SESSION_DEBUG_CSS_CLASS", false) {
			d.Client = append(d.Client, DebugRow{Key: "class"})
		}
	}
	return d
}

// analytics returns the Matomo settings when analytics are enabled (Matomo
// .enabled?). The Rails defaults point at UVA's Matomo server; to avoid
// sending IDS Network usage data there, analytics also require
// ANALYTICS_HOST to be set explicitly in the environment.
func (b *Builder) analytics() *Analytics {
	ev := b.Config.Env
	setting, _ := ev.Get("ANALYTICS_ENABLED")
	enabled := setting == true
	if b.Config.Deployed {
		enabled = setting != false
	}
	host := ev.EnvString("ANALYTICS_HOST")
	if !enabled || host == "" || b.Config.EmmaTestSignIn {
		return nil
	}
	root := host
	if !strings.HasPrefix(root, "http") {
		root = "https://" + root
	}
	root = strings.TrimSuffix(root, "/")
	site := ev.String("ANALYTICS_SITE")
	if site == "" {
		site = "53"
		if b.Config.IsProduction() {
			site = "52"
		}
	}
	tracker := root + "/matomo.php"
	return &Analytics{
		TrackerURL: tracker,
		ScriptURL:  root + "/matomo.js",
		Site:       site,
		NoJSImage:  tracker + "?idSite=" + site + "&rec=1",
	}
}
