//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// Under a release whose authentication policy sets mfa_enforced, a passkey
// sign-in challenge asks for the user verification the user schema needs: a
// schema without password requires it, any other schema prefers it.

const (
	uvObjectType  = "uv-user"
	uvWithPass    = `{"password": {"enabled": true}, "passkey": {"enabled": true}}`
	uvPasskeyOnly = `{"passkey": {"enabled": true}}`
)

func TestPasskeyUserVerification_SignInWithoutPasswordIsRequired(t *testing.T) {
	t.Parallel()
	project, _ := uvProject(t)
	uvDeploy(t, project.ID, uvPasskeyOnly, true)

	page := visitorAt(project.ID, primaryOriginForTests).start(t, map[string]any{})
	require.Equal(t, []api.SignInActionType{api.SignInActionTypePasskey}, actionTypes(page))

	var options struct {
		UserVerification string `json:"userVerification"`
	}
	require.NoError(t, json.Unmarshal([]byte(helpers.MustMarshal(t, page.Actions[0].Options)), &options))
	assert.Equal(t, "required", options.UserVerification)
}

func TestPasskeyUserVerification_SessionAPI(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		authMethods string
		mfa         bool
		requested   api.IssueChallengeRequestPasskeyOptionsUserVerification
		want        string
	}{
		{
			name:        "a schema with password raises discouraged to preferred",
			authMethods: uvWithPass,
			mfa:         true,
			requested:   api.IssueChallengeRequestPasskeyOptionsUserVerificationDiscouraged,
			want:        "preferred",
		},
		{
			name:        "a schema without password requires it",
			authMethods: uvPasskeyOnly,
			mfa:         true,
			requested:   api.IssueChallengeRequestPasskeyOptionsUserVerificationDiscouraged,
			want:        "required",
		},
		{
			name:        "a release without an authentication policy keeps the caller's value",
			authMethods: uvWithPass,
			requested:   api.IssueChallengeRequestPasskeyOptionsUserVerificationDiscouraged,
			want:        "discouraged",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			project, team := uvProject(t)
			schemaURL := uvDeploy(t, project.ID, tt.authMethods, tt.mfa)
			const email = "uv@example.com"
			createAttemptUser(t, project, team, schemaURL, "user_uv01", map[string]string{"email": email})

			client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, client, project)
			attemptID := newAttempt(t, client, project)
			verifyAttemptProof(t, client, attemptID, api.ChallengeMethodIdentifier, identifierProof(email))

			resp, err := client.CreateAuthAttemptChallenge(t.Context(), &api.IssueChallengeRequest{
				Method: api.ChallengeMethodPasskey,
				PasskeyOptions: api.NewOptIssueChallengeRequestPasskeyOptions(api.IssueChallengeRequestPasskeyOptions{
					RpID:             api.NewOptString("localhost"),
					RpOrigins:        []url.URL{{Scheme: "http", Host: "localhost"}},
					UserVerification: api.NewOptIssueChallengeRequestPasskeyOptionsUserVerification(tt.requested),
				}),
			}, api.CreateAuthAttemptChallengeParams{ProjectID: api.ProjectID(project.ID), AttemptID: attemptID})
			require.NoError(t, err)
			require.IsType(t, &api.ChallengeResponse{}, resp, helpers.MustMarshal(t, resp))

			var body struct {
				Payload struct {
					PublicKey struct {
						UserVerification string `json:"user_verification"`
					} `json:"public_key"`
				} `json:"payload"`
			}
			require.NoError(t, json.Unmarshal([]byte(helpers.MustMarshal(t, resp)), &body))
			assert.Equal(t, tt.want, body.Payload.PublicKey.UserVerification)
		})
	}
}

// uvProject is a project with a primary origin and a team for its users.
func uvProject(t *testing.T) (*domain.Project, *domain.Team) {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: primaryOriginForTests, Kind: domain.OriginKindPrimary},
	}, true, nil)
	require.NoError(t, err)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	return project, team
}

// uvDeploy deploys a release of one user schema with authMethods, and, when
// mfa is set, the authentication policy with mfa_enforced and the
// factor_enrollment policy it needs. It returns the schema revision the
// release pins.
func uvDeploy(t *testing.T, projectID, authMethods string, mfa bool) string {
	t.Helper()
	bundle := service.BuildReleaseInput{
		ProjectID: projectID,
		Schemas: []service.BuildSchema{{Document: fmt.Appendf(nil, `{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"kind": "user-schema",
			"metaSchema": "%s/user-schema.json",
			"objectType": %q,
			"type": "object",
			"x-auth-methods": %s,
			"x-identifier": "email",
			"properties": {"email": {"type": "string", "format": "email", "x-unique": "project"}}
		}`, helpers.BuiltinSchemaBaseURL, uvObjectType, authMethods)}},
	}
	if mfa {
		bundle.Policies = []service.BuildPolicy{
			{Index: 0, Name: domain.PolicyAuthentication, Config: map[string]any{"mfa_enforced": true}},
			{Index: 1, Name: domain.PolicyFactorEnrollment, Config: map[string]any{"first_enrollment": "none"}},
		}
	}
	deployment := deployBundle(t, projectID, bundle)
	release, err := harness.EnsureReleaseService(t).Get(t.Context(), projectID, deployment.ReleaseID)
	require.NoError(t, err)
	pin, ok := release.Pins(domain.ReleasePointerKindSchema)[uvObjectType]
	require.True(t, ok, "the release pins the user schema")
	return pin.RevisionID
}
