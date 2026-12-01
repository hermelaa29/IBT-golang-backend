# Addis Eats API — Endpoint Design Table

> **API Contract (`v1`)** | **Base Path:** `/api/v1` | **Format:** JSON over HTTPS  
> A one-page endpoint design document for the Addis Eats API. Every path uses plural nouns, places identifiers in the path, places filters in the query string, and is versioned under `/api/v1`.

---

## Endpoint Table

| # | Method | Path | One-Line Purpose | Success Code | Failure Code |
| :-: | :--- | :--- | :--- | :--- | :--- |
| 1 | `GET` | `/api/v1/restaurants` | List restaurants with optional query filters (e.g. `?area=bole&cuisine=ethiopian`) | `200 OK` | `400 Bad Request` |
| 2 | `POST` | `/api/v1/restaurants` | Register a new partner restaurant on the platform | `201 Created` | `422 Unprocessable Entity` |
| 3 | `GET` | `/api/v1/restaurants/{id}` | Retrieve details and status for a single restaurant | `200 OK` | `404 Not Found` |
| 4 | `PATCH` | `/api/v1/restaurants/{id}` | Update a restaurant's operating hours, area, or active status | `200 OK` | `404 Not Found` |
| 5 | `GET` | `/api/v1/restaurants/{id}/menus` | List menu items for a restaurant (optional `?category=vegetarian&available=true`) | `200 OK` | `404 Not Found` |
| 6 | `POST` | `/api/v1/restaurants/{id}/menus` | Add a new dish or beverage to a restaurant's menu | `201 Created` | `422 Unprocessable Entity` |
| 7 | `PATCH` | `/api/v1/restaurants/{id}/menus/{menu_id}` | Update a menu item's price, description, or availability | `200 OK` | `404 Not Found` |
| 8 | `DELETE` | `/api/v1/restaurants/{id}/menus/{menu_id}` | Remove a dish from a restaurant's menu | `204 No Content` | `404 Not Found` |
| 9 | `POST` | `/api/v1/orders` | Create a new customer food delivery order | `201 Created` | `422 Unprocessable Entity` |
| 10 | `GET` | `/api/v1/orders` | List orders for the authenticated caller with filters (e.g. `?status=pending&limit=20`) | `200 OK` | `401 Unauthorized` |
| 11 | `GET` | `/api/v1/orders/{id}` | Retrieve a single order's items, total, and delivery status | `200 OK` | `404 Not Found` |
| 12 | `PATCH` | `/api/v1/orders/{id}` | Update an order's lifecycle status (e.g. `accepted`, `in_transit`, `cancelled`) | `200 OK` | `409 Conflict` |
| 13 | `POST` | `/api/v1/payments` | Initiate a payment transaction for an order | `201 Created` | `402 Payment Required` |
| 14 | `GET` | `/api/v1/payments/{id}` | Retrieve a payment transaction's status and receipt reference | `200 OK` | `404 Not Found` |
| 15 | `POST` | `/api/v1/users` | Register a new user account (customer, restaurant owner, or courier) | `201 Created` | `409 Conflict` |
| 16 | `POST` | `/api/v1/tokens` | Authenticate user credentials and issue an access token | `201 Created` | `401 Unauthorized` |
| 17 | `DELETE` | `/api/v1/tokens/{id}` | Revoke an active access token (end session) | `204 No Content` | `401 Unauthorized` |

---

## Design Rules & Self-Check

- **Nouns over verbs:** Paths name resources (`/tokens`, `/orders`, `/restaurants`) while HTTP methods express actions (`GET`, `POST`, `PATCH`, `DELETE`).
- **Plural collections:** Every collection uses its plural noun (`restaurants`, `menus`, `orders`, `payments`, `users`, `tokens`).
- **Path vs. query:** Resource identifiers live in the path (`{id}`, `{menu_id}`); filtering and pagination live in the query string (`?area=bole`, `?status=pending&limit=20`).
- **Status codes:** Creations (`POST`) return `201 Created` (never `200`), deletions return `204 No Content`, and caller/validation failures return `4xx` codes (`400`, `401`, `402`, `404`, `409`, `422`)—never `500`.
