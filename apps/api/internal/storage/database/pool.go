package database

import (
	"context"
)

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
	// build ships. It takes no migration lock and changes nothing, so a
	// server can check at start while a release job migrates.
	CheckSchema(ctx context.Context) error
}
