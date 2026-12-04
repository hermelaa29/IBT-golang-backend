package main

import (
	"net/http"
)

// routes configures and returns the application router grouped by resource with a catch-all
// JSON error envelope for unrouted paths and disallowed methods.
func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	// Health
	mux.HandleFunc("GET /v1/health", app.healthHandler)

	// Dishes
	mux.HandleFunc("GET /v1/dishes", app.getMenuHandler)
	mux.HandleFunc("GET /v1/dishes/{id}", app.getDishHandler)

	// Orders
	mux.HandleFunc("POST /v1/orders", app.createOrderHandler)
	mux.HandleFunc("GET /v1/orders/{id}", app.getOrderHandler)
	mux.HandleFunc("PATCH /v1/orders/{id}", app.updateOrderStatusHandler)

	// Catch-all for unrouted paths and method-not-allowed responses
	return app.recoverPanic(app.catchAllErrors(mux))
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

// catchAllErrors intercepts ServeMux's plain-text 404/405 responses and writes JSON envelopes.
func (app *application) catchAllErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &muxErrorInterceptor{ResponseWriter: w}
		next.ServeHTTP(rw, r)

		if rw.intercepted {
			if rw.status == http.StatusMethodNotAllowed {
				app.methodNotAllowedResponse(w, r)
				return
			}
			app.notFoundResponse(w, r)
		}
	})
}

type muxErrorInterceptor struct {
	http.ResponseWriter
	status      int
	intercepted bool
}

func (m *muxErrorInterceptor) WriteHeader(code int) {
	if (code == http.StatusNotFound || code == http.StatusMethodNotAllowed) &&
		m.Header().Get("Content-Type") != "application/json" {
		m.status = code
		m.intercepted = true
		m.Header().Del("Content-Type")
		m.Header().Del("X-Content-Type-Options")
		return
	}
	m.ResponseWriter.WriteHeader(code)
}

func (m *muxErrorInterceptor) Write(b []byte) (int, error) {
	if m.intercepted {
		return len(b), nil
	}
	return m.ResponseWriter.Write(b)
}
