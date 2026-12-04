// Package runstate translates app/models/run_state.rb: the system
// availability state reported by /health/run_state and used to divert
// requests to /system_unavailable.
package runstate

import (
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/idsproject/emma/internal/i18n"
)

// CLEARABLE: PUT "/health/run_state" clears the RunState initially set at
// system startup, allowing a system which starts unavailable to be made
// available at some point.
const CLEARABLE = true

// DYNAMIC: allow RunState to be changed dynamically (not recommended for
// production; false in the Rails application).
const DYNAMIC = false

// STATIC: RunState is set at system startup and cannot be changed.
const STATIC = !CLEARABLE && !DYNAMIC

// Status names (the keys of en.emma.page.health.action.run_state.state).
const (
	Available   = "available"
	Unavailable = "unavailable"
)

// Entry is one key/value of the run state hash, in insertion order.
type Entry struct {
	Key   string
	Value any
}

// RunState is a system availability state.
type RunState struct {
	// Hash holds the state's hash entries (state, code, text, ...) in order;
	// it is what the JSON and XML views render.
	Hash []Entry

	status string
	code   int
	text   string
	html   template.HTML
	// after is either a duration in seconds (afterSecs) or a timestamp.
	afterSecs int
	afterTime time.Time
}

// States holds the configured run states (RunState::STATE), with
// available first and unavailable last.
type States struct {
	order []string
	props map[string][]Entry
}

// LoadStates reads RunState::STATE from
// en.emma.page.health.action.run_state.state.
func LoadStates(store *i18n.Store) (*States, error) {
	section := store.ConfigPageSection("health", "run_state", "state")
	st := &States{props: map[string][]Entry{}}
	for _, name := range []string{Available, Unavailable} {
		entry, ok := section[name].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("runstate: missing state %q in configuration: %w", name, i18n.ErrYAML)
		}
		values := []Entry{{Key: "state", Value: name}}
		if prop, ok := entry["property"].(map[string]any); ok {
			for _, k := range []string{"code", "text", "html", "message", "retry_after"} {
				if v, ok := prop[k]; ok {
					values = append(values, Entry{Key: k, Value: v})
				}
			}
		}
		st.order = append(st.order, name)
		st.props[name] = values
	}
	return st, nil
}

// New creates a run state.
//
// With a nil source, or a true value, the state indicates that the system is
// available; with false (or "false") that it is unavailable. A JSON object
// supplies explicit properties.
func (st *States) New(source any) *RunState {
	rs := &RunState{}
	switch s := source.(type) {
	case nil:
		rs.merge(st.props[Available])
	case bool:
		if s {
			rs.merge(st.props[Available])
		} else {
			rs.merge(st.props[Unavailable])
		}
	case string:
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true", "yes", "on":
			rs.merge(st.props[Available])
		case "false", "no", "off":
			rs.merge(st.props[Unavailable])
		default:
			var m map[string]any
			if err := json.Unmarshal([]byte(s), &m); err == nil {
				rs.mergeMap(m)
			} else {
				rs.merge(st.props[Available])
				rs.merge([]Entry{{Key: "text", Value: "invalid: " + strconv.Quote(s)}})
			}
		}
	case map[string]any:
		rs.mergeMap(s)
	default:
		rs.merge(st.props[Available])
		rs.merge([]Entry{{Key: "text", Value: fmt.Sprintf("invalid: %v", s)}})
	}
	if rs.status == "" {
		rs.status = Available
	}
	if rs.code == 0 {
		rs.code = st.intProp(rs.status, "code")
	}
	if rs.text == "" {
		rs.text = st.strProp(rs.status, "text")
	}
	if rs.html == "" {
		rs.html = template.HTML(html.EscapeString(rs.text)) //nolint:gosec // escaped
	}
	return rs
}

func (st *States) strProp(status, key string) string {
	for _, e := range st.props[status] {
		if e.Key == key {
			s, _ := e.Value.(string)
			return s
		}
	}
	return ""
}

func (st *States) intProp(status, key string) int {
	for _, e := range st.props[status] {
		if e.Key == key {
			if i, ok := e.Value.(int); ok {
				return i
			}
		}
	}
	return 0
}

func (rs *RunState) mergeMap(m map[string]any) {
	var entries []Entry
	for _, k := range []string{"state", "code", "text", "html", "message", "after", "retry_after"} {
		if v, ok := m[k]; ok {
			entries = append(entries, Entry{Key: k, Value: v})
		}
	}
	rs.merge(entries)
}

var reTags = regexp.MustCompile(`<[^>]*>`)
var reSpace = regexp.MustCompile(`\s+`)

