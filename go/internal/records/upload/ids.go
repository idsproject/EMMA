package upload

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/idsproject/emma/internal/i18n"
)

// SIDPattern is Record::EmmaIdentification::SID_PATTERN.
var SIDPattern = regexp.MustCompile(`^u[0-9a-fA-F]{8,}[g-z]\d\d$`)

// ValidSID is Record::EmmaIdentification#valid_sid?.
func ValidSID(s string) bool { return SIDPattern.MatchString(s) }

// SIDGenerator generates submission ids (generate_submission_id). The
// trailing counter cycles through 0..99 from a random start
// (Upload.sid_counter); it is held by the generator, not in package state.
type SIDGenerator struct {
	mu      sync.Mutex
	counter int
	started bool
}

// Next is generate_submission_id(time): "u" + the hex Unix time + a random
// letter g..z + the two-digit counter.
func (g *SIDGenerator) Next(t time.Time) string {
	g.mu.Lock()
	if g.started {
		g.counter = (g.counter + 1) % 100
	} else {
		g.counter = rand.IntN(100) //nolint:gosec // not security sensitive
		g.started = true
	}
	n := g.counter
	g.mu.Unlock()
	letter := 'g' + rune(rand.IntN(int('z'-'g'+1))) //nolint:gosec // not security sensitive
	return fmt.Sprintf("u%x%c%02d", t.Unix(), letter, n)
}

// Groups holds the workflow phase groups (Upload::WorkflowMethods
// WORKFLOW_GROUP) and the display state groups (STATE_GROUP from
// en.emma.page.upload.state_group).
type Groups struct {
	workflow map[string]string
	// StateGroups are the display groups in configuration order.
	StateGroups []StateGroup
	state       map[string]string
}

// StateGroup is one en.emma.page.upload.state_group entry.
type StateGroup struct {
	Name    string
	Label   string
	Tooltip string
	Show    string
	Enabled bool
	States  []string
}

// LoadGroups reads the workflow and state group configuration.
func LoadGroups(store *i18n.Store) *Groups {
	g := &Groups{workflow: map[string]string{}, state: map[string]string{}}
	for key, group := range map[string]string{
		"_create_states": "create", "_edit_states": "edit", "_remove_states": "remove",
		"_review_states": "review", "_submit_states": "submission", "_index_states": "finalization",
		"_terminal_states": "done",
	} {
		for _, s := range store.Keys("emma.workflow." + key) {
			g.workflow[s] = group
		}
	}
	sec, _ := store.Lookup("emma.page.upload.state_group")
	m, _ := sec.(map[string]any)
	for _, name := range store.Keys("emma.page.upload.state_group") {
		e, _ := m[name].(map[string]any)
		sg := StateGroup{Name: name, Enabled: true}
		sg.Label, _ = e["label"].(string)
		sg.Tooltip, _ = e["tooltip"].(string)
		sg.Show, _ = e["show"].(string)
		if v, ok := e["enabled"].(bool); ok {
			sg.Enabled = v
		}
		sg.States = strs(e["states"])
		for _, s := range sg.States {
			g.state[s] = name
		}
		g.StateGroups = append(g.StateGroups, sg)
	}
	return g
}

// WorkflowGroup is Upload::WorkflowMethods.workflow_group (default
// "create").
func (g *Groups) WorkflowGroup(state string) string {
	if v, ok := g.workflow[state]; ok {
		return v
	}
	return "create"
}

// StateGroup is Upload::WorkflowMethods.state_group (default "create").
func (g *Groups) StateGroup(state string) string {
	if v, ok := g.state[state]; ok {
		return v
	}
	return "create"
}

// Group returns a state group by name.
func (g *Groups) Group(name string) (StateGroup, bool) {
	for _, sg := range g.StateGroups {
		if sg.Name == name {
			return sg, true
		}
	}
	return StateGroup{}, false
}

// States returns the states of the named groups (filter_by_group!).
func (g *Groups) States(names ...string) []string {
	var out []string
	for _, n := range names {
		if sg, ok := g.Group(strings.ToLower(strings.TrimSpace(n))); ok {
			out = append(out, sg.States...)
		}
	}
	return out
}
