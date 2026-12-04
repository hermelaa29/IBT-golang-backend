package main

import (
	"errors"
	"net/http"

	"addis-eats-api/internal/menu"
)

var (
	allowedDishParams = []string{"category", "fasting", "available", "sort", "page", "page_size"}
	allowedDishSorts  = []string{"id", "-id", "price_santim", "-price_santim", "name", "-name"}
)

// getMenuHandler returns paginated, filtered, and sorted dishes with a meta block.
func (app *application) getMenuHandler(w http.ResponseWriter, r *http.Request) {
	filter, err := app.parseDishFilter(r)
	if err != nil {
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	dishes, meta, err := app.dishes.List(filter)
	if err != nil {
		app.serverErrorResponse(w, r, err)
		return
	}
	headers := http.Header{"Cache-Control": []string{"public, max-age=60"}}
	if err := app.writeJSON(w, http.StatusOK, envelope{"dishes": dishes, "meta": meta}, headers); err != nil {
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
	headers := http.Header{"Cache-Control": []string{"public, max-age=60"}}
	if err := app.writeJSON(w, http.StatusOK, envelope{"dish": dish}, headers); err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) parseDishFilter(r *http.Request) (menu.Filter, error) {
	qs := r.URL.Query()
	if err := app.validateQueryParams(qs, allowedDishParams...); err != nil {
		return menu.Filter{}, err
	}
	fasting, err := app.readBool(qs, "fasting")
	if err != nil {
		return menu.Filter{}, err
	}
	available, err := app.readBool(qs, "available")
	if err != nil {
		return menu.Filter{}, err
	}
	sortKey, err := app.readSort(qs, "sort", "id", allowedDishSorts...)
	if err != nil {
		return menu.Filter{}, err
	}
	page, err := app.readInt(qs, "page", 1, 1, 1000)
	if err != nil {
		return menu.Filter{}, err
	}
	pageSize, err := app.readInt(qs, "page_size", 20, 1, 100)
	if err != nil {
		return menu.Filter{}, err
	}
	return menu.Filter{
		Category:  app.readString(qs, "category", ""),
		Fasting:   fasting,
		Available: available,
		Sort:      sortKey,
		Page:      page,
		PageSize:  pageSize,
	}, nil
}
