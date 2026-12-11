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

	"addis-eats-api/internal/auth"
	"addis-eats-api/internal/menu"
	"addis-eats-api/internal/order"
	"addis-eats-api/internal/storage"
	"addis-eats-api/internal/user"
	"addis-eats-api/internal/validator"
)

// errBadRequest marks syntax, path, or query-parameter parsing failures as 400 Bad Request.
var errBadRequest = errors.New("bad request")

// errPayloadTooLarge marks oversized request bodies/uploads as 413 Request Entity Too Large.
var errPayloadTooLarge = errors.New("request body exceeds maximum allowed size")

// errUnauthorized marks missing or invalid bearer authentication as 401 Unauthorized.
var errUnauthorized = errors.New("unauthorized")

// errForbidden marks authenticated callers lacking the required role as 403 Forbidden.
var errForbidden = errors.New("you do not have permission to perform this action")

// errRateLimited marks requests rejected by per-client rate limiting as 429 Too Many Requests.
var errRateLimited = errors.New("rate limit exceeded, please try again later")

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

// ok writes a 200 OK JSON envelope and routes any serialization error through handleError.
func (app *application) ok(w http.ResponseWriter, r *http.Request, data envelope, headers http.Header) {
	if err := app.writeJSON(w, http.StatusOK, data, headers); err != nil {
		app.handleError(w, r, err)
	}
}

// created writes a 201 Created JSON envelope and routes any serialization error through handleError.
func (app *application) created(w http.ResponseWriter, r *http.Request, data envelope, headers http.Header) {
	if err := app.writeJSON(w, http.StatusCreated, data, headers); err != nil {
		app.handleError(w, r, err)
	}
}

// handleError maps domain, validation, and request-parsing errors to standardized JSON envelopes.
func (app *application) handleError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *validator.ValidationError
	switch {
	case errors.As(err, &valErr):
		app.writeEnvelopeError(w, r, http.StatusUnprocessableEntity, envelope{
			"error":  "validation failed",
			"fields": valErr.Fields,
		})
	case errors.Is(err, errBadRequest):
		app.errorResponse(w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, errUnauthorized):
		w.Header().Set("WWW-Authenticate", "Bearer")
		app.errorResponse(w, r, http.StatusUnauthorized, "missing or invalid authentication token")
	case errors.Is(err, errForbidden):
		app.errorResponse(w, r, http.StatusForbidden, errForbidden.Error())
	case errors.Is(err, errRateLimited):
		app.errorResponse(w, r, http.StatusTooManyRequests, errRateLimited.Error())
	case errors.Is(err, user.ErrInvalidCredentials):
		app.errorResponse(w, r, http.StatusUnauthorized, user.ErrInvalidCredentials.Error())
	case errors.Is(err, auth.ErrInvalidToken), errors.Is(err, auth.ErrTokenReused):
		w.Header().Set("WWW-Authenticate", "Bearer")
		app.errorResponse(w, r, http.StatusUnauthorized, auth.ErrInvalidToken.Error())
	case errors.Is(err, errPayloadTooLarge):
		app.errorResponse(w, r, http.StatusRequestEntityTooLarge, errPayloadTooLarge.Error())
	case errors.Is(err, menu.ErrNotFound), errors.Is(err, order.ErrNotFound), errors.Is(err, storage.ErrNotFound):
		app.errorResponse(w, r, http.StatusNotFound, err.Error())
	case errors.Is(err, order.ErrUnavailable), errors.Is(err, order.ErrIllegalTransition):
		app.errorResponse(w, r, http.StatusConflict, err.Error())
	default:
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) writeEnvelopeError(w http.ResponseWriter, r *http.Request, status int, env envelope) {
	if err := app.writeJSON(w, status, env, nil); err != nil {
		app.loggerFor(r).Error("failed to write error response", "error", err, "path", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// errorResponse writes a standardized JSON error envelope across all failure cases.
func (app *application) errorResponse(w http.ResponseWriter, r *http.Request, status int, message any) {
	app.writeEnvelopeError(w, r, status, envelope{"error": message})
}

// serverErrorResponse logs an unexpected error and returns a 500 JSON envelope.
func (app *application) serverErrorResponse(w http.ResponseWriter, r *http.Request, err error) {
	app.loggerFor(r).Error("unexpected server error", "error", err, "method", r.Method, "path", r.URL.Path)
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
		return 0, fmt.Errorf("%w: invalid id parameter: must be a positive integer", errBadRequest)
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
		return nil, fmt.Errorf("%w: invalid boolean value for %q: %q", errBadRequest, key, s)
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
	return "", fmt.Errorf("%w: invalid sort value %q: allowed values are %s", errBadRequest, s, strings.Join(allowList, ", "))
}

// readInt parses a bounded integer query parameter, returning defaultValue when absent.
func (app *application) readInt(qs url.Values, key string, defaultValue, minValue, maxValue int) (int, error) {
	s := strings.TrimSpace(qs.Get(key))
	if s == "" {
		return defaultValue, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid integer value for %q: %q", errBadRequest, key, s)
	}
	if v < minValue || v > maxValue {
		return 0, fmt.Errorf("%w: %q must be between %d and %d", errBadRequest, key, minValue, maxValue)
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
			return fmt.Errorf("%w: unknown query parameter %q", errBadRequest, k)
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
			return fmt.Errorf("%w: body contains badly-formed JSON (at character %d)", errBadRequest, syntaxError.Offset)
		case errors.Is(err, io.ErrUnexpectedEOF):
			return fmt.Errorf("%w: body contains badly-formed JSON", errBadRequest)
		case errors.As(err, &unmarshalTypeError):
			if unmarshalTypeError.Field != "" {
				return fmt.Errorf("%w: body contains incorrect JSON type for field %q", errBadRequest, unmarshalTypeError.Field)
			}
			return fmt.Errorf("%w: body contains incorrect JSON type (at character %d)", errBadRequest, unmarshalTypeError.Offset)
		case errors.Is(err, io.EOF):
			return fmt.Errorf("%w: body must not be empty", errBadRequest)
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			fieldName := strings.TrimPrefix(err.Error(), "json: unknown field ")
			return fmt.Errorf("%w: body contains unknown key %s", errBadRequest, fieldName)
		case errors.As(err, &maxBytesError):
			return fmt.Errorf("%w: body must not be larger than %d bytes", errBadRequest, maxBytesError.Limit)
		default:
			return err
		}
	}

	err = dec.Decode(&struct{}{})
	if !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: body must only contain a single JSON value", errBadRequest)
	}

	return nil
}
