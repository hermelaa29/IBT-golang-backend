package main

import (
	"net/http"
)

// Middleware order (outermost -> innermost):
// 1. recoverPanic  - catches panics from all inner middleware/handlers and returns a 500 JSON envelope.
// 2. requestID     - assigns/propagates X-Request-ID on context and response headers.
// 3. logRequest    - logs each request once with request_id, method, path, real status, and duration.
// 4. secureHeaders - sets defensive HTTP security headers on every response.
// 5. enableCORS    - enforces the configured origin whitelist (never a wildcard) and handles preflight.
// 6. rateLimit     - enforces per-client IP token bucket rate limiting (429 + Retry-After).
func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	// Health
	mux.HandleFunc("GET /v1/health", app.healthHandler)

	// Auth (public; login guarded by stricter loginLimiter)
	mux.Handle("POST /v1/auth/login", chain(http.HandlerFunc(app.loginHandler), app.rateLimit(app.loginLimiter)))
	mux.HandleFunc("POST /v1/auth/refresh", app.refreshHandler)

	// Dishes (public reads; owning restaurant/admin image upload)
	mux.HandleFunc("GET /v1/dishes", app.getMenuHandler)
	mux.HandleFunc("GET /v1/dishes/{id}", app.getDishHandler)
	mux.HandleFunc("GET /v1/dishes/{id}/image", app.getDishImageHandler)
	mux.Handle("POST /v1/dishes/{id}/image", chain(http.HandlerFunc(app.uploadDishImageHandler), app.requireAuth, app.requireRole("restaurant", "admin")))

	// Orders (every route protected by requireAuth + requireRole)
	mux.Handle("POST /v1/orders", chain(http.HandlerFunc(app.createOrderHandler), app.requireAuth, app.requireRole("customer", "admin")))
	mux.Handle("GET /v1/orders", chain(http.HandlerFunc(app.listOrdersHandler), app.requireAuth, app.requireRole("customer", "admin")))
	mux.Handle("GET /v1/orders/{id}", chain(http.HandlerFunc(app.getOrderHandler), app.requireAuth, app.requireRole("customer", "admin")))
	mux.Handle("PATCH /v1/orders/{id}", chain(http.HandlerFunc(app.updateOrderStatusHandler), app.requireAuth, app.requireRole("customer", "admin")))

	// Docs
	mux.HandleFunc("GET /swagger", app.swaggerUIHandler)
	mux.HandleFunc("GET /swagger/", app.swaggerUIHandler)
	mux.HandleFunc("GET /swagger/openapi.json", app.openAPISpecHandler)

	return chain(
		app.catchAllErrors(mux),
		app.recoverPanic,
		app.requestID,
		app.logRequest,
		app.secureHeaders,
		app.enableCORS,
		app.rateLimit(app.globalLimiter),
	)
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
