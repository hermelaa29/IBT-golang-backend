# Addis Eats API (`addis-eats-api`)

HTTP service for the Addis Eats menu and order flow, backed by thread-safe `menu.DishReader` and `order.Store` in-memory stores.

## Project Structure

```text
addis-eats-backend/
├── cmd/
│   └── api/
│       ├── main.go       # Entrypoint
│       ├── app.go        # application struct, http.Server timeouts & API_ADDR
│       ├── routes.go     # Resource-grouped routes, recoverPanic & catchAllErrors
│       ├── health.go     # healthHandler
│       ├── menu.go       # getMenuHandler, getDishHandler & query filter parser
│       ├── orders.go     # createOrderHandler, getOrderHandler & orderErrorResponse
│       ├── helpers.go    # writeJSON, errorResponse, readID, readString, readBool, readSort, readJSON
│       └── api_test.go   # Unit, HTTP handler, catch-all, and concurrency tests
├── internal/
│   ├── menu/
│   │   ├── models.go     # Dish & Filter domain types
│   │   └── store.go      # DishReader interface & sync.RWMutex memoryStore
│   └── order/
│       ├── models.go     # Order, OrderItem, ItemInput domain types (RFC 3339 timestamps)
│       └── store.go      # order.Store interface, crypto/rand IDs, santim math & sync.RWMutex memoryStore
├── go.mod
├── requests.http
└── README.md
```

## Response Contract

Every response—including `400`, `404`, `405`, `409`, and `500` errors on unrouted paths—uses a JSON envelope. Collection responses include a `meta` block, statuses are strings, and timestamps use RFC 3339 (`UTC`).

| Method | Path | Query / Body | Success | Envelope Shape | Error Codes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `GET` | `/health` | — | `200 OK` | `{"status", "environment", "version"}` | `405`, `500` |
| `GET` | `/menu` | `?category=&fasting=&available=&sort=` (`id`, `-id`, `price_santim`, `-price_santim`, `name`, `-name`) | `200 OK` | `{"dishes": [...], "meta": {"count", "sort"}}` | `400`, `405`, `500` |
| `GET` | `/menu/{id}` | Positive integer `id` | `200 OK` | `{"dish": {...}}` | `400`, `404`, `405`, `500` |
| `POST` | `/orders` | `{"customer": "...", "items": [{"dish_id": 1, "quantity": 2}]}` | `201 Created` + `Location` | `{"order": {...}}` | `400`, `404`, `405`, `409`, `500` |
| `GET` | `/orders/{id}` | String order ID (`ord_...`) | `200 OK` | `{"order": {...}}` | `400`, `404`, `405`, `500` |
| `*` | `/*` (unrouted) | — | — | `{"error": "..."}` | `404` |

## Known Gaps

- **Order-ownership hole**: `GET /orders/{id}` currently has no authentication or caller-ownership check—anyone who possesses or guesses an order ID can read that customer's order details. Ownership enforcement requires authentication middleware and a customer/user identity check in a future milestone.

## Running & Testing

```bash
go test -v ./...
go run ./cmd/api
```
