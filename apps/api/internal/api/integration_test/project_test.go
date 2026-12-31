//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"cmp"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/passwap/argon2"
	"github.com/zitadel/passwap/bcrypt"
	api "go.zitadel.com/zitadel/v5/api"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// actionNames returns the names of the given step actions in order, useful
// for assert.Contains checks now that Actions is an ordered slice.
func actionNames(actions []domain.FlowStepAction) []string {
	names := make([]string, len(actions))
	for i, a := range actions {
		names[i] = a.Name
	}
	return names
}

// stubFlowService satisfies [service.FlowService] while doing nothing.
type stubFlowService struct{}

func (stubFlowService) Resolve(_ context.Context, _ service.ResolveFlowRequest) (*domain.FlowDefinition, error) {
	return nil, nil
}

func (stubFlowService) AdmitAuthRequest(_ context.Context, _ service.AdmitAuthRequestInput) (*service.AdmittedAuthRequest, error) {
	return nil, nil
}

func (stubFlowService) Start(_ context.Context, _ service.StartFlowRequest) (flowengine.StepResult, error) {
	return flowengine.StepResult{}, nil
}

func (stubFlowService) Submit(_ context.Context, _ service.SubmitFlowRequest) (flowengine.StepResult, error) {
	return flowengine.StepResult{}, nil
}

func (stubFlowService) GetStep(_ context.Context, _ service.GetFlowStepRequest) (flowengine.StepResult, error) {
	return flowengine.StepResult{}, nil
}

// stubAuthAttemptService satisfies [service.AuthAttemptService] while doing nothing.
type stubAuthAttemptService struct{}

// Create implements [service.AuthAttemptService].
func (s *stubAuthAttemptService) Create(ctx context.Context, input service.CreateAuthAttemptInput) (*domain.AuthAttempt, error) {
	return nil, nil
}

// CheckRequirements implements [service.AuthAttemptService].
func (s *stubAuthAttemptService) CheckRequirements(context.Context, *domain.AuthAttempt, bool) error {
	return nil
}

// ListCompletingMethods implements [service.AuthAttemptService].
func (s *stubAuthAttemptService) ListCompletingMethods(context.Context, *domain.AuthAttempt) ([]domain.AuthCheckType, error) {
	return nil, nil
}

// GetByID implements [service.AuthAttemptService].
func (s *stubAuthAttemptService) GetByID(ctx context.Context, projectID string, attemptID string) (*domain.AuthAttempt, error) {
	return nil, nil
}

// Handoff implements [service.AuthAttemptService].
func (s *stubAuthAttemptService) Handoff(ctx context.Context, input service.HandoffInput) (*domain.AuthAttempt, error) {
	return nil, nil
}

// IssueChallenge implements [service.AuthAttemptService].
func (s *stubAuthAttemptService) IssueChallenge(ctx context.Context, input service.IssueChallengeInput) (*domain.AuthAttempt, error) {
	return nil, nil
}

func (s *stubAuthAttemptService) IssueSSOState(ctx context.Context, input service.IssueSSOStateInput) (*domain.SSOState, error) {
	return nil, nil
}

func (s *stubAuthAttemptService) ConsumeSSOState(ctx context.Context, projectID, state, bindingNonce string) (*domain.SSOCallbackCheck, error) {
	return nil, nil
}

func (s *stubAuthAttemptService) SetSSOCallbackResult(ctx context.Context, projectID string, check *domain.SSOCallbackCheck, result *domain.SSOCallbackResult, eventType domain.EventType) error {
	return nil
}

// VerifyProof implements [service.AuthAttemptService].
func (s *stubAuthAttemptService) VerifyProof(ctx context.Context, input service.VerifyProofInput) (*domain.AuthAttempt, error) {
	return nil, nil
}

func (s *stubAuthAttemptService) RegisterCreatedUser(ctx context.Context, projectID, attemptID, userID string) error {
	return nil
}

func (s *stubAuthAttemptService) BeginPasskeyEnrollment(context.Context, service.BeginPasskeyEnrollmentInput) (*service.BeginPasskeyEnrollmentOutput, error) {
	return nil, nil
}

func (s *stubAuthAttemptService) FinishPasskeyEnrollment(context.Context, service.FinishPasskeyEnrollmentInput) (*service.FinishPasskeyEnrollmentOutput, error) {
	return nil, nil
}

var _ service.AuthAttemptService = (*stubAuthAttemptService)(nil)

