package csvsafe_test

import (
	"testing"

	"github.com/idsproject/emma/internal/csvsafe"
)

func TestCell(t *testing.T) {
	for in, want := range map[string]string{
		"":                   "",
		"plain":              "plain",
		"=HYPERLINK(\"x\")":  "'=HYPERLINK(\"x\")",
		"+1":                 "'+1",
		"-2":                 "'-2",
		"@SUM(A1)":           "'@SUM(A1)",
		"\tx":                "'\tx",
		"a=b":                "a=b",
		"9780306406157":      "9780306406157",
		"isbn:9780306406157": "isbn:9780306406157",
		"'already quoted":    "'already quoted",
	} {
		if got := csvsafe.Cell(in); got != want {
			t.Errorf("Cell(%q) = %q; want %q", in, got, want)
		}
	}
	if got := csvsafe.Row([]string{"=1", "ok"}); got[0] != "'=1" || got[1] != "ok" {
		t.Errorf("Row: %v", got)
	}
}
