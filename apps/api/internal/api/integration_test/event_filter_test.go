//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestListEventsByRequestAndResourceType pins GET /events's resource type,
// operation and status class filters through the API: each returns exactly
// its events, newest first, page after page.
func TestListEventsByRequestAndResourceType(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false, nil)
	require.NoError(t, err)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	harness.SeedOwningTeam(t, project.ID, team.ID)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	stmts := harness.EnsureServiceDB(t).Statements()
	// request.api events as the request middleware writes them.
	request := func(operationID string, status int) string {
		t.Helper()
		recorded := domain.RequestAPIPayload{OperationID: operationID, Method: "POST", RouteTemplate: operationID, Status: status}
		payload, err := json.Marshal(recorded)
		require.NoError(t, err)
		event := &domain.Event{
			ProjectID: project.ID,
			EventType: domain.EventTypeRequestAPI,
			Category:  domain.EventCategoryRequest,
			Payload:   payload,
		}
		event.OperationID, event.StatusClass = recorded.Indexed()
		require.NoError(t, stmts.InsertEvent(t.Context(), event))
		return event.ID
	}
	// An event on a resource of a type that no other test writes.
	entity := func(eventType domain.EventType, category domain.EventCategory, entityType, payload string) string {
		t.Helper()
		event := &domain.Event{
			ProjectID:  project.ID,
			EventType:  eventType,
			Category:   category,
			EntityType: &entityType,
			EntityID:   new("res_" + entityType),
			Payload:    json.RawMessage(payload),
		}
		require.NoError(t, stmts.InsertEvent(t.Context(), event))
		return event.ID
	}

	created := request("createUser", 201)
	conflict := request("createUser", 409)
	listed := request("listUsers", 200)
	failed := request("createUser", 503)
	unrouted := request("", 404)
	redirected := request("getMyUser", 302)
	conflictAgain := request("createUser", 409)
	widgetMade := entity(domain.EventTypeUserCreated, domain.EventCategoryEntity, "widget", `{}`)
	widgetSignIn := entity(domain.EventTypeAuthCheckSucceeded, domain.EventCategoryAuth, "widget", `{"check_id":"chk_1"}`)
	entity(domain.EventTypeUserCreated, domain.EventCategoryEntity, "gadget", `{}`)

	// Every event of a filter, following the token with pages of two.
	all := func(t *testing.T, params api.ListEventsParams) []string {
		t.Helper()
		params.ProjectID = api.ProjectID(project.ID)
		params.Limit = api.NewOptLimit(2)
		var ids []string
		for pages := 0; ; pages++ {
			require.Less(t, pages, 10, "the list must end")
			resp, err := client.ListEvents(t.Context(), params)
			require.NoError(t, err)
			page, ok := resp.(*api.ListEventsResponse)
			require.True(t, ok, helpers.MustMarshal(t, resp))
			require.LessOrEqual(t, len(page.Events), 2)
			for _, event := range page.Events {
				raw, err := event.MarshalJSON()
				require.NoError(t, err)
				var envelope struct {
					ID string `json:"id"`
				}
				require.NoError(t, json.Unmarshal(raw, &envelope))
				ids = append(ids, envelope.ID)
			}
			token, ok := page.NextPageToken.Get()
			if !ok {
				return ids
			}
			params.PageToken = api.NewOptPageToken(token)
		}
	}
	classes := func(values ...api.ListEventsStatusClassItem) []api.ListEventsStatusClassItem { return values }

	for name, tc := range map[string]struct {
		params api.ListEventsParams
		want   []string
	}{
		"one operation, every class": {
			params: api.ListEventsParams{ProjectID: api.ProjectID(project.ID), OperationID: []string{"createUser"}},
			want:   []string{conflictAgain, failed, conflict, created},
		},
		"one operation, failed": {
			params: api.ListEventsParams{
				ProjectID:   api.ProjectID(project.ID),
				OperationID: []string{"createUser"},
				StatusClass: classes(api.ListEventsStatusClassItem4xx, api.ListEventsStatusClassItem5xx),
			},
			want: []string{conflictAgain, failed, conflict},
		},
		"several operations": {
			params: api.ListEventsParams{ProjectID: api.ProjectID(project.ID), OperationID: []string{"listUsers", "getMyUser"}},
			want:   []string{redirected, listed},
		},
		"failed requests, whatever the operation": {
			params: api.ListEventsParams{ProjectID: api.ProjectID(project.ID), StatusClass: classes(api.ListEventsStatusClassItem4xx, api.ListEventsStatusClassItem5xx)},
			want:   []string{conflictAgain, unrouted, failed, conflict},
		},
		"one class": {
			params: api.ListEventsParams{ProjectID: api.ProjectID(project.ID), StatusClass: classes(api.ListEventsStatusClassItem3xx)},
			want:   []string{redirected},
		},
		"one resource type, every category": {
			params: api.ListEventsParams{ProjectID: api.ProjectID(project.ID), EntityType: api.NewOptString("widget")},
			want:   []string{widgetSignIn, widgetMade},
		},
		"one resource type in one category": {
			params: api.ListEventsParams{ProjectID: api.ProjectID(project.ID), EntityType: api.NewOptString("widget"), Category: []api.ListEventsCategoryItem{api.ListEventsCategoryItemAuth}},
			want:   []string{widgetSignIn},
		},
		"an operation beside a type it is not": {
			params: api.ListEventsParams{ProjectID: api.ProjectID(project.ID), OperationID: []string{"createUser"}, EventType: []string{string(domain.EventTypeUserCreated)}},
			want:   nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, all(t, tc.params))
		})
	}

	t.Run("an unknown status class is refused", func(t *testing.T) {
		status, body := cookieRequest(t, nil, "GET", "/projects/"+project.ID+"/events"+"?status_class=6xx", "",
			map[string]string{"Authorization": "Bearer " + harness.ProjectSecret(t, project)})
		assert.Equal(t, 400, status, body)
	})
}

