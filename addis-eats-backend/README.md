# Addis Eats API (`addis-eats-api`)

Versioned (`/v1`) REST API for Addis Eats dishes and orders, backed by thread-safe `menu.DishReader` and `order.Store` in-memory stores and `internal/validator` field validation.

## Project Structure

```text
addis-eats-backend/
├── cmd/
│   └── api/
│       ├── main.go       # Entrypoint
│       ├── app.go        # application struct, JSON slog logger (LOG_LEVEL), http.Server timeouts, API_ADDR & CORS_ALLOWED_ORIGINS
│       ├── docs.go       # Swagger UI (/swagger) and OpenAPI spec (/swagger/openapi.json) handlers
│       ├── middleware.go # chain helper, loggerFor context logger & 5 wrappers (recoverPanic, requestID, logRequest, secureHeaders, enableCORS)
│       ├── middleware_test.go # Tests for panic recovery, JSON logging/level policy, security headers, CORS & Swagger
│       ├── routes.go     # /v1 resource-grouped routes, /swagger docs, documented middleware chain & catchAllErrors
│       ├── health.go     # healthHandler
│       ├── menu.go       # getMenuHandler, getDishHandler & whitelisted query parser
│       ├── orders.go     # createOrderHandler, getOrderHandler, updateOrderStatusHandler
│       ├── helpers.go    # handleError, ok, created, writeJSON, readID, readString, readBool, readSort, readInt, validateQueryParams, readJSON
│       └── api_test.go   # Unit, HTTP handler, validation (422), pagination & concurrency tests
├── internal/
│   ├── menu/
│   │   ├── models.go     # Dish, Filter & Metadata (pagination)
│   │   └── store.go      # DishReader interface & sync.RWMutex memoryStore
│   ├── order/
│   │   ├── models.go     # CreateInput, Order, OrderItem, ItemInput (RFC 3339 timestamps)
│   │   └── store.go      # order.Store interface, normalization, validation, crypto/rand IDs & status state machine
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

## Known Gaps

- **Order-ownership hole**: `GET /v1/orders/{id}` and `PATCH /v1/orders/{id}` have no authentication or caller-ownership check—anyone who possesses or guesses an order ID can read or transition that order. Ownership enforcement requires authentication middleware and user identity checks in a future milestone.

## Running & Testing

```bash
go test -v ./...
go run ./cmd/api
```
