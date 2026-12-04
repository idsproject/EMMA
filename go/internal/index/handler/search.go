package handler

import (
	"errors"
	"net/http"

	"github.com/idsproject/emma/internal/index/search"
)

// Search handles GET /search (SearchService::Action::Records#get_records).
//
// 200 with a JSON array of metadata records matching the search criteria
// (an empty array when nothing matches); 400 with the error envelope for a
// bad query parameter.
func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	q, err := search.ParseQuery(r.URL.Query(), h.Enums)
	if err != nil {
		h.fail(w, r, "Search/ParseQuery", http.StatusBadRequest, err.Error(), err)
		return
	}
	recs, err := h.Backend.Search(r.Context(), q)
	if err != nil {
		h.fail(w, r, "Search/Backend", http.StatusInternalServerError, "search failed", err)
		return
	}
	if err := writeJSON(w, http.StatusOK, recs); err != nil {
		h.logger(r).Error("Search/writeJSON", "err", err)
	}
}

// badBody reports an unusable Ingest API body with 400.
func (h *Handler) badBody(w http.ResponseWriter, r *http.Request, callPath string, err error) {
	status := http.StatusBadRequest
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		status = http.StatusRequestEntityTooLarge
	}
	h.fail(w, r, callPath, status, err.Error(), err)
}
