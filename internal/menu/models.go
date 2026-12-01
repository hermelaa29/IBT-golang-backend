package menu

// Dish represents a food item on the Addis Eats menu.
type Dish struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceSantim int    `json:"price_santim"`
	Category    string `json:"category"`
	Fasting     bool   `json:"fasting"`
	Available   bool   `json:"available"`
}

// Order represents a customer order consisting of selected dishes.
type Order struct {
	ID         int    `json:"id"`
	Customer   string `json:"customer"`
	Dishes     []Dish `json:"dishes"`
	TotalPrice int    `json:"total_price"`
	Paid       bool   `json:"paid"`
}
