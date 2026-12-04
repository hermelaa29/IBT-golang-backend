package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
)

// application holds application-level dependencies: logger, menu reader, and order store.
type application struct {
	logger *slog.Logger
	dishes menu.DishReader
	orders order.Store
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
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	dishes := menu.NewMemoryStore()
	orders := order.NewMemoryStore(dishes)

	app := &application{
		logger: logger,
		dishes: dishes,
		orders: orders,
	}

	return app.serve()
}
