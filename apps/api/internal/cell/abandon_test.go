package cell

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnlyTheControlPlaneAbandonsInACell(t *testing.T) {
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	eu1 := Config{Self: "eu1", HopKey: cp.hopKey("eu1"), s: &shared{}}
	now := time.Now()
	v, err := cp.signAbandon("eu1", "proj_acme", now)
	require.NoError(t, err)
	require.NoError(t, eu1.verifyAbandon(v, "proj_acme", now))
	assert.Error(t, eu1.verifyAbandon(v, "proj_other", now), "bound to the project")
	assert.Error(t, eu1.verifyAbandon(v, "proj_acme", now.Add(time.Minute)), "expires")
	us, err := cp.signAbandon("us1", "proj_acme", now)
	require.NoError(t, err)
	assert.Error(t, eu1.verifyAbandon(us, "proj_acme", now), "us1's abandon is not eu1's")
	_, err = eu1.signAbandon("eu1", "proj_acme", now)
	assert.Error(t, err, "a cell cannot sign an abandon")
	create, err := cp.SignCreate("eu1", "proj_acme", now, []byte(`{"project_id":"proj_acme"}`))
	require.NoError(t, err)
	assert.Error(t, eu1.verifyAbandon(create, "proj_acme", now), "a create's signature is not an abandon's")

	serve := func(header, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, AbandonPath, strings.NewReader(body))
		if header != "" {
			r.Header.Set(AbandonHeader, header)
		}
		rec := httptest.NewRecorder()
		serveAbandon(rec, r, eu1)
		return rec
	}
	body := `{"project_id":"proj_acme"}`
	assert.Equal(t, http.StatusForbidden, serve("", body).Code)
	assert.Equal(t, http.StatusForbidden, serve(us, body).Code)
	assert.Equal(t, http.StatusBadRequest, serve(v, `{}`).Code)
	assert.Equal(t, http.StatusServiceUnavailable, serve(v, body).Code, "a cell that cannot remove projects says so")

	var removed []string
	eu1.s.abandon = func(_ context.Context, id string) error {
		removed = append(removed, id)
		return nil
	}
	assert.Equal(t, http.StatusNoContent, serve(v, body).Code)
	assert.Equal(t, []string{"proj_acme"}, removed)

	eu1.s.abandon = func(context.Context, string) error { return errors.New("database down") }
	assert.Equal(t, http.StatusServiceUnavailable, serve(v, body).Code, "the sweeper tries again")
}
