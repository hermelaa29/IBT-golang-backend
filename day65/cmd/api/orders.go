package main

import (
	"fmt"
	"net/http"
	"strings"

	"addis-eats-api/internal/order"
)

// createOrderHandler decodes the payload, binds owner UserID from JWT claims,
// delegates validation/pricing to order.Store, and responds with 201 + Location.
func (app *application) createOrderHandler(w http.ResponseWriter, r *http.Request) {
	claims, ok := app.claimsFromContext(r)
	if !ok {
		app.handleError(w, r, errUnauthorized)
		return
	}
	var input order.CreateInput
	if err := app.readJSON(w, r, &input); err != nil {
		app.handleError(w, r, err)
		return
	}
	input.UserID = claims.Subject
	ord, err := app.orders.Create(input)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	app.notifier.EnqueueOrderConfirmation(ord)
	headers := http.Header{"Location": []string{"/v1/orders/" + ord.ID}}
	app.created(w, r, envelope{"order": ord}, headers)
}

// listOrdersHandler returns orders scoped strictly from the caller's JWT claims.
func (app *application) listOrdersHandler(w http.ResponseWriter, r *http.Request) {
	if err := app.validateQueryParams(r.URL.Query()); err != nil {
		app.handleError(w, r, err)
		return
	}
	claims, ok := app.claimsFromContext(r)
	if !ok {
		app.handleError(w, r, errUnauthorized)
		return
	}
	orders, err := app.orders.List(claims.Subject, claims.Role == "admin")
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	headers := http.Header{"Cache-Control": []string{"private, no-cache"}}
	app.ok(w, r, envelope{"orders": orders, "meta": envelope{"count": len(orders)}}, headers)
}

// getOrderHandler retrieves an order by ID and enforces object-level ownership (404 on refusal).
func (app *application) getOrderHandler(w http.ResponseWriter, r *http.Request) {
	claims, ok := app.claimsFromContext(r)
	if !ok {
		app.handleError(w, r, errUnauthorized)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		app.handleError(w, r, fmt.Errorf("%w: order id is required", errBadRequest))
		return
	}
	ord, err := app.orders.ByID(id)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if !canViewOrder(claims, ord) {
		app.handleError(w, r, order.ErrNotFound)
		return
	}
	headers := http.Header{"Cache-Control": []string{"private, no-cache"}}
	app.ok(w, r, envelope{"order": ord}, headers)
}

type adminOrderPatchInput struct {
	Status string `json:"status"`
}

type customerOrderPatchInput struct {
	Status *string `json:"status"`
	Area   *string `json:"area"`
}

// updateOrderStatusHandler enforces object policy (404 on refusal), decodes per-role PATCH structs,
// and applies allowed transitions (403 on disallowed status for customer, 409 on illegal transition).
func (app *application) updateOrderStatusHandler(w http.ResponseWriter, r *http.Request) {
	claims, ok := app.claimsFromContext(r)
	if !ok {
		app.handleError(w, r, errUnauthorized)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	ord, err := app.orders.ByID(id)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if !canUpdateOrder(claims, ord) {
		app.handleError(w, r, order.ErrNotFound)
		return
	}

	var updated order.Order
	if claims.Role == "admin" {
		var input adminOrderPatchInput
		if err := app.readJSON(w, r, &input); err != nil {
			app.handleError(w, r, err)
			return
		}
		updated, err = app.orders.UpdateStatus(id, input.Status)
	} else {
		var input customerOrderPatchInput
		if err := app.readJSON(w, r, &input); err != nil {
			app.handleError(w, r, err)
			return
		}
		if input.Status != nil && strings.TrimSpace(*input.Status) != "cancelled" {
			app.handleError(w, r, errForbidden)
			return
		}
		updated, err = app.orders.PatchCustomer(id, input.Status, input.Area)
	}
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	app.ok(w, r, envelope{"order": updated}, nil)
}
