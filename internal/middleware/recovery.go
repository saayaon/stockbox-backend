package middleware

import (
	"net/http"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
	"github.com/saayaon/stockbox-backend/internal/platform/logger"
)

// Recover turns a panic into a 500 and logs it.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				logger.From(r.Context()).Error("panic", "panic", p)
				httpx.JSON(w, http.StatusInternalServerError,
					httpx.ErrorBody{Error: httpx.ErrorDetail{Code: domain.CodeInternal, Message: "internal error"}})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
