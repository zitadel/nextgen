//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	api "go.zitadel.com/zitadel/v5/api"
)

// A flow completes only when the checks of its attempt meet the
// authentication policy of the release the flow started under. The flow is
// the sign-up of the password-passkey preset: a password, then a step that
// enrolls a passkey or skips it (#3478, rows 1, 9 and 10).
func TestFlowAuthenticationPolicy(t *testing.T) {
	for name, tc := range map[string]struct {
		// mfaBeforeStart deploys mfa_enforced before the flow starts, else after.
		mfaBeforeStart bool
		skip           bool
		// refused expects the skip to be refused and recorded.
		refused bool
	}{
		"a password alone is refused, then an enrolled passkey completes": {mfaBeforeStart: true, skip: true, refused: true},
		"a password and an enrolled passkey complete with no denial":      {mfaBeforeStart: true},
		// The flow keeps the release it started under.
		"mfa_enforced deployed after the flow started": {skip: true},
	} {
		t.Run(name, func(t *testing.T) {
			testServer := harness.EnsureTestServer(t)
			project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
			require.NoError(t, err)
			client, err := helpers.NewApiClient(testServer.URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, client, project)

			if tc.mfaBeforeStart {
				publishMFAEnforced(t, project)
			} else {
				publishPasswordPasskeyFlow(t, project)
			}
			deployPrimary(t, project.ID)
			created, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
				Purpose: api.CreateFlowRequestPurposeRegister,
			}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
			require.NoError(t, err)
			require.IsType(t, &api.FlowResponseHeaders{}, created, helpers.MustMarshal(t, created))
			flowID := created.(*api.FlowResponseHeaders).Response.ID
			zflow := mustExtractZflow(t, created.(*api.FlowResponseHeaders).SetCookie)
			if !tc.mfaBeforeStart {
				publishMFAEnforced(t, project)
				deployPrimary(t, project.ID)
			}

			origin := passkeyOrigin(t, testServer.URL)
			submit := func(t *testing.T, req *api.FlowSubmitRequest) *api.FlowResponse {
				t.Helper()
				resp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), req,
					api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID, Origin: api.NewOptURI(*origin)})
				require.NoError(t, err)
				// A step error is a 400 that holds the step.
				if bad, ok := resp.(*api.SubmitFlowStepBadRequestHeaders); ok {
					zflow = mustExtractZflow(t, bad.SetCookie)
					step := badRequestStep(t, resp)
					return &step
				}
				require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
				// The terminal response clears the cookie.
				if !resp.(*api.FlowResponseHeaders).Response.HandoffToken.Set {
					zflow = mustExtractZflow(t, resp.(*api.FlowResponseHeaders).SetCookie)
				}
				return &resp.(*api.FlowResponseHeaders).Response
			}

			submit(t, &api.FlowSubmitRequest{
				Action: "submit",
				Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{"email": jx.Raw(`"mfa-flow@example.com"`)}),
			})
			passkeyStep := submit(t, &api.FlowSubmitRequest{
				GateProofs: currentSignupProofs(t, client, flowID, zflow),
				Action:     "submit",
				Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
					"x-auth-methods#password": jx.Raw(`"very-good-password-1"`),
				}),
			})
			require.Equal(t, "register-passkey", passkeyStep.Step.Name)
			userID := openFlowState(t, project.ID, zflow).CollectedData.UserID
			require.NotEmpty(t, userID)

			if tc.skip {
				skipped := submit(t, &api.FlowSubmitRequest{Action: "skip"})
				if !tc.refused {
					assert.Equal(t, "done", skipped.Step.Name)
					assert.True(t, skipped.HandoffToken.Set, "expected a handoff token")
					assert.Empty(t, policyDenials(t, project.ID))
					return
				}
				assert.Equal(t, "register-passkey", skipped.Step.Name)
				assert.Equal(t, flowengine.StepErrorUnmetAuthenticationRequirements, skipped.Step.Error.Or(""))
				assert.False(t, skipped.HandoffToken.Set, "a refused flow returns no handoff token")
				assert.False(t, skipped.Step.Complete.Set)

				shown, err := client.GetFlowStep(helpers.WithFlowCookie(t.Context(), zflow), api.GetFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
				require.NoError(t, err)
				require.IsType(t, &api.FlowResponseHeaders{}, shown, helpers.MustMarshal(t, shown))
				assert.Equal(t, "register-passkey", shown.(*api.FlowResponseHeaders).Response.Step.Name)

				denials := policyDenials(t, project.ID)
				require.Len(t, denials, 1)
				require.NotNil(t, denials[0].UserID)
				assert.Equal(t, userID, *denials[0].UserID)
				var decision domain.PolicyDecisionPayload
				require.NoError(t, json.Unmarshal(denials[0].Payload, &decision))
				assert.Equal(t, domain.OperationAuthAttemptHandOff, decision.Operation)
				assert.Equal(t, true, decision.Violations["mfa"])
			}

			issued := submit(t, &api.FlowSubmitRequest{Action: "passkey_register"})
			require.True(t, issued.Step.Challenge.Set && issued.Step.Challenge.Value.Options.Set, helpers.MustMarshal(t, issued))
			options, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, issued.Step.Challenge.Value.Options.Value))
			require.NoError(t, err)
			rp := virtualwebauthn.RelyingParty{ID: origin.Hostname(), Name: origin.Hostname(), Origin: origin.String()}
			var proof api.FlowSubmitRequestChallengeResponseProof
			require.NoError(t, json.Unmarshal([]byte(virtualwebauthn.CreateAttestationResponse(rp,
				virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *options)), &proof))
			done := submit(t, &api.FlowSubmitRequest{
				Action: "passkey_register",
				ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
					ChallengeID: issued.Step.Challenge.Value.ChallengeID,
					Method:      api.NewOptString("passkey_register"),
					Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
				}),
			})
			assert.Equal(t, "done", done.Step.Name)
			assert.True(t, done.HandoffToken.Set, "expected a handoff token")
			// The completed sign-in adds no denial to the one of the refused skip.
			if tc.refused {
				assert.Len(t, policyDenials(t, project.ID), 1)
			} else {
				assert.Empty(t, policyDenials(t, project.ID))
			}
		})
	}
}
