package main

import (
	"errors"
	"net/http"

	"addis-eats-api/internal/menu"
)

var allowedMenuSorts = []string{"id", "-id", "price_santim", "-price_santim", "name", "-name"}

// getMenuHandler returns filtered and sorted dishes with a meta block.
func (app *application) getMenuHandler(w http.ResponseWriter, r *http.Request) {
	filter, err := app.parseMenuFilter(r)
	if err != nil {
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	dishes, err := app.dishes.List(filter)
	if err != nil {
		app.serverErrorResponse(w, r, err)
		return
	}
	data := envelope{
		"dishes": dishes,
		"meta":   envelope{"count": len(dishes), "sort": filter.Sort},
	}
	if err := app.writeJSON(w, http.StatusOK, data, nil); err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

// getDishHandler returns a single dish by ID or a 400/404 JSON envelope.
func (app *application) getDishHandler(w http.ResponseWriter, r *http.Request) {
	id, err := app.readID(r)
	if err != nil {
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	dish, err := app.dishes.ByID(id)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.errorResponse(w, r, http.StatusNotFound, "dish not found")
			return
		}
		app.serverErrorResponse(w, r, err)
		return
	}
	if err := app.writeJSON(w, http.StatusOK, envelope{"dish": dish}, nil); err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) parseMenuFilter(r *http.Request) (menu.Filter, error) {
	qs := r.URL.Query()
	fasting, err := app.readBool(qs, "fasting")
	if err != nil {
		return menu.Filter{}, err
	}
	available, err := app.readBool(qs, "available")
	if err != nil {
		return menu.Filter{}, err
	}
	sortKey, err := app.readSort(qs, "sort", "id", allowedMenuSorts...)
	if err != nil {
		return menu.Filter{}, err
	}
	return menu.Filter{
		Category:  app.readString(qs, "category", ""),
		Fasting:   fasting,
		Available: available,
		Sort:      sortKey,
	}, nil
}
