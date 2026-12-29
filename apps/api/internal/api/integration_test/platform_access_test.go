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
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// TestPlatformAccessIsThePlatforms holds ADR 104 §4 on a deployment as
// `zitadel start` makes it: what a platform user holds on a customer project
// is the platform's. Its role assignment events are on the platform project's
// list, naming the project, and never on the project's own; and storage
// refuses to write such a role except through the platform's access store.
func TestPlatformAccessIsThePlatforms(t *testing.T) {
	t.Parallel()
	h := reservedHarness(t)
	platform := h.EnsurePlatformProject(t)
	require.Equal(t, domain.PlatformProjectID, platform.ID)
	stmts := h.EnsureServiceDB(t).Statements()

	ownerID := reservedUser(t, h)
	project, err := h.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	t.Cleanup(func() { h.CleanupProject(t, project.ID) })
	holding := createLastOwnerTeam(t, platform.ID)
	h.SeedOwningTeam(t, project.ID, holding.ID)

	colleague := reservedUser(t, h)
	granted, err := h.EnsureRoleAssignmentService(t).Create(t.Context(), service.CreateRoleAssignmentInput{
		ProjectID: project.ID, UserID: colleague, Relation: domain.ProjectRoleViewer, CallerUserID: ownerID,
	})
	require.NoError(t, err)
	id := granted.Assignment.ID
	require.NoError(t, h.EnsureRoleAssignmentService(t).Revoke(t.Context(), project.ID, id))

	// eventsOf lists the events about the assignment on one project's list.
	eventsOf := func(t *testing.T, projectID string) []*domain.Event {
		t.Helper()
		opts := events.ListOptions(projectID, 10)
		opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.EventFieldEntityID), id))
		page, err := stmts.ListEvents(t.Context(), opts)
		require.NoError(t, err)
		return page.Items
	}
	assert.Empty(t, eventsOf(t, project.ID), "the project's own list holds no change of a platform user's access")
	onPlatform := eventsOf(t, platform.ID)
	require.Len(t, onPlatform, 2)
	for i, want := range []domain.EventType{domain.EventTypeRoleAssignmentCreated, domain.EventTypeRoleAssignmentDeleted} {
		assert.Equal(t, want, onPlatform[i].EventType)
		var payload struct {
			ProjectID   string `json:"project_id"`
			PrincipalID string `json:"principal_id"`
		}
		require.NoError(t, json.Unmarshal(onPlatform[i].Payload, &payload))
		assert.Equal(t, project.ID, payload.ProjectID, "the event names the project it is about")
		assert.Equal(t, colleague, payload.PrincipalID)
	}

	// Going around the platform's access store is refused.
	bypass := &domain.AuthzAssignment{
		ProjectID: project.ID, CatalogID: domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: colleague,
		ObjectType: "project", Relation: domain.ProjectRoleViewer,
	}
	bypass.ApplyScope(domain.NewProjectAssignmentScope())
	assert.ErrorIs(t, stmts.CreateAuthzAssignment(t.Context(), bypass), authz.ErrPlatformGrantOutsidePlatformAccess)
}
