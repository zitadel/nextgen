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
