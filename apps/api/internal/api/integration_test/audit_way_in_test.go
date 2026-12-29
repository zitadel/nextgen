//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The project's own log says who changed it and which way in, one entry for
// each change, and holds a viewer's refused try. Someone who may not know the
// project exists leaves nothing there.
func TestProjectLogSaysWhoAndWhichWayIn(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	person := func() (string, *http.Cookie) {
		id, _ := harness.CreateUserOwnedByTeam(t, platform.ID)
		return id, sessionCookieIn(t, platform, id)
	}
	adminID, admin := person()
	viewerID, viewer := person()
	_, stranger := person()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	harness.SeedProjectAdmin(t, project.ID, adminID)
	harness.SeedProjectViewer(t, project.ID, viewerID)
	secret := "Bearer " + harness.ProjectSecret(t, project)

	stmts := harness.EnsureServiceDB(t).Statements()
	events := audit.NewRequestBuffer(stmts, audit.RequestBufferConfig{BatchSize: 1, Capacity: 100, MaxAge: 10 * time.Millisecond})
	t.Cleanup(events.Close)
	handler := middleware.WithUserAgentMiddleware(api.WithCSRFRequest(
		audit.WithRequestEventMiddleware(events, harness.EnsureAPIServers(t).API)))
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

	type entry struct{ event, who, via string }
	read := func(eventType domain.EventType) (entries []entry) {
		page, err := stmts.ListEvents(t.Context(), &database.ListOptions[domain.EventField]{
			Filter: database.And(
				database.Equal(database.Col(domain.EventFieldProjectID), project.ID),
				database.Equal(database.Col(domain.EventFieldEventType), string(eventType)),
			),
		})
		require.NoError(t, err)
		for _, event := range page.Items {
			var metadata domain.EventMetadata
			require.NoError(t, json.Unmarshal(event.Metadata, &metadata))
			who := ""
			if event.ActorID != nil {
				who = *event.ActorID
			}
			entries = append(entries, entry{string(event.EventType), who, metadata.InvokedBy})
		}
		return entries
	}
	assert.ElementsMatch(t, []entry{
		{"project.updated", adminID, "console"}, {"project.updated", "", "cli"}, {"project.updated", "", ""},
	}, read(domain.EventTypeProjectUpdated))
	require.Eventually(t, func() bool { return len(read(domain.EventTypeAuthzDenied)) > 0 }, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, []entry{{"authz.denied", viewerID, "console"}}, read(domain.EventTypeAuthzDenied))
}
