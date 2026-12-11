package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/notify"
	"addis-eats-api/internal/order"
	"addis-eats-api/internal/user"
)

type slowFailingNotifier struct {
	delay  time.Duration
	ctxErr error
}

func (s *slowFailingNotifier) Send(ctx context.Context, _ notify.Message) error {
	select {
	case <-time.After(s.delay):
		s.ctxErr = ctx.Err()
		return errors.New("downstream mail provider down")
	case <-ctx.Done():
		s.ctxErr = ctx.Err()
		return ctx.Err()
	}
}

func TestOrder201FastWhileNotifierFailsAndUsesFreshContext(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	dishes := menu.NewMemoryStore()
	tokens, _ := auth.NewManager("test-jwt-secret-key-at-least-32-bytes")
	slow := &slowFailingNotifier{delay: 80 * time.Millisecond}
	disp := notify.NewDispatcher(slow, logger)

	app := &application{
		logger:        logger,
		dishes:        dishes,
		orders:        order.NewMemoryStore(dishes),
		users:         user.NewMemoryStore(),
		notifier:      disp,
		tokens:        tokens,
		refreshTokens: auth.NewMemoryRefreshStore(),
		corsOrigins:   []string{"http://localhost:3000"},
	}
	handler := app.routes()

	tok, _ := app.tokens.IssueAccessToken("usr_1", "customer")
	reqCtx, cancel := context.WithCancel(context.Background())
	payload := `{"customer":"Abebe Bikila","phone":"0911223344","area":"Bole Medhanialem","items":[{"dish_id":1,"quantity":1}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader(payload)).WithContext(reqCtx)
	req.Header.Set("Authorization", "Bearer "+tok)

	start := time.Now()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	elapsed := time.Since(start)

	// Cancel the HTTP request context immediately after response
	cancel()

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	if elapsed >= 50*time.Millisecond {
		t.Errorf("POST /v1/orders took %v, expected immediate return off request path", elapsed)
	}

	disp.Wait()
	if slow.ctxErr != nil {
		t.Errorf("expected fresh context (ctx.Err() == nil) despite cancelled request ctx, got %v", slow.ctxErr)
	}

	// Ensure no phone, address/area, or body appears in any log line
	logs := logBuf.String()
	for _, sensitive := range []string{"0911223344", "251911223344", "Bole Medhanialem", "Shiro Tegabino", "Hello Abebe"} {
		if strings.Contains(logs, sensitive) {
			t.Errorf("log output leaked sensitive value %q:\n%s", sensitive, logs)
		}
	}
}
