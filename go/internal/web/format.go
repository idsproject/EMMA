package web

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Format symbols, as Rails names MIME types.
const (
	FormatHTML = "html"
	FormatJSON = "json"
	FormatXML  = "xml"
	FormatJS   = "js"
	FormatText = "text"
	FormatAny  = "any" // "*/*"
)

// mimeSymbols maps MIME types to Rails format symbols (Mime::Type defaults
// plus config/initializers/mime_types.rb).
var mimeSymbols = map[string]string{
	"text/html":                    FormatHTML,
	"application/xhtml+xml":        FormatHTML,
	"text/plain":                   FormatText,
	"text/javascript":              FormatJS,
	"application/javascript":       FormatJS,
	"application/x-javascript":     FormatJS,
	"text/css":                     "css",
	"text/calendar":                "ics",
	"text/csv":                     "csv",
	"text/vcard":                   "vcf",
	"text/vtt":                     "vtt",
	"image/png":                    "png",
	"image/jpeg":                   "jpeg",
	"image/gif":                    "gif",
	"image/bmp":                    "bmp",
	"image/tiff":                   "tiff",
	"image/svg+xml":                "svg",
	"image/webp":                   "webp",
	"video/mpeg":                   "mpeg",
	"audio/mpeg":                   "mp3",
	"audio/ogg":                    "ogg",
	"audio/aac":                    "m4a",
	"video/webm":                   "webm",
	"video/mp4":                    "mp4",
	"font/otf":                     "otf",
	"font/ttf":                     "ttf",
	"font/woff":                    "woff",
	"font/woff2":                   "woff2",
	"application/xml":              FormatXML,
	"text/xml":                     FormatXML,
	"application/x-xml":            FormatXML,
	"application/rss+xml":          "rss",
	"application/atom+xml":         "atom",
	"application/x-yaml":           "yaml",
	"text/yaml":                    "yaml",
	"application/json":             FormatJSON,
	"text/x-json":                  FormatJSON,
	"application/jsonrequest":      FormatJSON,
	"application/pdf":              "pdf",
	"application/zip":              "zip",
	"application/x-zip":            "zip",
	"application/x-zip-compressed": "zip",
	"application/gzip":             "gzip",
	"application/x-rar-compressed": "rar",
	"application/xml-dtd":          "dtd",
	"multipart/form-data":          "multipart_form",
	"*/*":                          FormatAny,
}

// extensionFormats maps path extensions to format symbols.
var extensionFormats = map[string]string{
	"html": FormatHTML, "htm": FormatHTML, "json": FormatJSON, "xml": FormatXML,
	"js": FormatJS, "txt": FormatText, "text": FormatText, "css": "css",
	"csv": "csv", "ics": "ics", "vcf": "vcf", "rss": "rss", "atom": "atom",
	"yaml": "yaml", "yml": "yaml", "pdf": "pdf", "zip": "zip", "gzip": "gzip",
	"rar": "rar", "dtd": "dtd", "xsd": "xsd", "png": "png", "jpg": "jpeg",
	"jpeg": "jpeg", "gif": "gif", "svg": "svg",
}

// contentTypes maps format symbols to response Content-Type values.
var contentTypes = map[string]string{
	FormatHTML: "text/html; charset=utf-8",
	FormatJSON: "application/json; charset=utf-8",
	FormatXML:  "application/xml; charset=utf-8",
	FormatJS:   "text/javascript; charset=utf-8",
	FormatText: "text/plain; charset=utf-8",
	"csv":      "text/csv; charset=utf-8",
}

// ContentType returns the response Content-Type for a format symbol.
func ContentType(format string) string {
	if ct, ok := contentTypes[format]; ok {
		return ct
	}
	return "application/octet-stream"
}

var reBrowserLikeAccept = regexp.MustCompile(`,\s*\*/\*|\*/\*\s*,`)

type requestFormat struct {
	formats []string
	// explicit is set when the format came from the path or the "format"
	// parameter.
	explicit bool
}

