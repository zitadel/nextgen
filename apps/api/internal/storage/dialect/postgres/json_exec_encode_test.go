package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

type execCall struct {
	sql  string
	args []any
}

// execLog records every Exec. It does not begin a transaction, so
// withTransaction runs the callback on this executor.
type execLog struct {
	stubExecutor
	calls []execCall
}

func (e *execLog) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	e.calls = append(e.calls, execCall{sql: sql, args: append([]any(nil), args...)})
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (e *execLog) QueryRow(context.Context, string, ...any) pgx.Row {
	return scanErrRow{}
}

// [][]byte is encoded as bytea hex when pgx has no server OID, and the
// jsonb[] cast rejects it. CreateUser and PatchUser pass json.RawMessage,
// which encodes as JSON text in that case and as jsonb when the OID is known.
func TestUserJSONAttributes_execModeEncodesJSON(t *testing.T) {
	attr, err := domain.NewCreateAttribute("name", map[string]any{"given": "Ada"}, domain.AttributeUniquenessUnspecified)
	require.NoError(t, err)
	attrs := domain.CreateAttributes{*attr}

	raw, err := json.Marshal(attr.Value)
	require.NoError(t, err)
	bytea, err := pgtype.NewMap().Encode(0, pgtype.TextFormatCode, [][]byte{raw}, nil)
	require.NoError(t, err)
	assert.Contains(t, string(bytea), `\x`, "[][]byte is bytea hex under exec mode")

	ex := &execLog{}
	stmts := newUserStatements(traced(ex))
	require.NoError(t, stmts.CreateUser(sampledContext(t), &domain.CreateUser{
		ProjectID:  "proj_1",
		SchemaURL:  "https://example.test/schema",
		ID:         "user_1",
		Attributes: attrs,
	}))
	assertJSONAttributeArg(t, ex.calls, "$7::jsonb[]")

	ex = &execLog{}
	stmts = newUserStatements(traced(ex))
	require.NoError(t, stmts.PatchUser(sampledContext(t), &domain.PatchUser{
		ProjectID:         "proj_1",
		UserID:            "user_1",
		SchemaURL:         "https://example.test/schema",
		ExpectedUpdatedAt: time.Unix(1, 0).UTC(),
		Attributes:        attrs,
		UniqueTeamScopes:  []string{""},
	}))
	assertJSONAttributeArg(t, ex.calls, "$4::jsonb[]")
}

func assertJSONAttributeArg(t *testing.T, calls []execCall, marker string) {
	t.Helper()
	var found *execCall
	for i := range calls {
		if strings.Contains(calls[i].sql, marker) {
			found = &calls[i]
			break
		}
	}
	require.NotNil(t, found, "no statement containing %s", marker)
	assert.Contains(t, found.sql, "traceparent=")
	require.NotEmpty(t, found.args)
	assert.Equal(t, pgx.QueryExecModeCacheDescribe, found.args[0])

	var values []json.RawMessage
	var hashes [][]byte
	for _, arg := range found.args {
		if v, ok := arg.([]json.RawMessage); ok {
			values = v
		}
		if v, ok := arg.([][]byte); ok {
			hashes = v
		}
	}
	require.NotEmpty(t, values)
	require.NotNil(t, hashes, "value hashes stay [][]byte so exec mode still encodes them as bytea")

	buf, err := pgtype.NewMap().Encode(0, pgtype.TextFormatCode, values, nil)
	require.NoError(t, err)
	text := string(buf)
	assert.NotContains(t, text, `\x`)
	assert.Contains(t, text, "Ada")
}
