package order

import (
	"time"

	"addis-eats-api/internal/validator"
)

// CreateInput represents the inbound payload for creating an order.
type CreateInput struct {
	Customer string      `json:"customer"`
	Phone    string      `json:"phone"`
	Area     string      `json:"area"`
	Items    []ItemInput `json:"items"`
}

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

// Order represents a customer order with normalized contact fields and server-computed santim totals.
type Order struct {
	ID          string      `json:"id"`
	Customer    string          `json:"customer"`
	Phone       validator.Phone `json:"phone"`
	Area        string          `json:"area"`
	Items       []OrderItem `json:"items"`
	TotalSantim int         `json:"total_santim"`
	Status      string      `json:"status"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}
