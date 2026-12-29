//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// The auth-attempt REST surface is how a client that renders no login step
// signs a user in. Its identifier proof carries only the login name: the server
// resolves it against the designated identifier of each user schema in the
// project (ADR 058 §5), so these tests pin that resolution end to end — the
// flow tests cannot, because the flow names the property from its own step.

// A password alone completes the attempt unless the release the attempt was
// created under sets mfa_enforced: then the attempt stays in progress and the
// handoff is refused and recorded (#3478, rows 1 and 9). required_factors
// lists the passkey only when the user has one, and only after the password
// (#3753, rows 1 to 3).
func TestAuthAttemptPasswordLogin(t *testing.T) {
	deployMFAEnforced := func(t *testing.T, project *domain.Project) {
		publishMFAEnforced(t, project)
		deployPrimary(t, project.ID)
	}
	for name, tc := range map[string]struct {
		publish []func(*testing.T, *domain.Project)
		// afterCreate runs once the attempt exists.
		afterCreate func(*testing.T, *domain.Project)
		refused     bool
		// passkey gives the user a passkey.
		passkey bool
		// required is the required_factors after the password.
		required []api.FactorMethod
		// stepUpRefused expects an attempt for the signed-in session, created
		// after the handoff, to be refused: it starts with that session's checks,
		// and lists the user's passkey from its creation.
		stepUpRefused bool
	}{
		"without an authentication policy": {},
		"with mfa_enforced":                {publish: []func(*testing.T, *domain.Project){publishMFAEnforced}, refused: true},
		"with mfa_enforced for a user with a passkey": {
			publish: []func(*testing.T, *domain.Project){publishMFAEnforced}, refused: true,
			passkey: true, required: []api.FactorMethod{api.FactorMethodPasskey},
		},
		// The attempt keeps the release it was created under.
		"with mfa_enforced deployed after the attempt was created": {afterCreate: deployMFAEnforced, passkey: true, stepUpRefused: true},
	} {
		t.Run(name, func(t *testing.T) {
			project, team := attemptProject(t, tc.publish...)

			const (
				userID    = "user_attempt01"
				userEmail = "attempt@example.com"
				userPass  = "correct-horse-battery-staple"
			)
			createAttemptUser(t, project, team, defaultSchemaURL(), userID, map[string]string{"email": userEmail})
			setAttemptPassword(t, project, userID, userPass)
			if tc.passkey {
				harness.RegisterPasskey(t, project.ID, userID, "laptop")
			}

			client := attemptClient(t, project)
			attemptID := newAttempt(t, client, project)
			if tc.afterCreate != nil {
				tc.afterCreate(t, project)
			}

			// The default schema designates `email`, so the bare value identifies them.
			identified := verifyAttemptProof(t, client, attemptID, api.ChallengeMethodIdentifier, identifierProof(userEmail))
			require.Contains(t, completedMethods(identified), api.FactorMethodIdentifier)
			require.Equal(t, userID, identifiedUser(t, identified), "identified the wrong user")
			assert.Empty(t, identified.RequiredFactors, "an identifier does not show the user's methods")

			passworded := verifyAttemptProof(t, client, attemptID, api.ChallengeMethodPassword,
				&api.VerifyChallengeRequest{
					OneOf: api.NewPasswordProofVerifyChallengeRequestSum(api.PasswordProof{Password: userPass}),
				})
			require.Contains(t, completedMethods(passworded), api.FactorMethodPassword)
			read, err := client.GetAuthAttempt(t.Context(), api.GetAuthAttemptParams{ProjectID: api.ProjectID(project.ID), AttemptID: attemptID})
			require.NoError(t, err)
			require.IsType(t, &api.AuthAttemptResponse{}, read, helpers.MustMarshal(t, read))
			assert.ElementsMatch(t, tc.required, passworded.RequiredFactors)
			assert.ElementsMatch(t, tc.required, read.(*api.AuthAttemptResponse).RequiredFactors)

			handoffResp, err := client.CreateAuthAttemptHandoff(t.Context(), api.CreateAuthAttemptHandoffParams{ProjectID: api.ProjectID(project.ID), AttemptID: attemptID})
			require.NoError(t, err)
			denials := policyDenials(t, project.ID)
			if !tc.refused {
				assert.Equal(t, api.AuthAttemptResponseStateCompleted, passworded.State)
				assert.Equal(t, api.AuthAttemptResponseStateCompleted, read.(*api.AuthAttemptResponse).State)
				require.IsType(t, &api.HandoffResponse{}, handoffResp, helpers.MustMarshal(t, handoffResp))
				require.NotEmpty(t, handoffResp.(*api.HandoffResponse).HandoffToken)
				assert.Empty(t, denials)
				if !tc.stepUpRefused {
					return
				}
				exchanged, err := client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: handoffResp.(*api.HandoffResponse).HandoffToken},
					api.ExchangeHandoffParams{ProjectID: api.ProjectID(project.ID)})
				require.NoError(t, err)
				require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, helpers.MustMarshal(t, exchanged))
				session := exchanged.(*api.SessionWithTokenResponseHeaders).Response
				stepUp, err := client.CreateAuthAttempt(t.Context(), &api.CreateAuthAttemptRequest{
					SessionID:    api.NewOptNilSessionID(session.Session.SessionID),
					SessionToken: api.NewOptSessionProofToken(api.SessionProofToken(session.SessionToken)),
				}, api.CreateAuthAttemptParams{ProjectID: api.ProjectID(project.ID)})
				require.NoError(t, err)
				require.IsType(t, &api.AuthAttemptResponse{}, stepUp, helpers.MustMarshal(t, stepUp))
				assert.Equal(t, api.AuthAttemptResponseStateInProgress, stepUp.(*api.AuthAttemptResponse).State)
				assert.Equal(t, []api.FactorMethod{api.FactorMethodPasskey}, stepUp.(*api.AuthAttemptResponse).RequiredFactors)
				stepUpHandoff, err := client.CreateAuthAttemptHandoff(t.Context(), api.CreateAuthAttemptHandoffParams{ProjectID: api.ProjectID(project.ID), AttemptID: stepUp.(*api.AuthAttemptResponse).AttemptID})
				require.NoError(t, err)
				stepUpRejected, ok := stepUpHandoff.(*api.CreateAuthAttemptHandoffConflict)
				require.True(t, ok, "expected handoff refused, got %s", helpers.MustMarshal(t, stepUpHandoff))
				assert.Equal(t, api.ErrorCode("att.unmet_authentication_requirements"), api.ErrorCode(stepUpRejected.Type))
				return
			}
			assert.Equal(t, api.AuthAttemptResponseStateInProgress, passworded.State)
			assert.Equal(t, api.AuthAttemptResponseStateInProgress, read.(*api.AuthAttemptResponse).State)
			rejected, ok := handoffResp.(*api.CreateAuthAttemptHandoffConflict)
			require.True(t, ok, "expected handoff refused, got %s", helpers.MustMarshal(t, handoffResp))
			assert.Equal(t, api.ErrorCode("att.unmet_authentication_requirements"), api.ErrorCode(rejected.Type), helpers.MustMarshal(t, rejected))

			// Only the refused handoff is recorded, not the two state reads.
			require.Len(t, denials, 1)
			require.NotNil(t, denials[0].UserID)
			assert.Equal(t, userID, *denials[0].UserID)
			var decision domain.PolicyDecisionPayload
			require.NoError(t, json.Unmarshal(denials[0].Payload, &decision))
			assert.Equal(t, domain.OperationAuthAttemptHandOff, decision.Operation)
			assert.NotEmpty(t, decision.RevisionID)
			assert.Equal(t, true, decision.Violations["mfa"])
		})
	}
}

