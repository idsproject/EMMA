package manifest

import (
	"encoding/json"
	"slices"
	"time"
)

// Status values (en.emma.type.manifest_item).
const (
	StatusMissing  = "missing"
	StatusInvalid  = "invalid"
	StatusNameOnly = "name_only"
	StatusURLOnly  = "url_only"
	StatusComplete = "complete"
	StatusMinimal  = "minimal"
	StatusNoBib    = "no_bib"
	StatusNeedBib  = "need_bib"
	StatusMinBib   = "min_bib"
	StatusNoRem    = "no_rem"
	StatusNeedRem  = "need_rem"
	StatusMinRem   = "min_rem"
	StatusReady    = "ready"
	StatusUnsaved  = "unsaved"
)

// allStatus are the values of the status columns.
var allStatus = []string{
	StatusMissing, StatusInvalid, StatusNameOnly, StatusURLOnly, StatusComplete, StatusMinimal, StatusNoBib,
	StatusNeedBib, StatusMinBib, StatusNoRem, StatusNeedRem, StatusMinRem, StatusReady, StatusUnsaved,
}

// StatusReadyValues is ManifestItem::STATUS_READY.
var StatusReadyValues = map[string][]string{
	"file_status":  {StatusComplete, StatusNameOnly},
	"data_status":  {StatusComplete, StatusMinimal, StatusMinBib, StatusMinRem},
	"ready_status": {StatusComplete, StatusReady},
}

// StatusValidValues is ManifestItem::STATUS_VALID.
var StatusValidValues = map[string][]string{
	"file_status":  {StatusComplete, StatusNameOnly, StatusURLOnly},
	"data_status":  {StatusComplete, StatusMinimal, StatusMinBib, StatusMinRem},
	"ready_status": {StatusComplete, StatusReady},
}

// StatusOptions are the update_status! options (UPDATE_STATUS_OPT).
type StatusOptions struct {
	File, Data, Ready, Overwrite bool
}

// AllStatus updates every status (the update_status! defaults).
var AllStatus = StatusOptions{File: true, Data: true, Ready: true, Overwrite: true}

// Item is the field hash of a manifest item (ManifestItem#fields), with
// plain values as data.ItemValue returns them.
type Item = *Values

func str(v any) string {
	s, _ := v.(string)
	return s
}

// UpdateStatus is ManifestItem::StatusMethods#update_status! on a field
// hash; added are explicit status values (\*\*added).
func (n *Normalizer) UpdateStatus(item Item, opt StatusOptions, added Item) {
	oldFS, _ := item.Get("file_status")
	difFS, difDS := false, false
	if opt.File && (opt.Overwrite || blank(oldFS)) {
		v := n.EvaluateFileStatus(item, added)
		if difFS = v != str(oldFS); difFS {
			item.Set("file_status", v)
		}
	}
	oldDS, _ := item.Get("data_status")
	if opt.Data && (opt.Overwrite || blank(oldDS)) {
		v := n.EvaluateDataStatus(item, added)
		if difDS = v != str(oldDS); difDS {
			item.Set("data_status", v)
		}
	}
	oldRS, _ := item.Get("ready_status")
	if opt.Ready && (opt.Overwrite || blank(oldRS)) || (difFS && difDS) {
		item.Set("ready_status", n.EvaluateReadyStatus(item, added))
	}
}

func merged(item, added Item) Item {
	if added == nil || added.Len() == 0 {
		return item
	}
	m := item.Clone()
	for _, k := range added.Keys() {
		v, _ := added.Get(k)
		m.Set(k, v)
	}
	return m
}

// EvaluateReadyStatus is evaluate_ready_status.
func (n *Normalizer) EvaluateReadyStatus(item, added Item) string {
	if v, ok := added.Get("ready_status"); ok && !blank(v) {
		return str(v)
	}
	if Ready(merged(item, added)) {
		return StatusReady
	}
	return StatusMissing
}

// objectOf decodes a JSON column value to a map (nil when not an object).
func objectOf(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case *Values:
		m := map[string]any{}
		for _, k := range x.Keys() {
			m[k], _ = x.Get(k)
		}
		return m
	case json.RawMessage:
		var m map[string]any
		if json.Unmarshal(x, &m) == nil {
			return m
		}
	case []byte:
		var m map[string]any
		if json.Unmarshal(x, &m) == nil {
			return m
		}
	case string:
		if f, ok := NormalizeFile(x).(map[string]any); ok {
			return f
		}
	}
	return nil
}

// EvaluateFileStatus is evaluate_file_status.
func (n *Normalizer) EvaluateFileStatus(item, added Item) string {
	if v, ok := added.Get("file_status"); ok && !blank(v) {
		return str(v)
	}
	m := merged(item, added)
	fdv, _ := m.Get("file_data")
	fd := objectOf(fdv)
	for k, v := range fd {
		if blank(v) {
			delete(fd, k)
		}
	}
	errv, _ := m.Get("field_error")
	errs := objectOf(errv)
	switch {
	case len(fd) == 0:
		return StatusMissing
	case !blank(errs["file_data"]):
		return StatusInvalid
	case fd["url"] != nil:
		return StatusURLOnly
	case fd["name"] != nil:
		return StatusNameOnly
	case fd["storage"] != nil:
		return StatusComplete
	}
	return StatusInvalid
}

