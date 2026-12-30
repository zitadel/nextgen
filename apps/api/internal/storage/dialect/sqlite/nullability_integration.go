//go:build sqlite_integration

package sqlite

import (
	"context"
	"fmt"
	"slices"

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
	// Introspection always reports the generated sessions.expires_at as
	// nullable, so the flag is only checkable on postgres, where it is a
	// plain column.
	return slices.DeleteFunc(cols, func(c schematest.ColumnNullability) bool {
		return c.Table == "sessions" && c.Column == "expires_at"
	})
}

// LiveColumnNullability reads column nullability per table from the live
// database schema. pragma_table_xinfo, not pragma_table_info: only the former
// lists generated columns.
func LiveColumnNullability(ctx context.Context, pool database.Pool) (map[string]map[string]bool, error) {
	p, ok := pool.(*Pool)
	if !ok {
		return nil, fmt.Errorf("sqlite.LiveColumnNullability: expected *Pool, got %T", pool)
	}
	rows, err := p.sqlDB.QueryContext(ctx,
		`SELECT m.name, ti.name, ti."notnull" FROM sqlite_master m JOIN pragma_table_xinfo(m.name) ti WHERE m.type = 'table'`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	live := map[string]map[string]bool{}
	for rows.Next() {
		var table, column string
		var notNull int
		if err := rows.Scan(&table, &column, &notNull); err != nil {
			return nil, err
		}
		if live[table] == nil {
			live[table] = map[string]bool{}
		}
		live[table][column] = notNull == 0
	}
	return live, rows.Err()
}

// CascadingParents lists, per table of the live database schema, the tables
// whose deleted rows delete its own (ON DELETE CASCADE). A table without any
// is listed with none.
func CascadingParents(ctx context.Context, pool database.Pool) (map[string][]string, error) {
	p, ok := pool.(*Pool)
	if !ok {
		return nil, fmt.Errorf("sqlite.CascadingParents: expected *Pool, got %T", pool)
	}
	rows, err := p.sqlDB.QueryContext(ctx, `SELECT m.name, COALESCE(fk."table", '')
FROM sqlite_master m
LEFT JOIN pragma_foreign_key_list(m.name) fk ON fk.on_delete = 'CASCADE'
WHERE m.type = 'table'`)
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
