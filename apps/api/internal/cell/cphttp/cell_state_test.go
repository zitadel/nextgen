package cphttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
)

// A cell asks the platform about its own state before an anonymous create
// (ADR 103 §11), keeps the answer 10 s, and keeps the last one while the
// platform cannot answer.
func TestACellKnowsWhetherItTakesNewProjects(t *testing.T) {
	t.Parallel()
	var (
		mu      sync.Mutex
		state   = cell.CellActive
		status  = http.StatusOK
		code    string
		asked   atomic.Int32
		answers = func(w http.ResponseWriter, r *http.Request) {
			asked.Add(1)
			require.Equal(t, cell.PathCellState, r.URL.Path)
			mu.Lock()
			defer mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			if status != http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message": "no"})
				return
			}
			_ = json.NewEncoder(w).Encode(cell.CellStateResponse{CellID: "us1", State: state, Residencies: []string{"eu1"}})
		}
	)
	set := func(s cell.CellState, st int, c string) {
		mu.Lock()
		defer mu.Unlock()
		state, status, code = s, st, c
	}
	server := httptest.NewServer(http.HandlerFunc(answers))
	t.Cleanup(server.Close)
	clk := newClock()
	client := cphttp.NewClient(server.URL, server.Client(), cphttp.WithClock(clk.Now), cphttp.WithTimeout(200*time.Millisecond))

	takes, _, err := client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.True(t, takes, "an active cell takes new projects")

	set(cell.CellDraining, http.StatusOK, "")
	takes, _, err = client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.True(t, takes, "the answer is kept 10 s")
	assert.EqualValues(t, 1, asked.Load())

	clk.advance(10 * time.Second)
	takes, residencies, err := client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.False(t, takes, "a draining cell takes none")
	assert.Equal(t, []string{"eu1"}, residencies)

	set(cell.CellActive, http.StatusBadGateway, "")
	clk.advance(time.Hour)
	takes, _, err = client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.False(t, takes, "while the platform cannot answer, the last answer stands")

	set(cell.CellActive, http.StatusUnauthorized, cell.ErrCodeAssertionRefused)
	takes, _, err = client.TakesNewProjects(t.Context())
	require.NoError(t, err)
	assert.False(t, takes, "a cell whose assertion the platform refuses (retired) takes none")

	fresh := cphttp.NewClient(server.URL, server.Client(), cphttp.WithClock(clk.Now), cphttp.WithTimeout(200*time.Millisecond))
	set(cell.CellActive, http.StatusBadGateway, "")
	takes, _, err = fresh.TakesNewProjects(t.Context())
	assert.Error(t, err)
	assert.True(t, takes, "a cell that never got an answer takes projects while the platform cannot say")
}
