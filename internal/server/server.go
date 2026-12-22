package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/saayaon/stockbox-backend/internal/config"
	"github.com/saayaon/stockbox-backend/internal/middleware"
	"github.com/saayaon/stockbox-backend/internal/modules/audit"
	"github.com/saayaon/stockbox-backend/internal/modules/auth"
	"github.com/saayaon/stockbox-backend/internal/modules/catalogue"
	"github.com/saayaon/stockbox-backend/internal/modules/entry"
	"github.com/saayaon/stockbox-backend/internal/modules/storage"
	"github.com/saayaon/stockbox-backend/internal/modules/summary"
	"github.com/saayaon/stockbox-backend/internal/modules/user"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/internal/platform/security"
	"github.com/saayaon/stockbox-backend/internal/repository/postgres"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// Server is the wired application: every module, behind one HTTP handler.
type Server struct {
	Config *config.Config
	Log    *slog.Logger
	DB     *database.DB
	// Users is exposed for the admin bootstrap command, which creates the first admin
	// without going through HTTP.
	Users   *user.Service
	Handler http.Handler
}

// New wires the application. The caller owns db and closes it.
func New(cfg *config.Config, log *slog.Logger, db *database.DB) (*Server, error) {
	if cfg.Auth.SigningKey == "" {
		return nil, fmt.Errorf("%s is not set; generate one with `make keygen`", config.EnvJWTSigningKey)
	}
	key, err := security.ParseEd25519Seed(cfg.Auth.SigningKey)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(cfg.Business.TimeZone)
	if err != nil {
		return nil, err
	}
	now := time.Now
	clock := civil.Clock{Loc: loc, Now: now}
	hasher := security.NewArgon2Hasher(security.DefaultArgon2)
	signer := security.NewTokenSigner(key, cfg.Auth.Issuer, now)

	// Repositories.
	auditRepo := postgres.NewAuditRepository(db)
	userRepo := postgres.NewUserRepository(db)
	tokenRepo := postgres.NewTokenRepository(db)

	// Services.
	authSvc, err := auth.NewService(userRepo, tokenRepo, db, hasher, signer, auditRepo, auth.Settings{
		AccessTTL: cfg.Auth.AccessTokenTTL, RefreshTTL: cfg.Auth.RefreshTokenTTL,
		PasswordChangeTTL: cfg.Auth.PasswordChangeTokenTTL, MaxFailedAttempts: cfg.Auth.MaxFailedAttempts,
		LockoutDuration: cfg.Auth.LockoutDuration, StatusCacheTTL: cfg.Auth.UserStatusCacheTTL,
	}, now)
	if err != nil {
		return nil, err
	}
	userSvc := user.NewService(userRepo, db, hasher, auditRepo, authSvc, now, cfg.Auth.TemporaryPasswordLength)
	catSvc := catalogue.NewService(postgres.NewCatalogueRepository(db), db, auditRepo)
	storeSvc := storage.NewService(postgres.NewStorageRepository(db), db, auditRepo)
	entrySvc := entry.NewService(postgres.NewEntryRepository(db), db, auditRepo, clock,
		entry.Rules{UserBackdateDays: cfg.Business.UserBackdateDays, MaxBatch: cfg.Business.MaxBatchEntries})
	sumSvc := summary.NewService(postgres.NewSummaryRepository(db), clock)
	auditSvc := audit.NewService(auditRepo)

	// Transport.
	authMW := middleware.NewAuth(authSvc)
	limiter := middleware.NewRateLimiter(cfg.Auth.LoginAttemptsPerMinute, time.Minute, now)
	handler := NewRouter(log, cfg, db, Handlers{
		Auth:      auth.NewHandler(authSvc, authMW, limiter, cfg.Server.TrustProxyHeaders),
		AuthMW:    authMW,
		Users:     user.NewHandler(userSvc),
		Catalogue: catalogue.NewHandler(catSvc),
		Storage:   storage.NewHandler(storeSvc),
		Entries:   entry.NewHandler(entrySvc),
		Summary:   summary.NewHandler(sumSvc),
		Audit:     audit.NewHandler(auditSvc),
	})
	return &Server{Config: cfg, Log: log, DB: db, Users: userSvc, Handler: handler}, nil
}

// Run serves until ctx is cancelled, then shuts down gracefully.
func (s *Server) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", s.Config.Server.Port),
		Handler:           s.Handler,
		ReadTimeout:       s.Config.Server.ReadTimeout,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      s.Config.Server.WriteTimeout,
		IdleTimeout:       s.Config.Server.IdleTimeout,
	}
	errCh := make(chan error, 1)
	go func() {
		s.Log.Info("http server listening", "addr", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	s.Log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.Config.Server.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
