package mailer

import (
	"context"
	"log/slog"
	"slices"
	"sync"

	"tt-platform-api/internal/platform/requestid"
)

// Outbox keeps sent messages in memory. It is the dev and test mailer: nothing leaves
// the process, and GET /dev/outbox/latest reads it. It is safe for concurrent use.
type Outbox struct {
	mu       sync.Mutex
	messages []Message
}

// NewOutbox returns an empty Outbox.
func NewOutbox() *Outbox { return &Outbox{} }

// Send records m, or refuses it with ErrBadHeader like Resend does. It logs the purpose and a redacted recipient, never the body.
func (o *Outbox) Send(ctx context.Context, m Message) error {
	if err := validate(m); err != nil {
		return err
	}
	o.mu.Lock()
	o.messages = append(o.messages, m)
	o.mu.Unlock()
	slog.InfoContext(ctx, "mail queued in outbox", "request_id", requestid.From(ctx), "recipient", RedactEmail(m.To), "purpose", purpose(m))
	return nil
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