func TestCreateProject(t *testing.T) {
	t.Parallel()

	tcs := []struct {
		name string
		req  *api.CreateProjectRequest
	}{
		{
			name: "no optional fields",
			req: &api.CreateProjectRequest{
				Name:    helpers.ProjectName(),
				Origins: make([]api.ProjectOrigin, 0),
			},
		},
		{
			name: "with optional fields",
			req: &api.CreateProjectRequest{
				Name: helpers.ProjectName(),
				Origins: []api.ProjectOrigin{
					{Pattern: "https://*-acme.vercel.app", Kind: api.ProjectOriginKindPreview},
					{Pattern: "https://*--acme.netlify.app", Kind: api.ProjectOriginKindPreview},
				},
			},
		},
		{
			name: "with a link target",
			req: &api.CreateProjectRequest{
				Name:       helpers.ProjectName(),
				Origins:    []api.ProjectOrigin{{Pattern: "https://app.example.com", Kind: api.ProjectOriginKindPrimary}},
				LinkTarget: api.NewOptLinkTarget("https://app.example.com/sign-in"),
			},
		},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)

			resp, err := client.CreateProject(t.Context(), tc.req)
			require.NoError(t, err)

			require.IsType(t, &api.CreateProjectResponse{}, resp, helpers.MustMarshal(t, resp))
			got := resp.(*api.CreateProjectResponse)
			harness.CleanupProject(t, got.ID)
			assert.NotEmpty(t, got.ID)
			assert.Equal(t, tc.req.Name, got.Name)
			assert.NotEmpty(t, got.ProjectSecret)
			assert.NotEmpty(t, got.PreviewSecret)
			assert.Equal(t, tc.req.Origins, got.Origins)
			assert.Equal(t, tc.req.LinkTarget.Or(""), got.LinkTarget.Or(""))
			assert.Equal(t, helpers.APIAudience, got.APIURL)
			assert.Equal(t, api.NewNilString(helpers.EndpointAudience), got.McpURL)
			assert.True(t, got.LoginURL.IsNull())
			assert.True(t, got.Issuer.IsNull())
		})
	}
}

func TestCreateProjectProvisionsDefaultLoginFlow(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
	schema, err := harness.EnsureSchemaStore(t).GetJSONSchemaByID(
		t.Context(),
		project.ID,
		schemaURL,
	)
	require.NoError(t, err)
	assert.Equal(t, schemaURL, schema.URL)

	listed, err := harness.EnsureServiceDB(t).Statements().ListFlowDefinitions(
		service.WithAuthzListUnrestricted(t.Context()),
		&database.ListOptions[domain.FlowDefinitionField]{
			Filter: database.And(
				database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), project.ID),
				database.Equal(database.Col(domain.FlowDefinitionFieldName), "default-login"),
			),
		},
		service.FlowDefinitionQueryOptions{},
	)
	require.NoError(t, err)
	require.NotNil(t, listed)
	require.Len(t, listed.Items, 1)

	flowDef := listed.Items[0]
	require.NotNil(t, schema.ObjectType)
	assert.Equal(t, *schema.ObjectType, flowDef.UserSchema, "the flow names the schema by objectType")
	assert.Equal(t, "identifier", flowDef.Purposes[domain.FlowDefinitionPurposeLogin])
	assert.Equal(t, "register", flowDef.Purposes[domain.FlowDefinitionPurposeRegister])

	// The shipped default offers no passkey: the preset does.
	identifierStep, ok := flowDef.FindStep("identifier")
	require.True(t, ok)
	assert.NotContains(t, actionNames(identifierStep.Actions), flowengine.ActionPasskey)

	passwordStep, ok := flowDef.FindStep("password")
	require.True(t, ok)
	assert.Equal(t, []domain.Field{"x-auth-methods#password"}, passwordStep.Fields)
	assert.NotContains(t, actionNames(passwordStep.Actions), flowengine.ActionPasskey)

	registerStep, ok := flowDef.FindStep("register")
	require.True(t, ok)
	assert.Equal(t, []domain.Field{"email"}, registerStep.Fields)
	assert.NotContains(t, actionNames(registerStep.Actions), flowengine.ActionPasskeyRegister)

	registerPasswordStep, ok := flowDef.FindStep("register-password")
	require.True(t, ok)
	assert.Equal(t, []domain.Field{"x-auth-methods#password"}, registerPasswordStep.Fields)
	require.NotNil(t, registerPasswordStep.OnSuccess)
	assert.Equal(t, domain.FlowOnSuccessCreateUser, *registerPasswordStep.OnSuccess)
	// Registration completes directly — no passkey upsell step; passkey
	// registration is offered up front on the register step instead.
	assert.Equal(t, "done", registerPasswordStep.Transitions[flowengine.ActionSubmit].Target)

	_, ok = flowDef.FindStep("passkey-upsell")
	assert.False(t, ok)
}