// TestAuthAttemptIdentifierOnly_CannotHandoff is the REST-path regression for
// the identifier-only session hole: a caller that verifies only the identifier
// (no password/passkey/SSO) must not be able to mint a handoff token, and so
// cannot exchange one for a session. Resolving the identifier proves who the
// caller claims to be, never that they are that user; handoff fails closed with
// att.not_completed. Before the fix, the attempt was "completed" the moment the
// identifier resolved (RequiredChecks is empty on this path) and a token was
// minted — a full account takeover from the public publishable key plus a known
// email.
func TestAuthAttemptIdentifierOnly_CannotHandoff(t *testing.T) {
	// The policy does not change the refusal: it is evaluated only for an
	// attempt that has a verified credential.
	for name, publish := range map[string][]func(*testing.T, *domain.Project){
		"without an authentication policy": nil,
		"with mfa_enforced":                {publishMFAEnforced},
	} {
		t.Run(name, func(t *testing.T) {
			project, team := attemptProject(t, publish...)

			const (
				userID    = "user_attempt_idonly"
				userEmail = "idonly@example.com"
			)
			createAttemptUser(t, project, team, defaultSchemaURL(), userID, map[string]string{"email": userEmail})

			client := attemptClient(t, project)
			attemptID := newAttempt(t, client, project)

			identified := verifyAttemptProof(t, client, attemptID, api.ChallengeMethodIdentifier, identifierProof(userEmail))
			require.Contains(t, completedMethods(identified), api.FactorMethodIdentifier)
			require.Equal(t, userID, identifiedUser(t, identified), "identified the wrong user")
			// The attempt is not complete on the identifier alone, even though it was
			// created with no explicit required checks.
			require.Equal(t, api.AuthAttemptResponseStateInProgress, identified.State, helpers.MustMarshal(t, identified))

			handoffResp, err := client.CreateAuthAttemptHandoff(t.Context(), api.CreateAuthAttemptHandoffParams{ProjectID: client.ProjectID(t), AttemptID: attemptID})
			require.NoError(t, err)
			// createAuthAttemptHandoff declares 409 explicitly (att.not_completed), so ogen decodes
			// that conflict as its 409 type.
			rejected, ok := handoffResp.(*api.CreateAuthAttemptHandoffConflict)
			require.True(t, ok, "expected handoff refused, got %s", helpers.MustMarshal(t, handoffResp))
			require.Equal(t, api.ErrorCode("att.not_completed"), api.ErrorCode(rejected.Type), helpers.MustMarshal(t, rejected))
		})
	}
}

