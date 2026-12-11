package notify

import (
	"context"
	"log/slog"
	"sync"
)

// Message represents a rendered notification ready to be delivered by a Notifier.
type Message struct {
	Key      string
	OrderID  string
	Subject  string
	TextBody string
	HTMLBody string
	MIMEBody string
	Boundary string
}

// Notifier defines the delivery contract for outbound notifications.
type Notifier interface {
	Send(ctx context.Context, msg Message) error
}

// LogNotifier is a test/development Notifier that records messages in memory and logs
// only non-sensitive metadata (never address, phone, or message body).
type LogNotifier struct {
	logger *slog.Logger
	mu     sync.Mutex
	sent   []Message
}

// NewLogNotifier creates a LogNotifier writing metadata to logger.
func NewLogNotifier(logger *slog.Logger) *LogNotifier {
	return &LogNotifier{logger: logger}
}

// Send records msg and logs key, order_id, and subject without any PII or body content.
func (n *LogNotifier) Send(_ context.Context, msg Message) error {
	n.mu.Lock()
	n.sent = append(n.sent, msg)
	n.mu.Unlock()

	if n.logger != nil {
		n.logger.Info("notification dispatched",
			"key", msg.Key,
			"order_id", msg.OrderID,
			"subject", msg.Subject,
		)
	}
	return nil
}

// Sent returns a copy of all messages recorded by this LogNotifier.
func (n *LogNotifier) Sent() []Message {
	n.mu.Lock()
	defer n.mu.Unlock()

	out := make([]Message, len(n.sent))
	copy(out, n.sent)
	return out
}
