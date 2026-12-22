// Package database owns the PostgreSQL connection pool, transactions and migrations.
package database

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier is what repositories run SQL on: the pool, or the transaction in the context.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Options holds everything needed to connect. URL, User and Password come from the
// environment; the rest comes from the configuration file.
type Options struct {
	// URL is a complete postgres:// connection string. When it is set the host, port and
	// database name are taken from it; User and Password still override its credentials,
	// so the URL itself need not carry them.
	URL                                 string
	Host, Name, SSLMode, User, Password string
	QueryExecMode                       string
	Port                                int
	MaxConns, MinConns                  int32
	ConnectTimeout                      time.Duration
}

// DSN returns the connection string, with the credentials escaped.
func (o Options) DSN() (string, error) {
	if o.URL != "" {
		u, err := url.Parse(o.URL)
		if err != nil {
			return "", fmt.Errorf("parse database url: %w", err)
		}
		if o.User != "" {
			if o.Password != "" {
				u.User = url.UserPassword(o.User, o.Password)
			} else {
				u.User = url.User(o.User)
			}
		}
		q := u.Query()
		if o.SSLMode != "" && q.Get("sslmode") == "" {
			q.Set("sslmode", o.SSLMode)
		}
		if o.ConnectTimeout > 0 && q.Get("connect_timeout") == "" {
			q.Set("connect_timeout", strconv.Itoa(int(o.ConnectTimeout.Seconds())))
		}
		u.RawQuery = q.Encode()
		return u.String(), nil
	}
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(o.User, o.Password),
		Host:   net.JoinHostPort(o.Host, strconv.Itoa(o.Port)),
		Path:   "/" + o.Name,
	}
	q := url.Values{}
	q.Set("sslmode", o.SSLMode)
	if o.ConnectTimeout > 0 {
		q.Set("connect_timeout", strconv.Itoa(int(o.ConnectTimeout.Seconds())))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// DB wraps the pool and hands out the right Querier for a context.
type DB struct {
	Pool *pgxpool.Pool
}

// Connect opens the pool and checks the connection.
func Connect(ctx context.Context, o Options) (*DB, error) {
	dsn, err := o.DSN()
	if err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}
	cfg.MaxConns = o.MaxConns
	cfg.MinConns = o.MinConns
	if o.QueryExecMode == "simple" {
		// Supabase's transaction pooler (port 6543) cannot keep prepared statements.
		cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &DB{Pool: pool}, nil
}

// Close closes the pool.
func (d *DB) Close() { d.Pool.Close() }

// Ping checks the database is reachable.
func (d *DB) Ping(ctx context.Context) error { return d.Pool.Ping(ctx) }

type txKey struct{}

// Q returns the transaction stored in ctx, or the pool when there is none.
func (d *DB) Q(ctx context.Context) Querier {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return tx
	}
	return d.Pool
}

// WithinTx runs fn in a transaction. A nested call joins the outer transaction.
func (d *DB) WithinTx(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if _, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return fn(ctx)
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()
	if err = fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// TxRunner is the transaction boundary services depend on.
type TxRunner interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// IsUniqueViolation reports whether err is a unique-constraint violation.
func IsUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// IsCheckViolation reports whether err violates a CHECK constraint.
func IsCheckViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23514"
}

// IsNoRows reports whether err means a query returned no rows.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
