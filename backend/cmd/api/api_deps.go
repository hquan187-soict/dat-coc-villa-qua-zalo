package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const selectCurrentRoleFlagsSQL = `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`

// openPool connects, pings, and verifies the database role is NOSUPERUSER + NOBYPASSRLS so RLS
// policies cannot be bypassed accidentally. Errors never include the DSN.
func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("%w: DATABASE_URL unparsable", errConfig)
	}
	cfg.ConnConfig.ConnectTimeout = connectTimeout
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres pool: %w", err)
	}
	pctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres ping: %w", err)
	}
	if err := verifyAppRole(pctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func verifyAppRole(ctx context.Context, pool *pgxpool.Pool) error {
	var super, bypass bool
	if err := pool.QueryRow(ctx, selectCurrentRoleFlagsSQL).Scan(&super, &bypass); err != nil {
		return fmt.Errorf("verify db role: %w", err)
	}
	return checkAppRoleFlags(super, bypass)
}

func checkAppRoleFlags(super, bypass bool) error {
	if super || bypass {
		return fmt.Errorf("%w: DATABASE_URL role must be NOSUPERUSER and NOBYPASSRLS (got super=%v bypassrls=%v)", errConfig, super, bypass)
	}
	return nil
}

func openRedis(ctx context.Context, rawURL string) (*redis.Client, error) {
	opts, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("%w: REDIS_URL unparsable", errConfig)
	}
	opts.DialTimeout = connectTimeout
	client := redis.NewClient(opts)
	pctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := client.Ping(pctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", errors.Join(err, client.Close()))
	}
	return client, nil
}

func closeRedis(c *redis.Client, log *slog.Logger) {
	if err := c.Close(); err != nil {
		log.Warn("redis close failed", "error", err)
	}
}
