//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const loginConfigOrigin = "https://login-config.acme.test"

// newLoginConfigProject creates a project with the default login config
// applied, on one primary origin unless origins is false.
func newLoginConfigProject(t *testing.T, origins bool) (*service.LiveConfigService, string) {
	t.Helper()
	var listed []domain.Origin
	if origins {
		listed = []domain.Origin{{Pattern: loginConfigOrigin, Kind: domain.OriginKindPrimary}}
	}
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), listed, true)
	require.NoError(t, err)
	live := service.NewLiveConfigService(harness.EnsureReleaseService(t), harness.EnsureDeploymentService(t), helpers.BuiltinSchemaBaseURL, service.NewUndoneVersionEnder(harness.DB))
	require.NoError(t, live.Seed(t.Context(), project.ID))
	return live, project.ID
}

func liveNow(t *testing.T, live *service.LiveConfigService, projectID string) service.LiveConfig {
	t.Helper()
	config, err := live.Live(t.Context(), projectID)
	require.NoError(t, err)
	require.NotNil(t, config.Release)
	return config
}

func pinned(config service.LiveConfig, kind domain.ReleasePointerKind) map[string]string {
	out := map[string]string{}
	for _, pointer := range config.Release.Pointers {
		if pointer.Kind == kind {
			out[pointer.Handle] = pointer.RevisionID
		}
	}
	return out
}

func passwordPolicy(minLength int) service.BuildReleaseInput {
	return service.BuildReleaseInput{Policies: []service.BuildPolicy{{Name: "password", Config: map[string]any{"min_length": minLength}}}}
}

// schemaWith is the default user schema with one more optional property.
func schemaWith(t *testing.T, property string) service.BuildReleaseInput {
	t.Helper()
	var document map[string]any
	require.NoError(t, json.Unmarshal(schemas.DefaultHumanUserSchema(helpers.BuiltinSchemaBaseURL), &document))
	document["properties"].(map[string]any)[property] = map[string]any{"type": "string"}
	// A bundled document is stored under an id the build mints.
	delete(document, "$id")
	raw, err := json.Marshal(document)
	require.NoError(t, err)
	return service.BuildReleaseInput{Schemas: []service.BuildSchema{{Document: raw}}}
}

func TestLoginConfig(t *testing.T) {
	t.Parallel()

	t.Run("a project with no primary origin keeps its config until one is added", func(t *testing.T) {
		t.Parallel()
		live, projectID := newLoginConfigProject(t, false)
		held := liveNow(t, live, projectID)
		assert.Nil(t, held.Deployment, "nowhere to serve it yet")

		_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), projectID, domain.Origin{Pattern: loginConfigOrigin, Kind: domain.OriginKindPrimary})
		require.NoError(t, err)
		require.NoError(t, live.Serve(t.Context(), projectID))

		served := liveNow(t, live, projectID)
		require.NotNil(t, served.Deployment)
		assert.Equal(t, held.Release.ID, served.Release.ID)
		assert.Equal(t, []string{loginConfigOrigin}, served.Deployment.Origins())
	})

	t.Run("removing the last primary origin keeps the config", func(t *testing.T) {
		t.Parallel()
		live, projectID := newLoginConfigProject(t, true)
		before := liveNow(t, live, projectID)

		require.NoError(t, harness.EnsureProjectService(t).RemoveOrigin(t.Context(), projectID, loginConfigOrigin))
		require.NoError(t, live.Serve(t.Context(), projectID))

		assert.Equal(t, before.Release.ID, liveNow(t, live, projectID).Release.ID)
	})

	t.Run("a change keeps every resource it does not name as it is live", func(t *testing.T) {
		t.Parallel()
		live, projectID := newLoginConfigProject(t, true)
		original := liveNow(t, live, projectID)

		// A newer schema revision than the live one: applied, then undone.
		_, err := live.Apply(t.Context(), service.ApplyLoginConfigInput{ProjectID: projectID, Bundle: schemaWith(t, "nickname")})
		require.NoError(t, err)
		_, err = live.Undo(t.Context(), projectID, nil)
		require.NoError(t, err)
		require.Equal(t, original.Release.ID, liveNow(t, live, projectID).Release.ID)

		// The live flows again, alone: they name the schema that serves them.
		defaults, err := service.DefaultLoginConfig(helpers.BuiltinSchemaBaseURL, projectID)
		require.NoError(t, err)
		out, err := live.Apply(t.Context(), service.ApplyLoginConfigInput{
			ProjectID: projectID,
			Bundle:    service.BuildReleaseInput{FlowDefinitions: defaults.FlowDefinitions},
		})
		require.NoError(t, err)
		assert.False(t, out.Changed)
		assert.Equal(t, pinned(original, domain.ReleasePointerKindSchema), pinned(out.Live, domain.ReleasePointerKindSchema))

		// A policy alone changes the policy and nothing else.
		out, err = live.Apply(t.Context(), service.ApplyLoginConfigInput{ProjectID: projectID, Bundle: passwordPolicy(20)})
		require.NoError(t, err)
		assert.True(t, out.Changed)
		assert.Equal(t, pinned(original, domain.ReleasePointerKindSchema), pinned(out.Live, domain.ReleasePointerKindSchema))
		assert.Equal(t, pinned(original, domain.ReleasePointerKindFlowDefinition), pinned(out.Live, domain.ReleasePointerKindFlowDefinition))
		assert.NotEqual(t, pinned(original, domain.ReleasePointerKindPolicy)["password"], pinned(out.Live, domain.ReleasePointerKindPolicy)["password"])
	})

	t.Run("an undo after an origin change goes back, not forward", func(t *testing.T) {
		t.Parallel()
		live, projectID := newLoginConfigProject(t, true)
		original := liveNow(t, live, projectID)
		changed, err := live.Apply(t.Context(), service.ApplyLoginConfigInput{ProjectID: projectID, Bundle: passwordPolicy(20)})
		require.NoError(t, err)

		// An origin added after the change: undo still goes back over it.
		_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), projectID, domain.Origin{Pattern: "https://second.acme.test", Kind: domain.OriginKindPrimary})
		require.NoError(t, err)
		require.NoError(t, live.Serve(t.Context(), projectID))
		require.Equal(t, changed.Live.Release.ID, liveNow(t, live, projectID).Release.ID)

		undone, err := live.Undo(t.Context(), projectID, nil)
		require.NoError(t, err)
		assert.Equal(t, original.Release.ID, undone.Release.ID)

		// Another origin change, then undo: nothing is earlier than the
		// default config, and the change undone stays undone.
		_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), projectID, domain.Origin{Pattern: "https://third.acme.test", Kind: domain.OriginKindPrimary})
		require.NoError(t, err)
		require.NoError(t, live.Serve(t.Context(), projectID))
		_, err = live.Undo(t.Context(), projectID, nil)
		require.ErrorIs(t, err, domain.ErrLoginConfigInvalid(""))
		assert.Equal(t, original.Release.ID, liveNow(t, live, projectID).Release.ID)
	})

	t.Run("an apply on top of a version no longer live is refused", func(t *testing.T) {
		t.Parallel()
		live, projectID := newLoginConfigProject(t, true)
		stale := "rel_00000000000000000000000000"
		_, err := live.Apply(t.Context(), service.ApplyLoginConfigInput{ProjectID: projectID, Bundle: passwordPolicy(20), ExpectedVersion: &stale})
		require.ErrorIs(t, err, domain.ErrLoginConfigConflict(""))
	})
}
