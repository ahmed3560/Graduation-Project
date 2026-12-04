// Package db opens the Postgres connection pool that the API shares across requests.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ahmed3560/Graduation-Project/backend/internal/config"
)

// startupPingTimeout limits the first ping, so a dead database stops startup quickly
// instead of leaving the process hanging.
const startupPingTimeout = 5 * time.Second

// New opens a pool using cfg.DB and pings the database once before returning.
// If the database cannot be reached, it returns an error instead of a pool that
// would only fail on the first request.
//
// Pool settings that are zero (for example from config.LoadDB, which does not read
// them) keep pgx's defaults.
func New(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DB.URL)
	if err != nil {
		// The parse error can quote the URL, password included, so it is not wrapped.
		return nil, errors.New("db: DATABASE_URL is not a valid Postgres connection string")
	}

	if cfg.DB.MaxConns > 0 {
		poolCfg.MaxConns = cfg.DB.MaxConns
	}
	if cfg.DB.MinConns > 0 {
		poolCfg.MinConns = cfg.DB.MinConns
	}
	if cfg.DB.MaxConnLifetime > 0 {
		poolCfg.MaxConnLifetime = cfg.DB.MaxConnLifetime
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("db: open pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, startupPingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return pool, nil
}
