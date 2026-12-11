package order

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/validator"
)

var (
	// ErrNotFound is returned when a requested order does not exist.
	ErrNotFound = errors.New("order not found")
	// ErrUnavailable is returned when a requested dish is not available.
	ErrUnavailable = errors.New("dish unavailable")
	// ErrIllegalTransition is returned when an order status transition is not permitted.
	ErrIllegalTransition = errors.New("illegal order status transition")
)

var allStatuses = []string{
	"pending",
	"confirmed",
	"preparing",
	"out_for_delivery",
	"delivered",
	"cancelled",
}

var validTransitions = map[string]map[string]bool{
	"pending":          {"confirmed": true, "cancelled": true},
	"confirmed":        {"preparing": true, "cancelled": true},
	"preparing":        {"out_for_delivery": true},
	"out_for_delivery": {"delivered": true},
	"delivered":        {},
	"cancelled":        {},
}

// Store defines the contract for persisting, retrieving, listing, and updating orders.
type Store interface {
	Create(input CreateInput) (Order, error)
	ByID(id string) (Order, error)
	List(userID string, isAdmin bool) ([]Order, error)
	UpdateStatus(id, status string) (Order, error)
	PatchCustomer(id string, status, area *string) (Order, error)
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

// Create normalizes phone and area, validates all fields, computes santim totals,
// generates a random ID using crypto/rand, and persists the order.
func (s *memoryStore) Create(input CreateInput) (Order, error) {
	customer := strings.TrimSpace(input.Customer)
	phone, phoneOK := validator.NormalizePhone(input.Phone)
	area := validator.NormalizeArea(input.Area)

	v := validator.New()
	v.Check(validator.NotBlank(customer), "customer", "must not be blank")
	v.Check(validator.MaxRunes(customer, 100), "customer", "must be at most 100 characters")
	v.Check(validator.NotBlank(input.Phone), "phone", "must not be blank")
	if validator.NotBlank(input.Phone) {
		v.Check(phoneOK, "phone", "must be a valid Ethiopian phone number (e.g. +251911223344 or 0911223344)")
	}
	v.Check(validator.NotBlank(area), "area", "must not be blank")
	v.Check(validator.MaxRunes(area, 80), "area", "must be at most 80 characters")
	v.Check(len(input.Items) > 0, "items", "must contain at least 1 item")
	for i, item := range input.Items {
		v.Check(item.DishID >= 1, fmt.Sprintf("items[%d].dish_id", i), "must be a positive integer")
		v.Check(item.Quantity >= 1, fmt.Sprintf("items[%d].quantity", i), "must be at least 1")
		v.Check(item.Quantity <= 50, fmt.Sprintf("items[%d].quantity", i), "must be at most 50")
	}
	if !v.Valid() {
		return Order{}, v.Err()
	}

	orderItems := make([]OrderItem, 0, len(input.Items))
	totalSantim := 0

	for _, item := range input.Items {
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
		UserID:      input.UserID,
		Customer:    customer,
		Phone:       validator.Phone(phone),
		Area:        area,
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

// List returns orders scoped to userID, or all orders when isAdmin is true.
func (s *memoryStore) List(userID string, isAdmin bool) ([]Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Order, 0)
	for _, ord := range s.orders {
		if !isAdmin && ord.UserID != userID {
			continue
		}
		result = append(result, ord)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result, nil
}

// UpdateStatus validates the target status and applies an allowed state transition.
func (s *memoryStore) UpdateStatus(id, status string) (Order, error) {
	nextStatus := strings.TrimSpace(status)

	v := validator.New()
	v.Check(validator.NotBlank(nextStatus), "status", "must not be blank")
	if validator.NotBlank(nextStatus) {
		v.Check(
			validator.PermittedValue(nextStatus, allStatuses...),
			"status",
			"must be one of: pending, confirmed, preparing, out_for_delivery, delivered, cancelled",
		)
	}
	if !v.Valid() {
		return Order{}, v.Err()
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

// PatchCustomer applies customer-allowed updates (cancelling own order or updating delivery area).
func (s *memoryStore) PatchCustomer(id string, status, area *string) (Order, error) {
	v := validator.New()
	if status == nil && area == nil {
		v.AddError("status", "must provide status or area to update")
		return Order{}, v.Err()
	}

	var normArea string
	if area != nil {
		normArea = validator.NormalizeArea(*area)
		v.Check(validator.NotBlank(normArea), "area", "must not be blank")
		v.Check(validator.MaxRunes(normArea, 80), "area", "must be at most 80 characters")
	}
	var nextStatus string
	if status != nil {
		nextStatus = strings.TrimSpace(*status)
		v.Check(validator.NotBlank(nextStatus), "status", "must not be blank")
	}
	if !v.Valid() {
		return Order{}, v.Err()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	ord, exists := s.orders[id]
	if !exists {
		return Order{}, ErrNotFound
	}

	if status != nil {
		if !validTransitions[ord.Status][nextStatus] {
			return Order{}, fmt.Errorf("%w: cannot transition from %q to %q", ErrIllegalTransition, ord.Status, nextStatus)
		}
		ord.Status = nextStatus
	}
	if area != nil {
		ord.Area = normArea
	}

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
