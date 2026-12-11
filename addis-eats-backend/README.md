# Addis Eats API (`addis-eats-api`)

Versioned (`/v1`) REST API for Addis Eats dishes and orders, backed by thread-safe `menu.DishReader` and `order.Store` in-memory stores and `internal/validator` field validation.

## Project Structure

```text
addis-eats-backend/
├── cmd/
│   └── api/
│       ├── main.go       # Entrypoint
│       ├── app.go        # application struct, JWT_SECRET check, JSON slog logger, timeouts & CORS
│       ├── auth.go       # loginHandler (POST /v1/auth/login) and refreshHandler (POST /v1/auth/refresh)
│       ├── auth_test.go  # Auth, JWT_SECRET, rotation, timing-parity, and log-redaction tests
│       ├── authz_test.go # 12 authorization & BOLA tests (401/403/404, token-scoped lists, role logging)
│       ├── docs.go       # Swagger UI (/swagger) and OpenAPI spec (/swagger/openapi.json) handlers
│       ├── middleware.go # chain helper, loggerFor, requireAuth, requireRole & 5 wrappers
│       ├── middleware_test.go # Tests for panic recovery, JSON logging/level policy, security headers, CORS & Swagger
│       ├── notify_test.go # Async order confirmation, fresh context & PII-free log tests
│       ├── policy.go     # Object-level ownership policies (canViewDish, canViewOrder, canUpdateOrder)
│       ├── ratelimit.go  # Per-client token bucket limiter with background stale-entry sweep
│       ├── routes.go     # /v1 resource-grouped routes, role guards, login limiter & catchAllErrors
│       ├── security_test.go # Rate limiting (429 + Retry-After), sweep & per-role PATCH struct tests
│       ├── uploads.go    # Multipart dish image upload & safe serving handlers
│       └── uploads_test.go # 8-row dish image upload security & two-system ordering tests
│       ├── health.go     # healthHandler
│       ├── menu.go       # getMenuHandler, getDishHandler & whitelisted query parser
│       ├── orders.go     # createOrderHandler, getOrderHandler, updateOrderStatusHandler
│       ├── helpers.go    # handleError, ok, created, writeJSON, readID, readString, readBool, readSort, readInt, validateQueryParams, readJSON
│       └── api_test.go   # Unit, HTTP handler, validation (422), pagination & concurrency tests
├── internal/
│   ├── auth/
│   │   ├── auth.go       # HS256 JWT Manager (pinned alg/iss/aud/exp) & single-use RefreshStore
│   │   └── auth_test.go  # Isolated JWT & refresh-rotation unit tests
│   ├── menu/
│   │   ├── models.go     # Dish, Filter & Metadata (pagination)
│   │   └── store.go      # DishReader interface & sync.RWMutex memoryStore
│   ├── notify/
│   │   ├── notifier.go   # Notifier interface & LogNotifier (metadata-only logging)
│   │   ├── render.go     # Embedded text/html templates & multipart/alternative UTF-8 builder
│   │   ├── dispatcher.go # Async Dispatcher (fresh ctx, panic recovery, dedup, exponential backoff)
│   │   ├── notify_test.go # Template, backoff, dedup & panic recovery tests
│   │   └── templates/    # Embedded order_confirmation.txt and order_confirmation.html
│   ├── order/
│   │   ├── models.go     # CreateInput, Order, OrderItem, ItemInput (RFC 3339 timestamps)
│   │   └── store.go      # order.Store interface, normalization, validation, crypto/rand IDs & status state machine
│   ├── storage/
│   │   ├── local.go      # storage.Store interface & path-contained LocalStore
│   │   └── local_test.go # Isolated LocalStore save/open/delete & traversal tests
│   └── user/
│       ├── models.go     # User domain type (PasswordHash excluded from JSON)
│       ├── store.go      # user.Store interface, bcrypt hashing & constant-work timing parity
│       └── store_test.go # Isolated user auth & timing-parity tests
│   └── validator/
│       ├── validator.go      # Validator, ValidationError, NormalizePhone, NormalizeArea & predicates
│       └── validator_test.go # Isolated unit tests for validator & normalization
├── docs/
│   ├── embed.go          # go:embed wrapper for openapi.json
│   └── openapi.json      # OpenAPI 3.0.3 specification for all 6 endpoints
├── go.mod
├── requests.http
└── README.md
```

