# Addis Eats API (`addis-eats-api`)

HTTP service for the Addis Eats menu and order creation flow, backed by thread-safe `menu.DishReader` and `order.Store` in-memory stores.

## Project Structure

```text
day55/
├── cmd/
│   └── api/
│       ├── main.go       # Entrypoint
│       ├── app.go        # application struct, http.Server timeouts & API_ADDR
│       ├── routes.go     # Route registration, recoverPanic & JSON error envelope middleware
│       ├── handlers.go   # healthHandler, getMenuHandler, getDishHandler, createOrderHandler
│       ├── helpers.go    # writeJSON, errorResponse, readIDParam, readJSON
│       └── api_test.go   # Unit, HTTP handler, and concurrency tests
├── internal/
│   ├── menu/
│   │   ├── models.go     # Dish domain type
│   │   └── store.go      # DishReader interface & sync.RWMutex memoryStore
│   └── order/
│       ├── models.go     # Order, OrderItem, ItemInput domain types
│       └── store.go      # order.Store interface, crypto/rand IDs, santim math & sync.RWMutex memoryStore
├── go.mod
├── requests.http         # 8 verification calls with expected status codes
└── README.md
```

## Endpoints

| Method | Path | Description | Success Status |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Returns service health and version envelope | `200 OK` |
| `GET` | `/menu` | Returns all eight dishes sorted by ID | `200 OK` |
| `GET` | `/menu/{id}` | Returns a single dish by ID | `200 OK` |
| `POST` | `/orders` | Creates an order with server-computed santim totals and `Location` header | `201 Created` |

All responses—including errors (`400`, `404`, `405`, `409`, `500`)—use a consistent JSON envelope (`{"error": "..."}` on failure).

## Running & Testing

```bash
go test -v ./...
go run ./cmd/api
```

## Verification Calls (`requests.http`)

| # | Request | Expected Status |
| :--- | :--- | :--- |
| 1 | `GET /health` | `200 OK` |
| 2 | `GET /menu` | `200 OK` |
| 3 | `GET /menu/1` | `200 OK` |
| 4 | `GET /menu/999` | `404 Not Found` |
| 5 | `GET /menu/abc` | `400 Bad Request` |
| 6 | `POST /orders` (valid payload) | `201 Created` (+ `Location: /orders/<id>`) |
| 7 | `POST /orders` (empty `items`) | `400 Bad Request` |
| 8 | `POST /orders` (unknown `dish_id`) | `404 Not Found` |
