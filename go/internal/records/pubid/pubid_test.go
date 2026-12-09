package pubid

import (
	"encoding/json"
	"os"
	"testing"
)

// TestGoldenPubID replays PublicationIdentifier.create / #valid? / #to_s /
// .cast as recorded from the Rails application
// (testdata/contract/pubid_record.rb).
func TestGoldenPubID(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/golden/4/pubid.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Entries []struct {
			Input string  `json:"input"`
			Type  *string `json:"type"`
			Value *string `json:"value"`
			ToS   *string `json:"to_s"`
			Valid bool    `json:"valid"`
			Cast  *string `json:"cast"`
		} `json:"entries"`
		ObjectMap [][2]*string `json:"object_map"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	str := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}
	for _, e := range golden.Entries {
		id := Create(e.Input, "")
		got := struct{ typ, val, tos string }{"<nil>", "<nil>", "<nil>"}
		if id != nil {
			got.typ, got.val, got.tos = string(id.Type), id.Value, id.String()
		}
		if got.typ != str(e.Type) || got.val != str(e.Value) || got.tos != str(e.ToS) {
			t.Errorf("Create(%q) = %s %q %q; want %s %q %q", e.Input, got.typ, got.val, got.tos, str(e.Type), str(e.Value), str(e.ToS))
		}
		if id.Valid() != e.Valid {
			t.Errorf("Create(%q).Valid() = %v; want %v", e.Input, id.Valid(), e.Valid)
		}
		cast := "<nil>"
		if c := Cast(e.Input, false); c != nil {
			cast = c.String()
		}
		if cast != str(e.Cast) {
			t.Errorf("Cast(%q) = %q; want %q", e.Input, cast, str(e.Cast))
		}
	}
	terms := ObjectMap("isbn:9780756633905,lccn:2018012;xyz | 3012345678")
	if len(terms) != len(golden.ObjectMap) {
		t.Fatalf("ObjectMap: %d terms; want %d", len(terms), len(golden.ObjectMap))
	}
	for i, term := range terms {
		want := golden.ObjectMap[i]
		got := "<nil>"
		if term.ID != nil {
			got = term.ID.String()
		}
		if term.Term != str(want[0]) || got != str(want[1]) {
			t.Errorf("ObjectMap[%d] = %q %q; want %q %q", i, term.Term, got, str(want[0]), str(want[1]))
		}
	}
}

// TestValidateCases are the identifier cases of test/system/search_test.rb
// ("search - validate - standard identifiers").
func TestValidateCases(t *testing.T) {
	for _, v := range []string{
		"isbn:9780756633905", "9780756633905", "lccn:2018012345", "2018012345",
		"oclc:3012345678", "3012345678", "doi:10.26717/bjstr.2024.55.008734", "10.26717/bjstr.2024.55.008734",
	} {
		if id := Cast(v, true); !id.Valid() {
			t.Errorf("%q: want valid, got %v", v, id)
		}
	}
	for _, v := range []string{"isbn:9780756633900", "lccn:2018012", "oclc:301234567800"} {
		id := Cast(v, true)
		if id == nil || id.Valid() {
			t.Errorf("%q: want an invalid identifier, got %v", v, id)
		}
	}
}
