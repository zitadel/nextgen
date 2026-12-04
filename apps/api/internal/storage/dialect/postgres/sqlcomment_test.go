package postgres

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func setCockroach(t *testing.T, on bool) {
	t.Helper()
	prev := cockroach.Swap(on)
	t.Cleanup(func() { cockroach.Store(prev) })
}

// captureExecutor records the SQL and arguments of one call and, while the
// statement span is still recording, runs the pgx query tracer over that SQL.
type captureExecutor struct {
	stubExecutor
	ctx  context.Context
	sql  string
	args []any
	rows pgx.Rows
	row  pgx.Row
}

func (e *captureExecutor) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	e.record(ctx, sql, args)
	return pgconn.NewCommandTag("SELECT 1"), nil
}

func (e *captureExecutor) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	e.record(ctx, sql, args)
	return e.rows, nil
}

func (e *captureExecutor) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	e.record(ctx, sql, args)
	if e.row == nil {
		return scanErrRow{}
	}
	return e.row
}

// rejectDescribe fails cache-describe the way pgx does when the description
// cache is disabled, and records every call.
type rejectDescribe struct {
	calls []execCall
}

func (e *rejectDescribe) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, e.attempt(sql, args)
}

func (e *rejectDescribe) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, e.attempt(sql, args)
}

func (e *rejectDescribe) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return scanErrRow{err: e.attempt(sql, args)}
}

// fixedRowError returns one error from every call and counts them. It stands
// in for a statement that already reached the server.
type fixedRowError struct {
	err   error
	calls int
}

func (e *fixedRowError) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	e.calls++
	return pgconn.CommandTag{}, e.err
}

func (e *fixedRowError) Query(context.Context, string, ...any) (pgx.Rows, error) {
	e.calls++
	return nil, e.err
}

func (e *fixedRowError) QueryRow(context.Context, string, ...any) pgx.Row {
	e.calls++
	return scanErrRow{err: e.err}
}

func (e *rejectDescribe) attempt(sql string, args []any) error {
	e.calls = append(e.calls, execCall{sql: sql, args: append([]any(nil), args...)})
	for _, arg := range args {
		if mode, ok := arg.(pgx.QueryExecMode); ok && mode == pgx.QueryExecModeCacheDescribe {
			return errors.New(disabledDescriptionCacheMessage)
		}
	}
	return nil
}

func (e *captureExecutor) record(ctx context.Context, sql string, args []any) {
	e.ctx = ctx
	e.sql = sql
	e.args = append([]any(nil), args...)
	var tr pgxTracer
	qctx := tr.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: sql, Args: args})
	tr.TraceQueryEnd(qctx, nil, pgx.TraceQueryEndData{})
}

// The comment carries the statement span, which is the parent of pgx.query.
// The client span stays a child span named pgx.query.
func TestTraceComment_correlatesStatementSpan(t *testing.T) {
	spanExporter.Reset()
	parent := sampledContext(t)
	ex := &captureExecutor{}

	_, err := traced(ex).Exec(parent, "SELECT id FROM users WHERE id = $1", "user-1")
	require.NoError(t, err)

	stmt := trace.SpanFromContext(ex.ctx).SpanContext()
	parentSC := trace.SpanFromContext(parent).SpanContext()
	require.NotEqual(t, parentSC.SpanID(), stmt.SpanID())
	require.Equal(t, parentSC.TraceID(), stmt.TraceID())

	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ex.ctx, carrier)
	want := "/*traceparent='" + url.PathEscape(carrier.Get("traceparent")) + "'*/"
	assert.True(t, strings.HasSuffix(ex.sql, want), "sql %q", ex.sql)
	gotTrace, gotSpan := parseTraceparent(t, ex.sql)
	assert.Equal(t, stmt.TraceID().String(), gotTrace)
	assert.Equal(t, stmt.SpanID().String(), gotSpan)
	assert.NotEqual(t, parentSC.SpanID().String(), gotSpan)
	require.NotEmpty(t, ex.args)
	assert.Equal(t, pgx.QueryExecModeCacheDescribe, ex.args[0])
	assert.Equal(t, "user-1", ex.args[1])

	var pgxSpans int
	for _, sp := range spanExporter.GetSpans() {
		if sp.Name != "pgx.query" {
			continue
		}
		pgxSpans++
		assert.Equal(t, trace.SpanKindClient, sp.SpanKind)
		assert.Equal(t, stmt.SpanID(), sp.Parent.SpanID())
		assert.NotEqual(t, sp.SpanContext.SpanID().String(), gotSpan)
		assert.Equal(t, "SELECT", attributeString(sp.Attributes, "db.operation.name"))
	}
	assert.Equal(t, 1, pgxSpans)
}

