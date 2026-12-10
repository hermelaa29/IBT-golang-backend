package main

import (
	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
)

// canViewDish enforces object-level access on dishes (public catalog).
func canViewDish(_ *auth.Claims, _ menu.Dish) bool {
	return true
}

// canViewOrder enforces object-level ownership on orders (deny by default).
// Only the owning user or an admin may view the order.
func canViewOrder(claims auth.Claims, ord order.Order) bool {
	if claims.Role == "admin" {
		return true
	}
	return ord.UserID != "" && ord.UserID == claims.Subject
}

// canUpdateOrder enforces object-level authorization for order status transitions (deny by default).
func canUpdateOrder(claims auth.Claims, _ order.Order) bool {
	return claims.Role == "admin"
}
