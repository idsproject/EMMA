// Package cable implements the ActionCable server protocol
// (actioncable-v1-json) that the unmodified @rails/actioncable browser
// client of the EMMA bundle speaks (app/channels/**,
// app/assets/javascripts/shared/cable-*.js):
//
//   - the server greets with {"type":"welcome"} and sends
//     {"type":"ping","message":<unix seconds>} every 3 seconds;
//   - {"command":"subscribe","identifier":"<json>"} is answered with
//     {"identifier":...,"type":"confirm_subscription"} or
//     "reject_subscription";
//   - {"command":"message","identifier":...,"data":"<json with action>"}
//     invokes the channel action;
//   - broadcasts reach the client as {"identifier":...,"message":{...}}.
//
// Connections are identified only from the server-side session (the
// signed-in user; ApplicationCable::Connection#connect), never from request
// headers. A connection without a signed-in user is refused with
// {"type":"disconnect","reason":"unauthorized","reconnect":false}.
//
// Messages are delivered only to subscriptions of the user who started the
// job that produced them, so a guessed stream id receives nothing.
package cable

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Protocol is the ActionCable subprotocol.
const Protocol = "actioncable-v1-json"

// PingInterval is ActionCable::Server::Connections::BEAT_INTERVAL.
const PingInterval = 3 * time.Second

// MaxPayloadSize is ApplicationCable::Payload::MAX_PAYLOAD_SIZE: messages
// whose JSON is at least this large carry a data_url instead of data.
const MaxPayloadSize = 8000

// User is the identity of a connection (identified_by :current_user).
type User struct {
	ID int64
	// Label is the user as text (current_user.to_s: the email).
	Label string
	// Can reports a CanCan ability of the user (action, model).
	Can func(action, model string) bool
	// Valid reports whether the session still holds the user (checked
	// periodically; nil skips the check).
	Valid func(ctx context.Context) bool
}

// Subscription is one channel subscription of a connection.
type Subscription struct {
	// Identifier is the JSON subscription identifier sent by the client.
	Identifier string
	// Channel is the channel class name ("LookupChannel").
	Channel string
	// StreamID is params[:stream_id].
	StreamID string
	// Stream is the stream the subscription receives.
	Stream string
	// User is the connection identity.
	User User

	conn *conn
}

// Channel is a channel class (ApplicationCable::Channel subclass).
type Channel interface {
	// Subscribed authorizes the subscription and returns its stream name;
	// ok false rejects it.
	Subscribed(ctx context.Context, sub *Subscription) (stream string, ok bool)
	// Perform runs a client action with its data (the parsed "data" JSON
	// without "action").
	Perform(ctx context.Context, sub *Subscription, action string, data map[string]any)
}

// Hub fans messages out to the subscriptions of this process.
type Hub struct {
	mu      sync.RWMutex
	streams map[string]map[*Subscription]struct{}
}

// NewHub returns an empty hub.
func NewHub() *Hub { return &Hub{streams: map[string]map[*Subscription]struct{}{}} }

func (h *Hub) add(s *Subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.streams[s.Stream]
	if m == nil {
		m = map[*Subscription]struct{}{}
		h.streams[s.Stream] = m
	}
	m[s] = struct{}{}
}

func (h *Hub) remove(s *Subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m := h.streams[s.Stream]; m != nil {
		delete(m, s)
		if len(m) == 0 {
			delete(h.streams, s.Stream)
		}
	}
}

// Deliver sends a message to the stream's subscriptions owned by user.
func (h *Hub) Deliver(stream string, user int64, msg json.RawMessage) int {
	h.mu.RLock()
	var subs []*Subscription
	for s := range h.streams[stream] {
		if s.User.ID == user {
			subs = append(subs, s)
		}
	}
	h.mu.RUnlock()
	for _, s := range subs {
		frame, err := json.Marshal(struct {
			Identifier string          `json:"identifier"`
			Message    json.RawMessage `json:"message"`
		}{s.Identifier, msg})
		if err == nil {
			s.conn.send(frame)
		}
	}
	return len(subs)
}

// Broadcaster sends a message to a stream (ActionCable.server.broadcast),
// for the subscriptions of one user.
type Broadcaster interface {
	Broadcast(ctx context.Context, stream string, user int64, msg any) error
}

// LocalBroadcaster delivers within this process.
type LocalBroadcaster struct{ Hub *Hub }

// Broadcast implements Broadcaster.
func (b LocalBroadcaster) Broadcast(_ context.Context, stream string, user int64, msg any) error {
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	b.Hub.Deliver(stream, user, raw)
	return nil
}

// Server is the /cable endpoint.
type Server struct {
	Logger   *slog.Logger
	Hub      *Hub
	Channels map[string]Channel
	// Identify returns the signed-in user of the request (nil if none).
	Identify func(r *http.Request) *User
	// AllowOrigin reports an acceptable Origin header
	// (allowed_request_origins, or the same origin as the host).
	AllowOrigin func(r *http.Request, origin string) bool
	// PingInterval overrides the 3 second heartbeat (tests).
	PingInterval time.Duration
	// Debug is DEBUG_CABLE (frame logging at debug level).
	Debug bool
}

type frameIn struct {
	Command    string `json:"command"`
	Identifier string `json:"identifier"`
	Data       string `json:"data"`
}

