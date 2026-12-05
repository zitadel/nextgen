package database_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics/metricstest"
	"github.com/zitadel/nextgen/internal/instrumentation/zotel"
	"github.com/zitadel/nextgen/internal/storage/database"
)

var (
	spanExporter  = tracetest.NewInMemoryExporter()
	metricsReader *metricstest.Reader
)

// TestMain sets the global providers once: the package tracer and the
// metrics package's instruments delegate to the first provider set in the
// process.
func TestMain(m *testing.M) {
	metricsReader = metricstest.Install()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(
		sdktrace.WithSyncer(spanExporter),
		sdktrace.WithSampler(zotel.NewSampler(1.0)),
	))
	os.Exit(m.Run())
}

// tracedExecutor, tokenStatements and withTransaction mirror the dialect call
// chain that StartStatement reads its statement name from.
type tracedExecutor struct{ err error }

func (e tracedExecutor) Exec(ctx context.Context) error {
	_, end := database.StartStatement(ctx, metrics.DBSystemPostgreSQL)
	end(e.err)
	return e.err
}

func withTransaction(ctx context.Context, client tracedExecutor, fn func(ctx context.Context, tx tracedExecutor) error) error {
	return fn(ctx, client)
}

type tokenStatements struct{ client tracedExecutor }

func (s *tokenStatements) GetTokenByID(ctx context.Context) error {
	return s.client.Exec(ctx)
}

// execHelper stands for a package helper such as execAffected: it has no
// receiver, so the statement takes the name of the method that called it.
func execHelper(ctx context.Context, client tracedExecutor) error {
	return client.Exec(ctx)
}

func (s *tokenStatements) ListTokens(ctx context.Context) error {
	return execHelper(ctx, s.client)
}

func (s tokenStatements) UpdateToken(ctx context.Context) error {
	return withTransaction(ctx, s.client, func(ctx context.Context, tx tracedExecutor) error {
		return tx.Exec(ctx)
	})
}

func sampledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, span := otel.Tracer("test").Start(t.Context(), "request", trace.WithSpanKind(trace.SpanKindServer))
	require.True(t, span.SpanContext().IsSampled())
	t.Cleanup(func() { span.End() })
	return ctx
}

func TestStartStatement_nameFromMethod(t *testing.T) {
	spanExporter.Reset()
	s := &tokenStatements{}

	require.NoError(t, s.GetTokenByID(sampledContext(t)))

	spans := spanExporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "tokenStatements.GetTokenByID", spans[0].Name)
	assert.Equal(t, []attribute.KeyValue{attribute.String("db.system.name", "postgresql")}, spans[0].Attributes)
	assert.Equal(t, codes.Unset, spans[0].Status.Code)
}

func TestStartStatement_nameFromClosureInMethod(t *testing.T) {
	spanExporter.Reset()
	s := tokenStatements{}

	require.NoError(t, s.UpdateToken(sampledContext(t)))

	spans := spanExporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "tokenStatements.UpdateToken", spans[0].Name)
}

func TestStartStatement_errorKeepsMessageOut(t *testing.T) {
	spanExporter.Reset()
	// Driver messages carry user values, so none of this may reach the span.
	s := &tokenStatements{client: tracedExecutor{err: errors.New("Key (email)=(x@y) already exists")}}

	require.Error(t, s.GetTokenByID(sampledContext(t)))

	spans := spanExporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, sdktrace.Status{Code: codes.Error}, spans[0].Status)
	assert.Contains(t, spans[0].Attributes, attribute.String("error.type", "*errors.errorString"))
	assert.Empty(t, spans[0].Events)
	for _, attr := range spans[0].Attributes {
		assert.NotContains(t, attr.Value.String(), "x@y")
	}
}

func TestStartStatement_parentNotSampled(t *testing.T) {
	spanExporter.Reset()
	ctx := t.Context()

	got, end := database.StartStatement(ctx, metrics.DBSystemPostgreSQL)
	end(errors.New("boom"))

	assert.Equal(t, ctx, got, "no span may be started")
	assert.Empty(t, spanExporter.GetSpans())
}