func TestCreateProjectSkipsDefaultLoginFlow(t *testing.T) {
	t.Parallel()

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)

	resp, err := client.CreateProject(t.Context(), &api.CreateProjectRequest{
		Name:         helpers.ProjectName(),
		Origins:      make([]api.ProjectOrigin, 0),
		SeedDefaults: api.NewOptBool(false),
	})
	require.NoError(t, err)
	require.IsType(t, &api.CreateProjectResponse{}, resp, helpers.MustMarshal(t, resp))
	projectID := resp.(*api.CreateProjectResponse).ID
	harness.CleanupProject(t, projectID)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
	_, err = harness.EnsureSchemaStore(t).GetJSONSchemaByID(
		t.Context(),
		projectID,
		schemaURL,
	)
	require.Error(t, err)

	listed, err := harness.EnsureServiceDB(t).Statements().ListFlowDefinitions(
		service.WithAuthzListUnrestricted(t.Context()),
		&database.ListOptions[domain.FlowDefinitionField]{
			Filter: database.And(
				database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
				database.Equal(database.Col(domain.FlowDefinitionFieldName), "default-login"),
			),
		},
		service.FlowDefinitionQueryOptions{},
	)
	require.NoError(t, err)
	if listed != nil {
		assert.Empty(t, listed.Items)
	}
}

func TestGetProject(t *testing.T) {
	t.Parallel()

	origins := []domain.Origin{
		{Pattern: "https://*.example.com", Kind: domain.OriginKindPreview},
		{Pattern: "http://localhost:3000", Kind: domain.OriginKindPreview},
	}
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), origins, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	tcs := []struct {
		name string
		// projectID targets a project other than the caller's own.
		projectID api.ProjectID
		want      api.GetProjectRes
	}{
		{
			name: "ok",
			want: &api.ProjectDetailResponse{Name: project.Name, OwningTeamID: api.NilTeamID{Null: true}, Origins: []api.ProjectOrigin{
				{Pattern: "https://*.example.com", Kind: api.ProjectOriginKindPreview},
				{Pattern: "http://localhost:3000", Kind: api.ProjectOriginKindPreview},
			}},
		},
		{
			name:      "not found",
			projectID: "does_not_exist",
			want:      &api.GetProjectForbidden{},
		},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resp, err := client.GetProject(t.Context(), api.GetProjectParams{
				ProjectID: cmp.Or(tc.projectID, api.ProjectID(project.ID)),
			})

			assert.NoError(t, err)
			assertProjectResponse(t, tc.want, resp)
		})
	}
}

