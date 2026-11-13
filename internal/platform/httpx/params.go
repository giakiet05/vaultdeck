package httpx

import (
	"net/http"
	"regexp"
	"strconv"
)

// uuidPattern matches canonical textual UUIDs.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID reports whether s is a canonical UUID string.
func IsUUID(s string) bool { return uuidPattern.MatchString(s) }

// PathUUID reads a UUID path value; malformed IDs are reported as 404 because
// such a resource cannot exist.
//
// @param r the request (routed by a ServeMux pattern containing {name}).
// @param name the path wildcard name.
// @returns the UUID string, or a 404 *Error.
func PathUUID(r *http.Request, name string) (string, error) {
	v := r.PathValue(name)
	if !IsUUID(v) {
		return "", NotFound("not_found", name+" "+strconv.Quote(v)+" does not exist")
	}
	return v, nil
}

// QueryInt reads an integer query parameter with bounds.
//
// @param r the request.
// @param name query parameter name.
// @param def value used when the parameter is absent.
// @param min smallest accepted value.
// @param max largest accepted value.
// @returns the value, or a 400 *Error when it is not an integer within bounds.
func QueryInt(r *http.Request, name string, def, min, max int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < min || v > max {
		return 0, BadRequest("invalid_query", name+" must be an integer between "+strconv.Itoa(min)+" and "+strconv.Itoa(max))
	}
	return v, nil
}
