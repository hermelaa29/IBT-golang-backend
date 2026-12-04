package order

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"addis-eats-api/internal/menu"
)

var (
	// ErrNotFound is returned when a requested order does not exist.
	ErrNotFound = errors.New("order not found")
	// ErrInvalidOrder is returned when order input fails validation.
	ErrInvalidOrder = errors.New("invalid order")
	// ErrUnavailable is returned when a requested dish is not available.
	ErrUnavailable = errors.New("dish unavailable")
	// ErrIllegalTransition is returned when an order status transition is not permitted.
	ErrIllegalTransition = errors.New("illegal order status transition")
)

var validTransitions = map[string]map[string]bool{
	"pending":          {"confirmed": true, "cancelled": true},
	"confirmed":        {"preparing": true, "cancelled": true},
	"preparing":        {"out_for_delivery": true},
	"out_for_delivery": {"delivered": true},
	"delivered":        {},
	"cancelled":        {},
}

// Store defines the contract for persisting and retrieving orders.
type Store interface {
	Create(customer string, items []ItemInput) (Order, error)
	ByID(id string) (Order, error)
	UpdateStatus(id, status string) (Order, error)
}

// memoryStore provides an in-memory implementation of Store protected by a sync.RWMutex.
type memoryStore struct {
	mu     sync.RWMutex
	dishes menu.DishReader
	orders map[string]Order
}

// NewMemoryStore initializes an in-memory order store backed by the given DishReader.
func NewMemoryStore(dishes menu.DishReader) Store {
	return &memoryStore{
		dishes: dishes,
		orders: make(map[string]Order),
	}
}

// Create validates the order, computes line and total amounts in santim, generates a
// random ID using crypto/rand, and persists the order.
func (s *memoryStore) Create(customer string, items []ItemInput) (Order, error) {
	trimmedCustomer := strings.TrimSpace(customer)
	if trimmedCustomer == "" {
		return Order{}, fmt.Errorf("%w: customer name is required", ErrInvalidOrder)
	}
	if len(items) == 0 {
		return Order{}, fmt.Errorf("%w: at least one item is required", ErrInvalidOrder)
	}

	orderItems := make([]OrderItem, 0, len(items))
	totalSantim := 0

	for _, item := range items {
		if item.DishID < 1 {
			return Order{}, fmt.Errorf("%w: dish_id must be a positive integer", ErrInvalidOrder)
		}
		if item.Quantity < 1 {
			return Order{}, fmt.Errorf("%w: quantity must be at least 1", ErrInvalidOrder)
		}

		dish, err := s.dishes.ByID(item.DishID)
		if err != nil {
			if errors.Is(err, menu.ErrNotFound) {
				return Order{}, fmt.Errorf("dish %d: %w", item.DishID, menu.ErrNotFound)
			}
			return Order{}, err
		}
		if !dish.Available {
			return Order{}, fmt.Errorf("%w: dish %d (%s) is not available", ErrUnavailable, dish.ID, dish.Name)
		}

		lineSantim := dish.PriceSantim * item.Quantity
		totalSantim += lineSantim

		orderItems = append(orderItems, OrderItem{
			DishID:      dish.ID,
			DishName:    dish.Name,
			Quantity:    item.Quantity,
			PriceSantim: dish.PriceSantim,
			LineSantim:  lineSantim,
		})
	}

	id, err := newID()
	if err != nil {
		return Order{}, fmt.Errorf("failed to generate order id: %w", err)
	}

	now := time.Now().UTC()
	ord := Order{
		ID:          id,
		Customer:    trimmedCustomer,
		Items:       orderItems,
		TotalSantim: totalSantim,
		Status:      "pending",
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	s.mu.Lock()
	s.orders[id] = ord
	s.mu.Unlock()

	return ord, nil
}

// ByID retrieves an order by its ID or returns ErrNotFound.
func (s *memoryStore) ByID(id string) (Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ord, exists := s.orders[id]
	if !exists {
		return Order{}, ErrNotFound
	}
	return ord, nil
}

// UpdateStatus validates and applies a state transition to an existing order.
func (s *memoryStore) UpdateStatus(id, status string) (Order, error) {
	nextStatus := strings.TrimSpace(status)
	if _, ok := validTransitions[nextStatus]; !ok {
		return Order{}, fmt.Errorf("%w: unknown status %q", ErrInvalidOrder, nextStatus)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	ord, exists := s.orders[id]
	if !exists {
		return Order{}, ErrNotFound
	}

	if !validTransitions[ord.Status][nextStatus] {
		return Order{}, fmt.Errorf("%w: cannot transition from %q to %q", ErrIllegalTransition, ord.Status, nextStatus)
	}

	ord.Status = nextStatus
	ord.UpdatedAt = time.Now().UTC()
	s.orders[id] = ord
	return ord, nil
}

func newID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "ord_" + hex.EncodeToString(b), nil
}
