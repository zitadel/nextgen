//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
)

// The project's own log says who changed it and which way in, one entry for
// each change, and holds a viewer's refused try. Someone who may not know the
// project exists leaves nothing there.
func TestProjectLogSaysWhoAndWhichWayIn(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	person := func() (id, team string, cookie *http.Cookie) {
		id, team = harness.CreateUserOwnedByTeam(t, platform.ID)
		return id, team, sessionCookieIn(t, platform, id)
	}
	adminID, team, admin := person()
	viewerID, _, viewer := person()
	_, _, stranger := person()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.SeedOwningTeam(t, project.ID, team)
	harness.SeedProjectAdmin(t, project.ID, adminID)
	harness.SeedProjectViewer(t, project.ID, viewerID)
	secret := "Bearer " + harness.ProjectSecret(t, project)

	stmts := harness.EnsureServiceDB(t).Statements()
	events := audit.NewRequestBuffer(stmts, audit.RequestBufferConfig{BatchSize: 1, Capacity: 100, MaxAge: 10 * time.Millisecond})
	t.Cleanup(events.Close)
	handler := middleware.WithRequestContextMiddleware(idgen.NewULID(), "", middleware.WithLogging(
		middleware.WithUserAgentMiddleware(api.WithCSRFRequest(
			audit.WithRequestEventMiddleware(events, harness.EnsureAPIServers(t).API)))))
	rename := func(cookie *http.Cookie, headers map[string]string) (int, string) {
		req := httptest.NewRequest(http.MethodPatch, client.PathPrefix+"/projects/"+project.ID, strings.NewReader(`{"name":"`+helpers.ProjectName()+`"}`))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
			req.Header.Set(api.CSRFHeader, api.CSRFToken(cookie.Value))
			req.Header.Set("Sec-Fetch-Site", "same-origin")
		}
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, req)
		var body struct{ Code string }
		_ = json.Unmarshal(answer.Body.Bytes(), &body)
		return answer.Code, body.Code
	}

	status, code := rename(admin, nil)
	require.Equal(t, http.StatusOK, status, code)
	status, _ = rename(nil, map[string]string{"Authorization": secret, "User-Agent": "zitadel-cli/0.0.0 node/v22"})
	require.Equal(t, http.StatusOK, status)
	status, _ = rename(nil, map[string]string{"Authorization": secret})
	require.Equal(t, http.StatusOK, status)
	status, code = rename(stranger, nil)
	require.Equal(t, http.StatusNotFound, status, code)
	status, code = rename(viewer, nil)
	require.Equal(t, http.StatusForbidden, status)
	require.Equal(t, "auth.permission_denied", code)

	// A refused try is written after its answer, so it can come a moment later.
	sdk, err := zitadel.New(harness.EnsureTestServer(t).URL, harness.ProjectSecret(t, project))
	require.NoError(t, err)
	var log []string
	require.Eventually(t, func() bool {
		entries, err := sdk.Audit.List(t.Context(), zitadel.Project{ID: project.ID}, 100)
		require.NoError(t, err)
		log = nil
		for _, entry := range entries {
			if entry.Action == "project.updated" || entry.Denied {
				log = append(log, fmt.Sprintf("%s %s %s %t", entry.Who, entry.Via, entry.Action, entry.Denied))
			}
		}
		return len(log) >= 4
	}, 5*time.Second, 20*time.Millisecond)
	assert.ElementsMatch(t, []string{
		adminID + " console project.updated false",
		" cli project.updated false",
		" api project.updated false",
		viewerID + " console updateProject true",
	}, log)
}
