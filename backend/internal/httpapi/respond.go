package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"stockflow/backend/internal/inventory"
)

// errorBody is the single error envelope: {"error": {...}}.
type errorBody struct {
	Code      string                 `json:"code"`
	Message   string                 `json:"message"`
	Details   []inventory.FieldError `json:"details,omitempty"`
	SKU       string                 `json:"sku,omitempty"`
	Available *int                   `json:"available,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeErrorBody(w http.ResponseWriter, status int, body errorBody) {
	writeJSON(w, status, map[string]errorBody{"error": body})
}

func statusFor(k inventory.Kind) int {
	switch k {
	case inventory.KindValidation:
		return http.StatusBadRequest
	case inventory.KindNotFound:
		return http.StatusNotFound
	case inventory.KindConflict, inventory.KindInsufficientStock:
		return http.StatusConflict
	case inventory.KindUnprocessable:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if e, ok := inventory.AsError(err); ok {
		writeErrorBody(w, statusFor(e.Kind), errorBody{
			Code: e.Code, Message: e.Message, Details: e.Details, SKU: e.SKU, Available: e.Available,
		})
		return
	}
	s.log.Error("unhandled error", "method", r.Method, "path", r.URL.Path, "err", err)
	writeErrorBody(w, http.StatusInternalServerError, errorBody{Code: "INTERNAL", Message: "internal server error"})
}

// decode reads a JSON body (max 1 MiB) into dst.
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		msg := "request body must be valid JSON"
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			msg = "field " + typeErr.Field + " has the wrong type"
		} else if errors.Is(err, io.EOF) {
			msg = "request body is required"
		}
		writeErrorBody(w, http.StatusBadRequest, errorBody{Code: "INVALID_JSON", Message: msg})
		return false
	}
	return true
}

// pathID parses {id}; anything that is not a positive integer is treated as not found.
func pathID(r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	return id, err == nil && id > 0
}

func queryInt(r *http.Request, key string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil {
		return v
	}
	return def
}