// TestProjectSessionCaller covers the session scheme on the by-id project
// endpoints: a signed-in person holding a grant on a project (the projects
// `GET /users/me/projects` lists for them) can open it, and somebody without a
// foothold gets the same proj.not_found a wrong id gets, so the response does
// not confirm the project exists.
func TestProjectSessionCaller(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	granteeID := harness.CreateUserWithTeam(t, platform.ID)
	// One grant covers the read and the rename below.
	harness.SeedProjectAdmin(t, project.ID, granteeID)

	grantee, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	grantee.SetSessionToken(platformSessionCookie(t, granteeID).Value)

	params := api.GetProjectParams{ProjectID: api.ProjectID(project.ID)}

	// Sequential: the rename below changes what the read before it sees.
	t.Run("granted person opens the project", func(t *testing.T) {
		resp, err := grantee.GetProject(t.Context(), params)
		require.NoError(t, err)
		assertProjectResponse(t, &api.ProjectDetailResponse{Name: project.Name, OwningTeamID: api.NilTeamID{Null: true}, Origins: []api.ProjectOrigin{}}, resp)
	})

	t.Run("granted person renames the project", func(t *testing.T) {
		resp, err := grantee.UpdateProject(t.Context(), &api.PatchProjectRequest{Name: api.NewOptNilString(project.Name + " renamed")}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ProjectDetailResponse{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("viewer opens but cannot rename", func(t *testing.T) {
		// Roles are monotonic, never the reverse: a viewer passes the read
		// check and is refused the editor check. The foothold makes the refusal
		// a 403, not the anti-oracle 404 a stranger gets.
		viewerID := harness.CreateUserWithTeam(t, platform.ID)
		harness.SeedProjectViewer(t, project.ID, viewerID)
		viewer, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		viewer.SetSessionToken(platformSessionCookie(t, viewerID).Value)

		resp, err := viewer.GetProject(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.ProjectDetailResponse{}, resp, helpers.MustMarshal(t, resp))

		patchResp, err := viewer.UpdateProject(t.Context(), &api.PatchProjectRequest{Name: api.NewOptNilString("viewer rename")}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.UpdateProjectForbidden{}, patchResp, helpers.MustMarshal(t, patchResp))
		denied := patchResp.(*api.UpdateProjectForbidden)
		assert.Equal(t, api.UpdateProjectForbiddenType(domain.ErrProjectPermissionDenied().Code), denied.Type)
	})

	t.Run("no foothold is not found", func(t *testing.T) {
		strangerID := harness.CreateUserWithTeam(t, platform.ID)
		stranger, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		stranger.SetSessionToken(platformSessionCookie(t, strangerID).Value)

		notFound := domain.ErrProjectNotFound()
		resp, err := stranger.GetProject(t.Context(), params)
		require.NoError(t, err)
		assertProjectResponse(t, &api.GetProjectNotFound{Type: api.ProjNotFoundGetProjectNotFound, ProjNotFound: api.ProjNotFound{Code: notFound.Code, Message: notFound.Message}}, resp)

		patchResp, err := stranger.UpdateProject(t.Context(), &api.PatchProjectRequest{Name: api.NewOptNilString("taken")}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.UpdateProjectNotFound{}, patchResp, helpers.MustMarshal(t, patchResp))
	})
}

func TestPatchProject(t *testing.T) {
	t.Parallel()

	foreign, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	var (
		renamed     = helpers.ProjectName()
		renamedKeep = helpers.ProjectName()
		keptOrigins = []domain.Origin{
			{Pattern: "https://*.example.com", Kind: domain.OriginKindPreview},
			{Pattern: "http://localhost:3000", Kind: domain.OriginKindPreview},
		}
		nameInvalid   = domain.ErrProjectNameInvalid()
		validRenameTo = &api.PatchProjectRequest{Name: api.NewOptNilString(helpers.ProjectName())}
	)

	tcs := []struct {
		name      string
		origins   []domain.Origin
		projectID api.ProjectID
		req       *api.PatchProjectRequest
		want      api.UpdateProjectRes
	}{
		{
			name: "rename",
			req:  &api.PatchProjectRequest{Name: api.NewOptNilString(renamed)},
			want: &api.ProjectDetailResponse{Name: renamed, OwningTeamID: api.NilTeamID{Null: true}, Origins: []api.ProjectOrigin{}},
		},
		{
			name:    "origins are left untouched",
			origins: keptOrigins,
			req:     &api.PatchProjectRequest{Name: api.NewOptNilString(renamedKeep)},
			want: &api.ProjectDetailResponse{Name: renamedKeep, OwningTeamID: api.NilTeamID{Null: true}, Origins: []api.ProjectOrigin{
				{Pattern: "https://*.example.com", Kind: api.ProjectOriginKindPreview},
				{Pattern: "http://localhost:3000", Kind: api.ProjectOriginKindPreview},
			}},
		},
		{
			name: "absent name",
			req:  &api.PatchProjectRequest{},
			want: &api.UpdateProjectBadRequest{Type: api.ProjNameInvalidUpdateProjectBadRequest, ProjNameInvalid: api.ProjNameInvalid{Code: nameInvalid.Code, Message: nameInvalid.Message}},
		},
		{
			name: "null name",
			req:  &api.PatchProjectRequest{Name: api.OptNilString{Set: true, Null: true}},
			want: &api.UpdateProjectBadRequest{Type: api.ProjNameInvalidUpdateProjectBadRequest, ProjNameInvalid: api.ProjNameInvalid{Code: nameInvalid.Code, Message: nameInvalid.Message}},
		},
		{
			name: "empty name",
			req:  &api.PatchProjectRequest{Name: api.NewOptNilString("")},
			want: &api.UpdateProjectBadRequest{Type: api.ProjNameInvalidUpdateProjectBadRequest, ProjNameInvalid: api.ProjNameInvalid{Code: nameInvalid.Code, Message: nameInvalid.Message}},
		},
		{
			name:      "nonexistent project",
			projectID: "does_not_exist",
			req:       validRenameTo,
			want:      &api.UpdateProjectForbidden{},
		},
		{
			name:      "foreign project",
			projectID: api.ProjectID(foreign.ID),
			req:       validRenameTo,
			want:      &api.UpdateProjectForbidden{},
		},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), tc.origins, true, nil)
			require.NoError(t, err)

			client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, client, project)

			projectID := cmp.Or(tc.projectID, api.ProjectID(project.ID))

			resp, err := client.UpdateProject(t.Context(), tc.req,
				api.UpdateProjectParams{ProjectID: projectID},
			)
			assert.NoError(t, err)
			assertProjectResponse(t, tc.want, resp)
		})
	}
}

