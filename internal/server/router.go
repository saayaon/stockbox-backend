// Package server builds the HTTP router and runs the HTTP server. It is the composition
// root: New wires the repositories, services and handlers of every module together, and
// nothing else constructs dependencies.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/saayaon/stockbox-backend/internal/config"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/middleware"
	"github.com/saayaon/stockbox-backend/internal/modules/audit"
	"github.com/saayaon/stockbox-backend/internal/modules/auth"
	"github.com/saayaon/stockbox-backend/internal/modules/catalogue"
	"github.com/saayaon/stockbox-backend/internal/modules/entry"
	"github.com/saayaon/stockbox-backend/internal/modules/storage"
	"github.com/saayaon/stockbox-backend/internal/modules/summary"
	"github.com/saayaon/stockbox-backend/internal/modules/user"
	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
)

// Handlers are the module handlers the router mounts.
type Handlers struct {
	Auth      *auth.Handler
	AuthMW    *middleware.Auth
	Users     *user.Handler
	Catalogue *catalogue.Handler
	Storage   *storage.Handler
	Entries   *entry.Handler
	Summary   *summary.Handler
	Audit     *audit.Handler
}

// Pinger checks a dependency for /readyz.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter returns the application's HTTP handler.
func NewRouter(log *slog.Logger, cfg *config.Config, db Pinger, h Handlers) http.Handler {
	r := chi.NewRouter()
	r.Use(
		middleware.RequestID(log),
		middleware.Recover,
		middleware.AccessLog,
		middleware.CORS(middleware.CORSConfig{
			AllowedOrigins:   cfg.CORS.AllowedOrigins,
			AllowedMethods:   cfg.CORS.AllowedMethods,
			AllowedHeaders:   cfg.CORS.AllowedHeaders,
			AllowCredentials: cfg.CORS.AllowCredentials,
			MaxAge:           cfg.CORS.MaxAge,
		}),
		middleware.LimitBody(cfg.Server.MaxBodyBytes),
		middleware.SecurityHeaders,
	)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "database unavailable"})
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		h.Auth.Routes(r)

		r.Group(func(r chi.Router) {
			r.Use(h.AuthMW.Authenticated, middleware.FullAccess)
			h.Catalogue.Routes(r)
			h.Storage.Routes(r)
			h.Entries.Routes(r)
			h.Summary.Routes(r)

			r.Route("/admin", func(r chi.Router) {
				r.Use(middleware.RequireRole(domain.RoleAdmin))
				h.Users.AdminRoutes(r)
				h.Catalogue.AdminRoutes(r)
				h.Storage.AdminRoutes(r)
				h.Audit.AdminRoutes(r)
			})
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, domain.NotFound("route"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, domain.NewError(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed"))
	})
	return r
}
