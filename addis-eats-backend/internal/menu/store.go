package menu

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

// ErrNotFound is returned when a requested dish does not exist in the store.
var ErrNotFound = errors.New("dish not found")

// DishReader defines the contract for reading, filtering, and updating menu items.
type DishReader interface {
	All() ([]Dish, error)
	List(filter Filter) ([]Dish, Metadata, error)
	ByID(id int) (Dish, error)
	SetImage(id int, key, imageURL string) (Dish, string, error)
}

// memoryStore provides an in-memory implementation of DishReader protected by a sync.RWMutex.
type memoryStore struct {
	mu     sync.RWMutex
	dishes map[int]Dish
}

// NewMemoryStore initializes and populates the store with eight Addis Eats dishes.
func NewMemoryStore() DishReader {
	initialDishes := map[int]Dish{
		1: {
			ID:          1,
			OwnerID:     "usr_2",
			Name:        "Shiro Tegabino",
			Description: "Slow-cooked chickpea stew served bubbling in a traditional clay pot.",
			PriceSantim: 14550,
			Category:    "Vegetarian",
			Fasting:     true,
			Available:   true,
		},
		2: {
			ID:          2,
			OwnerID:     "usr_2",
			Name:        "Doro Wat",
			Description: "Traditional spicy chicken stew simmered with rich berbere and hard-boiled egg.",
			PriceSantim: 38000,
			Category:    "Poultry",
			Fasting:     false,
			Available:   true,
		},
		3: {
			ID:          3,
			OwnerID:     "usr_2",
			Name:        "Beef Tibs",
			Description: "Sauteed tender beef cubes with onions, rosemary, and fresh green chilies.",
			PriceSantim: 31000,
			Category:    "Meat",
			Fasting:     false,
			Available:   true,
		},
		4: {
			ID:          4,
			OwnerID:     "usr_2",
			Name:        "Kitfo",
			Description: "Finely minced prime beef warmed in niter kibbeh and mitmita spice.",
			PriceSantim: 35000,
			Category:    "Meat",
			Fasting:     false,
			Available:   true,
		},
		5: {
			ID:          5,
			OwnerID:     "usr_2",
			Name:        "Beyaynetu",
			Description: "Colorful vegan combination platter with diverse vegetable and pulse stews.",
			PriceSantim: 19500,
			Category:    "Vegetarian",
			Fasting:     true,
			Available:   true,
		},
		6: {
			ID:          6,
			OwnerID:     "usr_2",
			Name:        "Gomen Besiga",
			Description: "Tender collard greens braised with succulent beef chunks and garlic.",
			PriceSantim: 26000,
			Category:    "Meat",
			Fasting:     false,
			Available:   true,
		},
		7: {
			ID:          7,
			OwnerID:     "usr_2",
			Name:        "Special Firfir",
			Description: "Shredded injera sauteed in aromatic berbere sauce and spiced butter.",
			PriceSantim: 16500,
			Category:    "Breakfast",
			Fasting:     true,
			Available:   true,
		},
		8: {
			ID:          8,
			OwnerID:     "usr_2",
			Name:        "Misir Wat",
			Description: "Red lentils slow-cooked in berbere spice, garlic, and ginger.",
			PriceSantim: 13000,
			Category:    "Vegetarian",
			Fasting:     true,
			Available:   true,
		},
	}

	return &memoryStore{
		dishes: initialDishes,
	}
}

// All retrieves all dishes sorted stably by their ID.
func (s *memoryStore) All() ([]Dish, error) {
	dishes, _, err := s.List(Filter{Sort: "id", Page: 1, PageSize: 100})
	return dishes, err
}

// List retrieves bounded dishes matching the given filter, pagination, and sort criteria.
func (s *memoryStore) List(filter Filter) ([]Dish, Metadata, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	filtered := make([]Dish, 0, len(s.dishes))
	for _, dish := range s.dishes {
		if filter.Category != "" && !strings.EqualFold(dish.Category, filter.Category) {
			continue
		}
		if filter.Fasting != nil && dish.Fasting != *filter.Fasting {
			continue
		}
		if filter.Available != nil && dish.Available != *filter.Available {
			continue
		}
		filtered = append(filtered, dish)
	}

	sortDishes(filtered, filter.Sort)

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	total := len(filtered)
	start := (page - 1) * pageSize
	if start >= total {
		empty := []Dish{}
		return empty, NewMetadata(total, 0, page, pageSize, filter.Sort), nil
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	paged := filtered[start:end]
	return paged, NewMetadata(total, len(paged), page, pageSize, filter.Sort), nil
}

// ByID retrieves a single dish by its numeric ID or returns ErrNotFound.
func (s *memoryStore) ByID(id int) (Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	dish, exists := s.dishes[id]
	if !exists {
		return Dish{}, ErrNotFound
	}

	return dish, nil
}

// SetImage updates a dish's image key and URL under a write lock, returning the updated dish and old key.
func (s *memoryStore) SetImage(id int, key, imageURL string) (Dish, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dish, exists := s.dishes[id]
	if !exists {
		return Dish{}, "", ErrNotFound
	}
	oldKey := dish.ImageKey
	dish.ImageKey = key
	dish.ImageURL = imageURL
	s.dishes[id] = dish
	return dish, oldKey, nil
}

func sortDishes(dishes []Dish, sortKey string) {
	sort.Slice(dishes, func(i, j int) bool {
		switch sortKey {
		case "-id":
			return dishes[i].ID > dishes[j].ID
		case "price_santim":
			if dishes[i].PriceSantim != dishes[j].PriceSantim {
				return dishes[i].PriceSantim < dishes[j].PriceSantim
			}
		case "-price_santim":
			if dishes[i].PriceSantim != dishes[j].PriceSantim {
				return dishes[i].PriceSantim > dishes[j].PriceSantim
			}
		case "name":
			if dishes[i].Name != dishes[j].Name {
				return dishes[i].Name < dishes[j].Name
			}
		case "-name":
			if dishes[i].Name != dishes[j].Name {
				return dishes[i].Name > dishes[j].Name
			}
		}
		return dishes[i].ID < dishes[j].ID
	})
}