// EvaluateDataStatus is evaluate_data_status.
func (n *Normalizer) EvaluateDataStatus(item, added Item) string {
	if v, ok := added.Get("data_status"); ok && !blank(v) {
		return str(v)
	}
	m := merged(item, added)
	present := map[string]bool{}
	for _, k := range m.Keys() {
		if v, _ := m.Get(k); v != nil {
			present[k] = true
		}
	}
	errv, _ := m.Get("field_error")
	errs := objectOf(errv)
	delete(errs, "file_data")
	if len(errs) > 0 {
		return StatusInvalid
	}
	var remData, bibData, remReq, bibReq []string
	for _, f := range n.Cfg.Category("rem") {
		if present[f.Name] {
			remData = append(remData, f.Name)
		}
		if f.Required {
			remReq = append(remReq, f.Name)
		}
	}
	for _, f := range n.Cfg.Category("bib") {
		if present[f.Name] {
			bibData = append(bibData, f.Name)
		}
		if f.Required {
			bibReq = append(bibReq, f.Name)
		}
	}
	switch {
	case len(remData) == 0 && len(bibData) == 0:
		return StatusMissing
	case len(remData) == 0:
		return StatusNoRem
	case len(bibData) == 0:
		return StatusNoBib
	}
	adequateRem := subset(remReq, remData)
	adequateBib := subset(bibReq, bibData)
	completeRem := adequateRem && len(minus(remData, remReq)) > 0
	completeBib := adequateBib && len(minus(bibData, bibReq)) > 0
	switch {
	case completeRem && completeBib:
		return StatusComplete
	case completeRem && adequateBib:
		return StatusMinBib
	case adequateRem && completeBib:
		return StatusMinRem
	case adequateRem && adequateBib:
		return StatusMinimal
	case adequateRem:
		return StatusNeedBib
	}
	return StatusNeedRem
}

func subset(req, have []string) bool {
	for _, r := range req {
		if !slices.Contains(have, r) {
			return false
		}
	}
	return true
}

func minus(a, b []string) []string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func statusOK(item Item, column string) bool {
	v, _ := item.Get(column)
	return slices.Contains(StatusValidValues[column], str(v))
}

// FileOK is file_ok?.
func FileOK(item Item) bool { return statusOK(item, "file_status") }

// DataOK is data_ok?.
func DataOK(item Item) bool { return statusOK(item, "data_status") }

// Ready is ready?.
func Ready(item Item) bool { return FileOK(item) && DataOK(item) }

func timeOf(v any) (time.Time, bool) {
	t, ok := v.(time.Time)
	return t, ok && !t.IsZero()
}

// Initial is initial? (updated_at == created_at).
func Initial(item Item) bool {
	u, _ := item.Get("updated_at")
	c, _ := item.Get("created_at")
	ut, ok1 := timeOf(u)
	ct, ok2 := timeOf(c)
	return ok1 == ok2 && ut.Equal(ct)
}

// Unsaved is unsaved?.
func Unsaved(item Item) bool {
	if Initial(item) {
		return false
	}
	ls, _ := item.Get("last_saved")
	ua, _ := item.Get("updated_at")
	lt, ok := timeOf(ls)
	if !ok {
		return true
	}
	ut, ok := timeOf(ua)
	return ok && lt.Before(ut)
}

// FileData returns the decoded file_data of an item.
func FileData(item Item) map[string]any {
	v, _ := item.Get("file_data")
	return objectOf(v)
}

// PendingFileName is pending_file_name.
func PendingFileName(item Item) string { return str(FileData(item)["name"]) }

// PendingFileURL is pending_file_url.
func PendingFileURL(item Item) string { return str(FileData(item)["url"]) }

// FileLiteral is file_literal? (encoded file data).
func FileLiteral(item Item) bool { return !blank(FileData(item)["data"]) }

// FileUploadData is file_upload_data: the Shrine data of an uploaded
// file (unwrapping an :uploader hash), nil if none.
func FileUploadData(fd map[string]any) map[string]any {
	if u, ok := fd["uploader"].(map[string]any); ok {
		fd = u
	}
	if blank(fd["storage"]) {
		return nil
	}
	return fd
}

// FileUploaded is file_uploaded?.
func FileUploaded(item Item) bool { return FileUploadData(FileData(item)) != nil }

// FileNameType is file_name_type: the file name and its source (uploader,
// name, url, data).
func FileNameType(item Item) (string, string) {
	fd := FileData(item)
	if up := FileUploadData(fd); up != nil {
		if md, ok := up["metadata"].(map[string]any); ok {
			if fn := str(md["filename"]); fn != "" {
				return fn, "uploader"
			}
		}
	}
	if n := str(fd["name"]); n != "" {
		return n, "name"
	}
	if u := str(fd["url"]); u != "" {
		return u, "url"
	}
	if !blank(fd["data"]) {
		return "ENCODED", "data"
	}
	return "", ""
}

// InIndex is in_index? (last_indexed after last_saved).
func InIndex(item Item) bool {
	ls, _ := item.Get("last_saved")
	li, _ := item.Get("last_indexed")
	lt, ok1 := timeOf(ls)
	it, ok2 := timeOf(li)
	return ok1 && ok2 && it.After(lt)
}

// Submitted is submitted? (submission_id and last_submit after
// last_indexed).
func Submitted(item Item) bool {
	sid, _ := item.Get("submission_id")
	if blank(sid) {
		return false
	}
	lsub, _ := item.Get("last_submit")
	li, _ := item.Get("last_indexed")
	st, ok1 := timeOf(lsub)
	it, ok2 := timeOf(li)
	return ok1 && ok2 && st.After(it)
}

// StatusColumns is ManifestItem::STATUS_COLS (in update order).
var StatusColumns = []string{"file_status", "data_status", "ready_status"}