// merge is RunState#merge!: set/update the hash and the derived attributes.
func (rs *RunState) merge(entries []Entry) {
	get := func(k string) (any, bool) {
		for _, e := range entries {
			if e.Key == k {
				return e.Value, true
			}
		}
		return nil, false
	}
	for _, e := range entries {
		rs.set(e.Key, e.Value)
	}
	if v, ok := get("state"); ok && v != nil {
		rs.status = strings.TrimSpace(fmt.Sprint(v))
	}
	if v, ok := get("code"); ok {
		switch c := v.(type) {
		case int:
			rs.code = c
		case float64:
			rs.code = int(c)
		case string:
			rs.code, _ = strconv.Atoi(strings.TrimSpace(c))
		}
	}
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := get(k); ok && v != nil {
				if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
					return s
				}
			}
		}
		return ""
	}
	if h := str("html", "message"); h != "" {
		rs.html = template.HTML(h) //nolint:gosec // configured or administrator-supplied
	}
	if t := str("text", "message", "html"); t != "" {
		t = reSpace.ReplaceAllString(strings.TrimSpace(html.UnescapeString(reTags.ReplaceAllString(t, ""))), " ")
		if t != "" {
			rs.text = t
		}
	}
	if a := str("after", "retry_after"); a != "" {
		rs.afterSecs, rs.afterTime = timestampOrDuration(a, time.Now())
	}
}

func (rs *RunState) set(key string, value any) {
	for i, e := range rs.Hash {
		if e.Key == key {
			rs.Hash[i].Value = value
			return
		}
	}
	rs.Hash = append(rs.Hash, Entry{Key: key, Value: value})
}

// Status is the run state status (one of the configured state names).
func (rs *RunState) Status() string { return rs.status }

// Code is the HTTP result code associated with the run state.
func (rs *RunState) Code() int { return rs.code }

// Text is the text-only message associated with the run state.
func (rs *RunState) Text() string { return rs.text }

// HTML is the HTML-ready message associated with the run state.
func (rs *RunState) HTML() template.HTML { return rs.html }

// IsAvailable indicates whether the system should be available.
func (rs *RunState) IsAvailable() bool { return rs.status == Available }

// IsUnavailable indicates whether the system should be unavailable.
func (rs *RunState) IsUnavailable() bool { return !rs.IsAvailable() }

// RetryValue is the value for the 'Retry-After' header: either a duration
// in seconds, or an HTTP date; "" if not set.
func (rs *RunState) RetryValue() string {
	switch {
	case !rs.afterTime.IsZero():
		return rs.afterTime.UTC().Format(time.RFC1123)
	case rs.afterSecs > 0:
		return strconv.Itoa(rs.afterSecs)
	}
	return ""
}

var (
	reDigits   = regexp.MustCompile(`^\d+$`)
	reDuration = regexp.MustCompile(`(?i)^\s*(?:\+|in)?\s*(\d+)(?:\.|\s+)?(seconds?|secs?|minutes?|mins?|hours?|hrs?|days?|dys?|weeks?|wks?)\s*$`)
)

// timestampOrDuration transforms a value into either a duration (an integral
// number of seconds) or a fixed timestamp ("+ 30.minutes", "in 2 hours").
func timestampOrDuration(v string, now time.Time) (int, time.Time) {
	v = strings.TrimSpace(v)
	if reDigits.MatchString(v) {
		n, _ := strconv.Atoi(v)
		return n, time.Time{}
	}
	m := reDuration.FindStringSubmatch(v)
	if m == nil {
		return 0, time.Time{}
	}
	n, _ := strconv.Atoi(m[1])
	unit := time.Second
	switch u := strings.ToLower(m[2]); {
	case strings.HasPrefix(u, "min"):
		unit = time.Minute
	case strings.HasPrefix(u, "h"):
		unit = time.Hour
	case strings.HasPrefix(u, "d"):
		unit = 24 * time.Hour
	case strings.HasPrefix(u, "w"):
		unit = 7 * 24 * time.Hour
	}
	return 0, now.Add(time.Duration(n) * unit)
}

// Holder keeps the current run state (RunState.current) for the process.
type Holder struct {
	mu      sync.RWMutex
	states  *States
	current *RunState
}

// NewHolder establishes the configured system availability: unavailable
// when SERVICE_UNAVAILABLE is true (`set_current(!SERVICE_UNAVAILABLE)`).
func NewHolder(states *States, serviceUnavailable bool) *Holder {
	h := &Holder{states: states}
	h.current = states.New(!serviceUnavailable)
	return h
}

// Current returns the current run state.
func (h *Holder) Current() *RunState {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.current == nil {
		return h.states.New(nil)
	}
	return h.current
}

// Unavailable is `RunState.unavailable?`.
func (h *Holder) Unavailable() bool {
	return h.Current().IsUnavailable()
}

// Set replaces the current run state (RunState.set_current).
func (h *Holder) Set(source any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.current = h.states.New(source)
}

// Clear clears the current run state (RunState.clear_current); it becomes
// the default (available) state.
func (h *Holder) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.current = nil
}

// Update is HealthConcern#update_run_state: with DYNAMIC the state is set
// from source; with CLEARABLE it is cleared (source ignored); otherwise
// nothing happens. It returns a warning to log, if any.
func (h *Holder) Update(source any) string {
	switch {
	case DYNAMIC:
		h.Set(source)
		return ""
	case CLEARABLE:
		h.Clear()
		if source != nil {
			return "parameters ignored (RunState::CLEARABLE)"
		}
		return ""
	default:
		return "skipped (RunState::STATIC)"
	}
}