func attributeString(attrs []attribute.KeyValue, key string) string {
	for _, attr := range attrs {
		if string(attr.Key) == key {
			return attr.Value.AsString()
		}
	}
	return ""
}

func parseTraceparent(t *testing.T, sql string) (traceID, spanID string) {
	t.Helper()
	body := commentBody(t, sql)
	const key = "traceparent='"
	i := strings.Index(body, key)
	require.GreaterOrEqual(t, i, 0, "body %q", body)
	rest := body[i+len(key):]
	j := strings.IndexByte(rest, '\'')
	require.GreaterOrEqual(t, j, 0)
	parts := strings.Split(rest[:j], "-")
	require.Len(t, parts, 4)
	assert.Equal(t, "00", parts[0])
	return parts[1], parts[2]
}

func TestTraceComment_tracestateIsOneEncodedPair(t *testing.T) {
	spanExporter.Reset()
	ts, err := trace.ParseTraceState("congo=t61rcWkgMzE,rojo=00f067aa0ba902b7")
	require.NoError(t, err)
	parent := trace.ContextWithRemoteSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		SpanID:     trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8},
		TraceFlags: trace.FlagsSampled,
		TraceState: ts,
		Remote:     true,
	}))
	parent, span := tracer.Start(parent, "request", trace.WithSpanKind(trace.SpanKindServer))
	t.Cleanup(func() { span.End() })
	require.True(t, span.SpanContext().IsSampled())

	ex := &captureExecutor{}
	_, err = traced(ex).Query(parent, "SELECT 1;", "x")
	require.NoError(t, err)

	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ex.ctx, carrier)
	require.NotEmpty(t, carrier.Get("tracestate"))
	body := commentBody(t, ex.sql)
	assert.True(t, strings.HasSuffix(strings.TrimRight(ex.sql, " \t\n\r"), "*/;"), "semicolon stays after the comment: %q", ex.sql)

	pairs := strings.Split(body, ",")
	require.Len(t, pairs, 2, "a raw comma in tracestate would split into more than two pairs: %q", body)
	got := map[string]string{}
	for _, pair := range pairs {
		kv := strings.Split(pair, "=")
		require.Len(t, kv, 2, "pair %q", pair)
		require.True(t, strings.HasPrefix(kv[1], "'") && strings.HasSuffix(kv[1], "'"), "pair %q", pair)
		decoded, err := url.PathUnescape(kv[1][1 : len(kv[1])-1])
		require.NoError(t, err)
		got[kv[0]] = decoded
	}
	assert.Equal(t, carrier.Get("traceparent"), got["traceparent"])
	assert.Equal(t, carrier.Get("tracestate"), got["tracestate"])
	assert.Less(t, strings.Index(body, "traceparent="), strings.Index(body, "tracestate="))
	assert.Equal(t, pgx.QueryExecModeCacheDescribe, ex.args[0])
}

