// Package postgres is the PostgreSQL implementation of the modules' repository ports.
// Nothing here knows about HTTP; everything takes and returns domain types.
package postgres

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/config"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
)

// Connect opens the connection pool described by cfg. The credentials in cfg come from
// the environment (see internal/config), never from the configuration file.
func Connect(ctx context.Context, cfg config.DatabaseConfig) (*database.DB, error) {
	return database.Connect(ctx, database.Options{
		URL:            cfg.URL,
		Host:           cfg.Host,
		Port:           cfg.Port,
		Name:           cfg.Name,
		SSLMode:        cfg.SSLMode,
		User:           cfg.Username,
		Password:       cfg.Password,
		QueryExecMode:  cfg.QueryExecMode,
		MaxConns:       cfg.MaxConns,
		MinConns:       cfg.MinConns,
		ConnectTimeout: cfg.ConnectTimeout,
	})
}