type conn struct {
	ws   *websocket.Conn
	out  chan []byte
	done chan struct{}
	once sync.Once
}

func (c *conn) send(b []byte) {
	select {
	case c.out <- b:
	case <-c.done:
	default:
		// The client is not reading; drop the connection rather than block
		// the broadcaster.
		c.close()
	}
}

func (c *conn) close() { c.once.Do(func() { close(c.done) }) }

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// ServeHTTP upgrades the request and runs the connection.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	log := s.Logger
	if log == nil {
		log = slog.Default()
	}
	if origin := r.Header.Get("Origin"); origin != "" && s.AllowOrigin != nil && !s.AllowOrigin(r, origin) {
		log.Warn("cable: request origin not allowed", "origin", origin)
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	user := s.Identify(r)
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols:       []string{Protocol},
		InsecureSkipVerify: true, // origin checked above
	})
	if err != nil {
		log.Warn("cable: upgrade failed", "err", err)
		return
	}
	defer func() { _ = ws.CloseNow() }()
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	defer cancel()
	if user == nil {
		_ = ws.Write(ctx, websocket.MessageText, mustJSON(map[string]any{"type": "disconnect", "reason": "unauthorized", "reconnect": false}))
		_ = ws.Close(websocket.StatusNormalClosure, "")
		return
	}
	c := &conn{ws: ws, out: make(chan []byte, 64), done: make(chan struct{})}
	subs := map[string]*Subscription{}
	defer func() {
		for _, sub := range subs {
			s.Hub.remove(sub)
		}
	}()
	go s.writeLoop(ctx, c, user, log)
	c.send(mustJSON(map[string]string{"type": "welcome"}))
	go func() {
		<-c.done
		cancel()
	}()
	for {
		typ, data, err := ws.Read(ctx)
		if err != nil {
			c.close()
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		var f frameIn
		if err := json.Unmarshal(data, &f); err != nil {
			log.Warn("cable: invalid frame", "err", err)
			continue
		}
		if s.Debug {
			log.Debug("cable: received", "command", f.Command, "identifier", f.Identifier)
		}
		switch f.Command {
		case "subscribe":
			if _, dup := subs[f.Identifier]; dup {
				continue
			}
			sub, ok := s.subscribe(ctx, c, f.Identifier, user)
			t := "reject_subscription"
			if ok {
				t = "confirm_subscription"
				subs[f.Identifier] = sub
				s.Hub.add(sub)
			}
			c.send(mustJSON(map[string]string{"identifier": f.Identifier, "type": t}))
		case "unsubscribe":
			if sub := subs[f.Identifier]; sub != nil {
				s.Hub.remove(sub)
				delete(subs, f.Identifier)
			}
		case "message":
			sub := subs[f.Identifier]
			if sub == nil {
				log.Warn("cable: message for unknown subscription", "identifier", f.Identifier)
				continue
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(f.Data), &payload); err != nil {
				log.Warn("cable: invalid message data", "err", err)
				continue
			}
			action, _ := payload["action"].(string)
			delete(payload, "action")
			if ch := s.Channels[sub.Channel]; ch != nil && action != "" {
				ch.Perform(ctx, sub, action, payload)
			}
		default:
			log.Warn("cable: unknown command", "command", f.Command)
		}
	}
}

func (s *Server) subscribe(ctx context.Context, c *conn, identifier string, user *User) (*Subscription, bool) {
	var params map[string]any
	if err := json.Unmarshal([]byte(identifier), &params); err != nil {
		return nil, false
	}
	name, _ := params["channel"].(string)
	ch := s.Channels[name]
	if ch == nil {
		return nil, false
	}
	sub := &Subscription{Identifier: identifier, Channel: name, User: *user, conn: c}
	switch v := params["stream_id"].(type) {
	case string:
		sub.StreamID = v
	case float64:
		sub.StreamID = strconv.FormatFloat(v, 'f', -1, 64)
	}
	stream, ok := ch.Subscribed(ctx, sub)
	if !ok {
		return nil, false
	}
	sub.Stream = stream
	return sub, true
}

func (s *Server) writeLoop(ctx context.Context, c *conn, user *User, log *slog.Logger) {
	interval := s.PingInterval
	if interval <= 0 {
		interval = PingInterval
	}
	ping := time.NewTicker(interval)
	defer ping.Stop()
	check := time.NewTicker(30 * time.Second)
	defer check.Stop()
	write := func(b []byte) bool {
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := c.ws.Write(wctx, websocket.MessageText, b); err != nil {
			if !errors.Is(err, context.Canceled) {
				log.Debug("cable: write failed", "err", err)
			}
			c.close()
			return false
		}
		return true
	}
	for {
		select {
		case <-c.done:
			_ = c.ws.Close(websocket.StatusNormalClosure, "")
			return
		case b := <-c.out:
			if !write(b) {
				return
			}
		case t := <-ping.C:
			if !write(mustJSON(map[string]any{"type": "ping", "message": t.Unix()})) {
				return
			}
		case <-check.C:
			if user.Valid != nil && !user.Valid(ctx) {
				_ = write(mustJSON(map[string]any{"type": "disconnect", "reason": "unauthorized", "reconnect": false}))
				c.close()
				return
			}
		}
	}
}
