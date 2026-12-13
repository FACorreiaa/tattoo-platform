package mailer

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"tt-platform-api/internal/platform/requestid"
)

// Outbox keeps sent messages in memory. It is the dev and test mailer: nothing leaves
// the process, and GET /dev/outbox/latest reads it. It is safe for concurrent use.
type Outbox struct {
	mu       sync.Mutex
	messages []Message
	// limited is how many of the next sends are refused as rate limited, for retryAfter.
	limited    int
	retryAfter time.Duration
}

// NewOutbox returns an empty Outbox.
func NewOutbox() *Outbox { return &Outbox{} }

// Send records m, or refuses it with ErrBadHeader like Resend does, or with a rate limit
// while RateLimitNext says so. It logs the purpose and a redacted recipient, never the body.
func (o *Outbox) Send(ctx context.Context, m Message) error {
	if err := validate(m); err != nil {
		return err
	}
	o.mu.Lock()
	if o.limited > 0 {
		o.limited--
		d := o.retryAfter
		o.mu.Unlock()
		return RateLimited(d)
	}
	o.messages = append(o.messages, m)
	o.mu.Unlock()
	slog.InfoContext(ctx, "mail queued in outbox", "request_id", requestid.From(ctx), "recipient", RedactEmail(m.To), "purpose", purpose(m))
	return nil
}

// RateLimitNext makes the next n sends fail as Resend's 429 does, with RateLimited(d),
// recording nothing, so tests can drive a rate limit without a stub server.
func (o *Outbox) RateLimitNext(n int, d time.Duration) {
	o.mu.Lock()
	o.limited, o.retryAfter = n, d
	o.mu.Unlock()
}

// Latest returns the most recent message to the address to, compared exactly.
func (o *Outbox) Latest(to string) (Message, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for i := len(o.messages) - 1; i >= 0; i-- {
		if o.messages[i].To == to {
			return o.messages[i], true
		}
	}
	return Message{}, false
}

// All returns a copy of every message, oldest first.
func (o *Outbox) All() []Message {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.messages)
}
