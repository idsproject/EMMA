package data_test

import (
	"encoding/json"
	"testing"

	"github.com/idsproject/emma/internal/data"
)

// TestAbbreviateOrg translates the Org::Assignable#abbreviate_org rules.
func TestAbbreviateOrg(t *testing.T) {
	tests := map[string]string{
		"University of Virginia":           "UV",
		"The College of William and Mary":  "CWaM",
		"2nd Street School":                "SS",
		"the zeta institute of testing":    "zit",
		"A":                                "A",
		"University of One - example 2024": "UOe",
	}
	for in, want := range tests {
		if got := data.AbbreviateOrg(in); got != want {
			t.Errorf("AbbreviateOrg(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestNormalizeNames translates Org.normalize_names!, normalize_long_name
// and normalize_short_name.
func TestNormalizeNames(t *testing.T) {
	tests := []struct {
		in        data.OrgAttr
		long, abb string
		err       string
	}{
		{data.OrgAttr{"long_name": "  university   of  one "}, "University of one", "Uo", ""},
		{data.OrgAttr{"long_name": "Two U", "short_name": "T-W O"}, "Two U", "TWO", ""},
		{data.OrgAttr{"short_name": "X"}, "", "", "Missing organization name"},
		{data.OrgAttr{"long_name": "X", "short_name": "--"}, "", "", "Please use only letters or numbers for abbreviation"},
		{data.OrgAttr{"long_name": "X", "short_name": "1st"}, "", "", "Please begin abbreviation with a letter"},
	}
	for _, tt := range tests {
		err := data.NormalizeNames(tt.in)
		switch {
		case tt.err != "":
			if err == nil || err.Error() != tt.err {
				t.Errorf("%v: err = %v, want %q", tt.in, err, tt.err)
			}
		case err != nil:
			t.Errorf("%v: %v", tt.in, err)
		case tt.in["long_name"] != tt.long || tt.in["short_name"] != tt.abb:
			t.Errorf("got %v, want %q %q", tt.in, tt.long, tt.abb)
		}
	}
}

func usersJSON(t *testing.T, list []*data.OrgUser) string {
	t.Helper()
	b, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestNormalizeUsers translates Enrollment::Assignable#normalize_users.
func TestNormalizeUsers(t *testing.T) {
	tests := map[string]string{
		"jo@x.edu":                             `[{"email":"jo@x.edu"}]`,
		"Lee, Ann":                             `[{"last_name":"Lee","first_name":"Ann"}]`,
		"Ann  Marie Lee":                       `[{"last_name":"Lee","first_name":"Ann Marie"}]`,
		"Lee":                                  `[{"last_name":"Lee"}]`,
		"jo@x.edu; Lee, Ann":                   `[{"email":"jo@x.edu"},{"last_name":"Lee","first_name":"Ann"}]`,
		"a@x.edu\n\nb@x.edu":                   `[{"email":"a@x.edu"},{"email":"b@x.edu"}]`,
		`{"email":"e@x.edu","first_name":"E"}`: `[{"email":"e@x.edu","first_name":"E"}]`,
		`[{"last_name":"Z","email":"z@x.edu"}, {}]`: `[{"last_name":"Z","email":"z@x.edu"}]`,
	}
	for in, want := range tests {
		if got := usersJSON(t, data.NormalizeUsersText(in)); got != want {
			t.Errorf("NormalizeUsersText(%q) = %s, want %s", in, got, want)
		}
	}
	u := data.NewOrgUser().Set("email", " a@b.edu ").Set("first_name", "  Ann   B ").Set("last_name", "")
	if got := usersJSON(t, data.NormalizeUserFields(u)); got != `[{"email":"a@b.edu","first_name":"Ann B","last_name":""}]` {
		t.Errorf("NormalizeUserFields = %s", got)
	}
	if got := data.NormalizeUserFields(data.NewOrgUser().Set("email", " ")); len(got) != 0 {
		t.Errorf("blank subfields must give no user: %v", got)
	}
}

// TestNormalizeNotes translates Enrollment::Assignable#normalize_notes as
// applied to a textarea field.
func TestNormalizeNotes(t *testing.T) {
	tests := map[string]any{
		"line_1; line_2; line_3": "line_1;\nline_2;\nline_3",
		"  one  \n\n two  ":      "one;\ntwo",
		"   ":                    nil,
	}
	for in, want := range tests {
		got := data.NormalizeNotes(in)
		switch w := want.(type) {
		case nil:
			if got != nil {
				t.Errorf("NormalizeNotes(%q) = %q, want nil", in, *got)
			}
		case string:
			if got == nil || *got != w {
				t.Errorf("NormalizeNotes(%q) = %v, want %q", in, got, w)
			}
		}
	}
}

// TestPrepareUserList translates Enrollment#prepare_user_list.
func TestPrepareUserList(t *testing.T) {
	list := data.PrepareUserList(data.NormalizeUsersText("a@x.edu; b@x.edu"))
	if got := usersJSON(t, list); got != `[{"email":"a@x.edu","role":"manager"},{"email":"b@x.edu","role":"standard"}]` {
		t.Errorf("PrepareUserList = %s", got)
	}
	list = data.PrepareUserList(data.NormalizeUsersText(`[{"email":"a@x.edu"},{"email":"b@x.edu","role":"manager"}]`))
	if got := usersJSON(t, list); got != `[{"email":"a@x.edu","role":"standard"},{"email":"b@x.edu","role":"manager"}]` {
		t.Errorf("PrepareUserList with manager = %s", got)
	}
	if got := data.PrepareUserList(nil); len(got) != 1 || !got[0].Empty() {
		t.Errorf("PrepareUserList(nil) = %v", got)
	}
}
