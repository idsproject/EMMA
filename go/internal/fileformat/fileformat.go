// Package fileformat translates FileNaming and the FileFormat classes
// (app/models/concerns/file_naming.rb, file_format.rb, file_format/*.rb):
// the mapping between EMMA file formats, MIME types and file extensions
// configured in config/locales/format/*.en.yml, and the EMMA metadata that
// the upload endpoint derives from an uploaded file
// (Shrine::UploadedFileExt#extract_file_metadata).
package fileformat

import (
	"archive/zip"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// Naming holds the FileNaming tables.
type Naming struct {
	// Types are FileFormat::TYPES (the DublinCoreFormat values, in order).
	Types []string
	// MimeTypes and Extensions are FileNaming.mime_types / file_extensions.
	MimeTypes  map[string][]string
	Extensions map[string][]string
	// MimeFmts and ExtFmts are FileNaming.mime_to_fmt / ext_to_fmt.
	MimeFmts map[string][]string
	ExtFmts  map[string][]string
	// Parse is the per-format UPLOAD_PARSE setting.
	Parse map[string]bool
	// ExtOrder lists the extensions in registration order.
	ExtOrder []string
}

func strList(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// Load reads the format configuration from the locale store.
func Load(store *i18n.Store) *Naming {
	n := &Naming{
		MimeTypes:  map[string][]string{},
		Extensions: map[string][]string{},
		MimeFmts:   map[string][]string{},
		ExtFmts:    map[string][]string{},
		Parse:      map[string]bool{},
	}
	for _, k := range store.Keys("emma.type.search.DublinCoreFormat") {
		if !strings.HasPrefix(k, "_") {
			n.Types = append(n.Types, k)
		}
	}
	formats, _ := store.Lookup("emma.format")
	fm, _ := formats.(map[string]any)
	for _, typ := range n.Types {
		cfg, _ := fm[typ].(map[string]any)
		n.MimeTypes[typ] = strList(cfg["mimes"])
		var exts []string
		for _, e := range strList(cfg["exts"]) {
			exts = append(exts, strings.ToLower(e))
		}
		n.Extensions[typ] = exts
		if up, ok := cfg["upload"].(map[string]any); ok {
			n.Parse[typ], _ = up["parse"].(bool)
		}
		for _, m := range n.MimeTypes[typ] {
			n.MimeFmts[m] = append(n.MimeFmts[m], typ)
		}
		for _, e := range exts {
			if _, seen := n.ExtFmts[e]; !seen {
				n.ExtOrder = append(n.ExtOrder, e)
			}
			n.ExtFmts[e] = append(n.ExtFmts[e], typ)
		}
	}
	for _, m := range []map[string][]string{n.MimeFmts, n.ExtFmts} {
		for k, v := range m {
			sort.Strings(v)
			m[k] = slices.Compact(v)
		}
	}
	return n
}

func firstOf(m map[string][]string, k string) string {
	if v := m[k]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// ExtToFmt is FileNaming#ext_to_fmt.
func (n *Naming) ExtToFmt(ext string) string { return firstOf(n.ExtFmts, ext) }

// FmtToExt is FileNaming#fmt_to_ext.
func (n *Naming) FmtToExt(fmt string) string { return firstOf(n.Extensions, fmt) }

// MimeToFmt is FileNaming#mime_to_fmt.
func (n *Naming) MimeToFmt(mime string) string { return firstOf(n.MimeFmts, mime) }

// FmtToMime is FileNaming#fmt_to_mime.
func (n *Naming) FmtToMime(fmt string) string { return firstOf(n.MimeTypes, fmt) }

// ExtToMime is Emma::Mime#ext_to_mime: the first MIME type registered for
// the format of the extension.
func (n *Naming) ExtToMime(ext string) string { return n.FmtToMime(n.ExtToFmt(strings.ToLower(ext))) }

// MetadataFmt is FileFormat.metadata_fmt: the lowercase format if it is a
// DublinCoreFormat value, otherwise fmt unchanged.
func (n *Naming) MetadataFmt(fmt string) string {
	if t := strings.ToLower(fmt); slices.Contains(n.Types, t) {
		return t
	}
	return fmt
}

// Extension returns the lowercase extension of a filename (without ".").
func Extension(filename string) string {
	i := strings.LastIndexByte(filename, '.')
	if i < 0 || i == len(filename)-1 || strings.ContainsAny(filename[i:], "/\\") {
		return ""
	}
	return strings.ToLower(filename[i+1:])
}

// MimeType is the MIME type recorded for an upload: ext_to_mime(ext),
// otherwise the detected type.
func (n *Naming) MimeType(ext, detected string) string {
	if m := n.ExtToMime(ext); m != "" {
		return m
	}
	return detected
}

// ErrUnrecognized is the Record::SubmitError message for an unrecognized
// file when STRICT_FORMATS is on.
type ErrUnrecognized struct{ Mime, Ext string }

func (e ErrUnrecognized) Error() string {
	return `extract_file_metadata: unknown MIME type "` + e.Mime + `", extension "` + e.Ext + `"`
}

// EmmaMetadata is Shrine::UploadedFileExt#extract_file_metadata: the EMMA
// metadata that the upload endpoint returns as "emma_data".
//
// For formats with UPLOAD_PARSE (EPUB) and DAISY, Rails creates the format
// object and sets dc_format; the extracted common_metadata is always empty
// in the Rails application (FileParser::Ocf fails on the archive-zip reader
// and the failure is rescued), so only dc_format is returned (maintainer
// decision: match Rails). Other formats give no metadata. With strict
// formats an unrecognized file is an error.
func (n *Naming) EmmaMetadata(ext, mime string, file io.ReaderAt, size int64, strict bool) (map[string]any, error) {
	data := map[string]any{}
	fmt := n.MimeToFmt(mime)
	if fmt == "" {
		fmt = n.ExtToFmt(ext)
	}
	switch {
	case fmt == "":
		if strict {
			return nil, ErrUnrecognized{Mime: mime, Ext: ext}
		}
	case fmt == "daisy" || fmt == "daisyAudio":
		data["dc_format"] = n.MetadataFmt(DaisyType(file, size))
	case n.Parse[fmt]:
		data["dc_format"] = n.MetadataFmt(fmt)
	}
	return data, nil
}

// DaisyType is FileNaming.daisy_type: "daisyAudio" when the archive holds
// an MP3 file, otherwise "daisy".
func DaisyType(file io.ReaderAt, size int64) string {
	if file == nil {
		return "daisy"
	}
	z, err := zip.NewReader(file, size)
	if err != nil {
		return "daisy"
	}
	for _, f := range z.File {
		if strings.HasSuffix(strings.ToLower(f.Name), ".mp3") {
			return "daisyAudio"
		}
	}
	return "daisy"
}