## Endpoint Reference

All responses—including `400`, `404`, `405`, `409`, `422`, and `500` errors on unrouted paths—return `Content-Type: application/json` with a top-level JSON envelope. All monetary values are integers in **santim**, statuses are lowercase strings, and timestamps are **RFC 3339 (UTC)**.

- `400 Bad Request`: malformed JSON, unknown JSON keys, or invalid/unwhitelisted query parameters.
- `422 Unprocessable Entity`: `{"error": "validation failed", "fields": {"<json_field>": "must ..."}}` where every message completes `"this field …"`.
- `409 Conflict`: illegal order status transition or unavailable dish.

| Method | Path | Parameters / Request Body | Success | Response Headers | Response Envelope | Errors |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `GET` | `/v1/health` | — | `200 OK` | `Cache-Control: no-store` | `{"status": "available", "environment": "development", "version": "1.0.0"}` | `405`, `500` |
| `GET` | `/v1/dishes` | Query (whitelisted): `category` (string, default `""`), `fasting` (`true`/`false`), `available` (`true`/`false`), `sort` (`id`, `-id`, `price_santim`, `-price_santim`, `name`, `-name`, default `id`), `page` (`1..1000`, default `1`), `page_size` (`1..100`, default `20`) | `200 OK` | `Cache-Control: public, max-age=60` | `{"dishes": [Dish...], "meta": {"total", "count", "page", "page_size", "total_pages", "sort"}}` | `400`, `405`, `500` |
| `GET` | `/v1/dishes/{id}` | Path: `id` (positive integer `>= 1`) | `200 OK` | `Cache-Control: public, max-age=60` | `{"dish": Dish}` | `400`, `404`, `405`, `500` |
| `POST` | `/v1/orders` | Body: `{"customer": "string", "phone": "string", "area": "string", "items": [{"dish_id": int, "quantity": int}]}` (`phone` normalized to `+2519xxxxxxxx`/`+2517xxxxxxxx`; `area` trimmed & title-cased) | `201 Created` | `Location: /v1/orders/{id}` | `{"order": Order}` | `400`, `404`, `405`, `409`, `422`, `500` |
| `GET` | `/v1/orders/{id}` | Path: `id` (string `ord_<hex>`) | `200 OK` | `Cache-Control: private, no-cache` | `{"order": Order}` | `400`, `404`, `405`, `500` |
| `PATCH` | `/v1/orders/{id}` | Path: `id` (string `ord_<hex>`); Body: `{"status": "pending" \| "confirmed" \| "preparing" \| "out_for_delivery" \| "delivered" \| "cancelled"}` | `200 OK` | — | `{"order": Order}` | `400`, `404`, `405`, `409`, `422`, `500` |
| `*` | `/*` (unrouted) | — | — | — | `{"error": "the requested resource could not be found"}` | `404` |

### Order Status State Machine (`PATCH /v1/orders/{id}`)

| Current Status | Allowed Next Statuses | Illegal Transition Response |
| :--- | :--- | :--- |
| `pending` | `confirmed`, `cancelled` | `409 Conflict` |
| `confirmed` | `preparing`, `cancelled` | `409 Conflict` |
| `preparing` | `out_for_delivery` | `409 Conflict` |
| `out_for_delivery` | `delivered` | `409 Conflict` |
| `delivered` | *(none — terminal)* | `409 Conflict` |
| `cancelled` | *(none — terminal)* | `409 Conflict` |

## Middleware Stack (`routes.go`)

Applied outermost → innermost via `chain(...)`:

