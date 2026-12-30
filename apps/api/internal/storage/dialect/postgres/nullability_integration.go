//go:build postgres_integration

package postgres

import (
	"context"
	"fmt"

	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/schematest"
)

// SchemaColumnNullability lists the DDL nullability expected for every column
// bound by this dialect's unexported schemas, so stmttest can cross-check the
// Nullable flags against the live database schema.
func SchemaColumnNullability() []schematest.ColumnNullability {
	var cols []schematest.ColumnNullability
	cols = append(cols, schematest.Columns("projects", projectSchema)...)
	cols = append(cols, schematest.Columns("project_origins", originSchema)...)
	cols = append(cols, schematest.Columns("teams", teamSchema)...)
	cols = append(cols, schematest.Columns("tokens", tokenSchema)...)
	cols = append(cols, schematest.Columns("sessions", sessionSchema)...)
	cols = append(cols, schematest.Columns("encryption_keys", encryptionKeySchema)...)
	cols = append(cols, schematest.Columns("signing_keys", signingKeySchema)...)
	cols = append(cols, schematest.Columns("json_schemas", jsonSchemaSchema)...)
	return cols
}

// LiveColumnNullability reads column nullability per table from the live
// database schema.
func LiveColumnNullability(ctx context.Context, pool database.Pool) (map[string]map[string]bool, error) {
	p, ok := pool.(*Pool)
	if !ok {
		return nil, fmt.Errorf("postgres.LiveColumnNullability: expected *Pool, got %T", pool)
	}
	rows, err := p.pool.Query(ctx,
		`SELECT table_name, column_name, is_nullable = 'YES' FROM information_schema.columns WHERE table_schema = 'zitadel_nextgen'`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	live := map[string]map[string]bool{}
	for rows.Next() {
		var table, column string
		var nullable bool
		if err := rows.Scan(&table, &column, &nullable); err != nil {
			return nil, err
		}
		if live[table] == nil {
			live[table] = map[string]bool{}
		}
		live[table][column] = nullable
	}
	return live, rows.Err()
}

// CascadingParents lists, per table of the live database schema, the tables
// whose deleted rows delete its own (ON DELETE CASCADE). A table without any
// is listed with none.
func CascadingParents(ctx context.Context, pool database.Pool) (map[string][]string, error) {
	p, ok := pool.(*Pool)
	if !ok {
		return nil, fmt.Errorf("postgres.CascadingParents: expected *Pool, got %T", pool)
	}
	rows, err := p.pool.Query(ctx, `SELECT child.relname, COALESCE(parent.relname, '')
FROM pg_class child
JOIN pg_namespace n ON n.oid = child.relnamespace AND n.nspname = 'zitadel_nextgen'
LEFT JOIN pg_constraint c ON c.conrelid = child.oid AND c.contype = 'f' AND c.confdeltype = 'c'
LEFT JOIN pg_class parent ON parent.oid = c.confrelid
WHERE child.relkind IN ('r', 'p')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	parents := map[string][]string{}
	for rows.Next() {
		var child, parent string
		if err := rows.Scan(&child, &parent); err != nil {
			return nil, err
		}
		if parent == "" {
			parents[child] = nil
			continue
		}
		parents[child] = append(parents[child], parent)
	}
	return parents, rows.Err()
}