// TestListEventsFindsRoleAssignmentsStoredAsGrants pins that a role
// assignment event still stored under its grant name (one a deployment
// running the old code wrote after the rename's migration) is found by a
// filter on its new name, on a read by type and on one that matches the type
// beside another filter, and reads as the role assignment event it is: the
// same event the unfiltered list shows.
func TestListEventsFindsRoleAssignmentsStoredAsGrants(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false, nil)
	require.NoError(t, err)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	harness.SeedOwningTeam(t, project.ID, team.ID)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	stmts := harness.EnsureServiceDB(t).Statements()
	// An event on an assignment of a resource type no other test writes.
	const entityType = "legacy_grant_check"
	store := func(eventType domain.EventType) string {
		t.Helper()
		event := &domain.Event{
			ProjectID:  project.ID,
			EventType:  eventType,
			Category:   domain.EventCategoryAdmin,
			EntityType: new(entityType),
			EntityID:   new("asg_" + string(eventType)),
			Payload:    json.RawMessage(`{"principal_type":"user","principal_id":"user_1","relation":"admin"}`),
		}
		require.NoError(t, stmts.InsertEvent(t.Context(), event))
		return event.ID
	}
	granted := store("authz.granted")
	created := store(domain.EventTypeRoleAssignmentCreated)
	revoked := store("authz.revoked")
	deleted := store(domain.EventTypeRoleAssignmentDeleted)

	// The type each event of a filter reads as, by id, page after page.
	types := func(t *testing.T, params api.ListEventsParams) map[string]string {
		t.Helper()
		params.ProjectID = api.ProjectID(project.ID)
		params.Limit = api.NewOptLimit(2)
		got := map[string]string{}
		for pages := 0; ; pages++ {
			require.Less(t, pages, 50, "the list must end")
			resp, err := client.ListEvents(t.Context(), params)
			require.NoError(t, err)
			page, ok := resp.(*api.ListEventsResponse)
			require.True(t, ok, helpers.MustMarshal(t, resp))
			for _, event := range page.Events {
				raw, err := event.MarshalJSON()
				require.NoError(t, err)
				var envelope struct {
					ID        string         `json:"id"`
					EventType string         `json:"event_type"`
					Payload   map[string]any `json:"payload"`
				}
				require.NoError(t, json.Unmarshal(raw, &envelope))
				got[envelope.ID] = envelope.EventType
				if envelope.ID == granted || envelope.ID == revoked {
					assert.Equal(t, "admin", envelope.Payload["role"], "a grant event's relation reads as the role")
				}
			}
			token, ok := page.NextPageToken.Get()
			if !ok {
				return got
			}
			params.PageToken = api.NewOptPageToken(token)
		}
	}
	createdType := string(domain.EventTypeRoleAssignmentCreated)
	deletedType := string(domain.EventTypeRoleAssignmentDeleted)

	unfiltered := types(t, api.ListEventsParams{})
	assert.Equal(t, createdType, unfiltered[granted])
	assert.Equal(t, deletedType, unfiltered[revoked])

	t.Run("a read by type", func(t *testing.T) {
		got := types(t, api.ListEventsParams{EventType: []string{createdType}})
		assert.Equal(t, createdType, got[granted], "the grant event is found under its new name")
		assert.Equal(t, createdType, got[created])
		assert.NotContains(t, got, revoked)
		for id, eventType := range got {
			assert.Equal(t, createdType, eventType, id)
		}
	})
	t.Run("a type matched beside a resource type", func(t *testing.T) {
		got := types(t, api.ListEventsParams{EntityType: api.NewOptString(entityType), EventType: []string{deletedType}})
		assert.Equal(t, map[string]string{revoked: deletedType, deleted: deletedType}, got)
	})
	t.Run("both types, each event once", func(t *testing.T) {
		got := types(t, api.ListEventsParams{EntityType: api.NewOptString(entityType), EventType: []string{createdType, deletedType, "authz.granted"}})
		assert.Equal(t, map[string]string{granted: createdType, created: createdType, revoked: deletedType, deleted: deletedType}, got)
	})
}
