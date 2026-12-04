package main

import (
	"errors"
	"net/http"
	"strings"

	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
)

// createOrderHandler validates the order payload, delegates pricing and persistence to
// order.Store, and responds with 201 Created and a Location header.
func (app *application) createOrderHandler(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Customer string            `json:"customer"`
		Items    []order.ItemInput `json:"items"`
	}
	if err := app.readJSON(w, r, &input); err != nil {
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	ord, err := app.orders.Create(input.Customer, input.Items)
	if err != nil {
		app.orderErrorResponse(w, r, err)
		return
	}
	headers := http.Header{"Location": []string{"/v1/orders/" + ord.ID}}
	if err := app.writeJSON(w, http.StatusCreated, envelope{"order": ord}, headers); err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

// getOrderHandler retrieves a single order by its string ID.
func (app *application) getOrderHandler(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		app.errorResponse(w, r, http.StatusBadRequest, "order id is required")
		return
	}
	ord, err := app.orders.ByID(id)
	if err != nil {
		app.orderErrorResponse(w, r, err)
		return
	}
	headers := http.Header{"Cache-Control": []string{"private, no-cache"}}
	if err := app.writeJSON(w, http.StatusOK, envelope{"order": ord}, headers); err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

// updateOrderStatusHandler validates a status update and returns 409 on illegal transitions.
func (app *application) updateOrderStatusHandler(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var input struct {
		Status string `json:"status"`
	}
	if err := app.readJSON(w, r, &input); err != nil {
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	ord, err := app.orders.UpdateStatus(id, input.Status)
	if err != nil {
		app.orderErrorResponse(w, r, err)
		return
	}
	if err := app.writeJSON(w, http.StatusOK, envelope{"order": ord}, nil); err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) orderErrorResponse(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, menu.ErrNotFound), errors.Is(err, order.ErrNotFound):
		app.errorResponse(w, r, http.StatusNotFound, err.Error())
	case errors.Is(err, order.ErrInvalidOrder):
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, order.ErrUnavailable), errors.Is(err, order.ErrIllegalTransition):
		app.errorResponse(w, r, http.StatusConflict, err.Error())
	default:
		app.serverErrorResponse(w, r, err)
	}
}