func TestTraceComment_skipsWhenThereIsNothingToCorrelate(t *testing.T) {
	const sql = "SELECT id FROM users WHERE id = $1"
	spanExporter.Reset()

	t.Run("postgres", func(t *testing.T) {
		setCockroach(t, false)
		ex := &captureExecutor{}
		_, err := traced(ex).Exec(sampledContext(t), sql, "user-1")
		require.NoError(t, err)
		assert.Contains(t, ex.sql, "traceparent=")
		assert.NotEqual(t, sql, ex.sql)
		assert.Equal(t, []any{pgx.QueryExecModeCacheDescribe, "user-1"}, ex.args)
	})

	// description_cache_capacity=0 leaves pgx with no description cache.
	// Cache-describe fails before the server is touched. The executor retries
	// the original SQL, so the query still runs and the comment is omitted.
	t.Run("description cache disabled", func(t *testing.T) {
		cfg, err := pgxpool.ParseConfig("postgres://localhost/db?description_cache_capacity=0")
		require.NoError(t, err)
		assert.Equal(t, 0, cfg.ConnConfig.DescriptionCacheCapacity)

		ex := &rejectDescribe{}
		rows, err := traced(ex).Query(sampledContext(t), sql, "user-1")
		require.NoError(t, err)
		assert.Nil(t, rows)
		require.Len(t, ex.calls, 2)
		assert.Contains(t, ex.calls[0].sql, "traceparent=")
		assert.Equal(t, []any{pgx.QueryExecModeCacheDescribe, "user-1"}, ex.calls[0].args)
		assert.Equal(t, sql, ex.calls[1].sql)
		assert.Equal(t, []any{"user-1"}, ex.calls[1].args)

		ex = &rejectDescribe{}
		row := traced(ex).QueryRow(sampledContext(t), sql, "user-1")
		require.NoError(t, row.Scan())
		require.Len(t, ex.calls, 2)
		assert.Equal(t, sql, ex.calls[1].sql)
		assert.Equal(t, []any{"user-1"}, ex.calls[1].args)
		// pgx retains the first attempt's error. A second Scan must not send
		// the statement again.
		require.NoError(t, row.Scan())
		require.Len(t, ex.calls, 2)
	})

	// A server or scan error can contain the same sentence after the
	// statement has already run. That must not be treated as the pre-send
	// pgx rejection, or the original SQL would be submitted again.
	t.Run("executed error is not retried", func(t *testing.T) {
		const sql = "UPDATE checks SET failure_count = failure_count + 1 WHERE id = $1"
		pgErr := &pgconn.PgError{
			Severity: "ERROR",
			Code:     "XX000",
			Message:  disabledDescriptionCacheMessage,
		}
		require.Contains(t, pgErr.Error(), disabledDescriptionCacheMessage)

		ex := &fixedRowError{err: pgErr}
		require.Error(t, traced(ex).QueryRow(sampledContext(t), sql, "check-1").Scan())
		assert.Equal(t, 1, ex.calls)

		ex = &fixedRowError{err: errors.New("can't scan into dest[0]: " + disabledDescriptionCacheMessage)}
		require.Error(t, traced(ex).QueryRow(sampledContext(t), sql, "check-1").Scan())
		assert.Equal(t, 1, ex.calls)
	})

	t.Run("no span", func(t *testing.T) {
		ex := &captureExecutor{}
		_, err := traced(ex).Exec(t.Context(), sql, "user-1")
		require.NoError(t, err)
		assert.Equal(t, sql, ex.sql)
		assert.Equal(t, []any{"user-1"}, ex.args)
	})

	t.Run("valid span that is not recording", func(t *testing.T) {
		ctx := trace.ContextWithRemoteSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
			SpanID:  trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8},
			Remote:  true,
		}))
		require.True(t, trace.SpanFromContext(ctx).SpanContext().IsValid())
		require.False(t, trace.SpanFromContext(ctx).IsRecording())
		ex := &captureExecutor{}
		_, err := traced(ex).Exec(ctx, sql, "user-1")
		require.NoError(t, err)
		assert.Equal(t, sql, ex.sql)
		assert.Equal(t, []any{"user-1"}, ex.args)
	})

	t.Run("no arguments are not cached", func(t *testing.T) {
		const query = "SELECT 1"
		parent := sampledContext(t)

		ex := &captureExecutor{}
		_, err := traced(ex).Exec(parent, query)
		require.NoError(t, err)
		assert.Contains(t, ex.sql, "traceparent=")
		assert.Equal(t, []any{pgx.QueryExecModeSimpleProtocol}, ex.args)

		ex = &captureExecutor{}
		rows, err := traced(ex).Query(parent, query)
		require.NoError(t, err)
		assert.Nil(t, rows)
		assert.Contains(t, ex.sql, "traceparent=")
		assert.Equal(t, []any{pgx.QueryExecModeSimpleProtocol}, ex.args)

		ex = &captureExecutor{}
		require.NoError(t, traced(ex).QueryRow(parent, query).Scan())
		assert.Contains(t, ex.sql, "traceparent=")
		assert.Equal(t, []any{pgx.QueryExecModeSimpleProtocol}, ex.args)
	})

	t.Run("caller mode is kept", func(t *testing.T) {
		ex := &captureExecutor{}
		_, err := traced(ex).Exec(sampledContext(t), sql, pgx.QueryExecModeCacheStatement, "user-1")
		require.NoError(t, err)
		assert.Equal(t, []any{pgx.QueryExecModeCacheStatement, "user-1"}, ex.args)
	})

	t.Run("result format stays a leading option", func(t *testing.T) {
		ex := &captureExecutor{}
		formats := pgx.QueryResultFormats{1}
		_, err := traced(ex).Exec(sampledContext(t), sql, formats, "user-1")
		require.NoError(t, err)
		assert.Equal(t, []any{pgx.QueryExecModeCacheDescribe, formats, "user-1"}, ex.args)
	})

	t.Run("result format without a value uses cache-describe", func(t *testing.T) {
		parent := sampledContext(t)
		const query = "SELECT 1::int4"

		ex := &captureExecutor{}
		formats := pgx.QueryResultFormats{1}
		_, err := traced(ex).Query(parent, query, formats)
		require.NoError(t, err)
		assert.Contains(t, ex.sql, "traceparent=")
		assert.Equal(t, []any{pgx.QueryExecModeCacheDescribe, formats}, ex.args)

		ex = &captureExecutor{}
		byOID := pgx.QueryResultFormatsByOID{23: 1}
		require.NoError(t, traced(ex).QueryRow(parent, query, byOID).Scan())
		assert.Contains(t, ex.sql, "traceparent=")
		assert.Equal(t, []any{pgx.QueryExecModeCacheDescribe, byOID}, ex.args)
	})
}

