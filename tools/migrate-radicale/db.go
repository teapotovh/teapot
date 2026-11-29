package main

import (
	"context"
	"fmt"
	"net/url"

	"github.com/jackc/pgx/v5/pgxpool"
)

// openPool opens a connection pool to a PostgreSQL database, optionally
// forcing every transaction to be read-only.
func openPool(ctx context.Context, rawURL string, readOnly bool) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(rawURL)
	if err != nil {
		return nil, fmt.Errorf("could not parse PostgreSQL URL: %w", err)
	}

	config.MaxConns = 4
	config.MinConns = 1

	if readOnly {
		config.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("could not open PostgreSQL pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("could not connect to PostgreSQL: %w", err)
	}

	return pool, nil
}

// readExistingObjects reads every object already present in the calendar
// store, including its ETag and modification time.
func readExistingObjects(ctx context.Context, pool *pgxpool.Pool) (map[string]existingObject, error) {
	rows, err := pool.Query(ctx, `SELECT path, etag, mod_time FROM object_refs;`)
	if err != nil {
		return nil, fmt.Errorf("could not list calendar objects: %w", err)
	}

	defer rows.Close()

	objects := map[string]existingObject{}

	for rows.Next() {
		var (
			path   string
			object existingObject
		)

		if err := rows.Scan(&path, &object.ETag, &object.ModTime); err != nil {
			return nil, fmt.Errorf("could not scan calendar object: %w", err)
		}

		objects[path] = object
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("could not read all calendar objects: %w", err)
	}

	return objects, nil
}

// readExistingCalendarPaths reads every calendar path already present in the
// calendar store.
func readExistingCalendarPaths(ctx context.Context, pool *pgxpool.Pool) (map[string]struct{}, error) {
	rows, err := pool.Query(ctx, `SELECT path FROM calendars;`)
	if err != nil {
		return nil, fmt.Errorf("could not list calendar paths: %w", err)
	}

	defer rows.Close()

	paths := map[string]struct{}{}

	for rows.Next() {
		var path string

		if err := rows.Scan(&path); err != nil {
			return nil, fmt.Errorf("could not scan calendar path: %w", err)
		}

		paths[path] = struct{}{}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("could not read all calendar paths: %w", err)
	}

	return paths, nil
}

// checkCalendarSchema verifies that the calendar database has the tables used
// by this migration.
func checkCalendarSchema(ctx context.Context, pool *pgxpool.Pool) error {
	var (
		calendars bool
		objects   bool
	)

	err := pool.QueryRow(ctx, `
		SELECT
			to_regclass('public.calendars') IS NOT NULL,
			to_regclass('public.object_refs') IS NOT NULL;
	`).Scan(&calendars, &objects)
	if err != nil {
		return fmt.Errorf("could not inspect calendar schema: %w", err)
	}

	if !calendars || !objects {
		return errMissingCalendarSchema
	}

	return nil
}

// redactURL removes credentials from a connection URL before it is printed or
// written to a report.
func redactURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "<invalid URL>"
	}

	parsed.User = nil

	return parsed.String()
}
