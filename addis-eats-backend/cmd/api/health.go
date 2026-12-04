package main

import (
	"net/http"
)

// healthHandler returns operational health status as a JSON envelope.
func (app *application) healthHandler(w http.ResponseWriter, r *http.Request) {
	data := envelope{
		"status":      "available",
		"environment": "development",
		"version":     "1.0.0",
	}

	if err := app.writeJSON(w, http.StatusOK, data, nil); err != nil {
		app.serverErrorResponse(w, r, err)
	}
}