// A value held in a unique property the schema does not designate identifies
// nobody: uniqueness is data integrity, identification is a designation. This is
// the rule a caller-chosen property would break — a unique employee id or phone
// number becoming a login identifier the project never enabled.
func TestAuthAttemptIdentifier_UndesignatedPropertyDoesNotIdentify(t *testing.T) {
	project, team := attemptProject(t)
	createAttemptUser(t, project, team, defaultSchemaURL(), "user_attempt02", map[string]string{
		"email":      "undesignated@example.com",
		"employeeId": "E-1001",
	})

	client := attemptClient(t, project)

	requireProofRejected(t, client, newAttempt(t, client, project), identifierProof("E-1001"))
	// The same user is found by the property the schema does designate, so the
	// rejection above is the designation at work, not a broken endpoint.
	verifyAttemptProof(t, client, newAttempt(t, client, project), api.ChallengeMethodIdentifier,
		identifierProof("undesignated@example.com"))
}

// Two schemas designating different properties can each hold the same value
// for a different user — a race past the write-time check, or data from before
// it. Resolution never picks one by precedence; the proof is rejected.
func TestAuthAttemptIdentifier_AmbiguousAcrossSchemasIsRejected(t *testing.T) {
	project, team := attemptProject(t)
	adminSchemaURL := harness.CreateUserSchema(t, project, `{
		"title": "AttemptAdminUser",
		"metaSchema": "https://test.example.schemas.com/schemas/user-schema.json",
		"$id": "https://attempt-admin.example.com/schemas/admin-user.json",
		"kind": "user-schema",
		"objectType": "attempt-admin-user",
		"type": "object",
		"x-identifier": "username",
		"x-auth-methods": {"password": {"enabled": true}},
		"properties": {
			"username": {"type": "string", "x-unique": "project"}
		}
	}`)

	const shared = "shared@example.com"
	createAttemptUser(t, project, team, defaultSchemaURL(), "user_attempt03", map[string]string{"email": shared})
	createAttemptUser(t, project, team, adminSchemaURL, "user_attempt04", map[string]string{"username": shared})

	client := attemptClient(t, project)
	requireProofRejected(t, client, newAttempt(t, client, project), identifierProof(shared))
}

