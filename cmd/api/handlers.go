package main

import (
	"errors"
	"net/http"

	"addis-eats-api/internal/menu"
)

// healthHandler returns operational health status as a JSON object.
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

// getMenuHandler returns all eight dishes from the menu store.
func (app *application) getMenuHandler(w http.ResponseWriter, r *http.Request) {
	dishes, err := app.store.All()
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

// getDishHandler returns a single dish by ID or a 404 envelope.
func (app *application) getDishHandler(w http.ResponseWriter, r *http.Request) {
	id, err := app.readIDParam(r)
	if err != nil {
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}

	dish, err := app.store.ByID(id)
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
