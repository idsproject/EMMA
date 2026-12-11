package cable

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NotifyChannel is the PostgreSQL notification channel of the broadcaster
// (the Rails production cable adapter is PostgreSQL LISTEN/NOTIFY).
const NotifyChannel = "emma_cable"

type envelope struct {
	Stream  string          `json:"s"`
	User    int64           `json:"u"`
	Message json.RawMessage `json:"m"`
}

// PGBroadcaster sends broadcasts through PostgreSQL NOTIFY so that every
// EMMA process (replica) delivers them to its own connections; Listen
// receives them.
type PGBroadcaster struct {
	Pool   *pgxpool.Pool
	Hub    *Hub
	Logger *slog.Logger
}

// Broadcast implements Broadcaster. A message too large for a notification
// is delivered locally only.
func (b *PGBroadcaster) Broadcast(ctx context.Context, stream string, user int64, msg any) error {
	raw, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("cable broadcast: %w", err)
	}
	env, err := json.Marshal(envelope{Stream: stream, User: user, Message: raw})
	if err != nil {
		return fmt.Errorf("cable broadcast: %w", err)
	}
	if len(env) >= MaxPayloadSize {
		b.Hub.Deliver(stream, user, raw)
		return nil
	}
	if _, err := b.Pool.Exec(ctx, "SELECT pg_notify($1, $2)", NotifyChannel, string(env)); err != nil {
		return fmt.Errorf("cable broadcast: %w", err)
	}
	return nil
}

// Listen delivers notifications to the hub until ctx is done, reconnecting
// after errors.
func (b *PGBroadcaster) Listen(ctx context.Context) {
	for ctx.Err() == nil {
		if err := b.listen(ctx); err != nil && ctx.Err() == nil {
			b.Logger.Warn("cable: listener stopped", "err", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
}

func (b *PGBroadcaster) listen(ctx context.Context) error {
	c, err := b.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire: %w", err)
	}
	defer c.Release()
	if _, err := c.Exec(ctx, "LISTEN "+NotifyChannel); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer func() { _, _ = c.Exec(context.WithoutCancel(ctx), "UNLISTEN "+NotifyChannel) }()
	for {
		n, err := c.Conn().WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("wait: %w", err)
		}
		var env envelope
		if err := json.Unmarshal([]byte(n.Payload), &env); err != nil {
			b.Logger.Warn("cable: invalid notification", "err", err)
			continue
		}
		b.Hub.Deliver(env.Stream, env.User, env.Message)
	}
}
