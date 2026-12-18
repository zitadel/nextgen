//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	saveObjectType = "save-user"
	saveFlowName   = "save-login"
)

// integrityService is the save the server wires, on the test database.
func integrityService(t *testing.T) *service.IntegrityService {
	t.Helper()
	return service.NewIntegrityService(harness.EnsureServiceDB(t), harness.EnsureReleaseService(t), harness.EnsureDeploymentService(t))
}

// saveProject is a project with a primary origin, which a save deploys to.
func saveProject(t *testing.T) string {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: "https://save.acme.test", Kind: domain.OriginKindPrimary},
	}, false)
	require.NoError(t, err)
	return project.ID
}

// saveSchema is the project's user schema. passkey says whether its users may
// sign in with a passkey; note makes one revision differ from another.
func saveSchema(passkey bool, note string) service.BuildSchema {
	return service.BuildSchema{Document: fmt.Appendf(nil, `{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"kind": "user-schema",
		"metaSchema": "%s/user-schema.json",
		"objectType": %q,
		"type": "object",
		"x-auth-methods": {"passkey": {"enabled": %t}},
		"properties": {"email": {"type": "string", "format": "email"}, %q: {"type": "string"}}
	}`, helpers.BuiltinSchemaBaseURL, saveObjectType, passkey, note)}
}

// saveFlow signs users of saveSchema in with a passkey.
func saveFlow(projectID string) service.BuildFlowDefinition {
	show := domain.FlowStepCompleteShow
	return service.BuildFlowDefinition{Request: service.FlowDefinitionRequest{
		ProjectID:     projectID,
		Name:          saveFlowName,
		SchemaVersion: "1.0.0",
		UserSchema:    saveObjectType,
		Purposes:      map[string]string{"login": "identifier"},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:        "identifier",
				Actions:     []domain.FlowStepAction{{Name: "passkey", Kind: domain.FlowActionKindPasskey, Primary: true}},
				Transitions: map[string]domain.FlowStepTransition{"passkey": {Target: "done"}},
			},
			{Name: "done", Complete: &show},
		},
	}}
}

func saveResources(failures []domain.IntegrityFailure) []string {
	out := make([]string, len(failures))
	for i, failure := range failures {
		out[i] = failure.Resource
	}
	return out
}

func refusalFailures(t *testing.T, err error, code string) []domain.IntegrityFailure {
	t.Helper()
	var de domain.Error
	require.ErrorAs(t, err, &de)
	require.Equal(t, code, de.Code, de.Message)
	details, ok := de.Details.(domain.IntegrityRefusalDetails)
	require.True(t, ok, "details %T", de.Details)
	return details.Failures
}

