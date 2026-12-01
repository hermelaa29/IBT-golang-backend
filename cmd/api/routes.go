package main

import (
	"net/http"
)

// routes configures and returns the application router with all registered routes.
func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", app.healthHandler)
	mux.HandleFunc("GET /menu", app.getMenuHandler)
	mux.HandleFunc("GET /menu/{id}", app.getDishHandler)

	return app.recoverPanic(mux)
}

// recoverPanic recovers from panics and returns a 500 JSON envelope.
func (app *application) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				w.Header().Set("Connection", "close")
				app.logger.Error("server panic recovered", "error", err, "path", r.URL.Path)
				app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered an unexpected error")
			}
		}()

		next.ServeHTTP(w, r)
	})
}
