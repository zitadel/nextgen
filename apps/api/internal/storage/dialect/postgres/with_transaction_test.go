package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type stubExecutor struct {
	execs int
}

func (s *stubExecutor) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	s.execs++
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (s *stubExecutor) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("not implemented")
}

func (s *stubExecutor) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

type stubTx struct {
	stubExecutor
	committed  bool
	rolledBack bool
}

func (t *stubTx) Begin(context.Context) (pgx.Tx, error) {
	return t, nil
}

func (t *stubTx) Commit(context.Context) error {
	t.committed = true
	return nil
}

func (t *stubTx) Rollback(context.Context) error {
	t.rolledBack = true
	return nil
}

// Satisfy pgx.Tx for compile; unused methods panic if called unexpectedly.
func (t *stubTx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	panic("unexpected")
}
func (t *stubTx) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults { panic("unexpected") }
func (t *stubTx) LargeObjects() pgx.LargeObjects                         { panic("unexpected") }
func (t *stubTx) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	panic("unexpected")
}
func (t *stubTx) Conn() *pgx.Conn { panic("unexpected") }

type stubBeginner struct {
	tx *stubTx
}

func (b *stubBeginner) Begin(context.Context) (pgx.Tx, error) {
	return b.tx, nil
}

func (b *stubBeginner) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), errors.New("beginner must not Exec")
}

func (b *stubBeginner) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("beginner must not Query")
}

func (b *stubBeginner) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func TestWithTransaction_nonBeginnerRunsDirectly(t *testing.T) {
	t.Parallel()
	exec := &stubExecutor{}
	err := withTransaction(t.Context(), exec, func(ctx context.Context, tx queryExecutor) error {
		_, err := tx.Exec(ctx, "UPDATE")
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, 1, exec.execs)
}

func TestWithTransaction_beginnerCommitsOnSuccess(t *testing.T) {
	t.Parallel()
	inner := &stubTx{}
	beginner := &stubBeginner{tx: inner}
	err := withTransaction(t.Context(), beginner, func(ctx context.Context, tx queryExecutor) error {
		_, err := tx.Exec(ctx, "UPDATE")
		return err
	})
	require.NoError(t, err)
	assert.True(t, inner.committed)
	assert.False(t, inner.rolledBack)
	assert.Equal(t, 1, inner.execs)
}

func TestWithTransaction_beginnerRollsBackOnError(t *testing.T) {
	t.Parallel()
	inner := &stubTx{}
	beginner := &stubBeginner{tx: inner}
	want := errors.New("boom")
	err := withTransaction(t.Context(), beginner, func(ctx context.Context, tx queryExecutor) error {
		_, _ = tx.Exec(ctx, "UPDATE")
		return want
	})
	require.ErrorIs(t, err, want)
	assert.False(t, inner.committed)
	assert.True(t, inner.rolledBack)
	assert.Equal(t, 1, inner.execs)
}

func TestWithTransaction_tracedBeginnerCommitsOnSuccess(t *testing.T) {
	t.Parallel()
	inner := &stubTx{}
	client := traced(&stubBeginner{tx: inner})
	require.Equal(t, client, traced(client), "traced must not wrap twice")
	err := withTransaction(t.Context(), client, func(ctx context.Context, tx queryExecutor) error {
		require.IsType(t, tracedExecutor{}, tx)
		assert.Same(t, inner, untraced(tx))
		_, err := tx.Exec(ctx, "UPDATE")
		return err
	})
	require.NoError(t, err)
	assert.True(t, inner.committed)
	assert.False(t, inner.rolledBack)
	assert.Equal(t, 1, inner.execs)
}

func TestWithTransaction_tracedBeginnerRollsBackOnError(t *testing.T) {
	t.Parallel()
	inner := &stubTx{}
	want := errors.New("boom")
	err := withTransaction(t.Context(), traced(&stubBeginner{tx: inner}), func(ctx context.Context, tx queryExecutor) error {
		_, _ = tx.Exec(ctx, "UPDATE")
		return want
	})
	require.ErrorIs(t, err, want)
	assert.False(t, inner.committed)
	assert.True(t, inner.rolledBack)
}

func TestWithTransaction_tracedNonBeginnerRunsDirectly(t *testing.T) {
	t.Parallel()
	exec := &stubExecutor{}
	client := traced(exec)
	err := withTransaction(t.Context(), client, func(ctx context.Context, tx queryExecutor) error {
		assert.Equal(t, client, tx)
		_, err := tx.Exec(ctx, "UPDATE")
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, 1, exec.execs)
}

type failingTx struct {
	stubTx
	commitErr, rollbackErr error
}

func (tx *failingTx) Commit(context.Context) error   { return tx.commitErr }
func (tx *failingTx) Rollback(context.Context) error { return tx.rollbackErr }

type failingBeginner struct{ stubExecutor }

func (*failingBeginner) Begin(context.Context) (pgx.Tx, error) { return nil, context.Canceled }

func TestTransactionTrace(t *testing.T) {
	cause := errors.New("private")
	for _, tt := range []struct {
		name                 string
		client               queryExecutor
		callbackErr, wantErr error
	}{
		{"begin", &failingBeginner{}, nil, context.Canceled},
		{"commit", &stubBeginner{tx: &stubTx{}}, nil, nil},
		{"commit failure", &txBeginner{tx: &failingTx{commitErr: cause}}, nil, cause},
		{"rollback", &stubBeginner{tx: &stubTx{}}, cause, cause},
		{"rollback failure", &txBeginner{tx: &failingTx{rollbackErr: context.Canceled}}, cause, context.Canceled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			spanExporter.Reset()
			parent := sampledContext(t)
			err := withTransaction(parent, traced(tt.client), func(ctx context.Context, tx queryExecutor) error {
				// The inner Begin creates a savepoint on the same transaction.
				return withTransaction(ctx, tx, func(ctx context.Context, _ queryExecutor) error {
					return tt.callbackErr
				})
			})
			require.ErrorIs(t, err, tt.wantErr)
			if tt.callbackErr != nil {
				require.ErrorIs(t, err, tt.callbackErr)
			}
			spans := spanExporter.GetSpans()
			require.Len(t, spans, 1)
			assert.Equal(t, "pgx.transaction", spans[0].Name)
			assert.Equal(t, trace.SpanFromContext(parent).SpanContext(), spans[0].Parent)
			assert.Empty(t, spans[0].Events)
			assert.NotContains(t, fmt.Sprint(spans[0].Attributes), "private")
			if tt.wantErr != nil {
				assert.Equal(t, sdktrace.Status{Code: codes.Error}, spans[0].Status)
			} else {
				assert.Equal(t, codes.Unset, spans[0].Status.Code)
			}
		})
	}
}

func TestTransactionTracePanic(t *testing.T) {
	spanExporter.Reset()
	tx := &stubTx{}
	ctx := sampledContext(t)
	assert.PanicsWithValue(t, "private", func() {
		_ = withTransaction(ctx, &stubBeginner{tx: tx}, func(context.Context, queryExecutor) error {
			panic("private")
		})
	})
	assert.True(t, tx.rolledBack)
	spans := spanExporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, sdktrace.Status{Code: codes.Error}, spans[0].Status)
	assert.Empty(t, spans[0].Events)
	assert.Equal(t, []attribute.KeyValue{dbSystemAttr}, spans[0].Attributes)
}
