package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// envelope defines a top-level JSON container for API responses.
type envelope map[string]any

// writeJSON serializes data to indented JSON and writes the appropriate status and headers.
func (app *application) writeJSON(w http.ResponseWriter, status int, data envelope, headers http.Header) error {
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

// errorResponse writes a standardized JSON error envelope across all failure cases.
func (app *application) errorResponse(w http.ResponseWriter, r *http.Request, status int, message any) {
	env := envelope{"error": message}

	err := app.writeJSON(w, status, env, nil)
	if err != nil {
		app.logger.Error("failed to write error response", "error", err, "path", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// serverErrorResponse logs an unexpected error and returns a 500 JSON envelope.
func (app *application) serverErrorResponse(w http.ResponseWriter, r *http.Request, err error) {
	app.logger.Error("unexpected server error", "error", err, "method", r.Method, "path", r.URL.Path)
	app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem")
}

// notFoundResponse returns a 404 JSON envelope for unrouted or missing resources.
func (app *application) notFoundResponse(w http.ResponseWriter, r *http.Request) {
	app.errorResponse(w, r, http.StatusNotFound, "the requested resource could not be found")
}

// methodNotAllowedResponse returns a 405 JSON envelope for unsupported HTTP methods.
func (app *application) methodNotAllowedResponse(w http.ResponseWriter, r *http.Request) {
	app.errorResponse(w, r, http.StatusMethodNotAllowed, "method not allowed")
}

// readID extracts and parses the numeric "id" wildcard from the URL path.
func (app *application) readID(r *http.Request) (int, error) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id < 1 {
		return 0, errors.New("invalid id parameter: must be a positive integer")
	}
	return id, nil
}

// readString returns a trimmed query parameter or defaultValue when absent.
func (app *application) readString(qs url.Values, key, defaultValue string) string {
	s := strings.TrimSpace(qs.Get(key))
	if s == "" {
		return defaultValue
	}
	return s
}

// readBool parses an optional boolean query parameter, returning nil when absent.
func (app *application) readBool(qs url.Values, key string) (*bool, error) {
	s := strings.TrimSpace(qs.Get(key))
	if s == "" {
		return nil, nil
	}
	v, err := strconv.ParseBool(s)
	if err != nil {
		return nil, fmt.Errorf("invalid boolean value for %q: %q", key, s)
	}
	return &v, nil
}

// readSort validates a sort query parameter against an explicit allow-list.
func (app *application) readSort(qs url.Values, key, defaultValue string, allowList ...string) (string, error) {
	s := app.readString(qs, key, defaultValue)
	for _, allowed := range allowList {
		if s == allowed {
			return s, nil
		}
	}
	return "", fmt.Errorf("invalid sort value %q: allowed values are %s", s, strings.Join(allowList, ", "))
}

// readInt parses a bounded integer query parameter, returning defaultValue when absent.
func (app *application) readInt(qs url.Values, key string, defaultValue, minValue, maxValue int) (int, error) {
	s := strings.TrimSpace(qs.Get(key))
	if s == "" {
		return defaultValue, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid integer value for %q: %q", key, s)
	}
	if v < minValue || v > maxValue {
		return 0, fmt.Errorf("%q must be between %d and %d", key, minValue, maxValue)
	}
	return v, nil
}

// validateQueryParams rejects any query parameter not present in the allow-list.
func (app *application) validateQueryParams(qs url.Values, allowed ...string) error {
	allowSet := make(map[string]struct{}, len(allowed))
	for _, k := range allowed {
		allowSet[k] = struct{}{}
	}
	for k := range qs {
		if _, ok := allowSet[k]; !ok {
			return fmt.Errorf("unknown query parameter %q", k)
		}
	}
	return nil
}

// readJSON decodes a single JSON object from the request body with strict validation.
func (app *application) readJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	const maxBytes = 1_048_576
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	err := dec.Decode(dst)
	if err != nil {
		var syntaxError *json.SyntaxError
		var unmarshalTypeError *json.UnmarshalTypeError
		var maxBytesError *http.MaxBytesError

		switch {
		case errors.As(err, &syntaxError):
			return fmt.Errorf("body contains badly-formed JSON (at character %d)", syntaxError.Offset)
		case errors.Is(err, io.ErrUnexpectedEOF):
			return errors.New("body contains badly-formed JSON")
		case errors.As(err, &unmarshalTypeError):
			if unmarshalTypeError.Field != "" {
				return fmt.Errorf("body contains incorrect JSON type for field %q", unmarshalTypeError.Field)
			}
			return fmt.Errorf("body contains incorrect JSON type (at character %d)", unmarshalTypeError.Offset)
		case errors.Is(err, io.EOF):
			return errors.New("body must not be empty")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			fieldName := strings.TrimPrefix(err.Error(), "json: unknown field ")
			return fmt.Errorf("body contains unknown key %s", fieldName)
		case errors.As(err, &maxBytesError):
			return fmt.Errorf("body must not be larger than %d bytes", maxBytesError.Limit)
		default:
			return err
		}
	}

	err = dec.Decode(&struct{}{})
	if !errors.Is(err, io.EOF) {
		return errors.New("body must only contain a single JSON value")
	}

	return nil
}
