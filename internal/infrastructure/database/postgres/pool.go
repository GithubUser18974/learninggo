// Package postgres implements the domain repositories on PostgreSQL using
// pgx. All queries are parameterized; SQL is never built from input.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PoolConfig configures the connection pool.
type PoolConfig struct {
	// URL is the connection string. It contains credentials and must never
	// be logged.
	URL string
	// MaxConns caps open connections per application instance. The sum over
	// all instances must stay below the server's max_connections.
	MaxConns int32
	// ConnectTimeout bounds the initial connection and health check.
	ConnectTimeout time.Duration
}

// NewPool opens a connection pool and verifies the database is reachable.
func NewPool(ctx context.Context, cfg PoolConfig) (*pgxpool.Pool, error) {
	pgCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		// The parse error can echo parts of the URL, including the password,
		// so it is deliberately not wrapped.
		return nil, errors.New("parse database url: invalid connection string")
	}
	pgCfg.MaxConns = cfg.MaxConns
	pgCfg.ConnConfig.ConnectTimeout = cfg.ConnectTimeout

	pool, err := pgxpool.NewWithConfig(ctx, pgCfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}
