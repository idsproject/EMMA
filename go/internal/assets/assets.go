// Package assets serves the static files of the application layout at the
// URL paths the Rails layout uses: "/assets/<name>" and the fingerprinted
// "/assets/<base>-<sha256>.<ext>" form that Sprockets emits, plus the files of
// public/ at the site root.
package assets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// Prefix is the URL prefix for asset files.
const Prefix = "/assets/"

// longCache is used for fingerprinted asset URLs.
const longCache = "public, max-age=31536000, immutable"

type file struct {
	name    string
	data    []byte
	digest  string
	ctype   string
	modTime time.Time
}

// Assets is an immutable catalog of the embedded asset files.
type Assets struct {
	byName   map[string]*file
	byDigest map[string]*file
	public   map[string]*file
}

// New indexes assetFS (served under /assets/) and publicFS (served at the
// root). Both are rooted at their top directory.
func New(assetFS, publicFS fs.FS) (*Assets, error) {
	a := &Assets{byName: map[string]*file{}, byDigest: map[string]*file{}, public: map[string]*file{}}
	err := fs.WalkDir(assetFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := load(assetFS, p)
		if err != nil {
			return err
		}
		a.byName[p] = f
		a.byDigest[digestName(p, f.digest)] = f
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("assets: %w", err)
	}
	err = fs.WalkDir(publicFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := load(publicFS, p)
		if err != nil {
			return err
		}
		a.public["/"+p] = f
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("public files: %w", err)
	}
	return a, nil
}

func load(fsys fs.FS, p string) (*file, error) {
	data, err := fs.ReadFile(fsys, p)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	sum := sha256.Sum256(data)
	ctype := mime.TypeByExtension(path.Ext(p))
	if ctype == "" {
		ctype = http.DetectContentType(data)
	}
	return &file{name: p, data: data, digest: hex.EncodeToString(sum[:]), ctype: ctype}, nil
}

// digestName inserts the digest before the extension:
// "application.css" -> "application-<digest>.css".
func digestName(name, digest string) string {
	ext := path.Ext(name)
	return strings.TrimSuffix(name, ext) + "-" + digest + ext
}

// Path returns the fingerprinted URL path of an asset (Rails' asset_path),
// e.g. Path("application.css") = "/assets/application-<sha256>.css". An
// unknown name yields the plain "/assets/<name>" path.
func (a *Assets) Path(name string) string {
	if f, ok := a.byName[name]; ok {
		return Prefix + digestName(name, f.digest)
	}
	return Prefix + name
}

// Handler serves "/assets/..." requests (mount it at Prefix).
func (a *Assets) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, Prefix)
		if f, ok := a.byDigest[name]; ok {
			w.Header().Set("Cache-Control", longCache)
			serve(w, r, f)
			return
		}
		if f, ok := a.byName[name]; ok {
			serve(w, r, f)
			return
		}
		http.NotFound(w, r)
	})
}

// PublicPaths lists the URL paths of the public/ files.
func (a *Assets) PublicPaths() []string {
	out := make([]string, 0, len(a.public))
	for p := range a.public {
		out = append(out, p)
	}
	return out
}

// PublicHandler serves one public/ file by URL path.
func (a *Assets) PublicHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f, ok := a.public[r.URL.Path]; ok {
			serve(w, r, f)
			return
		}
		http.NotFound(w, r)
	})
}

func serve(w http.ResponseWriter, r *http.Request, f *file) {
	w.Header().Set("Content-Type", f.ctype)
	w.Header().Set("ETag", `"`+f.digest+`"`)
	http.ServeContent(w, r, path.Base(f.name), f.modTime, bytes.NewReader(f.data))
}
