package search_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/locales"
)

const goldenDir = "../../../testdata/golden/4/records/"

func load(t *testing.T) (*search.Repositories, *search.FieldHierarchy, []*search.Record) {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	rs := search.LoadRepositories(store, search.PartnerFlags{IA: true, ACE: true, BV: true})
	body, err := os.ReadFile(goldenDir + "index_title_man.json")
	if err != nil {
		t.Fatal(err)
	}
	recs, err := search.DecodeRecords(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		rs.Normalize(r)
	}
	return rs, search.LoadFieldHierarchy(store), recs
}

func props(total int, json bool) *search.Map {
	p := search.NewMap().Set("total", total)
	if json {
		p.Set("limit", nil).Set("links", nil)
	}
	return p
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	want, err := os.ReadFile(goldenDir + name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSpace(want), bytes.TrimSpace(got)) {
		i := 0
		for i < len(want) && i < len(got) && want[i] == got[i] {
			i++
		}
		lo := max(0, i-80)
		t.Errorf("%s differs at byte %d:\nwant …%s\ngot  …%s", name, i, want[lo:min(len(want), i+80)], got[lo:min(len(got), i+80)])
	}
}

// TestGoldenRecords replays the emma-index response for title=man through
// the record normalization, title aggregation and serialization and
// compares with the Rails responses for /search/direct.json, /search.json
// (records written like direct.json) and /search.xml.
func TestGoldenRecords(t *testing.T) {
	rs, fh, recs := load(t)

	var list []any
	for _, r := range recs {
		list = append(list, search.RecordHash(r))
	}
	out := search.NewMap().Set("response", search.NewMap().Set("properties", props(len(recs), true)).Set("records", list))
	b, _ := json.Marshal(out)
	golden(t, "direct_title_man.json", b)

	titles := rs.Aggregate(recs, false, "emma.lib.virginia.edu")
	var tj, tx []*search.Map
	for _, ti := range titles {
		tj = append(tj, ti.TitleHash(fh, false))
		tx = append(tx, search.NewMap().Set("record", ti.TitleHash(fh, true)))
	}
	out = search.NewMap().Set("response", search.NewMap().Set("properties", props(len(titles), true)).Set("titles", tj))
	b, _ = json.Marshal(out)
	golden(t, "title_man.json", b)

	out = search.NewMap().Set("response", search.NewMap().Set("properties", props(len(titles), false)).Set("titles", tx))
	golden(t, "title_man.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+search.MakeXML(out)))
}

// TestNumber checks TitleRecord::Number against values recorded from Rails.
func TestNumber(t *testing.T) {
	for _, c := range []struct {
		in   string
		str  string
		want float64
	}{
		{"v.1", "v. 1", 1}, {"vol. 2", "vol 2", 2}, {"Volume 3", "volume 3", 3}, {"v. 1-3", "v. 1-3", 1},
		{"pt. 2, v. 4", "pt. 2, v. 4", 2.4}, {"no. 05", "no. 5", 5}, {"1958", "", 0},
		{"Book 1", "book 1", 1}, {"Books 2", "book 2", 2}, {"parts 3", "part 3", 3},
	} {
		n := search.NewNumber(c.in)
		if n.String() != c.str || n.Value() != c.want {
			t.Errorf("Number(%q) = %q %v; want %q %v", c.in, n.String(), n.Value(), c.str, c.want)
		}
	}
	if s := search.NewNumberInt(7).String(); s != "v. 7" {
		t.Errorf("Number(7) = %q", s)
	}
}

// TestPartnerFlags checks that disabled partners are not active.
func TestPartnerFlags(t *testing.T) {
	store, _ := i18n.Load(locales.FS)
	off := search.LoadRepositories(store, search.PartnerFlags{})
	for _, k := range []string{"internetArchive", "ace", "biblioVault", "bibliovault_ump", "bookshare", "hathiTrust"} {
		if off.Get(k) != nil {
			t.Errorf("%s active with partner flags off", k)
		}
	}
	for _, k := range []string{"emma", "openAlex"} {
		if off.Get(k) == nil {
			t.Errorf("%s not active", k)
		}
	}
	on := search.LoadRepositories(store, search.PartnerFlags{IA: true, ACE: true, BV: true})
	var keys []string
	for _, r := range on.All() {
		keys = append(keys, r.Key)
	}
	if got := len(keys); got != 6 {
		t.Errorf("active repositories %v; want emma ace internetArchive openAlex bibliovault_ump biblioVault", keys)
	}
}
