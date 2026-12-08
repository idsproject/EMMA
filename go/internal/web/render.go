package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Cache-Control values Rails emits.
const (
	// CacheDefault is Rails' default for dynamic responses.
	CacheDefault = "max-age=0, private, must-revalidate"
	// CacheNoCache is the result of `expires_now` (ParamsConcern#no_cache).
	CacheNoCache = "no-cache"
)

// NoCache sets Cache-Control as `expires_now` does.
func NoCache(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", CacheNoCache)
}

// NoCacheOnGet is `after_action :no_cache, if: :request_get?`.
func NoCacheOnGet(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			NoCache(w)
		}
		next.ServeHTTP(w, r)
	})
}

// DefaultCacheControl sets Rails' default Cache-Control unless a handler
// overrides it.
func DefaultCacheControl(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", CacheDefault)
		next.ServeHTTP(w, r)
	})
}

// EncodeJSON renders v the way ActiveSupport's JSON encoder does: compact,
// non-ASCII characters left as UTF-8, and "<", ">", "&" escaped as \u003c,
// \u003e, \u0026 (escape_html_entities_in_json).
func EncodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(true)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("json encode: %w", err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// JSON writes `render json: v, status: status`.
func JSON(w http.ResponseWriter, status int, v any) error {
	b, err := EncodeJSON(v)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", ContentType(FormatJSON))
	w.WriteHeader(status)
	_, err = w.Write(b)
	return err
}

// XML writes an XML document produced by a builder-style template.
func XML(w http.ResponseWriter, status int, doc []byte) error {
	w.Header().Set("Content-Type", ContentType(FormatXML))
	w.WriteHeader(status)
	_, err := w.Write(doc)
	return err
}

// NotAcceptable answers a request whose format the action does not offer
// (ActionController::UnknownFormat).
func NotAcceptable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", ContentType(FormatHTML))
	w.WriteHeader(http.StatusNotAcceptable)
}

// OrderedMap is a JSON object that keeps insertion order, as Ruby hashes do.
type OrderedMap struct {
	keys   []string
	values map[string]any
}

// NewOrderedMap returns an empty OrderedMap.
func NewOrderedMap() *OrderedMap {
	return &OrderedMap{values: map[string]any{}}
}

// Set adds or replaces a key, keeping the original position on replace.
func (m *OrderedMap) Set(key string, value any) *OrderedMap {
	if _, ok := m.values[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.values[key] = value
	return m
}

// Get returns the value for key.
func (m *OrderedMap) Get(key string) (any, bool) {
	v, ok := m.values[key]
	return v, ok
}

// Keys returns the keys in insertion order.
func (m *OrderedMap) Keys() []string {
	return append([]string(nil), m.keys...)
}

// Len returns the number of entries.
func (m *OrderedMap) Len() int {
	return len(m.keys)
}

// MarshalJSON implements json.Marshaler.
func (m *OrderedMap) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range m.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := EncodeJSON(k)
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		vb, err := EncodeJSON(m.values[k])
		if err != nil {
			return nil, err
		}
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// XMLBuilder writes documents shaped like Ruby Builder::XmlMarkup output
// with two-space indentation (as produced by *.xml.builder views).
type XMLBuilder struct {
	buf   bytes.Buffer
	depth int
}

// NewXMLBuilder starts a document with `xml.instruct!`.
func NewXMLBuilder() *XMLBuilder {
	b := &XMLBuilder{}
	b.buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	return b
}

// Open starts an element containing child elements.
func (b *XMLBuilder) Open(name string) {
	b.indent()
	b.buf.WriteString("<" + name + ">\n")
	b.depth++
}

// Close ends the innermost element opened with Open.
func (b *XMLBuilder) Close(name string) {
	b.depth--
	b.indent()
	b.buf.WriteString("</" + name + ">\n")
}

// Tag writes `xml.tag!(name, value)`.
func (b *XMLBuilder) Tag(name string, value any) {
	b.indent()
	b.buf.WriteString("<" + name + ">" + xmlTextEscaper.Replace(fmt.Sprint(value)) + "</" + name + ">\n")
}

// Raw appends unindented markup (Builder's `xml << string`).
func (b *XMLBuilder) Raw(s string) {
	b.buf.WriteString(s)
}

// XMLText escapes text content as Builder does.
func XMLText(s string) string {
	return xmlTextEscaper.Replace(s)
}

// xmlTextEscaper escapes text content as Builder does (&, <, >).
var xmlTextEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func (b *XMLBuilder) indent() {
	b.buf.WriteString(strings.Repeat("  ", b.depth))
}

// Bytes returns the document.
func (b *XMLBuilder) Bytes() []byte {
	return b.buf.Bytes()
}
