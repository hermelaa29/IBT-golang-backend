package menu

// Dish represents a food item on the Addis Eats menu.
type Dish struct {
	ID          int    `json:"id"`
	OwnerID     string `json:"owner_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceSantim int    `json:"price_santim"`
	Category    string `json:"category"`
	Fasting     bool   `json:"fasting"`
	Available   bool   `json:"available"`
	ImageKey    string `json:"-"`
	ImageURL    string `json:"image_url,omitempty"`
}

// Filter defines whitelisted query criteria and pagination for listing dishes.
type Filter struct {
	Category  string
	Fasting   *bool
	Available *bool
	Sort      string
	Page      int
	PageSize  int
}

// Metadata describes pagination and sorting details for a dish collection response.
type Metadata struct {
	Total      int    `json:"total"`
	Count      int    `json:"count"`
	Page       int    `json:"page"`
	PageSize   int    `json:"page_size"`
	TotalPages int    `json:"total_pages"`
	Sort       string `json:"sort"`
}

// NewMetadata computes pagination metadata for a dish collection response.
func NewMetadata(total, count, page, pageSize int, sort string) Metadata {
	totalPages := 0
	if total > 0 && pageSize > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	return Metadata{
		Total:      total,
		Count:      count,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
		Sort:       sort,
	}
}
