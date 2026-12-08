package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/api/client"
)

func TestWithSessionStateNoStore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		method     string
		path       string
		status     int
		wantHeader string
	}{
		{name: "successful session state", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/sessions/me", status: http.StatusOK, wantHeader: sessionStateCacheControl},
		{name: "unauthorized session state", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/sessions/me", status: http.StatusUnauthorized, wantHeader: sessionStateCacheControl},
		{name: "missing session state", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/sessions/me", status: http.StatusNotFound, wantHeader: sessionStateCacheControl},
		{name: "failed session state", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/sessions/me", status: http.StatusInternalServerError, wantHeader: sessionStateCacheControl},
		{name: "session revoke", method: http.MethodDelete, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/sessions/me", status: http.StatusNoContent},
		{name: "head is not the state operation", method: http.MethodHead, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/sessions/me", status: http.StatusOK},
		{name: "session child path", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/sessions/me/details", status: http.StatusOK},
		{name: "other operation", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/users/me", status: http.StatusOK},
		// Flow steps can carry the single-use handoff token.
		{name: "flow step render", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flows/flow_1", status: http.StatusOK, wantHeader: sessionStateCacheControl},
		{name: "flow step render error", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flows/flow_1", status: http.StatusGone, wantHeader: sessionStateCacheControl},
		{name: "flow step submit", method: http.MethodPost, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flows/flow_1/submit", status: http.StatusOK, wantHeader: sessionStateCacheControl},
		{name: "flow step submit rejected", method: http.MethodPost, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flows/flow_1/submit", status: http.StatusBadRequest, wantHeader: sessionStateCacheControl},
		{name: "flow start", method: http.MethodPost, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flows", status: http.StatusCreated, wantHeader: sessionStateCacheControl},
		{name: "flow child path", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flows/flow_1/other", status: http.StatusOK},
		{name: "flow submit read", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flows/flow_1/submit", status: http.StatusOK},
		// The collection's name is no prefix of another's.
		{name: "flow definition", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flow_definitions/flowdef_1", status: http.StatusOK},
		{name: "longer first segment", method: http.MethodGet, path: "/projects/proj_01KWH1P4MYS7F0N9WD3P2E4YM5/flowsx/flow_1", status: http.StatusOK},
	}

	// The API answers under its prefix only: an operation's old root path, or
	// its old path under the prefix, names no session state.
	for _, prefix := range []string{client.PathPrefix} {
		for _, tt := range tests {
			t.Run(prefix+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				handler := WithSessionStateNoStore(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(tt.status)
				}))
				recorder := httptest.NewRecorder()
				handler.ServeHTTP(recorder, httptest.NewRequest(tt.method, prefix+tt.path, nil))

				assert.Equal(t, tt.status, recorder.Code)
				assert.Equal(t, tt.wantHeader, recorder.Header().Get("Cache-Control"))
			})
		}
	}
}

// Only the prefix itself is cut: a path that merely starts with its letters,
// or another prefix, names no session state.
func TestWithSessionStateNoStoreCutsOnlyThePrefix(t *testing.T) {
	t.Parallel()
	for _, path := range []string{client.PathPrefix + "projects/proj_1/sessions/me", "/api/v2/projects/proj_1/sessions/me", "/projects/proj_1/sessions/me", client.PathPrefix + "/sessions/me", "/sessions/me"} {
		recorder := httptest.NewRecorder()
		WithSessionStateNoStore(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).
			ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Empty(t, recorder.Header().Get("Cache-Control"), path)
	}
}
