package runstate_test

import (
	"testing"
	"time"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/runstate"
	"github.com/idsproject/emma/locales"
)

func states(t *testing.T) (*runstate.States, *i18n.Store) {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	st, err := runstate.LoadStates(store)
	if err != nil {
		t.Fatal(err)
	}
	return st, store
}

func TestNew(t *testing.T) {
	st, _ := states(t)
	tests := []struct {
		name   string
		source any
		status string
		code   int
		text   string
	}{
		{"nil is available", nil, "available", 200, "EMMA is available"},
		{"true is available", true, "available", 200, "EMMA is available"},
		{"false is unavailable", false, "unavailable", 503, "EMMA is temporarily unavailable for maintenance"},
		{"string false", "false", "unavailable", 503, "EMMA is temporarily unavailable for maintenance"},
		{"json", `{"state":"unavailable","code":503,"message":"<b>Back</b> soon","retry_after":"120"}`, "unavailable", 503, "Back soon"},
		{"invalid", "garbage", "available", 200, `invalid: "garbage"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs := st.New(tt.source)
			if rs.Status() != tt.status || rs.Code() != tt.code || rs.Text() != tt.text {
				t.Errorf("got %s %d %q", rs.Status(), rs.Code(), rs.Text())
			}
		})
	}
	rs := st.New(`{"state":"unavailable","retry_after":"120"}`)
	if rs.RetryValue() != "120" {
		t.Errorf("RetryValue = %q", rs.RetryValue())
	}
	rs = st.New(`{"state":"unavailable","after":"in 30 minutes"}`)
	if v := rs.RetryValue(); v == "" {
		t.Error("duration after should give a date")
	} else if _, err := time.Parse(time.RFC1123, v); err != nil {
		t.Errorf("RetryValue %q: %v", v, err)
	}
}

func TestHolder(t *testing.T) {
	st, _ := states(t)
	h := runstate.NewHolder(st, true)
	if !h.Unavailable() {
		t.Fatal("SERVICE_UNAVAILABLE should start unavailable")
	}
	if w := h.Update(nil); w != "" {
		t.Errorf("warning %q", w)
	}
	if h.Unavailable() {
		t.Error("CLEARABLE update should make the system available")
	}
	if w := h.Update(map[string]any{"state": "unavailable"}); w == "" || h.Unavailable() {
		t.Errorf("parameters must be ignored under CLEARABLE: %q", w)
	}
}

func TestExemptions(t *testing.T) {
	_, store := states(t)
	ex := runstate.LoadExemptions(store)
	tests := []struct {
		ctrl, action string
		redirect     bool
	}{
		{"health", "run_state", false},
		{"metrics", "test", false},
		{"help", "index", false},
		{"home", "main", false},
		{"home", "dashboard", true},
		{"user/sessions", "sign_in_as", false},
		{"upload", "index", true},
	}
	for _, tt := range tests {
		if got := ex.Redirect(tt.ctrl, tt.action); got != tt.redirect {
			t.Errorf("Redirect(%s, %s) = %v", tt.ctrl, tt.action, got)
		}
	}
}