// ADR 029 §Hashing: a project admin chooses the hashing method, so what a PATCH
// sets has to be what a later GET reads back, and null has to mean "back to the
// server default" rather than "leave it".
func TestPatchProjectPasswordHash(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	argon2id := api.PasswordHashPolicy{
		Algorithm: api.PasswordHashPolicyAlgorithmArgon2id,
		Params: api.PasswordHashPolicyParams{
			Time:    api.NewOptInt(1),
			Memory:  api.NewOptInt(32 * 1024),
			Threads: api.NewOptInt(1),
		},
	}

	t.Run("a new project reads back no method of its own", func(t *testing.T) {
		got, err := client.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		response, ok := got.(*api.ProjectDetailResponse)
		require.True(t, ok, helpers.MustMarshal(t, got))
		assert.True(t, response.PasswordHash.IsNull(), "no method chosen reads back as null")
	})

	t.Run("sets a method and reads it back", func(t *testing.T) {
		got, err := client.UpdateProject(t.Context(), &api.PatchProjectRequest{
			PasswordHash: api.NewOptNilPasswordHashPolicy(argon2id),
		}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		patched, ok := got.(*api.ProjectDetailResponse)
		require.True(t, ok, helpers.MustMarshal(t, got))

		policy, ok := patched.PasswordHash.Get()
		require.True(t, ok, helpers.MustMarshal(t, got))
		assert.Equal(t, api.PasswordHashPolicyAlgorithmArgon2id, policy.Algorithm)
		assert.Equal(t, api.NewOptInt(32*1024), policy.Params.Memory)

		read, err := client.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		reread, ok := read.(*api.ProjectDetailResponse)
		require.True(t, ok, helpers.MustMarshal(t, read))
		assert.Equal(t, patched.PasswordHash, reread.PasswordHash, "a GET reads back what the PATCH set")
	})

	t.Run("a rename leaves the method alone", func(t *testing.T) {
		got, err := client.UpdateProject(t.Context(), &api.PatchProjectRequest{
			Name: api.NewOptNilString(helpers.ProjectName()),
		}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		renamed, ok := got.(*api.ProjectDetailResponse)
		require.True(t, ok, helpers.MustMarshal(t, got))
		assert.False(t, renamed.PasswordHash.IsNull(), "a body that says nothing about hashing changes nothing")
	})

	t.Run("null gives the project back to the server default", func(t *testing.T) {
		got, err := client.UpdateProject(t.Context(), &api.PatchProjectRequest{
			PasswordHash: api.OptNilPasswordHashPolicy{Set: true, Null: true},
		}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		cleared, ok := got.(*api.ProjectDetailResponse)
		require.True(t, ok, helpers.MustMarshal(t, got))
		assert.True(t, cleared.PasswordHash.IsNull())
	})

	// The deployment's limits are the bar a project chooses inside. This
	// harness bounds bcrypt to 10..16, so cost 4 is refused, and it registers
	// no scrypt verifier, so scrypt is refused whatever it costs.
	t.Run("refuses a method the deployment would not take back", func(t *testing.T) {
		invalid := domain.ErrProjectPasswordHashInvalid()
		for name, policy := range map[string]api.PasswordHashPolicy{
			"cost below the limit": {
				Algorithm: api.PasswordHashPolicyAlgorithmBcrypt,
				Params:    api.PasswordHashPolicyParams{Cost: api.NewOptInt(4)},
			},
			"algorithm with no verifier": {
				Algorithm: api.PasswordHashPolicyAlgorithmScrypt,
				Params:    api.PasswordHashPolicyParams{Cost: api.NewOptInt(15)},
			},
			"parameters of another algorithm": {
				Algorithm: api.PasswordHashPolicyAlgorithmArgon2id,
				Params:    api.PasswordHashPolicyParams{Cost: api.NewOptInt(12)},
			},
		} {
			t.Run(name, func(t *testing.T) {
				got, err := client.UpdateProject(t.Context(), &api.PatchProjectRequest{
					PasswordHash: api.NewOptNilPasswordHashPolicy(policy),
				}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
				require.NoError(t, err)
				bad, ok := got.(*api.UpdateProjectBadRequest)
				require.True(t, ok, helpers.MustMarshal(t, got))
				assert.Equal(t, invalid.Code, string(bad.Type))
			})
		}
	})
}

// The subtests run in order: each one starts from the state the last one left.
func TestPatchProjectLinkTarget(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: "https://app.example.com", Kind: domain.OriginKindPrimary},
		{Pattern: "https://admin.example.com", Kind: domain.OriginKindPrimary},
	}, false, nil)
	require.NoError(t, err)
	harness.CleanupProject(t, project.ID)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	params := api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)}
	const adminOrigin = "https://admin.example.com"
	target := api.LinkTarget(adminOrigin + "/sign-in")
	removeAdminOrigin := func(t *testing.T) api.RemoveProjectOriginRes {
		t.Helper()
		got, err := client.RemoveProjectOrigin(t.Context(), &api.RemoveProjectOriginReq{Pattern: adminOrigin},
			api.RemoveProjectOriginParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		return got
	}

	t.Run("sets a link target and reads it back", func(t *testing.T) {
		got, err := client.UpdateProject(t.Context(), &api.PatchProjectRequest{
			LinkTarget: api.NewOptNilLinkTarget(target),
		}, params)
		require.NoError(t, err)
		patched, ok := got.(*api.ProjectDetailResponse)
		require.True(t, ok, helpers.MustMarshal(t, got))
		assert.Equal(t, api.NewOptNilLinkTarget(target), patched.LinkTarget)

		read, err := client.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		reread, ok := read.(*api.ProjectDetailResponse)
		require.True(t, ok, helpers.MustMarshal(t, read))
		assert.Equal(t, patched.LinkTarget, reread.LinkTarget, "a GET reads back what the PATCH set")
	})

	t.Run("refuses an origin the project does not have", func(t *testing.T) {
		got, err := client.UpdateProject(t.Context(), &api.PatchProjectRequest{
			LinkTarget: api.NewOptNilLinkTarget("https://other.example.com/sign-in"),
		}, params)
		require.NoError(t, err)
		status, code, _, ok := errorResponseParts(t, got)
		require.True(t, ok, helpers.MustMarshal(t, got))
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, domain.ErrProjectLinkTargetInvalid().Code, code)
	})

	t.Run("refuses to remove the origin the link target uses", func(t *testing.T) {
		got := removeAdminOrigin(t)
		status, code, _, ok := errorResponseParts(t, got)
		require.True(t, ok, helpers.MustMarshal(t, got))
		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, domain.ErrOriginUsedByLinkTarget().Code, code)
	})

	t.Run("null removes the link target, and then the origin can be removed", func(t *testing.T) {
		got, err := client.UpdateProject(t.Context(), &api.PatchProjectRequest{
			LinkTarget: api.OptNilLinkTarget{Set: true, Null: true},
		}, params)
		require.NoError(t, err)
		cleared, ok := got.(*api.ProjectDetailResponse)
		require.True(t, ok, helpers.MustMarshal(t, got))
		assert.True(t, cleared.LinkTarget.IsNull())

		removed := removeAdminOrigin(t)
		_, ok = removed.(*api.RemoveProjectOriginNoContent)
		require.True(t, ok, helpers.MustMarshal(t, removed))
	})
}

