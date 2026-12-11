package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"addis-eats-api/internal/auth"
)

type contextKey string

const (
	requestIDContextKey contextKey = "request_id"
	loggerContextKey    contextKey = "logger"
	claimsContextKey    contextKey = "auth_claims"
	requestMetaKey      contextKey = "request_meta"
)

type requestMeta struct {
	role string
}

type middleware func(http.Handler) http.Handler

// chain wraps h in wrappers such that the first wrapper in the slice is outermost.
func chain(h http.Handler, wrappers ...middleware) http.Handler {
	for i := len(wrappers) - 1; i >= 0; i-- {
		h = wrappers[i](h)
	}
	return h
}

// recoverPanic recovers from panics in downstream middleware or handlers and returns a 500 JSON envelope.
func (app *application) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				w.Header().Set("Connection", "close")
				app.loggerFor(r).Error("server panic recovered", "error", err, "path", r.URL.Path)
				app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered an unexpected error")
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// requestID propagates a safe inbound X-Request-ID or generates one via crypto/rand,
// attaches it and a correlated child logger to the request context, and sets X-Request-ID.
func (app *application) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := sanitizeRequestID(r.Header.Get("X-Request-ID"))
		if id == "" {
			id = generateRequestID()
		}

		w.Header().Set("X-Request-ID", id)
		reqLogger := app.logger.With("request_id", id)
		meta := &requestMeta{role: "anonymous"}
		ctx := context.WithValue(r.Context(), requestIDContextKey, id)
		ctx = context.WithValue(ctx, loggerContextKey, reqLogger)
		ctx = context.WithValue(ctx, requestMetaKey, meta)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// loggerFor returns the request-scoped logger with request_id, or the base logger.
func (app *application) loggerFor(r *http.Request) *slog.Logger {
	if l, ok := r.Context().Value(loggerContextKey).(*slog.Logger); ok && l != nil {
		return l
	}
	return app.logger
}

// logRequest records one structured log line per request with its real status code,
// numeric duration_ms, and request_id, applying a level policy so /v1/health does not flood INFO.
func (app *application) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)

		logger := app.loggerFor(r)
		role := "anonymous"
		if meta, ok := r.Context().Value(requestMetaKey).(*requestMeta); ok && meta != nil && meta.role != "" {
			role = meta.role
		}
		durationMS := float64(time.Since(start).Microseconds()) / 1000.0
		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"role", role,
			"status", rec.status,
			"duration_ms", durationMS,
		}

		switch {
		case rec.status >= http.StatusInternalServerError:
			logger.Error("http request", attrs...)
		case rec.status >= http.StatusBadRequest:
			logger.Warn("http request", attrs...)
		case r.URL.Path == "/v1/health":
			logger.Debug("http request", attrs...)
		default:
			logger.Info("http request", attrs...)
		}
	})
}

// secureHeaders sets defensive HTTP security headers to every response.
func (app *application) secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/swagger") {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' https://unpkg.com; style-src 'self' 'unsafe-inline' https://unpkg.com; img-src 'self' data:")
		} else {
			w.Header().Set("Content-Security-Policy", "default-src 'none'")
		}

		next.ServeHTTP(w, r)
	})
}

// enableCORS enforces the configured origin whitelist (never a wildcard) and handles preflight.
func (app *application) enableCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		w.Header().Add("Vary", "Access-Control-Request-Method")

		origin := r.Header.Get("Origin")
		if origin != "" && slices.Contains(app.corsOrigins, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// rateLimit enforces a per-client rate limiter without holding any lock across next.ServeHTTP.
func (app *application) rateLimit(limiter *rateLimiter) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if limiter != nil {
				if allowed, retryAfter := limiter.allow(clientIP(r)); !allowed {
					w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
					app.handleError(w, r, errRateLimited)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requireAuth verifies the Bearer JWT on protected routes and attaches verified claims to context.
func (app *application) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		token, ok := strings.CutPrefix(authHeader, "Bearer ")
		if !ok || strings.TrimSpace(token) == "" {
			app.handleError(w, r, errUnauthorized)
			return
		}

		claims, err := app.tokens.VerifyAccessToken(strings.TrimSpace(token))
		if err != nil {
			app.handleError(w, r, err)
			return
		}

		if meta, ok := r.Context().Value(requestMetaKey).(*requestMeta); ok && meta != nil {
			meta.role = claims.Role
		}
		ctx := context.WithValue(r.Context(), claimsContextKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireRole enforces route-level RBAC (401 if unauthenticated, 403 if role not permitted).
func (app *application) requireRole(roles ...string) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := app.claimsFromContext(r)
			if !ok {
				app.handleError(w, r, errUnauthorized)
				return
			}
			if !slices.Contains(roles, claims.Role) {
				app.handleError(w, r, errForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (app *application) claimsFromContext(r *http.Request) (auth.Claims, bool) {
	claims, ok := r.Context().Value(claimsContextKey).(auth.Claims)
	return claims, ok
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (sr *statusRecorder) WriteHeader(code int) {
	if !sr.wroteHeader {
		sr.status = code
		sr.wroteHeader = true
	}
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(b []byte) (int, error) {
	if !sr.wroteHeader {
		sr.wroteHeader = true
	}
	return sr.ResponseWriter.Write(b)
}

func sanitizeRequestID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 {
		return ""
	}
	for _, r := range s {
		if r < 0x21 || r > 0x7e {
			return ""
		}
	}
	return s
}

func generateRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "req_fallback"
	}
	return "req_" + hex.EncodeToString(b)
}