1. `recoverPanic` — recovers from panics in any downstream middleware/handler, sets `Connection: close`, and returns a `500` JSON envelope.
2. `requestID` — validates inbound `X-Request-ID` or generates `req_<hex>` via `crypto/rand`, stores it in context, and sets `X-Request-ID` on the response.
3. `logRequest` — logs one structured line per request (`request_id`, `method`, `path`, `status`, `duration_ms`) with no query strings, headers, or bodies.
4. `secureHeaders` — sets `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, and `Content-Security-Policy: default-src 'none'`.
5. `enableCORS` — enforces the `CORS_ALLOWED_ORIGINS` whitelist (comma-separated, defaults to `http://localhost:3000,http://127.0.0.1:3000`; never `*`) and handles `OPTIONS` preflight with `204 No Content`.

## Logging & Redaction

- **Structured JSON logs**: Production logs use `slog.NewJSONHandler` (`LOG_LEVEL=debug|info|warn|error`, default `info`) with a request-scoped `request_id` on every line and numeric `duration_ms`.
- **Level policy**: `5xx` → `ERROR`, `4xx` → `WARN`, `GET /v1/health` → `DEBUG` (prevents health-check flooding at `INFO`), other `2xx`/`3xx` → `INFO`.
- **PII redaction**: `validator.Phone` implements `slog.LogValuer` returning `"[REDACTED]"`; query strings, headers, tokens, and request bodies are never logged.

## API Documentation (Swagger UI)

- `GET /swagger` — Interactive Swagger UI listing all 6 endpoints.
- `GET /swagger/openapi.json` — Embedded OpenAPI 3.0.3 specification ([docs/openapi.json](docs/openapi.json)).

## Authorization Matrix (`routes.go` ↔ `policy.go`)

| Method | Path | Auth (`401`) | Role (`403`) | Object Policy (`404`) |
| :--- | :--- | :--- | :--- | :--- |
| `GET` | `/v1/health` | Public | — | — |
| `POST` | `/v1/auth/login` | Public | — | — |
| `POST` | `/v1/auth/refresh` | Public | — | — |
| `GET` | `/v1/dishes` | Public | — | — |
| `GET` | `/v1/dishes/{id}` | Public | — | `canViewDish` |
| `POST` | `/v1/orders` | `requireAuth` | `requireRole("customer", "admin")` | Owner set from JWT `sub` |
| `GET` | `/v1/orders` | `requireAuth` | `requireRole("customer", "admin")` | Scoped from JWT `sub` (all for `admin`); query params rejected (`400`) |
| `GET` | `/v1/orders/{id}` | `requireAuth` | `requireRole("customer", "admin")` | `canViewOrder` (owner or `admin`; `404` on refusal) |
| `PATCH` | `/v1/orders/{id}` | `requireAuth` | `requireRole("admin")` | `canUpdateOrder` (`admin` only; `404` on refusal) |

## BOLA Before & After

- **Before (Day 61)**: `GET /v1/orders/ord_b8f4335c6730045a` without auth returned `200 OK` with another customer's order.
- **After (Day 62)**: Unauthenticated returns `401`, wrong role returns `403`, and another customer requesting `GET /v1/orders/{id}` receives `404 Not Found`.

## Security

### 9-Point Security Audit Summary

