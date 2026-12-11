package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/notify"
	"addis-eats-api/internal/order"
	"addis-eats-api/internal/storage"
	"addis-eats-api/internal/user"
)

// application holds application-level dependencies: logger, stores, auth manager, notifier, limiters, and CORS whitelist.
type application struct {
	logger        *slog.Logger
	dishes        menu.DishReader
	orders        order.Store
	users         user.Store
	uploads       storage.Store
	notifier      *notify.Dispatcher
	tokens        *auth.Manager
	refreshTokens auth.RefreshStore
	globalLimiter *rateLimiter
	loginLimiter  *rateLimiter
	corsOrigins   []string
}

// serve starts the HTTP server with configured timeouts and API_ADDR environment handling.
func (app *application) serve() error {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	srv := &http.Server{
		Addr:         addr,
		Handler:      app.routes(),
		IdleTimeout:  time.Minute,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	app.logger.Info("starting Addis Eats API", "addr", srv.Addr)
	return srv.ListenAndServe()
}

// run initializes dependencies (refusing to start without JWT_SECRET) and starts the server.
func run() error {
	tokens, err := auth.NewManager(os.Getenv("JWT_SECRET"))
	if err != nil {
		return err
	}

	uploadDir := strings.TrimSpace(os.Getenv("UPLOAD_DIR"))
	if uploadDir == "" {
		uploadDir = "./uploads"
	}
	uploads, err := storage.NewLocalStore(uploadDir)
	if err != nil {
		return err
	}

	level := parseLogLevel(os.Getenv("LOG_LEVEL"))
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	dishes := menu.NewMemoryStore()
	orders := order.NewMemoryStore(dishes)
	users := user.NewMemoryStore()
	refreshTokens := auth.NewMemoryRefreshStore()
	notifier := notify.NewDispatcher(notify.NewLogNotifier(logger), logger)
	globalLimiter := newRateLimiter(10, 20, 3*time.Minute)
	loginLimiter := newRateLimiter(0.2, 5, 5*time.Minute)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	globalLimiter.startSweep(ctx, time.Minute)
	loginLimiter.startSweep(ctx, time.Minute)

	app := &application{
		logger:        logger,
		dishes:        dishes,
		orders:        orders,
		users:         users,
		uploads:       uploads,
		notifier:      notifier,
		tokens:        tokens,
		refreshTokens: refreshTokens,
		globalLimiter: globalLimiter,
		loginLimiter:  loginLimiter,
		corsOrigins:   parseCORSOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
	}

	return app.serve()
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func parseCORSOrigins(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{"http://localhost:3000", "http://127.0.0.1:3000"}
	}
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}
