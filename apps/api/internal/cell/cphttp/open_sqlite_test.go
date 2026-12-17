//go:build sqlite_integration

package cphttp_test

import "github.com/zitadel/nextgen/internal/storage/dbtest"

func init() {
	databases = append(databases, database{name: "sqlite", open: dbtest.SQLite})
}
