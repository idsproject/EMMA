package web

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/alexedwards/scs/v2"

	"github.com/idsproject/emma/internal/session"
)

// Flash message types rendered by the layout (alerts first, then notices).
const (
	FlashAlert  = "alert"
	FlashNotice = "notice"
)

// FlashTypes lists the types in the order the layout renders them.
var FlashTypes = []string{FlashAlert, FlashNotice}

// railsFlash is the shape ActionDispatch::Flash::FlashHash#to_session_value
// stores under the "flash" session key.
type railsFlash struct {
	Discard []string       `json:"discard"`
	Flashes map[string]any `json:"flashes"`
}

// Flash is the one-request flash of the current request: messages stored by
// the previous request, messages set now for the next request, and
// `flash.now` messages for this response only.
type Flash struct {
	sm  *scs.SessionManager
	ctx context.Context
	// raw is the stored flash, decoded (and removed from the session) on
	// first use, as Rails loads the flash lazily: a request that never
	// reads it (e.g. a redirect) leaves it for the next one.
	raw  any
	prev map[string][]string
	next map[string][]string
	now  map[string][]string
}

// FlashMiddleware loads (and consumes) the flash stored by the previous
// request. It must run inside the session middleware.
func FlashMiddleware(sm *scs.SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			f := &Flash{
				sm:   sm,
				ctx:  r.Context(),
				prev: map[string][]string{},
				next: map[string][]string{},
				now:  map[string][]string{},
			}
			f.raw = sm.Get(r.Context(), session.KeyFlash)
			ctx := context.WithValue(r.Context(), flashKey, f)
			f.ctx = ctx
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func decodeFlash(raw any) map[string][]string {
	out := map[string][]string{}
	b, err := json.Marshal(raw)
	if err != nil {
		return out
	}
	var rf railsFlash
	if err := json.Unmarshal(b, &rf); err != nil {
		return out
	}
	discard := map[string]bool{}
	for _, d := range rf.Discard {
		discard[d] = true
	}
	for k, v := range rf.Flashes {
		if discard[k] {
			continue
		}
		out[k] = toStrings(v)
	}
	return out
}

func toStrings(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// FlashOf returns the request flash. Outside [FlashMiddleware] it returns a
// detached flash that only supports Now.
func FlashOf(r *http.Request) *Flash {
	if f, ok := r.Context().Value(flashKey).(*Flash); ok {
		return f
	}
	return &Flash{prev: map[string][]string{}, next: map[string][]string{}, now: map[string][]string{}}
}

// load consumes the stored flash.
func (f *Flash) load() {
	if f.raw == nil {
		return
	}
	f.prev = decodeFlash(f.raw)
	f.raw = nil
	if f.sm != nil {
		f.sm.Remove(f.ctx, session.KeyFlash)
	}
}

// Set stores messages to be shown by the next request (`flash[type] = ...`).
func (f *Flash) Set(typ string, msgs ...string) {
	f.load()
	f.prev = map[string][]string{}
	f.next[typ] = msgs
	if f.sm == nil {
		return
	}
	flashes := make(map[string]any, len(f.next))
	for k, v := range f.next {
		if len(v) == 1 {
			flashes[k] = v[0]
		} else {
			flashes[k] = v
		}
	}
	f.sm.Put(f.ctx, session.KeyFlash, map[string]any{"discard": []string{}, "flashes": flashes})
}

// Now sets messages for the current response only (`flash.now[type] = ...`).
func (f *Flash) Now(typ string, msgs ...string) {
	f.now[typ] = msgs
}

// Messages returns the distinct messages of a type to render now
// (`[flash.now[type], flash[type]].flatten.compact_blank.uniq`).
func (f *Flash) Messages(typ string) []string {
	f.load()
	var out []string
	seen := map[string]bool{}
	for _, src := range [][]string{f.now[typ], f.prev[typ], f.next[typ]} {
		for _, m := range src {
			if m != "" && !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	return out
}

// Present reports whether any message is pending (`flash.present?` or
// `flash.now.present?`).
func (f *Flash) Present() bool {
	f.load()
	for _, t := range []map[string][]string{f.now, f.prev, f.next} {
		for _, v := range t {
			if len(v) > 0 {
				return true
			}
		}
	}
	return false
}
