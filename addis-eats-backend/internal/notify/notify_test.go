package notify

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"addis-eats-api/internal/order"
	"addis-eats-api/internal/validator"
)

func sampleOrder() order.Order {
	return order.Order{
		ID:          "ord_test1234",
		UserID:      "usr_1",
		Customer:    "Abebe <script>alert(1)</script>",
		Phone:       validator.Phone("+251911223344"),
		Area:        "Bole Medhanialem",
		TotalSantim: 29100,
		Status:      "pending",
		Items: []order.OrderItem{
			{DishID: 1, DishName: "Shiro Tegabino", Quantity: 2, PriceSantim: 14550, LineSantim: 29100},
		},
	}
}

func TestRenderMultipartAlternativeUTF8AndHTMLEscape(t *testing.T) {
	msg, err := RenderOrderConfirmation(sampleOrder())
	if err != nil {
		t.Fatalf("RenderOrderConfirmation failed: %v", err)
	}
	if msg.Key != "order_confirmed:ord_test1234" {
		t.Errorf("key = %q, want 'order_confirmed:ord_test1234'", msg.Key)
	}
	if strings.Contains(msg.HTMLBody, "<script>") {
		t.Errorf("html/template failed to escape <script>: %s", msg.HTMLBody)
	}

	mr := multipart.NewReader(strings.NewReader(msg.MIMEBody), msg.Boundary)
	var seenTypes []string
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("NextPart failed: %v", err)
		}
		mediaType, params, err := mime.ParseMediaType(p.Header.Get("Content-Type"))
		if err != nil {
			t.Fatalf("ParseMediaType failed: %v", err)
		}
		if !strings.EqualFold(params["charset"], "UTF-8") {
			t.Errorf("part %s charset = %q, want UTF-8", mediaType, params["charset"])
		}
		seenTypes = append(seenTypes, mediaType)
	}
	if len(seenTypes) != 2 || seenTypes[0] != "text/plain" || seenTypes[1] != "text/html" {
		t.Errorf("parts = %v, want [text/plain text/html]", seenTypes)
	}
}

type flakyNotifier struct {
	attempts atomic.Int32
	failUpTo int32
}

func (f *flakyNotifier) Send(_ context.Context, _ Message) error {
	n := f.attempts.Add(1)
	if n <= f.failUpTo {
		return errors.New("temporary smtp outage")
	}
	return nil
}

func TestDispatcherRetryBackoffAndDedup(t *testing.T) {
	flaky := &flakyNotifier{failUpTo: 2}
	var buf bytes.Buffer
	d := NewDispatcher(flaky, slog.New(slog.NewJSONHandler(&buf, nil)))
	d.baseBackoff = 5 * time.Millisecond

	ord := sampleOrder()
	d.EnqueueOrderConfirmation(ord)
	d.Wait()

	if flaky.attempts.Load() != 3 {
		t.Fatalf("attempts = %d, want 3 (1 initial + 2 retries)", flaky.attempts.Load())
	}

	// Enqueueing same order again must deduplicate by key
	d.EnqueueOrderConfirmation(ord)
	d.Wait()
	if flaky.attempts.Load() != 3 {
		t.Errorf("expected deduplication to skip duplicate key, got %d attempts", flaky.attempts.Load())
	}
}

type panicNotifier struct{}

func (p *panicNotifier) Send(_ context.Context, _ Message) error {
	panic("boom inside notifier")
}

func TestDispatcherPanicRecovery(t *testing.T) {
	var buf bytes.Buffer
	d := NewDispatcher(&panicNotifier{}, slog.New(slog.NewJSONHandler(&buf, nil)))
	d.EnqueueOrderConfirmation(sampleOrder())
	d.Wait()

	if !strings.Contains(buf.String(), "notification panic recovered") {
		t.Errorf("expected panic recovery log line, got: %s", buf.String())
	}
}