// The acceptance criterion of #504: a project configured to hash with argon2id
// writes argon2id, while the deployment default keeps writing bcrypt, and both
// keep verifying.
func TestProjectPasswordHashPolicyGovernsHashing(t *testing.T) {
	t.Parallel()

	const password = "Passw0rd!-504"

	hashOf := func(t *testing.T, projectID, userID string) string {
		t.Helper()
		stored, err := harness.EnsureServiceDB(t).Statements().GetUserPassword(t.Context(), database.And(
			database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
		))
		require.NoError(t, err)
		return domaintest.RawHash(t, stored.EncodedHash)
	}

	setPassword := func(t *testing.T, projectID string) (userID, encodedHash string) {
		t.Helper()
		userID = harness.CreateUserWithTeam(t, projectID)
		require.NoError(t, harness.EnsureUserService(t).SetPassword(releaseContext(t), service.SetPasswordInput{
			ProjectID: projectID,
			UserID:    userID,
			Password:  password,
		}))
		return userID, hashOf(t, projectID, userID)
	}

	signIn := func(t *testing.T, project *domain.Project, userID string) {
		t.Helper()
		user, err := harness.EnsureUserFixture(t).GetByID(t.Context(), project.ID, userID)
		require.NoError(t, err)
		attributes, err := user.Attributes.ToMap()
		require.NoError(t, err)
		email, ok := attributes["email"].(string)
		require.True(t, ok, "the user has an email to sign in with")

		client := attemptClient(t, project)
		attemptID := newAttempt(t, client, project)
		verifyAttemptProof(t, client, attemptID, api.ChallengeMethodIdentifier, identifierProof(email))
		passworded := verifyAttemptProof(t, client, attemptID, api.ChallengeMethodPassword, &api.VerifyChallengeRequest{
			OneOf: api.NewPasswordProofVerifyChallengeRequestSum(api.PasswordProof{Password: password}),
		})
		require.Contains(t, completedMethods(passworded), api.FactorMethodPassword)
	}

	deploymentDefault, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	ownMethod, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	policy, err := domain.NewPasswordHashPolicy("argon2id", map[string]any{
		"time": 1, "memory": 32 * 1024, "threads": 1,
	})
	require.NoError(t, err)
	_, err = harness.EnsureProjectService(t).Update(t.Context(), service.UpdateProjectRequest{
		ID:                 ownMethod.ID,
		PasswordHashPolicy: &policy,
	})
	require.NoError(t, err)

	_, defaultHash := setPassword(t, deploymentDefault.ID)
	ownUserID, ownHash := setPassword(t, ownMethod.ID)

	assert.True(t, strings.HasPrefix(defaultHash, bcrypt.Prefix),
		"a project with no method of its own writes the deployment's: %q", defaultHash)
	assert.True(t, strings.HasPrefix(ownHash, argon2.Prefix),
		"a project that chose argon2id writes argon2id: %q", ownHash)

	// Verification is deployment-wide and unchanged, which is what keeps a
	// password written under one method readable after the project picks
	// another.
	verifier := harness.EnsureHashVerifier(t)
	assert.NoError(t, verifier.VerifyHash(t.Context(), defaultHash, password))
	assert.NoError(t, verifier.VerifyHash(t.Context(), ownHash, password))

	// The deployment default is bcrypt, so this proves the sign-in verifies
	// with the project's hasher.
	signIn(t, ownMethod, ownUserID)
	assert.Equal(t, ownHash, hashOf(t, ownMethod.ID, ownUserID),
		"a sign-in keeps a hash written by the project's method")

	// Handing the project back to the default does not rewrite the stored hash.
	// The next sign-in does, and so does the next password written.
	var cleared *domain.PasswordHashPolicy
	_, err = harness.EnsureProjectService(t).Update(t.Context(), service.UpdateProjectRequest{
		ID:                 ownMethod.ID,
		PasswordHashPolicy: &cleared,
	})
	require.NoError(t, err)

	assert.True(t, strings.HasPrefix(hashOf(t, ownMethod.ID, ownUserID), argon2.Prefix),
		"the stored hash is not rewritten by a policy change")
	signIn(t, ownMethod, ownUserID)
	migrated := hashOf(t, ownMethod.ID, ownUserID)
	assert.True(t, strings.HasPrefix(migrated, bcrypt.Prefix),
		"the next sign-in moves the stored hash to the deployment default: %q", migrated)
	signIn(t, ownMethod, ownUserID)
	assert.Equal(t, migrated, hashOf(t, ownMethod.ID, ownUserID),
		"a sign-in with a current hash does not rewrite it")
	_, afterClearing := setPassword(t, ownMethod.ID)
	assert.True(t, strings.HasPrefix(afterClearing, bcrypt.Prefix),
		"the next password written goes back to the deployment default")
}