// attemptProject creates a project and deploys it. publish runs before the
// deploy, so the release pins what it publishes.
func attemptProject(t *testing.T, publish ...func(*testing.T, *domain.Project)) (*domain.Project, *domain.Team) {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	for _, p := range publish {
		p(t, project)
	}
	deployPrimary(t, project.ID)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	return project, team
}

func defaultSchemaURL() string {
	return apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
}

// createAttemptUser registers every attribute as project-unique, so a test can
// hold a value in a unique but undesignated property.
func createAttemptUser(t *testing.T, project *domain.Project, team *domain.Team, schemaURL, id string, attrs map[string]string) {
	t.Helper()
	created := make(domain.CreateAttributes, 0, len(attrs))
	for key, value := range attrs {
		attr, err := domain.NewCreateAttribute(domain.AttributeKey(key), value, domain.AttributeUniquenessProject)
		require.NoError(t, err)
		created = append(created, *attr)
	}
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               schemaURL,
		ID:                      id,
		InitialMembershipTeamID: &team.ID,
		Attributes:              created,
	}))
}

func setAttemptPassword(t *testing.T, project *domain.Project, userID, password string) {
	t.Helper()
	encodedHash, err := harness.EnsureHasher(t).Hash(t.Context(), password)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).SetPassword(t.Context(), &domain.SetUserPassword{
		ProjectID:   project.ID,
		UserID:      userID,
		EncodedHash: domaintest.Hashed(t, encodedHash),
	}))
}

func attemptClient(t *testing.T, project *domain.Project) *helpers.ApiClient {
	t.Helper()
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	deployPrimary(t, project.ID)
	return client
}

