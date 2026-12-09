package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/views/searchcall"
	"github.com/idsproject/emma/internal/web"
)

// SearchCallHandler translates SearchCallController with
// SearchCallConcern (administrators only).
type SearchCallHandler struct {
	*Deps
	views *searchcall.Builder
}

// NewSearchCallHandler returns the SearchCallController handler.
func NewSearchCallHandler(d *Deps) *SearchCallHandler {
	return &SearchCallHandler{Deps: d, views: searchcall.NewBuilder(d.Store)}
}

// Routes registers the SearchCallController routes (resources :search_call,
// only: %i[index show]).
func (h *SearchCallHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("index")).Get("/search_call", h.Index)
	r.With(page("show")).Get("/search_call/{id}", h.Show)
}

// prepare runs authenticate_admin! and authorize_resource (SearchCall).
func (h *SearchCallHandler) prepare(w http.ResponseWriter, r *http.Request) *auth.Identity {
	action := web.RouteOf(r).Action
	id := h.Guards.AuthenticateAdmin(w, r, action)
	if id == nil {
		return nil
	}
	if !id.Can(action, authz.ModelSubject(authz.SearchCall)) {
		h.accessDenied(w, r, authz.UnauthorizedMessage(h.Store, action, authz.SearchCall))
		return nil
	}
	return id
}

// rows adds the account names of the search call users.
func (h *SearchCallHandler) rows(r *http.Request, calls []data.SearchCall) []searchcall.Row {
	names := map[int64]string{}
	out := make([]searchcall.Row, 0, len(calls))
	for _, c := range calls {
		row := searchcall.Row{Call: c}
		if c.UserID != nil {
			name, ok := names[*c.UserID]
			if !ok {
				if u, err := h.Models.Users.Get(r.Context(), *c.UserID); err == nil && u != nil {
					name = u.Email
				}
				names[*c.UserID] = name
			}
			row.Account = name
		}
		out = append(out, row)
	}
	return out
}

// Index is SearchCallController#index (GET /search_call). The optional
// "like" parameter is matched as a substring of the JSON columns; "limit"
// and "offset" restrict the rows.
func (h *SearchCallHandler) Index(w http.ResponseWriter, r *http.Request) {
	format, ok := requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
	if !ok || h.prepare(w, r) == nil {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	calls, total, err := h.Models.SearchCalls.List(r.Context(), strings.TrimSpace(q.Get("like")), max(limit, 0), max(offset, 0))
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	switch format {
	case web.FormatJSON, web.FormatXML:
		list := make([]*rec.Map, 0, len(calls))
		for _, c := range calls {
			m := rec.NewMap()
			for _, kv := range searchcall.Attributes(c) {
				m.Set(kv[0].(string), kv[1])
			}
			list = append(list, m)
		}
		props := rec.NewMap().Set("total", int(total))
		body := rec.NewMap().Set("search_calls", rec.NewMap().Set("properties", props).Set("list", list))
		if format == web.FormatJSON {
			_ = web.JSON(w, http.StatusOK, body)
			return
		}
		_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+rec.MakeXML(body)))
		return
	}
	title := h.views.Title("index")
	opt := layout.Options{Title: h.views.Label("index"), Description: title}
	h.renderPage(w, r, http.StatusOK, opt, templ.Raw(string(h.views.Index(h.rows(r, calls), int(total), r.URL.Path))))
}

// Show is SearchCallController#show (GET /search_call/:id).
func (h *SearchCallHandler) Show(w http.ResponseWriter, r *http.Request) {
	format, ok := requireFormat(w, r, web.FormatHTML, web.FormatJSON, web.FormatXML)
	if !ok || h.prepare(w, r) == nil {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var call *data.SearchCall
	if err == nil {
		call, err = h.Models.SearchCalls.Find(r.Context(), id)
	}
	if err != nil {
		if errors.Is(err, data.ErrRecordNotFound) || call == nil {
			h.notFound(w, r, chi.URLParam(r, "id"))
			return
		}
		h.serverError(w, r, err)
		return
	}
	switch format {
	case web.FormatJSON, web.FormatXML:
		m := rec.NewMap()
		for _, kv := range searchcall.SearchParameters(*call) {
			m.Set(kv[0].(string), kv[1])
		}
		body := rec.NewMap().Set("search_call", m)
		if format == web.FormatJSON {
			_ = web.JSON(w, http.StatusOK, body)
			return
		}
		_ = web.XML(w, http.StatusOK, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+rec.MakeXML(body)))
		return
	}
	title := h.views.Title("show")
	opt := layout.Options{Title: h.views.Label("show") + " - " + title, Description: "Search: " + title}
	h.renderPage(w, r, http.StatusOK, opt, templ.Raw(string(h.views.Show(h.rows(r, []data.SearchCall{*call})[0]))))
}

// serverError logs err and answers 500.
func (h *SearchCallHandler) serverError(w http.ResponseWriter, r *http.Request, err error) {
	h.logger(r).Error("search call", "err", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// notFound answers ActiveRecord::RecordNotFound.
func (h *SearchCallHandler) notFound(w http.ResponseWriter, r *http.Request, id string) {
	msg := "Couldn't find SearchCall with 'id'=" + id
	if !htmlFormat(r) {
		errorBody(w, r, http.StatusNotFound, "error", msg)
		return
	}
	web.FlashOf(r).Now(web.FlashAlert, web.FlashText(msg))
	h.renderPage(w, r, http.StatusNotFound, layout.Options{Title: msg}, templ.Raw(""))
}