func TestQueryProjects(t *testing.T) {
	t.Parallel()

	origins := []domain.Origin{
		{Pattern: "https://*.example.com", Kind: domain.OriginKindPreview},
		{Pattern: "http://localhost:3000", Kind: domain.OriginKindPreview},
	}
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), origins, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	var (
		own = api.ProjectResponse{Name: project.Name, Origins: []api.ProjectOrigin{
			{Pattern: "https://*.example.com", Kind: api.ProjectOriginKindPreview},
			{Pattern: "http://localhost:3000", Kind: api.ProjectOriginKindPreview},
		}}
		requestInvalid = domain.ErrRequestInvalid()
		// A minute of slack absorbs the whole-second truncation RFC3339 applies.
		before = project.CreatedAt.Add(-time.Minute).Format(time.RFC3339)
		after  = project.CreatedAt.Add(time.Minute).Format(time.RFC3339)
	)

	createdAtFilter := func(op api.FilterOperation, value api.FilterValue) []api.QueryProjectsRequestFilterItem {
		return []api.QueryProjectsRequestFilterItem{{
			Field:     api.FilterFieldCreatedAt,
			Operation: op,
			Value:     api.NewOptFilterValue(value),
		}}
	}

	badRequest := func(details string) *api.QueryProjectsBadRequest {
		return &api.QueryProjectsBadRequest{
			Type: api.ReqInvalidQueryProjectsBadRequest,
			ReqInvalid: api.ReqInvalid{
				Code:    requestInvalid.Code,
				Message: requestInvalid.Message,
				Details: api.NewOptReqInvalidDetails(api.ReqInvalidDetails{
					"details": jx.Raw(helpers.MustMarshal(t, details)),
				}),
			},
		}
	}

	tcs := []struct {
		name string
		req  *api.QueryProjectsRequest
		want api.QueryProjectsRes
	}{
		{
			name: "empty request returns the caller's project",
			req:  &api.QueryProjectsRequest{},
			want: &api.QueryProjectsResponse{Projects: []api.ProjectResponse{own}},
		},
		{
			name: "createdAt filter matches",
			req:  &api.QueryProjectsRequest{Filter: createdAtFilter(api.FilterOperationGreaterThan, api.NewStringFilterValue(before))},
			want: &api.QueryProjectsResponse{Projects: []api.ProjectResponse{own}},
		},
		{
			name: "createdAt filter excludes",
			req:  &api.QueryProjectsRequest{Filter: createdAtFilter(api.FilterOperationGreaterThan, api.NewStringFilterValue(after))},
			want: &api.QueryProjectsResponse{Projects: []api.ProjectResponse{}},
		},
		{
			name: "sorting",
			req: &api.QueryProjectsRequest{Sorting: api.NewOptQueryProjectsRequestSorting(api.QueryProjectsRequestSorting{
				Field:     api.FilterFieldCreatedAt,
				Direction: api.SortDirectionDesc,
			})},
			want: &api.QueryProjectsResponse{Projects: []api.ProjectResponse{own}},
		},
		{
			// A full page that is also the last carries no cursor: look-ahead
			// reads one row past the limit and finds none, so no token (#849).
			name: "limit fills the page",
			req:  &api.QueryProjectsRequest{Limit: api.NewOptLimit(1)},
			want: &api.QueryProjectsResponse{
				Projects: []api.ProjectResponse{own},
			},
		},
		{
			name: "malformed page token",
			req:  &api.QueryProjectsRequest{PageToken: api.NewOptNilPageToken("not-a-cursor")},
			want: badRequest("invalid page token"),
		},
		{
			name: "filter value is not a timestamp",
			req:  &api.QueryProjectsRequest{Filter: createdAtFilter(api.FilterOperationEquals, api.NewStringFilterValue("yesterday"))},
			want: badRequest(`created_at filter value "yesterday" is not a valid RFC3339 timestamp`),
		},
		{
			name: "filter value is not a string",
			req:  &api.QueryProjectsRequest{Filter: createdAtFilter(api.FilterOperationEquals, api.NewBoolFilterValue(true))},
			want: badRequest("created_at filter value must be an RFC3339 string"),
		},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resp, err := client.QueryProjects(t.Context(), tc.req)

			assert.NoError(t, err)
			assertProjectResponse(t, tc.want, resp)
		})
	}
}

