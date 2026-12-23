package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/cmd/server"
)

func TestTrialRunsOnAPreviewOnly(t *testing.T) {
	t.Cleanup(func() { server.WrapHandler = nil })
	for _, env := range []string{"", "production"} {
		t.Setenv("VERCEL_ENV", env)
		startTrial()
		assert.Nil(t, server.WrapHandler, "VERCEL_ENV=%q", env)
	}
	t.Setenv("VERCEL_ENV", "preview")
	startTrial()
	assert.NotNil(t, server.WrapHandler)
}

func TestTrialReportsTheInstanceAndTheWorkItLeft(t *testing.T) {
	tr := &trial{instance: "abc", runtime: "container", started: wallNow()}
	handler := tr.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	other := get("/livez")
	assert.Equal(t, http.StatusTeapot, other.Code, "every other path is the server's")
	assert.Equal(t, "abc", other.Header().Get("X-Trial-Instance"))
	assert.Equal(t, "1", other.Header().Get("X-Trial-Request"))

	began := time.Now()
	require.Equal(t, http.StatusOK, get("/api/trial/after?seconds=1").Code)
	assert.Less(t, time.Since(began), 200*time.Millisecond, "the response does not wait for the work")
	require.Eventually(t, func() bool {
		var status struct {
			Requests int       `json:"requests"`
			After    afterWork `json:"after"`
		}
		require.NoError(t, json.Unmarshal(get("/api/trial/status").Body.Bytes(), &status))
		return status.After.Done && status.After.Ticks.Count == 4 && status.Requests > 2
	}, 5*time.Second, 50*time.Millisecond)
}
