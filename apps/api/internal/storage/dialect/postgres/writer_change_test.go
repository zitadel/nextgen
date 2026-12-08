package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/storage/database"
)

// TestWriterChangeErrorsAreTold: what a writer moving looks like (the old
// writer read-only, connections shut down or lost) is a writer change and
// wraps as unavailable (503); an answer about the data, or the caller's own
// deadline, is not. Only what cannot have taken effect is safe to repeat.
func TestWriterChangeErrorsAreTold(t *testing.T) {
	cases := []struct {
		name         string
		err          error
		change, safe bool
	}{
		{"read only", &pgconn.PgError{Code: "25006"}, true, true},
		{"admin shutdown", &pgconn.PgError{Code: "57P01"}, true, true},
		{"cannot connect now", &pgconn.PgError{Code: "57P03"}, true, true},
		{"connection failure", &pgconn.PgError{Code: "08006"}, true, true},
		{"connect error", &pgconn.ConnectError{}, true, true},
		{"connection lost after sending", fmt.Errorf("read: %w", io.ErrUnexpectedEOF), true, false},
		{"unique violation", &pgconn.PgError{Code: "23505"}, false, false},
		{"serialization failure", &pgconn.PgError{Code: "40001"}, false, false},
		{"deadline", context.DeadlineExceeded, false, false},
		{"canceled", fmt.Errorf("query: %w", context.Canceled), false, false},
		{"plain", errors.New("boom"), false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.change, isWriterChange(c.err), "writer change")
			assert.Equal(t, c.safe, c.change && safeToRepeat(c.err), "safe to repeat")
			_, unavailable := errors.AsType[*database.UnavailableError](wrapError(c.err))
			assert.Equal(t, c.change, unavailable, "wraps as unavailable")
		})
	}

	assert.True(t, transactionAgain(context.Background(), fmt.Errorf("x: %w", io.EOF), false), "a transaction that broke before COMMIT did not commit")
	assert.False(t, transactionAgain(context.Background(), fmt.Errorf("x: %w", io.EOF), true), "one that broke in COMMIT may have")
	assert.True(t, transactionAgain(context.Background(), &pgconn.PgError{Code: "25006"}, true), "a COMMIT the server refused did not commit")
}
