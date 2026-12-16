package httpx

import (
	"errors"
	"log/slog"
	"net/http"
)

// Error is an error that knows how it should be rendered to API clients.
type Error struct {
	// Status is the HTTP status code.
	Status int
	// Code is a stable machine-readable identifier, e.g. "deck_not_found".
	Code string
	// Message is a human-readable explanation safe to show to clients.
	Message string
	// Err is the optional underlying cause; it is logged but never sent to clients.
	Err error
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Message + ": " + e.Err.Error()
	}
	return e.Code + ": " + e.Message
}

// Unwrap exposes the underlying cause to errors.Is / errors.As.
func (e *Error) Unwrap() error { return e.Err }

// BadRequest builds a 400 Error.
//
// @param code stable error identifier.
// @param msg client-facing message.
func BadRequest(code, msg string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: code, Message: msg}
}

// NotFound builds a 404 Error.
//
// @param code stable error identifier.
// @param msg client-facing message.
func NotFound(code, msg string) *Error {
	return &Error{Status: http.StatusNotFound, Code: code, Message: msg}
}

// errorBody is the JSON shape of every error response.
type errorBody struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id,omitempty"`
	} `json:"error"`
}

// WriteError renders err as a JSON error response. An *Error keeps its status and
// message; any other error becomes a 500 with a generic message so internals never leak.
// 5xx errors are logged at ERROR level, 4xx at DEBUG.
//
// @param w response writer.
// @param r the failed request.
// @param err the error to render; must not be nil.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	apiErr := &Error{Status: http.StatusInternalServerError, Code: "internal_error",
		Message: "internal server error", Err: err}
	var e *Error
	if errors.As(err, &e) {
		apiErr = e
	}

	reqID := RequestID(r.Context())
	attrs := []any{"request_id", reqID, "method", r.Method, "path", r.URL.Path,
		"status", apiErr.Status, "code", apiErr.Code, "error", err}
	if apiErr.Status >= http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "request failed", attrs...)
	} else {
		slog.DebugContext(r.Context(), "request rejected", attrs...)
	}

	var body errorBody
	body.Error.Code = apiErr.Code
	body.Error.Message = apiErr.Message
	body.Error.RequestID = reqID
	WriteJSON(w, r, apiErr.Status, body)
}

// Conflict builds a 409 Error.
//
// @param code stable error identifier.
// @param msg client-facing message.
func Conflict(code, msg string) *Error {
	return &Error{Status: http.StatusConflict, Code: code, Message: msg}
}

// Unprocessable builds a 422 Error for well-formed requests that break a business rule.
//
// @param code stable error identifier.
// @param msg client-facing message.
func Unprocessable(code, msg string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: code, Message: msg}
}