func newAttempt(t *testing.T, client *helpers.ApiClient, project *domain.Project) api.AttemptID {
	t.Helper()
	resp, err := client.CreateAuthAttempt(t.Context(), &api.CreateAuthAttemptRequest{}, api.CreateAuthAttemptParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.AuthAttemptResponse{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.AuthAttemptResponse).AttemptID
}

func verifyAttemptProof(
	t *testing.T,
	client *helpers.ApiClient,
	attemptID api.AttemptID,
	method api.ChallengeMethod,
	proof *api.VerifyChallengeRequest,
) *api.AuthAttemptResponse {
	t.Helper()
	challengeID := issueAttemptChallenge(t, client, attemptID, method)
	verifyResp, err := client.VerifyAuthAttemptChallenge(t.Context(), proof, api.VerifyAuthAttemptChallengeParams{ProjectID: client.ProjectID(t),
		AttemptID:   attemptID,
		ChallengeID: challengeID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.AuthAttemptResponse{}, verifyResp, "verify %s: %s", method, helpers.MustMarshal(t, verifyResp))
	return verifyResp.(*api.AuthAttemptResponse)
}

// requireProofRejected asserts the specific rejection, not merely a failure: a
// broken endpoint or a validation error must not pass for a correct refusal.
func requireProofRejected(t *testing.T, client *helpers.ApiClient, attemptID api.AttemptID, proof *api.VerifyChallengeRequest) {
	t.Helper()
	challengeID := issueAttemptChallenge(t, client, attemptID, api.ChallengeMethodIdentifier)
	verifyResp, err := client.VerifyAuthAttemptChallenge(t.Context(), proof, api.VerifyAuthAttemptChallengeParams{ProjectID: client.ProjectID(t),
		AttemptID:   attemptID,
		ChallengeID: challengeID,
	})
	require.NoError(t, err)
	// Named 409 (att.proof_rejected) on this operation makes ogen decode that
	// conflict as its 409 type.
	rejected, ok := verifyResp.(*api.VerifyAuthAttemptChallengeConflict)
	require.True(t, ok, "expected a rejection, got %s", helpers.MustMarshal(t, verifyResp))
	require.Equal(t, api.ErrorCode("att.proof_rejected"), api.ErrorCode(rejected.Type), helpers.MustMarshal(t, rejected))
}

func issueAttemptChallenge(t *testing.T, client *helpers.ApiClient, attemptID api.AttemptID, method api.ChallengeMethod) api.ChallengeID {
	t.Helper()
	resp, err := client.CreateAuthAttemptChallenge(t.Context(), &api.IssueChallengeRequest{Method: method}, api.CreateAuthAttemptChallengeParams{ProjectID: client.ProjectID(t), AttemptID: attemptID})
	require.NoError(t, err)
	require.IsType(t, &api.ChallengeResponse{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.ChallengeResponse).ChallengeID
}

// The proof is a oneOf, so build it once here rather than at each call site.
func identifierProof(loginName string) *api.VerifyChallengeRequest {
	return &api.VerifyChallengeRequest{
		OneOf: api.NewIdentifierProofVerifyChallengeRequestSum(api.IdentifierProof{LoginName: loginName}),
	}
}

// identifiedUser reads the user an identifier factor resolved to. The attempt's
// top-level user_id is not populated, so the factor's payload is where the
// resolution is visible.
func identifiedUser(t *testing.T, attempt *api.AuthAttemptResponse) string {
	t.Helper()
	for _, factor := range attempt.CompletedFactors {
		if factor.Method == api.FactorMethodIdentifier {
			payload, ok := factor.Payload.Get()
			require.True(t, ok, "identifier factor without a payload")
			return string(payload.IdentifierFactorPayload.UserID)
		}
	}
	t.Fatalf("no identifier factor in %s", helpers.MustMarshal(t, attempt))
	return ""
}

func completedMethods(attempt *api.AuthAttemptResponse) []api.FactorMethod {
	methods := make([]api.FactorMethod, 0, len(attempt.CompletedFactors))
	for _, factor := range attempt.CompletedFactors {
		methods = append(methods, factor.Method)
	}
	return methods
}

// publishMFAEnforced publishes what a release with mfa_enforced needs: the
// authentication and factor_enrollment policies, and a login flow that offers
// a passkey, which the release check asks for under mfa_enforced.
func publishMFAEnforced(t *testing.T, project *domain.Project) {
	publishPasswordPasskeyFlow(t, project)
	publishMFAPolicies(t, project)
}

// publishMFAPolicies requires a second factor of everyone who signs in.
func publishMFAPolicies(t *testing.T, project *domain.Project) {
	t.Helper()
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	for _, policy := range []api.PublishPolicyRequest{
		api.NewAuthenticationPolicyInputPublishPolicyRequest(api.AuthenticationPolicyInput{
			Policy: api.AuthenticationPolicyNameAuthentication,
			Config: api.AuthenticationConfig{MfaEnforced: api.NewOptBool(true)},
		}),
		api.NewFactorEnrollmentPolicyInputPublishPolicyRequest(api.FactorEnrollmentPolicyInput{
			Policy: api.FactorEnrollmentPolicyNameFactorEnrollment,
			Config: api.FactorEnrollmentConfig{
				FirstEnrollment: api.NewOptFactorEnrollmentConfigFirstEnrollment(api.FactorEnrollmentConfigFirstEnrollmentNone),
			},
		}),
	} {
		resp, err := client.PublishPolicy(t.Context(), policy, api.PublishPolicyParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.Policy{}, resp, helpers.MustMarshal(t, resp))
	}
}

// publishPasswordPasskeyFlow publishes the login flow of the password-passkey
// preset.
func publishPasswordPasskeyFlow(t *testing.T, project *domain.Project) {
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	def, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{FlowDefinition: passwordPasskeyFlow(t)}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, def, helpers.MustMarshal(t, def))
}

// passwordPasskeyFlow reads the login flow of the password-passkey preset, on
// the default user schema.
func passwordPasskeyFlow(t *testing.T) api.FlowDefinition {
	t.Helper()
	raw, err := os.ReadFile("../../../../../packages/config/defaults/presets/password-passkey/login.json")
	require.NoError(t, err)
	var flow api.FlowDefinition
	require.NoError(t, flow.UnmarshalJSON(raw))
	flow.UserSchema = defaultSchemaURL()
	return flow
}

// policyDenials lists the project's policy.evaluate.denied events.
func policyDenials(t *testing.T, projectID string) []*domain.Event {
	t.Helper()
	listed, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), events.ListOptions(projectID, 100))
	require.NoError(t, err)
	var denials []*domain.Event
	for _, ev := range listed.Items {
		if ev.EventType == domain.EventTypePolicyEvaluateDenied {
			denials = append(denials, ev)
		}
	}
	return denials
}
