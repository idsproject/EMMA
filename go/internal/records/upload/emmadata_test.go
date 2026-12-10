package upload

import (
	"encoding/json"
	"os"
	"testing"
)

// TestParseEmmaDataGolden compares ParseEmmaData with
// Upload#parse_emma_data recorded from Rails
// (testdata/golden/5/parse_emma_data.json).
func TestParseEmmaDataGolden(t *testing.T) {
	cfg := LoadConfig(testStore(t))
	raw, err := os.ReadFile(golden5 + "parse_emma_data.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Src    string `json:"src"`
		Blanks bool   `json:"blanks"`
		Out    string `json:"out"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got := cfg.ParseEmmaData(DecodeMeta(c.Src), c.Blanks).JSON()
		if got != c.Out {
			t.Errorf("%s (blanks %v):\n got %s\nwant %s", c.Src, c.Blanks, got, c.Out)
		}
	}
}

func TestMetaMerge(t *testing.T) {
	a := DecodeMeta(`{"emma_repository":"emma","dc_title":"A","dc_creator":["x"]}`)
	b := DecodeMeta(`{"dc_creator":"\u007f\u007f","dc_format":"epub","dc_title":"B"}`)
	if got := a.Merge(b).JSON(); got != `{"emma_repository":"emma","dc_title":"B","dc_format":"epub"}` {
		t.Errorf("merge = %s", got)
	}
	if DecodeMeta("[1]") != nil || DecodeMeta("") != nil {
		t.Error("non-object decoded")
	}
}
