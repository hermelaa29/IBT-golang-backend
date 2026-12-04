package menu

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

// ErrNotFound is returned when a requested dish does not exist in the store.
var ErrNotFound = errors.New("dish not found")

// DishReader defines the contract for reading and filtering menu items.
type DishReader interface {
	All() ([]Dish, error)
	List(filter Filter) ([]Dish, error)
	ByID(id int) (Dish, error)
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
			Name:        "Shiro Tegabino",
			Description: "Slow-cooked chickpea stew served bubbling in a traditional clay pot.",
			PriceSantim: 14550,
			Category:    "Vegetarian",
			Fasting:     true,
			Available:   true,
		},
		2: {
			ID:          2,
			Name:        "Doro Wat",
			Description: "Traditional spicy chicken stew simmered with rich berbere and hard-boiled egg.",
			PriceSantim: 38000,
			Category:    "Poultry",
			Fasting:     false,
			Available:   true,
		},
		3: {
			ID:          3,
			Name:        "Beef Tibs",
			Description: "Sauteed tender beef cubes with onions, rosemary, and fresh green chilies.",
			PriceSantim: 31000,
			Category:    "Meat",
			Fasting:     false,
			Available:   true,
		},
		4: {
			ID:          4,
			Name:        "Kitfo",
			Description: "Finely minced prime beef warmed in niter kibbeh and mitmita spice.",
			PriceSantim: 35000,
			Category:    "Meat",
			Fasting:     false,
			Available:   true,
		},
		5: {
			ID:          5,
			Name:        "Beyaynetu",
			Description: "Colorful vegan combination platter with diverse vegetable and pulse stews.",
			PriceSantim: 19500,
			Category:    "Vegetarian",
			Fasting:     true,
			Available:   true,
		},
		6: {
			ID:          6,
			Name:        "Gomen Besiga",
			Description: "Tender collard greens braised with succulent beef chunks and garlic.",
			PriceSantim: 26000,
			Category:    "Meat",
			Fasting:     false,
			Available:   true,
		},
		7: {
			ID:          7,
			Name:        "Special Firfir",
			Description: "Shredded injera sauteed in aromatic berbere sauce and spiced butter.",
			PriceSantim: 16500,
			Category:    "Breakfast",
			Fasting:     true,
			Available:   true,
		},
		8: {
			ID:          8,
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
	return s.List(Filter{Sort: "id"})
}

// List retrieves dishes matching the given filter and sort criteria.
func (s *memoryStore) List(filter Filter) ([]Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Dish, 0, len(s.dishes))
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
		result = append(result, dish)
	}

	sortDishes(result, filter.Sort)
	return result, nil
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
