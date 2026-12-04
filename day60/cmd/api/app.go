package main

import (
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
)

// application holds application-level dependencies: logger, stores, and CORS whitelist.
type application struct {
	logger      *slog.Logger
	dishes      menu.DishReader
	orders      order.Store
	corsOrigins []string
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

// run initializes dependencies and starts the server.
func run() error {
	level := parseLogLevel(os.Getenv("LOG_LEVEL"))
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	dishes := menu.NewMemoryStore()
	orders := order.NewMemoryStore(dishes)

	app := &application{
		logger:      logger,
		dishes:      dishes,
		orders:      orders,
		corsOrigins: parseCORSOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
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
