package search

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// Repository is one entry of "en.emma.repository" (config/locales/
// repository.en.yml) as EmmaRepository::ENTRY sees it.
type Repository struct {
	Key  string
	Name string
	// Default is the repository named by "_default" (EMMA).
	Default    bool
	Partner    bool
	IAHosted   bool
	Collection bool
	// TitlePath is the base URL for title-level source pages.
	TitlePath string
	// DownloadPath / DownloadURL build the content file download URL
	// (HasDownloadPath is false for a nil download_path).
	DownloadPath    string
	HasDownloadPath bool
	DownloadURL     string
	DownloadFmt     map[string]string
	RecordSrc       string
	DownloadSrc     string
	Logo            map[string]string
}

// Repositories are the active repositories in configuration order
// (EmmaRepository::ACTIVE).
type Repositories struct {
	list  []*Repository
	byKey map[string]*Repository
	def   string
}

// PartnerFlags decides whether partner repositories are active. In the
// Rails application Internet Archive and ACE were active with
// IA_DOWNLOADS_SUPPORTED and BiblioVault always; the Go service enables each
// partner with its own flag (section 4c).
type PartnerFlags struct {
	IA, ACE, BV bool
}

// active is EmmaRepository::ACTIVE's test for one entry.
func (p PartnerFlags) active(key string, setting any) bool {
	switch key {
	case "internetArchive":
		return p.IA
	case "ace":
		return p.ACE
	case "biblioVault", "bibliovault_ump":
		return p.BV
	}
	b, ok := setting.(bool)
	return ok && b
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func strMap(v any) map[string]string {
	m, _ := v.(map[string]any)
	out := map[string]string{}
	for k, val := range m {
		if s, ok := val.(string); ok {
			out[k] = s
		}
	}
	return out
}

// LoadRepositories reads "en.emma.repository" in file order.
func LoadRepositories(store *i18n.Store, flags PartnerFlags) *Repositories {
	rs := &Repositories{byKey: map[string]*Repository{}}
	v, _ := store.Lookup("emma.repository._default")
	rs.def, _ = v.(string)
	for _, key := range store.Keys("emma.repository") {
		if strings.HasPrefix(key, "_") {
			continue
		}
		raw, _ := store.Lookup("emma.repository." + key)
		m, ok := raw.(map[string]any)
		if !ok || !flags.active(key, m["active"]) {
			continue
		}
		b := func(k string) bool { x, _ := m[k].(bool); return x }
		dp, hasDP := m["download_path"].(string)
		r := &Repository{
			Key:             key,
			Name:            str(m, "name"),
			Default:         key == rs.def,
			Partner:         b("partner"),
			IAHosted:        b("ia_hosted"),
			Collection:      b("collection"),
			TitlePath:       str(m, "title_path"),
			DownloadPath:    dp,
			HasDownloadPath: hasDP,
			DownloadURL:     str(m, "download_url"),
			DownloadFmt:     strMap(m["download_fmt"]),
			RecordSrc:       str(m, "record_src"),
			DownloadSrc:     str(m, "download_src"),
			Logo:            strMap(m["logo"]),
		}
		rs.list = append(rs.list, r)
		rs.byKey[key] = r
	}
	return rs
}

// Get returns the active repository for key (nil if none).
func (rs *Repositories) Get(key string) *Repository {
	if rs == nil {
		return nil
	}
	return rs.byKey[key]
}

// All returns the active repositories.
func (rs *Repositories) All() []*Repository { return rs.list }

// DefaultKey is EmmaRepository.default ("emma").
func (rs *Repositories) DefaultKey() string { return rs.def }

// IsDefault is EmmaRepository.default?.
func (rs *Repositories) IsDefault(key string) bool { return key != "" && key == rs.def }

// IsCollection is EmmaRepository.collection?.
func (rs *Repositories) IsCollection(key string) bool {
	r := rs.Get(key)
	return r != nil && r.Collection
}

// IsIAHosted is EmmaRepository.ia_hosted?.
func (rs *Repositories) IsIAHosted(key string) bool {
	r := rs.Get(key)
	return r != nil && r.IAHosted
}

var reHTTPStart = regexp.MustCompile(`^https?://`)
var reSlashes = regexp.MustCompile(`^/*(.*?)/*$`)
var reTrailQuery = regexp.MustCompile(`[?&\s]+$`)

// MakePath is Emma::Common::UrlMethods#make_path for path parts (no query
// parameters): the parts joined with "/", extraneous separators removed.
func MakePath(parts ...string) string {
	u := strings.TrimLeft(reTrailQuery.ReplaceAllString(strings.Join(parts, "/"), ""), " \t\r\n")
	u, query, hasQuery := strings.Cut(u, "?")
	start := ""
	if m := reHTTPStart.FindString(u); m != "" {
		start = m
		u = u[len(m):]
	}
	segs := strings.Split(u, "/")
	if start == "" && len(segs) > 0 {
		start, segs = segs[0], segs[1:]
	}
	out := []string{strings.TrimSuffix(start, "/")}
	for _, s := range segs {
		if s == "" {
			continue
		}
		out = append(out, reSlashes.ReplaceAllString(s, "$1"))
	}
	res := strings.Join(out, "/")
	if hasQuery && query != "" {
		res += "?" + query
	}
	return res
}

// GenerateTitleURL is Search::Shared::LinkMethods#generate_title_url: the
// source page of the record's title (absolute_path never applies because
// records have no request).
func (rs *Repositories) GenerateTitleURL(r *Record) (string, bool) {
	id, src := r.Str("emma_repositoryRecordId"), r.Str("emma_repository")
	if id == "" || src == "" {
		return "", false
	}
	cfg := rs.Get(src)
	if cfg == nil {
		return "", false
	}
	return MakePath(cfg.TitlePath, id), true
}

// GenerateDownloadURL is Search::Shared::LinkMethods#generate_download_url.
//
// A collection repository's template (`%{download_path}?url=%{url}`) has
// no value for %{url}; Rails raised KeyError there, which answered the
// whole search with 404. The Go service generates no link instead.
func (rs *Repositories) GenerateDownloadURL(r *Record) (string, bool) {
	id, src, f := r.Str("emma_repositoryRecordId"), r.Str("emma_repository"), r.Str("dc_format")
	if id == "" || src == "" || f == "" {
		return "", false
	}
	cfg := rs.Get(src)
	if cfg == nil {
		return "", false
	}
	fmt := cfg.DownloadFmt[f]
	if fmt == "" || !cfg.HasDownloadPath || cfg.DownloadPath == "" || cfg.DownloadURL == "" {
		return "", false
	}
	if strings.Contains(cfg.DownloadURL, "%{url}") {
		return "", false
	}
	return strings.NewReplacer("%{id}", id, "%{fmt}", fmt, "%{download_path}", cfg.DownloadPath).Replace(cfg.DownloadURL), true
}

// Canonical is Api::Shared::CommonMethods#canonical? for one record: true
// unless an EMMA record's retrieval link points away from productionHost.
func (rs *Repositories) Canonical(r *Record, productionHost string) bool {
	if !rs.IsDefault(r.Str("emma_repository")) {
		return true
	}
	link := r.Str("emma_retrievalLink")
	if link == "" {
		return true
	}
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return true
	}
	return u.Host == productionHost
}
