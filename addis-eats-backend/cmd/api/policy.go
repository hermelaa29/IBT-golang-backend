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

// canUploadDishImage enforces that only the owning restaurant/admin may upload a dish image.
func canUploadDishImage(claims auth.Claims, dish menu.Dish) bool {
	return dish.OwnerID != "" && dish.OwnerID == claims.Subject
}

// canViewOrder enforces object-level ownership on orders (deny by default).
// Only the owning user or an admin may view the order.
func canViewOrder(claims auth.Claims, ord order.Order) bool {
	if claims.Role == "admin" {
		return true
	}
	return ord.UserID != "" && ord.UserID == claims.Subject
}

// canUpdateOrder enforces object-level authorization for order updates (deny by default).
// Admins may update any order; customers may only update their own order.
func canUpdateOrder(claims auth.Claims, ord order.Order) bool {
	if claims.Role == "admin" {
		return true
	}
	return ord.UserID != "" && ord.UserID == claims.Subject
}
