package handler

import (
	"net/http"
	"strconv"

	"github.com/idsproject/emma/internal/index/schema"
)

func documentKey(i int) string {
	return "document-" + strconv.Itoa(i+1)
}

// PutRecords handles PUT /records (IngestService#put_records): inserts or
// updates metadata records. A record is created if none exists for the
// emma_repository, emma_repositoryRecordId, dc_format and (optionally)
// emma_formatVersion; otherwise the existing record is replaced.
//
// 202 (empty body) when every item was accepted; 207 when some items were
// rejected and 400 when all were, with a body of
// {"document-N": [" : 'FIELD' is a required property", "FIELD,N : MESSAGE"]}
// for each rejected (1-based) item, as IngestService::Error parses it.
func (h *Handler) PutRecords(w http.ResponseWriter, r *http.Request) {
	list, err := readList(w, r)
	if err != nil {
		h.badBody(w, r, "PutRecords/readList", err)
		return
	}
	var records []schema.Record
	var failed []errorEntry
	for i, raw := range list {
		rec, errs := schema.ParseIngestion(raw, h.Enums)
		if len(errs) > 0 {
			failed = append(failed, errorEntry{key: documentKey(i), msgs: errs})
			continue
		}
		records = append(records, *rec)
	}
	if len(records) > 0 {
		if err := h.Backend.Upsert(r.Context(), records); err != nil {
			h.fail(w, r, "PutRecords/Upsert", http.StatusInternalServerError, "record update failed", err)
			return
		}
	}
	h.logger(r).Info("put records", "accepted", len(records), "rejected", len(failed))
	switch {
	case len(failed) == 0:
		accepted(w)
	case len(records) == 0:
		_ = writeErrors(w, http.StatusBadRequest, failed)
	default:
		_ = writeErrors(w, http.StatusMultiStatus, failed)
	}
}

// parseIdentifiers validates an identifier list, returning the valid
// identifiers with their positions and the error entries of invalid ones.
func (h *Handler) parseIdentifiers(w http.ResponseWriter, r *http.Request, callPath string) ([]schema.Identifier, []errorEntry, bool) {
	list, err := readList(w, r)
	if err != nil {
		h.badBody(w, r, callPath, err)
		return nil, nil, false
	}
	var ids []schema.Identifier
	var failed []errorEntry
	for i, raw := range list {
		id, errs := schema.ParseIdentifier(raw, h.Enums)
		if len(errs) > 0 {
			failed = append(failed, errorEntry{key: documentKey(i), msgs: errs})
			continue
		}
		ids = append(ids, id)
	}
	return ids, failed, true
}

// DeleteRecords handles POST /recordDeletes (IngestService#delete_records):
// removes the identified records.
//
// Deletion is idempotent: an identifier that matches no record counts as
// deleted ("Document not found" is only logged), because the Rails client
// raises on any 207 reply before its IGNORED_REMOVE_ERRORS filter applies
// (maintainer decision). 202 (empty body) when every identifier was valid;
// 207 with {"document-N": [...]} for invalid identifiers; 400 when none was
// valid.
func (h *Handler) DeleteRecords(w http.ResponseWriter, r *http.Request) {
	ids, failed, ok := h.parseIdentifiers(w, r, "DeleteRecords/readList")
	if !ok {
		return
	}
	if len(ids) == 0 {
		_ = writeErrors(w, http.StatusBadRequest, failed)
		return
	}
	found, err := h.Backend.Delete(r.Context(), ids)
	if err != nil {
		h.fail(w, r, "DeleteRecords/Delete", http.StatusInternalServerError, "record deletion failed", err)
		return
	}
	var missing []string
	for i, ok := range found {
		if !ok {
			missing = append(missing, ids[i].Key())
		}
	}
	h.logger(r).Info("delete records", "deleted", len(ids)-len(missing), "invalid", len(failed))
	if len(missing) > 0 {
		h.logger(r).Info("delete records: "+DocumentNotFound, "identifiers", missing)
	}
	if len(failed) == 0 {
		accepted(w)
		return
	}
	_ = writeErrors(w, http.StatusMultiStatus, failed)
}

// GetRecords handles POST /recordGets (IngestService#get_records): 200 with
// a JSON array of the identified metadata records in request order
// (identifiers that match nothing are skipped); 400 when an identifier is
// invalid.
func (h *Handler) GetRecords(w http.ResponseWriter, r *http.Request) {
	ids, failed, ok := h.parseIdentifiers(w, r, "GetRecords/readList")
	if !ok {
		return
	}
	if len(failed) > 0 {
		_ = writeErrors(w, http.StatusBadRequest, failed)
		return
	}
	recs, err := h.Backend.Get(r.Context(), ids)
	if err != nil {
		h.fail(w, r, "GetRecords/Get", http.StatusInternalServerError, "record retrieval failed", err)
		return
	}
	if err := writeJSON(w, http.StatusOK, recs); err != nil {
		h.logger(r).Error("GetRecords/writeJSON", "err", err)
	}
}
