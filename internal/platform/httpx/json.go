// Package httpx holds HTTP helpers shared by every module: JSON encoding,
// error mapping, middleware and the SPA file server.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

// DefaultMaxBodyBytes caps request bodies; note content is at most 1 MB, plus JSON overhead.
const DefaultMaxBodyBytes int64 = 2 << 20

// WriteJSON encodes v as the JSON response body with the given status.
// An encoding failure can no longer change the status, so it is only logged.
//
// @param w response writer.
// @param r the request, used to attach request_id to the failure log.
// @param status HTTP status code.
// @param v value to encode; nil writes an empty body.
func WriteJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.ErrorContext(r.Context(), "failed to encode JSON response",
			"request_id", RequestID(r.Context()), "status", status, "error", err)
	}
}

// DecodeJSON strictly decodes a single JSON object from the request body into dst.
// Unknown fields, trailing data and bodies above maxBytes are rejected.
//
// @param w response writer, needed by http.MaxBytesReader.
// @param r request whose body is read.
// @param dst pointer to the destination value.
// @param maxBytes body size limit; <= 0 uses DefaultMaxBodyBytes.
// @returns an *Error with status 400 or 413 describing what is wrong, or nil.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBodyBytes
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return &Error{Status: http.StatusRequestEntityTooLarge, Code: "body_too_large",
				Message: fmt.Sprintf("request body exceeds %d bytes", maxBytes)}
		}
		if errors.Is(err, io.EOF) {
			return BadRequest("empty_body", "request body must be a JSON object")
		}
		return BadRequest("invalid_json", fmt.Sprintf("malformed JSON body: %v", err))
	}
	if dec.More() {
		return BadRequest("invalid_json", "request body must contain a single JSON object")
	}
	return nil
}
