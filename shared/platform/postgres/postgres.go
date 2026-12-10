// Package postgres centralizes pgxpool construction.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Options struct {
	DSN             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	ConnectTimeout  time.Duration
}

func NewPool(ctx context.Context, options Options) (*pgxpool.Pool, error) {
	if options.DSN == "" {
		return nil, fmt.Errorf("postgres DSN is required")
	}
	poolCfg, err := pgxpool.ParseConfig(options.DSN)
	if err != nil {
		return nil, fmt.Errorf("parse postgres DSN: %w", err)
	}
	if options.MaxConns > 0 {
		poolCfg.MaxConns = options.MaxConns
	}
	if options.MinConns >= 0 {
		poolCfg.MinConns = options.MinConns
	}
	if options.MaxConnLifetime > 0 {
		poolCfg.MaxConnLifetime = options.MaxConnLifetime
	}
	connectCtx := ctx
	cancel := func() {}
	if options.ConnectTimeout > 0 {
		connectCtx, cancel = context.WithTimeout(ctx, options.ConnectTimeout)
	}
	defer cancel()
	pool, err := pgxpool.NewWithConfig(connectCtx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}
	return pool, nil
}
