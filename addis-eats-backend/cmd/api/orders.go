package main

import (
	"fmt"
	"net/http"
	"strings"

	"addis-eats-api/internal/order"
)

// createOrderHandler decodes the payload, delegates validation/pricing to order.Store,
// and responds with 201 Created and a Location header.
func (app *application) createOrderHandler(w http.ResponseWriter, r *http.Request) {
	var input order.CreateInput
	if err := app.readJSON(w, r, &input); err != nil {
		app.handleError(w, r, err)
		return
	}
	ord, err := app.orders.Create(input)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	headers := http.Header{"Location": []string{"/v1/orders/" + ord.ID}}
	app.created(w, r, envelope{"order": ord}, headers)
}

// getOrderHandler retrieves a single order by its string ID.
func (app *application) getOrderHandler(w http.ResponseWriter, r *http.Request) {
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
	headers := http.Header{"Cache-Control": []string{"private, no-cache"}}
	app.ok(w, r, envelope{"order": ord}, headers)
}

// updateOrderStatusHandler validates a status update and returns 409 on illegal transitions.
func (app *application) updateOrderStatusHandler(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var input struct {
		Status string `json:"status"`
	}
	if err := app.readJSON(w, r, &input); err != nil {
		app.handleError(w, r, err)
		return
	}
	ord, err := app.orders.UpdateStatus(id, input.Status)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	app.ok(w, r, envelope{"order": ord}, nil)
}
