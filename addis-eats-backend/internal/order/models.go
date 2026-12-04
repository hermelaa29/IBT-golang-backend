package order

import "time"

// ItemInput represents a requested dish and quantity in an order creation request.
type ItemInput struct {
	DishID   int `json:"dish_id"`
	Quantity int `json:"quantity"`
}

// OrderItem represents a priced line item in a confirmed order.
type OrderItem struct {
	DishID      int    `json:"dish_id"`
	DishName    string `json:"dish_name"`
	Quantity    int    `json:"quantity"`
	PriceSantim int    `json:"price_santim"`
	LineSantim  int    `json:"line_santim"`
}

// Order represents a customer order with server-computed santim totals.
type Order struct {
	ID          string      `json:"id"`
	Customer    string      `json:"customer"`
	Items       []OrderItem `json:"items"`
	TotalSantim int         `json:"total_santim"`
	Status      string      `json:"status"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}