func TestTraceComment_doesNotMutateAnExistingComment(t *testing.T) {
	for _, sql := range []string{
		"SELECT 1 /*keep*/",
		"SELECT 1 -- keep",
		"SELECT 1 /*keep*/;",
	} {
		ex := &captureExecutor{}
		_, err := traced(ex).Exec(sampledContext(t), sql)
		require.NoError(t, err)
		assert.Equal(t, sql, ex.sql)
		assert.NotContains(t, ex.sql, "traceparent=")
	}
}

func TestHasSQLComment(t *testing.T) {
	assert.False(t, hasSQLComment("SELECT '/*not*/' AS c"))
	assert.False(t, hasSQLComment("SELECT '--not' AS c"))
	assert.False(t, hasSQLComment(`SELECT "/*not*/" AS c`))
	assert.False(t, hasSQLComment("SELECT 'it''s -- fine'"))
	assert.True(t, hasSQLComment("SELECT 1 /*keep*/"))
	assert.True(t, hasSQLComment("SELECT 1 -- keep"))
	assert.True(t, hasSQLComment("SELECT 'x' /*after*/"))
}

func commentBody(t *testing.T, sql string) string {
	t.Helper()
	start := strings.LastIndex(sql, "/*")
	end := strings.LastIndex(sql, "*/")
	require.GreaterOrEqual(t, start, 0)
	require.Greater(t, end, start)
	return sql[start+2 : end]
}