// Formats is middleware implementing the `(.:format)` route suffix: a known
// extension on the last path segment (".json", ".xml", ".html", ...) is
// removed from the path before routing and recorded as the request format.
func Formats(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rf := requestFormat{}
		path := r.URL.Path
		if i := strings.LastIndexByte(path, '.'); i > strings.LastIndexByte(path, '/') && i < len(path)-1 {
			if f, ok := extensionFormats[strings.ToLower(path[i+1:])]; ok {
				r.URL.Path = path[:i]
				if r.URL.RawPath != "" {
					if j := strings.LastIndexByte(r.URL.RawPath, '.'); j > 0 {
						r.URL.RawPath = r.URL.RawPath[:j]
					}
				}
				rf = requestFormat{formats: []string{f}, explicit: true}
			}
		}
		if !rf.explicit {
			if p := r.URL.Query().Get("format"); p != "" {
				f, ok := extensionFormats[strings.ToLower(p)]
				if !ok {
					f = strings.ToLower(p)
				}
				rf = requestFormat{formats: []string{f}, explicit: true}
			}
		}
		if !rf.explicit {
			rf.formats = negotiate(r)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), formatKey, rf)))
	})
}

// negotiate follows ActionDispatch::Http::MimeNegotiation#formats when no
// explicit format was given.
func negotiate(r *http.Request) []string {
	accept := strings.TrimSpace(r.Header.Get("Accept"))
	xhr := IsXHR(r)
	validAccept := (xhr && accept != "") || (accept != "" && !reBrowserLikeAccept.MatchString(accept))
	switch {
	case validAccept:
		if f := parseAccept(accept); len(f) > 0 {
			return f
		}
		return nil
	case xhr:
		return []string{FormatJS}
	default:
		return []string{FormatHTML}
	}
}

// parseAccept orders the known types of an Accept header by quality.
func parseAccept(accept string) []string {
	type entry struct {
		sym   string
		q     float64
		index int
	}
	var entries []entry
	for i, part := range strings.Split(accept, ",") {
		fields := strings.Split(part, ";")
		mt := strings.ToLower(strings.TrimSpace(fields[0]))
		q := 1.0
		for _, p := range fields[1:] {
			if k, v, ok := strings.Cut(strings.TrimSpace(p), "="); ok && strings.TrimSpace(k) == "q" {
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					q = f
				}
			}
		}
		if sym, ok := mimeSymbols[mt]; ok && q > 0 {
			entries = append(entries, entry{sym: sym, q: q, index: i})
		}
	}
	sort.SliceStable(entries, func(a, b int) bool { return entries[a].q > entries[b].q })
	out := make([]string, 0, len(entries))
	seen := map[string]bool{}
	for _, e := range entries {
		if !seen[e.sym] {
			seen[e.sym] = true
			out = append(out, e.sym)
		}
	}
	return out
}

// RequestFormats returns the formats acceptable for the request, most
// preferred first.
func RequestFormats(r *http.Request) []string {
	if rf, ok := r.Context().Value(formatKey).(requestFormat); ok {
		return rf.formats
	}
	return negotiate(r)
}

// Negotiate chooses the response format the way `respond_to` does: the first
// requested format that the action offers; "*/*" selects the first offered
// format. It returns false when nothing matches (Rails raises
// ActionController::UnknownFormat, answered with 406).
func Negotiate(r *http.Request, offered ...string) (string, bool) {
	for _, f := range RequestFormats(r) {
		if f == FormatAny && len(offered) > 0 {
			return offered[0], true
		}
		if slices.Contains(offered, f) {
			return f, true
		}
	}
	return "", false
}

// Format returns the primary requested format ("html" by default).
func Format(r *http.Request) string {
	if f := RequestFormats(r); len(f) > 0 {
		return f[0]
	}
	return FormatHTML
}

// ExplicitFormat returns the format given by a path suffix or the "format"
// parameter (as Rails keeps it in params[:format]); false when the format
// was negotiated from the Accept header.
func ExplicitFormat(r *http.Request) (string, bool) {
	rf, _ := r.Context().Value(formatKey).(requestFormat)
	if !rf.explicit || len(rf.formats) == 0 {
		return "", false
	}
	return rf.formats[0], true
}
