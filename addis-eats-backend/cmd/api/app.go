package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"addis-eats-api/internal/menu"
)

// application holds application-level dependencies: logger and menu store.
type application struct {
	logger *slog.Logger
	store  menu.DishReader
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

	app.logger.Info("starting Addis Eats menu service", "addr", srv.Addr)
	return srv.ListenAndServe()
}

// run initializes dependencies and starts the server.
func run() error {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	store := menu.NewMemoryStore()

	app := &application{
		logger: logger,
		store:  store,
	}

	return app.serve()
}
