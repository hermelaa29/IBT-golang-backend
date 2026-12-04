package main

import (
	"net/http"
	"strings"
)

// routes configures and returns the application router with all registered routes.
func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", app.healthHandler)
	mux.HandleFunc("GET /menu", app.getMenuHandler)
	mux.HandleFunc("GET /menu/{id}", app.getDishHandler)
	mux.HandleFunc("POST /orders", app.createOrderHandler)

	return app.recoverPanic(app.envelopeMuxErrors(mux))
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

// envelopeMuxErrors converts ServeMux's plain-text 404/405 responses into JSON envelopes.
func (app *application) envelopeMuxErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &muxErrorInterceptor{ResponseWriter: w}
		next.ServeHTTP(rw, r)

		if rw.intercepted {
			msg := http.StatusText(rw.status)
			app.errorResponse(w, r, rw.status, strings.ToLower(msg))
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
