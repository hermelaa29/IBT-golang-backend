package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

// envelope defines a top-level JSON container for API responses.
type envelope map[string]any

// writeJSON serializes data to indented JSON and writes the appropriate status and headers.
func (app *application) writeJSON(w http.ResponseWriter, status int, data any, headers http.Header) error {
	js, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	js = append(js, '\n')

	for key, value := range headers {
		w.Header()[key] = value
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(js)
	return err
}

// errorResponse writes a standardized JSON error envelope matching across all failure cases.
func (app *application) errorResponse(w http.ResponseWriter, r *http.Request, status int, message any) {
	env := envelope{"error": message}

	err := app.writeJSON(w, status, env, nil)
	if err != nil {
		app.logger.Error("failed to write error response", "error", err, "path", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// readIDParam extracts and parses the numeric "id" wildcard from the URL path.
func (app *application) readIDParam(r *http.Request) (int, error) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id < 1 {
		return 0, errors.New("invalid id parameter: must be a positive integer")
	}
	return id, nil
}