// A save is refused only for what is wrong with what it saves. What it
// leaves wrong with a live resource it does not save comes back as a warning,
// and strict refuses it.
func TestIntegritySave_WarnsForWhatItLeavesUnfit(t *testing.T) {
	saves := integrityService(t)
	projectID := saveProject(t)

	_, err := saves.Apply(t.Context(), service.IntegrityApplyInput{Bundle: service.BuildReleaseInput{
		ProjectID:       projectID,
		Schemas:         []service.BuildSchema{saveSchema(true, "first")},
		FlowDefinitions: []service.BuildFlowDefinition{saveFlow(projectID)},
	}})
	require.NoError(t, err)

	withoutPasskey := service.BuildReleaseInput{ProjectID: projectID, Schemas: []service.BuildSchema{saveSchema(false, "second")}}
	_, err = saves.Apply(t.Context(), service.IntegrityApplyInput{Bundle: withoutPasskey, Strict: true})
	failures := refusalFailures(t, err, domain.ErrIntegrityWouldBreak(nil).Code)
	assert.Equal(t, []string{"flow_definition/" + saveFlowName}, saveResources(failures), "strict refuses on the live flow the schema leaves unfit")

	saved, err := saves.Apply(t.Context(), service.IntegrityApplyInput{Bundle: withoutPasskey})
	require.NoError(t, err, "the schema itself is fine, so it is saved")
	assert.Equal(t, []string{"flow_definition/" + saveFlowName}, saveResources(saved.Warnings))
	require.Len(t, saved.Content.FlowDefinitions, 1, "the live flow stays as it is")
	require.Len(t, saved.Content.Schemas, 1)
	assert.Contains(t, string(saved.Content.Schemas[0].Schema), `"second"`, "the new schema is live")

	// Saving the flow itself against that schema is its own broken link.
	_, err = saves.Apply(t.Context(), service.IntegrityApplyInput{Bundle: service.BuildReleaseInput{
		ProjectID:       projectID,
		FlowDefinitions: []service.BuildFlowDefinition{saveFlow(projectID)},
	}})
	failures = refusalFailures(t, err, domain.ErrIntegrityWouldBreak(nil).Code)
	assert.Equal(t, []string{"flow_definition/" + saveFlowName}, saveResources(failures))

	// Saving both together fits again, and nothing is left to warn about.
	saved, err = saves.Apply(t.Context(), service.IntegrityApplyInput{Strict: true, Bundle: service.BuildReleaseInput{
		ProjectID:       projectID,
		Schemas:         []service.BuildSchema{saveSchema(true, "third")},
		FlowDefinitions: []service.BuildFlowDefinition{saveFlow(projectID)},
	}})
	require.NoError(t, err)
	assert.Empty(t, saved.Warnings)
}

// A save of configuration files never overwrites, unless forced, a resource
// that was changed through the API or the console since the files last
// saved it.
func TestIntegritySave_FilesDoNotOverwriteOtherChanges(t *testing.T) {
	saves := integrityService(t)
	projectID := saveProject(t)
	files := func(note string, force bool) error {
		t.Helper()
		_, err := saves.Apply(t.Context(), service.IntegrityApplyInput{FromFiles: true, Force: force, Bundle: service.BuildReleaseInput{
			ProjectID: projectID,
			Schemas:   []service.BuildSchema{saveSchema(true, note)},
		}})
		return err
	}
	console := func(note string) {
		t.Helper()
		_, err := saves.Apply(t.Context(), service.IntegrityApplyInput{Bundle: service.BuildReleaseInput{
			ProjectID: projectID,
			Schemas:   []service.BuildSchema{saveSchema(true, note)},
		}})
		require.NoError(t, err)
	}

	require.NoError(t, files("one", false), "nothing is live yet")
	require.NoError(t, files("two", false), "the files saved what is live")

	console("console")
	failures := refusalFailures(t, files("three", false), domain.ErrIntegrityWouldOverwrite(nil).Code)
	require.Len(t, failures, 1)
	assert.Equal(t, "schema/"+saveObjectType, failures[0].Resource)
	assert.Equal(t, domain.IntegrityRuleChangedOutsideApply, failures[0].Rule)

	require.NoError(t, files("console", false), "files that hold what is live change nothing")
	require.NoError(t, files("four", false), "and from then on the files saved what is live")

	console("console again")
	require.NoError(t, files("five", true), "force overwrites")
	require.NoError(t, files("six", false))

	// A resource the console made before the files ever named it counts too.
	other := saveProject(t)
	_, err := saves.Apply(t.Context(), service.IntegrityApplyInput{Bundle: service.BuildReleaseInput{
		ProjectID: other,
		Schemas:   []service.BuildSchema{saveSchema(true, "console")},
	}})
	require.NoError(t, err)
	_, err = saves.Apply(t.Context(), service.IntegrityApplyInput{FromFiles: true, Bundle: service.BuildReleaseInput{
		ProjectID: other,
		Schemas:   []service.BuildSchema{saveSchema(true, "files")},
	}})
	refusalFailures(t, err, domain.ErrIntegrityWouldOverwrite(nil).Code)
}
