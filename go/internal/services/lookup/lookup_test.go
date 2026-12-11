package lookup_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/services/lookup"
	"github.com/idsproject/emma/locales"
)

type golden struct {
	Requests []struct {
		Input struct {
			IDs   []string `json:"ids"`
			Query []string `json:"query"`
			Limit []string `json:"limit"`
		} `json:"input"`
		Request  json.RawMessage `json:"request"`
		IDTypes  []string        `json:"id_types"`
		WorldCat string          `json:"worldcat"`
		Services []string        `json:"services"`
	} `json:"requests"`
	Blends []struct {
		Input  []map[string]any `json:"input"`
		Output json.RawMessage  `json:"output"`
	} `json:"blends"`
}

var railsName = map[string]string{
	"world_cat": "LookupService::WorldCat", "google_books": "LookupService::GoogleBooks", "crossref": "LookupService::Crossref",
}

func registry(t *testing.T) *lookup.Registry {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	return lookup.Load(store, lookup.Options{WorldCat: true, GoogleBooks: true, Crossref: true})
}

// TestRequests compares LookupService::Request normalization, the WorldCat
// CQL query and services_for with values recorded from Rails.
func TestRequests(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/golden/6/lookup.json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	reg := registry(t)
	for i, c := range g.Requests {
		req := lookup.NewRequest(c.Input.IDs, c.Input.Query, c.Input.Limit)
		got, _ := json.Marshal(req.Hash())
		var gv, wv any
		_ = json.Unmarshal(got, &gv)
		_ = json.Unmarshal(c.Request, &wv)
		if !reflect.DeepEqual(gv, wv) {
			t.Errorf("%d: request %s, want %s", i, got, c.Request)
		}
		if q := lookup.WorldCatQuery(req); slices.Contains(c.Services, railsName["world_cat"]) && q != c.WorldCat {
			t.Errorf("%d: worldcat %q, want %q", i, q, c.WorldCat)
		}
		var names []string
		for _, s := range reg.For(req) {
			names = append(names, railsName[s.Key])
		}
		if !reflect.DeepEqual(names, c.Services) {
			t.Errorf("%d: services %v, want %v", i, names, c.Services)
		}
	}
	for i, b := range g.Blends {
		var items []lookup.Item
		for _, in := range b.Input {
			it := lookup.Item{}
			for k, v := range in {
				if l, ok := v.([]any); ok {
					var s []string
					for _, e := range l {
						s = append(s, e.(string)) //nolint:forcetypeassert // test data
					}
					it[k] = s
				} else {
					it[k] = v
				}
			}
			items = append(items, it)
		}
		got, _ := json.Marshal(lookup.Blend(items))
		var gv, wv any
		_ = json.Unmarshal(got, &gv)
		_ = json.Unmarshal(b.Output, &wv)
		if !reflect.DeepEqual(gv, wv) {
			t.Errorf("blend %d: %s, want %s", i, got, b.Output)
		}
	}
}

// TestServicesStubbed runs each service against a stub server.
func TestServicesStubbed(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.String())
		switch {
		case strings.Contains(r.URL.Path, "/sru"):
			_, _ = w.Write([]byte(`<?xml version="1.0"?><searchRetrieveResponse><records><record><recordData>` +
				`<oclcdcs xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>The Raven</dc:title>` +
				`<dc:creator>Poe, Edgar Allan</dc:creator><dc:identifier>9780306406157</dc:identifier>` +
				`<dc:date>1845</dc:date><dc:language>eng</dc:language><oclcterms:recordIdentifier xmlns:oclcterms="x">12345</oclcterms:recordIdentifier>` +
				`</oclcdcs></recordData></record></records></searchRetrieveResponse>`))
		case strings.Contains(r.URL.Path, "/volumes"):
			_, _ = w.Write([]byte(`{"items":[{"volumeInfo":{"title":"The Raven","subtitle":"A Poem","authors":["Edgar Allan Poe"],` +
				`"publishedDate":"2001-05-06","industryIdentifiers":[{"type":"ISBN_13","identifier":"9780306406157"}]}}]}`))
		case strings.Contains(r.URL.Path, "/works"):
			_, _ = w.Write([]byte(`{"message":{"title":["Mr. Jefferson"],"DOI":"10.2307/1100882","author":[{"given":"Th:","family":"Jefferson"}],` +
				`"container-title":["The Virginia Law Register"],"volume":"9","issue":"8","type":"journal-article",` +
				`"published":{"date-parts":[[1903,12]]}}}`))
		}
	}))
	defer srv.Close()
	reg := registry(t)
	for _, s := range reg.Services {
		s.Endpoint = srv.URL
		s.HTTP = srv.Client()
		s.APIKey = "k-" + s.Key
	}
	ctx := context.Background()
	isbn := lookup.NewRequest([]string{"isbn:9780306406157"}, nil, nil)
	for _, key := range []string{"world_cat", "google_books"} {
		r := reg.Get(key).Lookup(ctx, isbn)
		if r.Status != "completed" || r.Count() != 1 {
			t.Fatalf("%s: %+v %v", key, r, r.Err)
		}
		b, _ := json.Marshal(r.Hash())
		if !strings.Contains(string(b), `"isbn:9780306406157":[{"dc_title":"The Raven`) {
			t.Errorf("%s: %s", key, b)
		}
	}
	doi := lookup.NewRequest([]string{"doi:10.2307/1100882"}, nil, nil)
	r := reg.Get("crossref").Lookup(ctx, doi)
	b, _ := json.Marshal(r.Hash())
	if r.Count() != 1 || !strings.Contains(string(b), `"bib_seriesPosition":"vol. 9, no. 8"`) {
		t.Errorf("crossref: %s %v", b, r.Err)
	}
	joined := strings.Join(seen, "\n")
	for _, want := range []string{"wskey=k-world_cat", "api_key=k-google_books", "/works/10.2307%2F1100882"} {
		if !strings.Contains(joined, want) {
			t.Errorf("requests %s: missing %s", joined, want)
		}
	}
	merged, _ := json.Marshal(lookup.MergeData([]*lookup.Response{reg.Get("world_cat").Lookup(ctx, isbn), reg.Get("google_books").Lookup(ctx, isbn)}, isbn))
	if !strings.Contains(string(merged), `"blend":{"dc_title":["The Raven: A Poem"]`) {
		t.Errorf("merge %s", merged)
	}
}

// TestDisabledByDefault checks that no service is enabled without flags.
func TestDisabledByDefault(t *testing.T) {
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	if lookup.Load(store, lookup.Options{}).Enabled() {
		t.Error("lookup enabled without flags")
	}
}
