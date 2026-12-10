package handler

import (
	"html/template"
	"net/http"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/views/htmlx"
	"github.com/idsproject/emma/internal/views/layout"
)

// HomePlaceholderHandler serves minimal /home/welcome and /home/dashboard
// pages so that the redirects of the earlier slices (after sign-in, a
// submission or an enrollment request) land on a usable page with its
// flash message.
//
// TODO(slice 8): replace with the HomeController translation (main,
// welcome and dashboard, with their JSON/XML formats and locale text).
type HomePlaceholderHandler struct {
	*Deps
}

// Routes registers the placeholder routes.
func (h *HomePlaceholderHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("welcome")).Get(paths.Welcome(), h.Welcome)
	r.With(page("dashboard")).Get(paths.Dashboard(), h.Dashboard)
}

// Welcome is the placeholder for HomeController#welcome (no sign-in).
func (h *HomePlaceholderHandler) Welcome(w http.ResponseWriter, r *http.Request) {
	h.placeholder(w, r, "welcome")
}

// Dashboard is the placeholder for HomeController#dashboard, which requires
// sign-in (before_action :authenticate_user!).
func (h *HomePlaceholderHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	if h.Guards.AuthenticateUser(w, r) == nil {
		return
	}
	h.placeholder(w, r, "dashboard")
}

// placeholder renders the page: the heading from the locale configuration
// (emma.page.home.action.<action>.title), a short text and links to the
// main areas.
func (h *HomePlaceholderHandler) placeholder(w http.ResponseWriter, r *http.Request, action string) {
	title, _ := h.Store.ConfigPageSection("home", "action", action)["title"].(string)
	links := []template.HTML{
		htmlx.El("li", nil, htmlx.El("a", htmlx.A("href", paths.SearchIndex()), htmlx.Text("Search"))),
		htmlx.El("li", nil, htmlx.El("a", htmlx.A("href", paths.UploadIndex()), htmlx.Text("Uploads"))),
		htmlx.El("li", nil, htmlx.El("a", htmlx.A("href", paths.AccountIndex()), htmlx.Text("Account"))),
	}
	body := htmlx.Join("\n",
		htmlx.El("h1", htmlx.A("class", "heading plain"), htmlx.Text(title)),
		htmlx.El("p", htmlx.A("class", "placeholder-text"),
			htmlx.Text("This page is being rebuilt. Use the links below to continue.")),
		htmlx.El("ul", htmlx.A("class", "placeholder-links"), htmlx.Join("\n", links...)),
	)
	h.renderPage(w, r, http.StatusOK, layout.Options{Title: title}, templ.Raw(string(body)))
}
