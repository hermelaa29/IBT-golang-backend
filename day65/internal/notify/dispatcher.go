package notify

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"addis-eats-api/internal/order"
)

// Dispatcher sends notifications asynchronously off the HTTP request path with
// a fresh context, panic recovery, key-based deduplication, and exponential backoff.
type Dispatcher struct {
	notifier    Notifier
	logger      *slog.Logger
	sendTimeout time.Duration
	baseBackoff time.Duration
	maxAttempts int

	mu       sync.Mutex
	sentKeys map[string]bool
	wg       sync.WaitGroup
}

// NewDispatcher initializes a Dispatcher with production-safe defaults.
func NewDispatcher(notifier Notifier, logger *slog.Logger) *Dispatcher {
	return &Dispatcher{
		notifier:    notifier,
		logger:      logger,
		sendTimeout: 10 * time.Second,
		baseBackoff: 100 * time.Millisecond,
		maxAttempts: 3,
		sentKeys:    make(map[string]bool),
	}
}

// EnqueueOrderConfirmation renders the order confirmation and dispatches it in a background
// goroutine using a fresh context (never the HTTP request's context).
func (d *Dispatcher) EnqueueOrderConfirmation(ord order.Order) {
	if d == nil || d.notifier == nil {
		return
	}

	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer func() {
			if rec := recover(); rec != nil && d.logger != nil {
				d.logger.Error("notification panic recovered",
					"order_id", ord.ID,
					"error", rec,
				)
			}
		}()

		msg, err := RenderOrderConfirmation(ord)
		if err != nil {
			if d.logger != nil {
				d.logger.Error("failed to render notification", "order_id", ord.ID, "error", err)
			}
			return
		}

		if !d.reserveKey(msg.Key) {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), d.sendTimeout)
		defer cancel()

		var sendErr error
		backoff := d.baseBackoff
		for attempt := 1; attempt <= d.maxAttempts; attempt++ {
			sendErr = d.notifier.Send(ctx, msg)
			if sendErr == nil {
				return
			}
			if d.logger != nil {
				d.logger.Warn("notification attempt failed",
					"key", msg.Key,
					"order_id", msg.OrderID,
					"attempt", attempt,
					"error", sendErr,
				)
			}
			if attempt < d.maxAttempts {
				select {
				case <-ctx.Done():
					d.releaseKey(msg.Key)
					return
				case <-time.After(backoff):
					backoff *= 2
				}
			}
		}

		d.releaseKey(msg.Key)
		if d.logger != nil {
			d.logger.Error("notification exhausted retries",
				"key", msg.Key,
				"order_id", msg.OrderID,
				"error", sendErr,
			)
		}
	}()
}

// Wait blocks until all queued background notification goroutines have completed.
func (d *Dispatcher) Wait() {
	if d != nil {
		d.wg.Wait()
	}
}

func (d *Dispatcher) reserveKey(key string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sentKeys[key] {
		return false
	}
	d.sentKeys[key] = true
	return true
}

func (d *Dispatcher) releaseKey(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.sentKeys, key)
}
