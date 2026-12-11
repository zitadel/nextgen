package server

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestRunErrorAttrs(t *testing.T) {
	t.Run("a wrapped domain error logs its parent", func(t *testing.T) {
		cause := errors.New("ERROR: could not serialize access due to concurrent update (SQLSTATE 40001)")
		err := fmt.Errorf("failed to bootstrap platform project: %w",
			domain.ErrInternal(cause).WithMessage("failed to commit transaction"))

		var buf bytes.Buffer
		slog.New(slog.NewJSONHandler(&buf, nil)).Error("run error", runErrorAttrs(err)...)

		out := buf.String()
		assert.Contains(t, out, "failed to bootstrap platform project: failed to commit transaction")
		assert.Contains(t, out, `"cause":{`)
		assert.Contains(t, out, "SQLSTATE 40001")
	})

	t.Run("a plain error logs only itself", func(t *testing.T) {
		attrs := runErrorAttrs(errors.New("listen tcp :8080: bind: address already in use"))
		require.Len(t, attrs, 1)
	})

	t.Run("a domain error without a parent adds no cause", func(t *testing.T) {
		attrs := runErrorAttrs(fmt.Errorf("wrapped: %w", domain.ErrInternal(nil)))
		require.Len(t, attrs, 1)
	})
}
