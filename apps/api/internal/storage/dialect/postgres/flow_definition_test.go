//go:build postgres_integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func uniqueFlowDefinitionID(t *testing.T) string {
	t.Helper()
	return "flow-" + uniqueSuffix(t)
}

func sampleFlowDefinition(projectID, id string) *domain.FlowDefinition {
	pivotAction := domain.Pivot
	return &domain.FlowDefinition{
		ProjectID:     projectID,
		RevisionID:    id,
		Name:          "Default Login",
		SchemaVersion: "1.0.0",
		UserSchema:    "https://example.com/schemas/human-user.json",
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin: "identifier",
		},
		Audience: domain.FlowDefinitionAudience{
			AppIDs: []string{"app-1"},
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: "submit", Kind: domain.FlowActionKindSubmit, TextKey: "identifier.submit", Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					"submit":   {Target: "done"},
					"register": {Action: &pivotAction, Target: "register-flow"},
				},
			},
		},
	}
}

func TestFlowDefinitionStatements_CreateAndGet(t *testing.T) {
	projectID := uniqueProjectID(t)
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })
	require.NoError(t, testPool.CreateProject(t.Context(), newTestProject(projectID)))

	def := sampleFlowDefinition(projectID, uniqueFlowDefinitionID(t))
	t.Cleanup(func() { _ = testPool.DeleteFlowDefinitionRevision(context.Background(), projectID, def.RevisionID) })

	require.NoError(t, testPool.CreateFlowDefinition(t.Context(), def))

	got, err := testPool.GetFlowDefinitionRevision(t.Context(), projectID, def.RevisionID)
	require.NoError(t, err)
	assert.Equal(t, def.RevisionID, got.RevisionID)
	assert.Equal(t, def.Name, got.Name)
	assert.Equal(t, def.SchemaVersion, got.SchemaVersion)
	assert.Equal(t, def.UserSchema, got.UserSchema)
	assert.Equal(t, def.Purposes, got.Purposes)
	assert.Equal(t, def.Audience.AppIDs, got.Audience.AppIDs)
	assert.WithinDuration(t, time.Now(), got.CreatedAt, 5*time.Second)
	assert.WithinDuration(t, time.Now(), got.UpdatedAt, 5*time.Second)
}

func TestFlowDefinitionStatements_GetNotFound(t *testing.T) {
	_, err := testPool.GetFlowDefinitionRevision(t.Context(), uniqueProjectID(t), uniqueFlowDefinitionID(t))
	assert.ErrorIs(t, err, new(database.NoRowFoundError))
}

func TestFlowDefinitionStatements_ListAndDelete(t *testing.T) {
	projectID := uniqueProjectID(t)
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })
	require.NoError(t, testPool.CreateProject(t.Context(), newTestProject(projectID)))

	def := sampleFlowDefinition(projectID, uniqueFlowDefinitionID(t))
	require.NoError(t, testPool.CreateFlowDefinition(t.Context(), def))

	listed, err := testPool.ListFlowDefinitions(service.WithAuthzListUnrestricted(t.Context()), &database.ListOptions[domain.FlowDefinitionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
			database.Equal(database.Col(domain.FlowDefinitionFieldName), def.Name),
		),
	}, service.FlowDefinitionQueryOptions{})
	require.NoError(t, err)
	require.Len(t, listed.Items, 1)
	assert.Equal(t, def.RevisionID, listed.Items[0].RevisionID)

	require.NoError(t, testPool.DeleteFlowDefinitionRevision(t.Context(), projectID, def.RevisionID))
	_, err = testPool.GetFlowDefinitionRevision(t.Context(), projectID, def.RevisionID)
	assert.ErrorIs(t, err, new(database.NoRowFoundError))
}

func TestFlowDefinitionStatements_ListByPurpose(t *testing.T) {
	projectID := uniqueProjectID(t)
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })
	require.NoError(t, testPool.CreateProject(t.Context(), newTestProject(projectID)))

	login := sampleFlowDefinition(projectID, uniqueFlowDefinitionID(t)+"-login")
	register := sampleFlowDefinition(projectID, uniqueFlowDefinitionID(t)+"-register")
	register.Name = "Register"
	register.Purposes = map[domain.FlowDefinitionPurpose]string{
		domain.FlowDefinitionPurposeRegister: "identifier",
	}
	t.Cleanup(func() {
		_ = testPool.DeleteFlowDefinitionRevision(context.Background(), projectID, login.RevisionID)
		_ = testPool.DeleteFlowDefinitionRevision(context.Background(), projectID, register.RevisionID)
	})
	require.NoError(t, testPool.CreateFlowDefinition(t.Context(), login))
	require.NoError(t, testPool.CreateFlowDefinition(t.Context(), register))

	listed, err := testPool.ListFlowDefinitions(service.WithAuthzListUnrestricted(t.Context()), &database.ListOptions[domain.FlowDefinitionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
			database.ArrayContains(database.Col(domain.FlowDefinitionFieldPurposes), domain.FlowDefinitionPurposeLogin.String()),
		),
	}, service.FlowDefinitionQueryOptions{})
	require.NoError(t, err)
	require.Len(t, listed.Items, 1)
	assert.Equal(t, login.RevisionID, listed.Items[0].RevisionID)
}

func TestFlowDefinitionStatements_DeleteProjectCascades(t *testing.T) {
	projectID := uniqueProjectID(t)
	require.NoError(t, testPool.CreateProject(t.Context(), newTestProject(projectID)))

	def := sampleFlowDefinition(projectID, uniqueFlowDefinitionID(t))
	require.NoError(t, testPool.CreateFlowDefinition(t.Context(), def))

	_, err := testPool.DeleteProjectByID(t.Context(), projectID)
	require.NoError(t, err)
	_, err = testPool.GetFlowDefinitionRevision(t.Context(), projectID, def.RevisionID)
	assert.ErrorIs(t, err, new(database.NoRowFoundError))
}
