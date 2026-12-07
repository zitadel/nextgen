package cell

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnlyTheControlPlaneCreatesInACell(t *testing.T) {
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	eu1 := Config{Self: "eu1", HopKey: cp.hopKey("eu1")}
	now := time.Now()
	body := []byte(`{"name":"acme"}`)
	v, err := cp.SignCreate("eu1", now, body)
	require.NoError(t, err)
	require.NoError(t, eu1.VerifyCreate(v, now, body))
	assert.Error(t, eu1.VerifyCreate(v, now, []byte(`{"name":"other"}`)), "bound to the body")
	assert.Error(t, eu1.VerifyCreate(v, now.Add(time.Minute), body), "expires")
	us, _ := cp.SignCreate("us1", now, body)
	assert.Error(t, eu1.VerifyCreate(us, now, body), "us1's create is not eu1's")
	_, err = eu1.SignCreate("eu1", now, body)
	assert.Error(t, err, "a cell cannot sign a create")

	for _, c := range []struct {
		header string
		want   int
	}{{"", http.StatusForbidden}, {us, http.StatusForbidden}, {v, http.StatusOK}} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(string(body)))
		if c.header != "" {
			r.Header.Set(CreateHeader, c.header)
		}
		require.True(t, isProjectCreate(r))
		rec := httptest.NewRecorder()
		r2, ok := admitCreate(rec, r, eu1)
		if c.want != http.StatusOK {
			assert.False(t, ok)
			assert.Equal(t, c.want, rec.Code)
			continue
		}
		require.True(t, ok)
		assert.Empty(t, r2.Header.Get(CreateHeader), "the header goes no further")
		got, _ := io.ReadAll(r2.Body)
		assert.Equal(t, body, got, "the body is read again downstream")
	}
	assert.False(t, isProjectCreate(httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)))
	assert.False(t, isProjectCreate(httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj_1/users", nil)))
}

// A cell reached at its own base (NEXTGEN_CELL_BASES), with no cell prefix
// in the path, serves the control plane's signed create itself. Routed as a
// request that entered there, it went back to the control plane, which sent
// it to the cell again until the deadline.
func TestSignedCreateWithoutPrefixIsServedByTheCell(t *testing.T) {
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	// No route to anywhere: a relay would fail the test instead of looping.
	us1 := Config{Self: "us1", Cells: []string{"eu1", "us1"}, HopKey: cp.hopKey("us1"), Base: "http://127.0.0.1:1"}
	body := []byte(`{"name":"acme","residency":"us"}`)
	signed, err := cp.SignCreate("us1", time.Now(), body)
	require.NoError(t, err)

	served := false
	h := wrap(us1, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served = true
		got, _ := io.ReadAll(r.Body)
		assert.Equal(t, string(body), string(got))
		assert.Empty(t, r.Header.Get(CreateHeader))
		w.WriteHeader(http.StatusCreated)
	}))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(string(body)))
	r.Header.Set(CreateHeader, signed)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	assert.True(t, served, "served by the cell, not relayed")
	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "us1", rec.Header().Get(ServedByHeader))
}