func TestStartStatement_nameFromMethodCallingAHelper(t *testing.T) {
	spanExporter.Reset()
	s := &tokenStatements{}

	require.NoError(t, s.ListTokens(sampledContext(t)))

	spans := spanExporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "tokenStatements.ListTokens", spans[0].Name)
}

func TestStartStatement_notFoundIsNoError(t *testing.T) {
	for _, err := range []error{
		database.NewNoRowFoundError(nil),
		fmt.Errorf("get token: %w", sql.ErrNoRows),
	} {
		t.Run(fmt.Sprintf("%T", err), func(t *testing.T) {
			spanExporter.Reset()
			s := &tokenStatements{client: tracedExecutor{err: err}}

			require.Error(t, s.GetTokenByID(sampledContext(t)))

			spans := spanExporter.GetSpans()
			require.Len(t, spans, 1)
			assert.Equal(t, codes.Unset, spans[0].Status.Code)
			assert.Equal(t, []attribute.KeyValue{attribute.String("db.system.name", "postgresql")}, spans[0].Attributes)
		})
	}
}

// The statement histogram is recorded whether or not a span is, under the
// name the span would carry.
func TestStartStatement_metrics(t *testing.T) {
	count := func(t *testing.T) uint64 {
		t.Helper()
		return metricsReader.HistogramCount(t, metrics.DBOperationDuration,
			metrics.DBSystemNameKey.String(string(metrics.DBSystemPostgreSQL)),
			metrics.DBQuerySummaryKey.String("tokenStatements.GetTokenByID"))
	}

	t.Run("records the statement method without a span", func(t *testing.T) {
		spanExporter.Reset()
		s := &tokenStatements{}
		before := count(t)

		require.NoError(t, s.GetTokenByID(t.Context()))

		assert.Equal(t, before+1, count(t))
		assert.Empty(t, spanExporter.GetSpans())
	})

	t.Run("records a failed statement", func(t *testing.T) {
		s := &tokenStatements{client: tracedExecutor{err: errors.New("connection reset")}}
		before := count(t)

		require.Error(t, s.GetTokenByID(t.Context()))

		assert.Equal(t, before+1, count(t))
	})
}

// TokenService stands for a service method that opens a transaction through
// the storage packages: the transaction takes its name.
type TokenService struct{}

func (TokenService) Create(ctx context.Context, attempts int, err error) (summary string) {
	ctx, end := database.StartTransaction(ctx, metrics.DBSystemPostgreSQL)
	summary = database.StatementSummary(ctx)
	end(attempts, err)
	return summary
}

func TestStartTransaction(t *testing.T) {
	spanExporter.Reset()

	summary := TokenService{}.Create(sampledContext(t), 2, errors.New("user@example.com"))

	assert.Equal(t, "tx TokenService.Create", summary)
	spans := spanExporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "tx TokenService.Create", spans[0].Name)
	assert.Equal(t, codes.Error, spans[0].Status.Code)
	assert.Empty(t, spans[0].Status.Description)
	assert.Contains(t, spans[0].Attributes, attribute.Int("zitadel.db.tx.attempts", 2))
}

func TestStartTransaction_parentNotSampled(t *testing.T) {
	spanExporter.Reset()

	summary := TokenService{}.Create(t.Context(), 1, nil)

	assert.Empty(t, summary)
	assert.Empty(t, spanExporter.GetSpans())
}

func TestStatementSummary_fromStatement(t *testing.T) {
	ctx, end := database.StartStatement(sampledContext(t), metrics.DBSystemPostgreSQL)
	defer end(nil)
	// Called from the test function itself, a method of no type: the name
	// falls back to the first frame with a receiver, or "statement".
	assert.NotEmpty(t, database.StatementSummary(ctx))
}

func openTransaction(ctx context.Context) string {
	ctx, end := database.StartTransaction(ctx, metrics.DBSystemPostgreSQL)
	defer end(1, nil)
	return database.StatementSummary(ctx)
}

// A function of no type names the transaction with its package.
func TestStartTransaction_nameFromFunction(t *testing.T) {
	assert.Equal(t, "tx database_test.openTransaction", openTransaction(sampledContext(t)))
}
