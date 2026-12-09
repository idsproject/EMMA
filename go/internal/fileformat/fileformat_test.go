package fileformat

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/locales"
)

func testNaming(t *testing.T) *Naming {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	return Load(store)
}

// TestNamingGolden compares the tables with FileNaming recorded from Rails
// (testdata/golden/5/file_naming.json).
func TestNamingGolden(t *testing.T) {
	n := testNaming(t)
	raw, err := os.ReadFile("../../testdata/golden/5/file_naming.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Types          []string            `json:"types"`
		MimeTypes      map[string][]string `json:"mime_types"`
		FileExtensions map[string][]string `json:"file_extensions"`
		MimeToFmt      map[string][]string `json:"mime_to_fmt"`
		ExtToFmt       map[string][]string `json:"ext_to_fmt"`
		ExtToMime      map[string]string   `json:"ext_to_mime"`
		Parse          map[string]bool     `json:"parse"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	norm := func(m map[string][]string) map[string][]string {
		out := map[string][]string{}
		for k, v := range m {
			if len(v) > 0 {
				out[k] = v
			}
		}
		return out
	}
	checks := []struct {
		name      string
		got, want any
	}{
		{"types", n.Types, g.Types},
		{"mime_types", norm(n.MimeTypes), norm(g.MimeTypes)},
		{"file_extensions", norm(n.Extensions), norm(g.FileExtensions)},
		{"mime_to_fmt", n.MimeFmts, g.MimeToFmt},
		{"ext_to_fmt", n.ExtFmts, g.ExtToFmt},
		{"parse", n.Parse, g.Parse},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.name, c.got, c.want)
		}
	}
	for ext, mime := range g.ExtToMime {
		if got := n.ExtToMime(ext); got != mime {
			t.Errorf("ext_to_mime(%q) = %q, want %q", ext, got, mime)
		}
	}
}

func TestEmmaMetadata(t *testing.T) {
	n := testNaming(t)
	epub, err := os.ReadFile("../../../test/fixtures/files/pg2148.epub")
	if err != nil {
		t.Fatal(err)
	}
	var daisyAudio bytes.Buffer
	zw := zip.NewWriter(&daisyAudio)
	w, _ := zw.Create("book/audio_001.mp3")
	_, _ = w.Write([]byte("ID3"))
	_ = zw.Close()

	tests := []struct {
		name, ext, mime string
		file            []byte
		strict          bool
		want            map[string]any
		wantErr         bool
	}{
		// The Rails recording (testdata/golden/5/write_upload.json).
		{"epub", "epub", "application/epub+zip", epub, false, map[string]any{"dc_format": "epub"}, false},
		{"pdf has no metadata", "pdf", "application/pdf", nil, false, map[string]any{}, false},
		{"daisy audio", "daisy", "application/x-daisy", daisyAudio.Bytes(), false, map[string]any{"dc_format": "daisyAudio"}, false},
		{"daisy text", "dtb", "application/x-dtbook+xml", epub, false, map[string]any{"dc_format": "daisy"}, false},
		{"unknown", "xyz", "application/octet-stream", nil, false, map[string]any{}, false},
		{"unknown strict", "xyz", "application/octet-stream", nil, true, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := n.EmmaMetadata(tt.ext, tt.mime, bytes.NewReader(tt.file), int64(len(tt.file)), tt.strict)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExtension(t *testing.T) {
	for in, want := range map[string]string{"a.EPUB": "epub", "noext": "", "x.": "", "dir.d/file": "", "a.b.pdf": "pdf"} {
		if got := Extension(in); got != want {
			t.Errorf("Extension(%q) = %q, want %q", in, got, want)
		}
	}
}
