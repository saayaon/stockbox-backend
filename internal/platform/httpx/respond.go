// Package httpx holds the HTTP plumbing shared by every handler: JSON in and out, the
// error envelope, and path, query and page parsing. Middleware lives in
// internal/middleware.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/logger"
	"github.com/saayaon/stockbox-backend/pkg/paging"
)

// ErrorBody is the error envelope every failed request returns.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail is the content of ErrorBody.
type ErrorDetail struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// JSON writes v with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// NoContent writes 204.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// Error writes err as the error envelope. Unknown errors become 500 and are logged.
func Error(w http.ResponseWriter, r *http.Request, err error) {
	ae, ok := domain.AsError(err)
	if !ok {
		ae = domain.Internal(err)
	}
	if ae.Status >= http.StatusInternalServerError {
		logger.From(r.Context()).Error("request failed", "error", err)
	}
	JSON(w, ae.Status, ErrorBody{Error: ErrorDetail{Code: ae.Code, Message: ae.Message, Details: ae.Details}})
}

// Decode reads a JSON body into dst, rejecting unknown fields and trailing data.
func Decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			return domain.Validation("request body is too large", nil)
		case errors.Is(err, io.EOF):
			return domain.Validation("request body is empty", nil)
		default:
			return domain.Validation(fmt.Sprintf("invalid JSON: %v", err), nil)
		}
	}
	if dec.More() {
		return domain.Validation("request body must hold one JSON value", nil)
	}
	return nil
}

// PathInt64 reads a positive integer path parameter.
func PathInt64(r *http.Request, name string) (int64, error) {
	v, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || v <= 0 {
		return 0, domain.Validation("invalid "+name, map[string]string{name: "must be a positive integer"})
	}
	return v, nil
}

// QueryInt64 reads an optional positive integer query parameter; 0 means absent.
func QueryInt64(r *http.Request, name string) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, domain.Validation("invalid "+name, map[string]string{name: "must be a positive integer"})
	}
	return v, nil
}

// QueryBool reads an optional boolean query parameter.
func QueryBool(r *http.Request, name string) bool {
	v, _ := strconv.ParseBool(r.URL.Query().Get(name))
	return v
}

// PageRequest reads ?cursor= and ?limit= into a page request.
func PageRequest(r *http.Request) (paging.Request, error) {
	q := r.URL.Query()
	after, err := paging.Decode(q.Get("cursor"))
	if err != nil {
		return paging.Request{}, domain.Validation("invalid cursor", map[string]string{"cursor": "malformed"})
	}
	limit := paging.DefaultLimit
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 || n > paging.MaxLimit {
			return paging.Request{}, domain.Validation("invalid limit",
				map[string]string{"limit": fmt.Sprintf("must be between 1 and %d", paging.MaxLimit)})
		}
		limit = n
	}
	return paging.Request{After: after, Limit: limit}, nil
}
