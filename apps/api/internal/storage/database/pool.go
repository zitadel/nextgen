package database

import (
	"context"
	"errors"
)

// ErrSchemaBehind is what [Pool.CheckSchema] returns for a database that
// lacks migrations the build embeds.
var ErrSchemaBehind = errors.New("the database lacks migrations this build ships; run the migrate command first")

type Pool interface {
	// Close closes the pool and stops reporting its connections; it returns
	// the error of either.
	Close(ctx context.Context) error
	Ping(ctx context.Context) error
	// Migrate applies all pending database migrations. It is expected to be
	// safe to call concurrently: implementations should serialize migration
	// execution and run it once per process (and/or per database).
	Migrate(ctx context.Context) error
	// CheckSchema returns an error when the database lacks a migration this
	// build ships. It takes no migration lock and only reads a database
	// that was migrated before, so a server can check at start while a
	// release job migrates.
	CheckSchema(ctx context.Context) error
	// BindCell makes cellID the cell the ids of new projects name (ADR 103
	// §11). The first server to start on a database stores its cell there;
	// every later start refuses a cell that is not the stored one, with
	// domain.ErrCellIDMismatch. Call it once, after the schema is current
	// and before the pool serves.
	BindCell(ctx context.Context, cellID string) error
}