| # | Check | Status | Implementation |
| :--- | :--- | :--- | :--- |
| 1 | Secrets management | Pass | `JWT_SECRET` read strictly from env; server refuses to start if missing; no secrets in repo. |
| 2 | Log redaction | Pass | `validator.Phone` redacts via `slog.LogValuer`; no tokens, hashes, passwords, or query strings logged. |
| 3 | CORS origin policy | Pass | Exact-match lookup against `CORS_ALLOWED_ORIGINS` (`slices.Contains`); never `*`. |
| 4 | Security headers | Pass | `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Content-Security-Policy`. |
| 5 | Panic recovery | Pass | Outermost `recoverPanic` returns `500` JSON envelope with `Connection: close`. |
| 6 | AuthN & token hygiene | Pass | HS256 JWT with pinned `alg`/`iss`/`aud`/`exp`; bcrypt + dummy hash timing parity; single-use hashed refresh rotation. |
| 7 | AuthZ & BOLA defence | Pass | Deny-by-default `requireRole`, `policy.go` ownership checks (`404` on object refusal), token-scoped collections. |
| 8 | Mass-assignment defence | Pass | `DisallowUnknownFields` + per-role `PATCH /v1/orders/{id}` structs (`adminOrderPatchInput` vs `customerOrderPatchInput`). |
| 9 | Rate limiting | Pass | Per-client token bucket (`globalLimiter` + stricter `loginLimiter`), `429` + `Retry-After`, background `sweep()`, no lock held across `next.ServeHTTP`. |

### Residual Risks

- **Single-process rate limiter**: In-memory token buckets are not shared across multiple server instances and reset on process restart.
- **No HSTS yet**: `Strict-Transport-Security` is omitted until TLS termination is configured in front of the service.
- **No secret rotation**: Single `JWT_SECRET` with no `kid` (key ID) rotation or overlapping verification key window yet.
- **Direct `RemoteAddr` keying**: Rate limiting keys on `RemoteAddr`; behind a reverse proxy, a trusted-proxy CIDR list is required before reading `X-Forwarded-For`.

## Dish Image Uploads (`UPLOAD_DIR`, default `./uploads`)

- `POST /v1/dishes/{id}/image` (`requireAuth`, `requireRole("restaurant", "admin")`, `canUploadDishImage` owner check -> `404` on refusal): accepts `multipart/form-data` (`image` <= 5 MB), sniffs real `image/jpeg` or `image/png` via `http.DetectContentType`, checks `100x100..4096x4096` dimensions via `image.DecodeConfig`, generates a `crypto/rand` key (never using or logging client filenames), and enforces two-system ordering: write file → update dish record → delete old key.
- `GET /v1/dishes/{id}/image` (public): serves the stored image with `Content-Type`, `X-Content-Type-Options: nosniff`, and `Content-Disposition: inline`.

## Async Order Notifications (`internal/notify`)

- `POST /v1/orders` enqueues an order confirmation off the request path and returns `201 Created` immediately even if the `Notifier` is slow or failing.
- Uses a fresh `context.Background()` with timeout (never the HTTP request context), recovers from panics inside `Send`, deduplicates by `order_confirmed:<order_id>`, and retries with exponential backoff.
- Renders embedded `text/template` + `html/template` into `multipart/alternative` with `charset=UTF-8` on both parts; `LogNotifier` logs only `key`, `order_id`, and `subject` (no phone, address, or body).

## Known Gaps

- **Order-ownership hole**: `GET /v1/orders/{id}` and `PATCH /v1/orders/{id}` have no authentication or caller-ownership check—anyone who possesses or guesses an order ID can read or transition that order. Ownership enforcement requires authentication middleware and user identity checks in a future milestone.

## Authentication (`JWT_SECRET` required)

- Server refuses to start if `JWT_SECRET` is missing or empty.
- `POST /v1/auth/login` verifies credentials with `bcrypt` (constant-work dummy hash for unknown phones so status, body, and timing match wrong passwords) and returns an HS256 `access_token` (15m TTL, pinned `alg`/`iss`/`aud`/`exp`) + single-use `refresh_token` (stored as SHA-256 hash).
- `POST /v1/auth/refresh` consumes the single-use refresh token and rotates a new pair (reusing an old refresh token returns `401`).
- Write routes (`POST /v1/orders`, `PATCH /v1/orders/{id}`) are protected by `requireAuth` (`Authorization: Bearer <token>`); `GET /v1/dishes` remains public.
- Swagger UI (`/swagger`) includes the `bearerAuth` HTTP Bearer security scheme.

## Running & Testing

```bash
$env:JWT_SECRET="replace-with-32-plus-char-secret"
go test -v ./...
go run ./cmd/api
```
