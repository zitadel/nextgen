package cell

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A DSN's pool_max_conns sizes a cell's pools; without it they keep the
// sizes of one Vercel function instance.
func TestPoolsTakeTheDSNsSize(t *testing.T) {
	const dsn = "postgres://reader@db.example.test:5432/platform"
	for maxConns, want := range map[string]int32{"": 2, "?pool_max_conns=16": 16} {
		pool, err := openPool(t.Context(), dsn+maxConns)
		require.NoError(t, err)
		assert.Equal(t, want, pool.Config().MaxConns, maxConns)
		pool.Close()
	}
	for maxConns, want := range map[string]int32{"": 1, "?pool_max_conns=16": 16} {
		pool, err := openPlatformPool(t.Context(), dsn+maxConns)
		require.NoError(t, err)
		assert.Equal(t, want, pool.Config().MaxConns, maxConns)
		pool.Close()
	}
}
