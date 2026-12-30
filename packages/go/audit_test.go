package zitadel_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5"
)

func TestAuditList(t *testing.T) {
	event := func(eventType, category, who, request, payload, metadata string) string {
		return fmt.Sprintf(`{"id":"evt_1","project_id":"proj_1","event_type":%q,"category":%q,"occurred_at":"2026-01-01T00:00:00Z","created_at":"2026-01-01T00:00:00Z","actor_id":%s,"client_id":"","request_id":%s,"entity_type":"project","entity_id":"proj_1","payload":%s,"metadata":%s}`,
			eventType, category, who, request, payload, metadata)
	}
	renamed := event("project.updated", "admin", `"user_ada"`, `"req_1"`, `{"name":"Shop"}`, `{"invoked_by":"console"}`)
	pages := map[string]string{
		"": `{"events":[` + strings.Join([]string{
			renamed,
			event("authz.denied", "authz", `"user_bob"`, `"req_2"`, `{"operation_id":"updateProject"}`, `{"invoked_by":"mcp"}`),
		}, ",") + `],"next_page_token":"more"}`,
		"more": `{"events":[` + strings.Join([]string{
			event("project.updated", "admin", `null`, `"req_3"`, `{"name":"Shop"}`, `{}`),
			event("project.updated", "admin", `null`, `null`, `{"name":"Shop"}`, `{}`),
		}, ",") + `]}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasPrefix(r.URL.Path, "/api/v1/projects/proj_1/") {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"code":"auth.permission_denied","message":"no"}`)
			return
		}
		assert.Equal(t, []string{"admin", "entity", "authz"}, r.URL.Query()["category"])
		fmt.Fprint(w, pages[r.URL.Query().Get("page_token")])
	}))
	t.Cleanup(server.Close)
	client, err := zitadel.New(server.URL, "token_ada")
	require.NoError(t, err)

	entries, err := client.Audit.List(t.Context(), zitadel.Project{ID: "proj_1"}, 50)
	require.NoError(t, err)
	var told []string
	for _, entry := range entries {
		assert.Equal(t, zitadel.AuditTarget{Type: "project", ID: "proj_1"}, entry.Target)
		assert.Equal(t, 2026, entry.At.Year())
		told = append(told, fmt.Sprintf("%s %s %s %t", entry.Who, entry.Via, entry.Action, entry.Denied))
	}
	assert.Equal(t, []string{
		"user_ada console project.updated false",
		"user_bob mcp updateProject true",
		" api project.updated false",
		"  project.updated false",
	}, told)

	_, err = client.Audit.List(t.Context(), zitadel.Project{ID: "proj_2"}, 50)
	var refused *zitadel.Error
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, "auth.permission_denied", refused.Code)
}
