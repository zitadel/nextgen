package cell

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTheLeadsFunctionRunsTheControlPlane: with a lead, the control plane is
// the lead's cell path for every other cell, and the loopback control plane
// beside the lead's own cell.
func TestTheLeadsFunctionRunsTheControlPlane(t *testing.T) {
	other := Config{Self: "us1", Lead: "eu1", Base: "https://edge.example"}
	assert.Equal(t, "https://edge.example/eu1/cp", other.CellBase(ControlPlanePath))
	assert.Equal(t, "https://edge.example/eu1/cp", other.ControlPlaneBase())
	assert.Equal(t, "https://edge.example/us1", other.CellBase("us1"), "cells keep their own paths")

	lead := Config{Self: "eu1", Lead: "eu1", Base: "https://edge.example", LocalPlatform: "http://127.0.0.1:4000"}
	assert.Equal(t, "http://127.0.0.1:4000/cp", lead.CellBase(ControlPlanePath))
	assert.Equal(t, "http://127.0.0.1:4000/cp", lead.ControlPlaneBase())

	// A direct base still wins, and without a lead nothing changes.
	direct := Config{Self: "us1", Lead: "eu1", Base: "https://edge.example", Bases: map[string]string{ControlPlanePath: "https://cp.run.app"}}
	assert.Equal(t, "https://cp.run.app", direct.CellBase(ControlPlanePath))
	assert.Equal(t, "https://edge.example/cp", Config{Self: "us1", Base: "https://edge.example"}.CellBase(ControlPlanePath))
}

// TestTheLeadsCellHandsTheControlPlaneItsPath: a request on the control
// plane's path reaches the control plane beside the lead's cell unchanged,
// under the deployment's host, and never the cell's own handler.
func TestTheLeadsCellHandsTheControlPlaneItsPath(t *testing.T) {
	var got *http.Request
	var body string
	cp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("X-From", "cp")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "answer")
	}))
	defer cp.Close()
	called := false
	h := wrap(Config{Self: "eu1", Lead: "eu1", Base: "https://edge.example", LocalPlatform: cp.URL, Secret: []byte("hop-secret")},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	for _, path := range []string{"/cp/api/v1/users/me?x=1", "/eu1/cp/api/v1/users/me?x=1"} {
		got, body = nil, ""
		r := httptest.NewRequest(http.MethodPost, "https://app.example"+path, strings.NewReader("payload"))
		r.Header.Set(RelayedHeader, "signed")
		r.Header.Set("Cookie", "zitadel_session=s")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		require.NotNil(t, got, path)
		assert.Equal(t, http.StatusCreated, w.Code, path)
		assert.Equal(t, "cp", w.Header().Get("X-From"), path)
		assert.Equal(t, "answer", w.Body.String(), path)
		assert.Equal(t, "/cp/api/v1/users/me", got.URL.Path, path)
		assert.Equal(t, "x=1", got.URL.RawQuery, path)
		assert.Equal(t, "app.example", got.Host, path)
		assert.Equal(t, "signed", got.Header.Get(RelayedHeader), path)
		assert.Equal(t, "zitadel_session=s", got.Header.Get("Cookie"), path)
		assert.Equal(t, "payload", body, path)
	}
	assert.False(t, called)
}

// TestAnotherCellSendsTheControlPlanesPathToTheLead: a cell beside no control
// plane passes the control plane's path on to the lead's cell, and refuses
// it when it was asked for it by its own cell path (no loop between cells).
func TestAnotherCellSendsTheControlPlanesPathToTheLead(t *testing.T) {
	var got *http.Request
	lead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusNoContent)
	}))
	defer lead.Close()
	called := false
	h := wrap(Config{Self: "us1", Lead: "eu1", Base: "https://edge.example", Bases: map[string]string{"eu1": lead.URL + "/eu1"}, Bypass: "bypass", Secret: []byte("hop-secret")},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/cp/api/v1/sessions/me", nil))
	require.NotNil(t, got)
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Equal(t, "/eu1/cp/api/v1/sessions/me", got.URL.Path)
	assert.Equal(t, "bypass", got.Header.Get(bypassHeader))

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/us1/cp/api/v1/sessions/me", nil))
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.False(t, called)
}
