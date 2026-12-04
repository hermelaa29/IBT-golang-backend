# Addis Eats API (`addis-eats-api`)

The first running version of `addis-eats-api`: an HTTP menu service answering three JSON endpoints, built on the `Dish` and `Order` types and backed by a thread-safe `DishReader` in-memory store.

## Project Structure

```text
.
├── cmd/
│   └── api/
│       ├── main.go       # Entrypoint (< 10 lines)
│       ├── app.go        # application struct, http.Server timeouts & API_ADDR
│       ├── routes.go     # Single routes() function with recoverPanic middleware
│       ├── handlers.go   # healthHandler, getMenuHandler, getDishHandler
│       ├── helpers.go    # writeJSON, errorResponse, readIDParam
│       └── api_test.go   # Unit & HTTP handler tests
├── internal/
│   └── menu/
│       ├── models.go     # Dish and Order types (no net/http imports)
│       └── store.go      # DishReader interface & memoryStore behind sync.RWMutex
├── go.mod
└── README.md
```

## Endpoints & Responses

### 1. `GET /health`
Returns a JSON status object.

**Response (`200 OK`):**
```json
{
  "environment": "development",
  "status": "available",
  "version": "1.0.0"
}
```

### 2. `GET /menu`
Returns all eight Addis Eats dishes sorted by ID.

**Response (`200 OK`):**
```json
{
  "count": 8,
  "dishes": [
    {
      "id": 1,
      "name": "Shiro Tegabino",
      "description": "Slow-cooked chickpea stew served bubbling in a traditional clay pot.",
      "price_santim": 14550,
      "category": "Vegetarian",
      "fasting": true,
      "available": true
    }
  ]
}
```

### 3. `GET /menu/{id}`
Returns a single dish by ID (`200 OK`), a `404 Not Found` envelope if the dish does not exist, or a `400 Bad Request` envelope if the ID is malformed. Both error cases use the same `{"error": "..."}` shape.

**Success (`200 OK`):**
```json
{
  "dish": {
    "id": 1,
    "name": "Shiro Tegabino",
    "description": "Slow-cooked chickpea stew served bubbling in a traditional clay pot.",
    "price_santim": 14550,
    "category": "Vegetarian",
    "fasting": true,
    "available": true
  }
}
```

**Not Found (`404 Not Found`):**
```json
{
  "error": "dish not found"
}
```

## Terminal Transcript

```text
time=2026-12-01T14:31:51.262+03:00 level=INFO msg="starting Addis Eats menu service" addr=:8080

$ curl -i http://localhost:8080/health
HTTP/1.1 200 OK
Content-Type: application/json
Date: Tue, 01 Dec 2026 11:31:52 GMT
Content-Length: 82

{
  "environment": "development",
  "status": "available",
  "version": "1.0.0"
}

$ curl -i http://localhost:8080/menu
HTTP/1.1 200 OK
Content-Type: application/json
Date: Tue, 01 Dec 2026 11:31:52 GMT
Transfer-Encoding: chunked

{
  "count": 8,
  "dishes": [
    {
      "id": 1,
      "name": "Shiro Tegabino",
      "description": "Slow-cooked chickpea stew served bubbling in a traditional clay pot.",
      "price_santim": 14550,
      "category": "Vegetarian",
      "fasting": true,
      "available": true
    },
    {
      "id": 2,
      "name": "Doro Wat",
      "description": "Traditional spicy chicken stew simmered with rich berbere and hard-boiled egg.",
      "price_santim": 38000,
      "category": "Poultry",
      "fasting": false,
      "available": true
    },
    {
      "id": 3,
      "name": "Beef Tibs",
      "description": "Sauteed tender beef cubes with onions, rosemary, and fresh green chilies.",
      "price_santim": 31000,
      "category": "Meat",
      "fasting": false,
      "available": true
    },
    {
      "id": 4,
      "name": "Kitfo",
      "description": "Finely minced prime beef warmed in niter kibbeh and mitmita spice.",
      "price_santim": 35000,
      "category": "Meat",
      "fasting": false,
      "available": true
    },
    {
      "id": 5,
      "name": "Beyaynetu",
      "description": "Colorful vegan combination platter with diverse vegetable and pulse stews.",
      "price_santim": 19500,
      "category": "Vegetarian",
      "fasting": true,
      "available": true
    },
    {
      "id": 6,
      "name": "Gomen Besiga",
      "description": "Tender collard greens braised with succulent beef chunks and garlic.",
      "price_santim": 26000,
      "category": "Meat",
      "fasting": false,
      "available": true
    },
    {
      "id": 7,
      "name": "Special Firfir",
      "description": "Shredded injera sauteed in aromatic berbere sauce and spiced butter.",
      "price_santim": 16500,
      "category": "Breakfast",
      "fasting": true,
      "available": true
    },
    {
      "id": 8,
      "name": "Misir Wat",
      "description": "Red lentils slow-cooked in berbere spice, garlic, and ginger.",
      "price_santim": 13000,
      "category": "Vegetarian",
      "fasting": true,
      "available": true
    }
  ]
}

$ curl -i http://localhost:8080/menu/1
HTTP/1.1 200 OK
Content-Type: application/json
Date: Tue, 01 Dec 2026 11:31:52 GMT
Content-Length: 254

{
  "dish": {
    "id": 1,
    "name": "Shiro Tegabino",
    "description": "Slow-cooked chickpea stew served bubbling in a traditional clay pot.",
    "price_santim": 14550,
    "category": "Vegetarian",
    "fasting": true,
    "available": true
  }
}

$ curl -i http://localhost:8080/menu/999
HTTP/1.1 404 Not Found
Content-Type: application/json
Date: Tue, 01 Dec 2026 11:31:52 GMT
Content-Length: 32

{
  "error": "dish not found"
}

$ curl -i -X POST http://localhost:8080/health
HTTP/1.1 405 Method Not Allowed
Allow: GET, HEAD
Content-Type: text/plain; charset=utf-8
X-Content-Type-Options: nosniff
Date: Tue, 01 Dec 2026 11:31:53 GMT
Content-Length: 19

Method Not Allowed
```

## Running & Testing

```bash
# Run the server (defaults to :8080, override with API_ADDR)
go run ./cmd/api

# Run tests and static checks
go test -v ./...
go vet ./...
gofmt -l .
```
