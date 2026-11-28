// Package testdb gives each test package its own throw-away PostgreSQL
// database with the real schema applied. Tests talk to real Postgres on
// purpose: the guarantees under test (guarded UPDATEs, row locks,
// transactions) are database behaviour that a mock cannot prove.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow/backend/migrations"
)

// DefaultAdminURL is used when TEST_DATABASE_URL is unset; it matches docker-compose.
const DefaultAdminURL = "postgres://stockflow:stockflow@localhost:5432/postgres?sslmode=disable"

// Open creates a fresh database, applies the schema and returns a pool plus a
// cleanup func that drops the database.
func Open(ctx context.Context) (*pgxpool.Pool, func(), error) {
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		adminURL = DefaultAdminURL
	}
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return nil, nil, fmt.Errorf("connect admin db (set TEST_DATABASE_URL): %w", err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "stockflow_test_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		admin.Close(ctx)
		return nil, nil, err
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		return nil, nil, err
	}
	u.Path = "/" + name
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return nil, nil, err
	}
	cfg.MaxConns = 32
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	schema, err := migrations.Schema()
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	for _, sql := range schema {
		if _, err := pool.Exec(ctx, sql); err != nil {
			pool.Close()
			return nil, nil, fmt.Errorf("apply schema: %w", err)
		}
	}
	cleanup := func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		admin.Close(context.Background())
	}
	return pool, cleanup, nil
}

// Reset empties every table and restarts sequences.
func Reset(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		DO $$
		DECLARE tables text;
		BEGIN
			SELECT string_agg(quote_ident(tablename), ', ') INTO tables
			FROM pg_tables WHERE schemaname = 'public';
			IF tables IS NOT NULL THEN
				EXECUTE 'TRUNCATE ' || tables || ' RESTART IDENTITY CASCADE';
			END IF;
		END $$`)
	return err
}

// Seed applies the demo seed (used by tests that check seed consistency).
func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	seed, err := migrations.Seed()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, seed)
	return err
}
