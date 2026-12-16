//go:build postgres_integration

package cphttp_test

import "github.com/zitadel/nextgen/internal/storage/dbtest"

func init() {
	databases = append(databases, database{name: "postgres", open: dbtest.Postgres})
}
