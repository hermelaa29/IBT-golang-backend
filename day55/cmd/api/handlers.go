package main

import (
	"errors"
	"net/http"

	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
)

// healthHandler returns operational health status as a JSON envelope.
func (app *application) healthHandler(w http.ResponseWriter, r *http.Request) {
	data := envelope{
		"status":      "available",
		"environment": "development",
		"version":     "1.0.0",
	}

	err := app.writeJSON(w, http.StatusOK, data, nil)
	if err != nil {
		app.logger.Error("failed to write health response", "error", err)
		app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem")
	}
}

// getMenuHandler returns all dishes from the menu store in an envelope.
func (app *application) getMenuHandler(w http.ResponseWriter, r *http.Request) {
	dishes, err := app.dishes.All()
	if err != nil {
		app.logger.Error("failed to fetch menu dishes", "error", err)
		app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem")
		return
	}

	data := envelope{
		"dishes": dishes,
		"count":  len(dishes),
	}

	err = app.writeJSON(w, http.StatusOK, data, nil)
	if err != nil {
		app.logger.Error("failed to write menu response", "error", err)
		app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem")
	}
}

// getDishHandler returns a single dish by ID or a 400/404 JSON envelope.
func (app *application) getDishHandler(w http.ResponseWriter, r *http.Request) {
	id, err := app.readIDParam(r)
	if err != nil {
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}

	dish, err := app.dishes.ByID(id)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.errorResponse(w, r, http.StatusNotFound, "dish not found")
		} else {
			app.logger.Error("error retrieving dish", "id", id, "error", err)
			app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem")
		}
		return
	}

	err = app.writeJSON(w, http.StatusOK, envelope{"dish": dish}, nil)
	if err != nil {
		app.logger.Error("failed to write dish response", "error", err)
		app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem")
	}
}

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
		switch {
		case errors.Is(err, menu.ErrNotFound):
			app.errorResponse(w, r, http.StatusNotFound, err.Error())
		case errors.Is(err, order.ErrInvalidOrder):
			app.errorResponse(w, r, http.StatusBadRequest, err.Error())
		case errors.Is(err, order.ErrUnavailable):
			app.errorResponse(w, r, http.StatusConflict, err.Error())
		default:
			app.logger.Error("failed to create order", "error", err)
			app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem")
		}
		return
	}

	headers := make(http.Header)
	headers.Set("Location", "/orders/"+ord.ID)

	if err := app.writeJSON(w, http.StatusCreated, envelope{"order": ord}, headers); err != nil {
		app.logger.Error("failed to write order response", "error", err)
		app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem")
	}
}