// assertProjectResponse covers every operation answering with a project body:
// getProject and updateProject (the detail body), and each item of
// queryProjects.
func assertProjectResponse(t *testing.T, want, got any) {
	t.Helper()
	// An empty 403 wants the one a project secret gets on another project's
	// path, before anything is looked up.
	switch want.(type) {
	case *api.GetProjectForbidden, *api.UpdateProjectForbidden:
		assertProjectMismatch(t, got)
		return
	}
	if !assert.IsType(t, want, got, helpers.MustMarshal(t, got)) {
		return
	}

	switch expected := want.(type) {
	case *api.ProjectResponse:
		require.IsType(t, &api.ProjectResponse{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.ProjectResponse)

		assert.NotEmpty(t, actual.ID)
		assert.Equal(t, expected.Name, actual.Name)
		assert.Equal(t, expected.Origins, actual.Origins)
		assert.NotEmpty(t, actual.CreatedAt)
		assert.False(t, actual.UpdatedAt.Before(actual.CreatedAt))
	case *api.ProjectDetailResponse:
		require.IsType(t, &api.ProjectDetailResponse{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.ProjectDetailResponse)

		assert.NotEmpty(t, actual.ID)
		assert.Equal(t, expected.Name, actual.Name)
		assert.Equal(t, expected.Origins, actual.Origins)
		assert.Equal(t, expected.OwningTeamID, actual.OwningTeamID)
		assert.NotEmpty(t, actual.CreatedAt)
		assert.False(t, actual.UpdatedAt.Before(actual.CreatedAt))
	case *api.QueryProjectsResponse:
		require.IsType(t, &api.QueryProjectsResponse{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.QueryProjectsResponse)

		if !assert.Len(t, actual.Projects, len(expected.Projects), helpers.MustMarshal(t, got)) {
			return
		}
		for i := range expected.Projects {
			assertProjectResponse(t, &expected.Projects[i], &actual.Projects[i])
		}
		// The token is an opaque cursor; only whether a next page exists is
		// worth pinning.
		assert.Equal(t, expected.NextPageToken.IsSet(), actual.NextPageToken.IsSet())
	case *api.QueryProjectsBadRequest:
		require.IsType(t, &api.QueryProjectsBadRequest{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.QueryProjectsBadRequest)

		assert.Equal(t, expected, actual)
	case *api.GetProjectNotFound:
		require.IsType(t, &api.GetProjectNotFound{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.GetProjectNotFound)

		assert.Equal(t, expected, actual)
	case *api.UpdateProjectBadRequest:
		require.IsType(t, &api.UpdateProjectBadRequest{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.UpdateProjectBadRequest)

		assert.Equal(t, expected, actual)
	case *api.UpdateProjectNotFound:
		require.IsType(t, &api.UpdateProjectNotFound{}, got, helpers.MustMarshal(t, got))
		actual := got.(*api.UpdateProjectNotFound)

		assert.Equal(t, expected, actual)
	default:
		assert.Fail(t, "unexpected response type", helpers.MustMarshal(t, got))
	}
}

func (s *stubAuthAttemptService) BeginMyPasskeyEnrollment(context.Context, service.BeginMyPasskeyEnrollmentInput) (*service.BeginPasskeyEnrollmentOutput, error) {
	return nil, nil
}

func (s *stubAuthAttemptService) FinishMyPasskeyEnrollment(context.Context, service.FinishMyPasskeyEnrollmentInput) (*service.FinishPasskeyEnrollmentOutput, error) {
	return nil, nil
}
