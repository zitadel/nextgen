//go:build sqlite_integration

package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A platform whose first start stopped while its built-in cell enrolled
// enrolls it at the next start (ADR 103 §10), wherever the first one stopped.
func TestAnInterruptedFirstStartIsFinishedByTheNext(t *testing.T) {
	platform, _ := startRole(t, map[string]string{
		"NEXTGEN_ROLE":                       "platform",
		"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT": "true",
	})
	cells := service.NewCellService(platform.db, domain.PlatformProjectID)
	reachable := cphttp.InMemoryTransport(platform.handler)
	stopped := errors.New("the server stopped")

	// start enrolls the cell id as one start of the server does, over
	// transport, with what a process keeps in memory made anew.
	start := func(t *testing.T, id string, transport http.RoundTripper) error {
		t.Helper()
		cfg := Config{Cell: CellConfig{ID: id}, Server: ServerConfig{PublicBase: "https://platform.example.com"}}
		return enrollBuiltinCell(t.Context(), cfg, cells, service.NewCellKeyService(platform.db, platform.keys, id), &http.Client{Transport: transport})
	}

	tests := []struct {
		name, id string
		first    roundTrip
		// state is the platform's record of the cell after the first start.
		state cell.CellState
	}{
		{
			name: "before the platform took the join", id: "xa1", state: cell.CellPending,
			first: func(*http.Request) (*http.Response, error) { return nil, stopped },
		},
		{
			name: "after the platform took the join, before the cell knew", id: "xa2", state: cell.CellActive,
			first: func(r *http.Request) (*http.Response, error) {
				resp, err := reachable.RoundTrip(r)
				if err != nil {
					return nil, err
				}
				resp.Body.Close()
				return nil, stopped
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			require.ErrorIs(t, start(t, tt.id, tt.first), stopped)
			got, err := platform.db.Statements().GetCell(ctx, tt.id)
			require.NoError(t, err)
			require.Equal(t, tt.state, got.State)

			require.NoError(t, start(t, tt.id, reachable))

			got, err = platform.db.Statements().GetCell(ctx, tt.id)
			require.NoError(t, err)
			assert.Equal(t, cell.CellActive, got.State)
			// The platform takes the calls the cell now signs.
			keys := service.NewCellKeyService(platform.db, platform.keys, tt.id)
			_, err = cphttp.NewClient(inMemoryPlatformURL, cphttp.NewSignedClient(tt.id, keys, reachable)).ProjectHolders(ctx, []string{"proj_" + tt.id + "_01KWH1P4MYS7F0N9WD3P2E4YM5"})
			require.NoError(t, err)

			// A start after that has nothing to do.
			require.NoError(t, start(t, tt.id, roundTrip(func(*http.Request) (*http.Response, error) {
				t.Error("a cell that joined asks nothing")
				return nil, stopped
			})))
		})
	}

	t.Run("a cell another server joined is not taken over", func(t *testing.T) {
		ctx := t.Context()
		_, token, err := cells.Create(ctx, "xa3", "eu", "https://xa3.example.com")
		require.NoError(t, err)
		// The other server keeps its key in a database this one has not.
		public, _, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)
		_, err = cells.Join(ctx, cell.JoinRequest{CellID: "xa3", JoinToken: token, PublicKey: public})
		require.NoError(t, err)

		err = start(t, "xa3", reachable)
		require.ErrorIs(t, err, service.ErrCellNotPending)
		_, err = service.NewCellKeyService(platform.db, platform.keys, "xa3").SigningKey(ctx)
		require.ErrorIs(t, err, service.ErrNoCellKey)
	})
}
