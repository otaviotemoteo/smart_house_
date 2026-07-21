// Package database owns the PostgreSQL connection pool lifecycle and all queries.
// No ORM: plain SQL through pgx keeps the data layer explicit and easy to read.
package database

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// schemaSQL is compiled into the binary so a fresh database can be initialized
// without shipping .sql files next to the executable (single-binary deployment).
//
//go:embed schema.sql
var schemaSQL string

const (
	// initialBackoff to maxBackoff: 1s → 2s → 4s → 8s → 16s → capped at 30s.
	initialBackoff = 1 * time.Second
	maxBackoff     = 30 * time.Second
	// attemptTimeout bounds a single connect+ping so a black-holed TCP connect
	// cannot stall the retry loop.
	attemptTimeout = 5 * time.Second
)

// Connect opens a pgx connection pool and verifies it with a ping, retrying with
// exponential backoff until it succeeds or ctx is cancelled (SIGINT during boot).
// Postgres in Docker often comes up seconds after the backend — retrying at
// startup instead of crashing makes `docker compose up && make run` reliable.
func Connect(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	backoff := initialBackoff
	for attempt := 1; ; attempt++ {
		pool, err := tryConnect(ctx, dsn)
		if err == nil {
			slog.Info("database connected", "attempt", attempt)
			return pool, nil
		}
		slog.Warn("database connection failed, retrying",
			"attempt", attempt, "retry_in", backoff.String(), "error", err)

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("database connection aborted: %w", ctx.Err())
		case <-time.After(backoff):
		}
		// Double the wait after every failure, capped so a long outage doesn't
		// grow the interval unbounded.
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

// tryConnect performs one bounded connect+ping attempt.
func tryConnect(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()

	pool, err := pgxpool.New(attemptCtx, dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid pool config: %w", err)
	}
	// pgxpool.New is lazy — Ping forces a real connection so failures surface here.
	if err := pool.Ping(attemptCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return pool, nil
}

// EnsureSchema applies schema.sql on first boot. schema.sql uses plain CREATE
// TABLE (not IF NOT EXISTS), so it is guarded by an existence check instead of
// being re-run blindly.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	var table *string
	// to_regclass returns NULL when the relation doesn't exist.
	if err := pool.QueryRow(ctx, "SELECT to_regclass('public.device_states')::text").Scan(&table); err != nil {
		return fmt.Errorf("check schema: %w", err)
	}
	if table != nil {
		return nil
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()

	// PgConn().Exec speaks the simple query protocol, which accepts the multiple
	// semicolon-separated statements in schema.sql; pool.Exec would reject them.
	if _, err := conn.Conn().PgConn().Exec(ctx, schemaSQL).ReadAll(); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	slog.Info("database schema applied")
	return nil
}
