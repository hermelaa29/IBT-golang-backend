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

// Filter defines optional query criteria for listing menu dishes.
type Filter struct {
	Category  string
	Fasting   *bool
	Available *bool
	Sort      string
}
