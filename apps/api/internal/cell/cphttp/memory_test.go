package cphttp

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cellOnlyKey struct{}

// The platform's handler answers a request sent in memory as one from the
// network: path, method, headers and body arrive, the answer comes back, and
// nothing the cell's request carried in its context crosses over.
func TestInMemoryTransportServesThePlatformsHandler(t *testing.T) {
	t.Parallel()
	platform := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Nil(t, r.Context().Value(cellOnlyKey{}), "the cell's context values stay with the cell")
		assert.Equal(t, "/_cp/v1/authorize?x=1", r.RequestURI)
		assert.Equal(t, "signed", r.Header.Get("X-Test"))
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(append([]byte("echo:"), body...))
	})
	client := &http.Client{Transport: InMemoryTransport(platform)}
	ctx := context.WithValue(t.Context(), cellOnlyKey{}, "cell")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://platform.internal/_cp/v1/authorize?x=1", strings.NewReader("hi"))
	require.NoError(t, err)
	req.Header.Set("X-Test", "signed")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, resp.StatusCode)
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))
	assert.Equal(t, "echo:hi", string(body))
}

func TestInMemoryTransportEndsWithTheCellsRequest(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	platform := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://platform.internal/_cp/v1/x", nil)
	require.NoError(t, err)
	_, err = InMemoryTransport(platform).RoundTrip(req)
	require.ErrorIs(t, err, context.Canceled)
}
