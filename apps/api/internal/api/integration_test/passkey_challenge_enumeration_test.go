//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// A passkey challenge lists the identified user's credential IDs only after a
// completed check. The identifier alone proves nothing, so before a check the
// challenge has the same shape for a user with a passkey and one without; the
// identified user still signs in with their own discoverable passkey, and a
// valid passkey of anyone else fails like an invalid one.

const enumPassword = "correct-horse-battery-staple"

// passkeyHolder is a seeded user with one passkey on a virtual authenticator.
type passkeyHolder struct {
	id    string
	email string
	auth  virtualwebauthn.Authenticator
	cred  virtualwebauthn.Credential
}

func seedPasskeyHolder(t *testing.T, project *domain.Project, team *domain.Team) passkeyHolder {
	t.Helper()
	return seedHolder(t, project, team, true)
}

// seedSecurityKeyHolder seeds a user whose passkey is not discoverable, like a
// security key registered as a second factor: its assertion carries no user
// handle, so it answers only a challenge that lists its credential ID.
func seedSecurityKeyHolder(t *testing.T, project *domain.Project, team *domain.Team) passkeyHolder {
	t.Helper()
	return seedHolder(t, project, team, false)
}

func seedHolder(t *testing.T, project *domain.Project, team *domain.Team, discoverable bool) passkeyHolder {
	t.Helper()
	h := passkeyHolder{
		id:    "user_" + helpers.RandString(10),
		email: helpers.RandString(10) + "@example.com",
	}
	createAttemptUser(t, project, team, defaultSchemaURL(), h.id, map[string]string{"email": h.email})
	setAttemptPassword(t, project, h.id, enumPassword)

	var opts virtualwebauthn.AuthenticatorOptions
	if discoverable {
		opts.UserHandle = []byte(h.id)
	}
	h.auth = virtualwebauthn.NewAuthenticatorWithOptions(opts)
	h.cred = virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	// An ASCII credential ID keeps the stored row valid UTF-8 on Postgres.
	h.cred.ID = []byte("pk-enum-" + helpers.RandString(12))
	h.cred.Counter = 1
	h.auth.AddCredential(h.cred)
	require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
		ProjectID:    project.ID,
		UserID:       h.id,
		CredentialID: base64.RawURLEncoding.EncodeToString(h.cred.ID),
		PublicKey:    h.cred.Key.AttestationData(),
		AAGUID:       h.auth.Aaguid[:],
		Transports:   []string{},
		SignCount:    1,
	}))
	return h
}

// passkeyAfterIdentifierFlowDefinition mirrors the passkey-first preset's
// alternative path: an email, then a password step that also offers a
// passkey. A password leads to a step that offers a passkey as a second check.
func passkeyAfterIdentifierFlowDefinition(userSchema string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "passkey-after-identifier",
		UserSchema: userSchema,
		Purposes:   api.FlowDefinitionPurposes{"login": "identifier"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("password")},
				}),
			},
			{
				Name:   "password",
				Fields: []string{"x-auth-methods#password"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
					{Name: "passkey", Kind: api.StepActionKindPasskey},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit":  api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("second")},
					"passkey": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name: "second",
				Actions: []api.StepAction{
					{Name: "passkey", Kind: api.StepActionKindPasskey, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"passkey": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}

// enumFlow drives one flow of [passkeyAfterIdentifierFlowDefinition].
type enumFlow struct {
	client *helpers.ApiClient
	id     string
	zflow  string
	origin *url.URL
	// rpID is the domain the authenticator signs for.
	rpID string
}

func startEnumFlow(t *testing.T, client *helpers.ApiClient, project *domain.Project, origin *url.URL) *enumFlow {
	t.Helper()
	resp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	headers := resp.(*api.FlowResponseHeaders)
	require.Equal(t, "identifier", headers.Response.Step.Name)
	return &enumFlow{client: client, id: headers.Response.ID, zflow: mustExtractZflow(t, headers.SetCookie), origin: origin, rpID: origin.Hostname()}
}

// submit posts the request and returns the flow's response: a 200, or a 400
// that renders the step again with an error.
func (f *enumFlow) submit(t *testing.T, req *api.FlowSubmitRequest) *api.FlowResponse {
	t.Helper()
	resp, err := f.client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), f.zflow), req,
		api.SubmitFlowStepParams{ProjectID: f.client.ProjectID(t), FlowID: f.id, Origin: api.NewOptURI(*f.origin)})
	require.NoError(t, err)
	switch r := resp.(type) {
	case *api.FlowResponseHeaders:
		f.zflow = mustExtractZflow(t, r.SetCookie)
		return &r.Response
	case *api.SubmitFlowStepBadRequestHeaders:
		require.Equal(t, api.FlowResponseSubmitFlowStepBadRequest, r.Response.Type, helpers.MustMarshal(t, resp))
		f.zflow = mustExtractZflow(t, r.SetCookie)
		return &r.Response.FlowResponse
	default:
		t.Fatalf("unexpected flow response: %s", helpers.MustMarshal(t, resp))
		return nil
	}
}

func (f *enumFlow) identify(t *testing.T, email string) {
	t.Helper()
	resp := f.submit(t, &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{"email": jx.Raw(`"` + email + `"`)}),
	})
	require.Equal(t, "password", resp.Step.Name)
}

func (f *enumFlow) password(t *testing.T) {
	t.Helper()
	resp := f.submit(t, &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{"x-auth-methods#password": jx.Raw(`"` + enumPassword + `"`)}),
	})
	require.Equal(t, "second", resp.Step.Name)
}

// issuePasskey asks for the step's passkey challenge and returns its id and
// the WebAuthn request options the browser would get.
func (f *enumFlow) issuePasskey(t *testing.T) (string, map[string]any) {
	t.Helper()
	resp := f.submit(t, &api.FlowSubmitRequest{Action: "passkey"})
	require.True(t, resp.Step.Challenge.Set, "expected a passkey challenge: %s", helpers.MustMarshal(t, resp))
	challenge := resp.Step.Challenge.Value
	challengeID, ok := challenge.ChallengeID.Get()
	require.True(t, ok)
	require.True(t, challenge.Options.Set)
	raw, err := json.Marshal(challenge.Options.Value)
	require.NoError(t, err)
	var options map[string]any
	require.NoError(t, json.Unmarshal(raw, &options))
	return challengeID, options
}

// assertWith signs the challenge with h's authenticator and submits it.
func (f *enumFlow) assertWith(t *testing.T, challengeID string, options map[string]any, h passkeyHolder) *api.FlowResponse {
	t.Helper()
	raw, err := json.Marshal(options)
	require.NoError(t, err)
	assertionOpts, err := virtualwebauthn.ParseAssertionOptions(string(raw))
	require.NoError(t, err)
	rp := virtualwebauthn.RelyingParty{ID: f.rpID, Name: "Test", Origin: f.origin.String()}
	assertion := virtualwebauthn.CreateAssertionResponse(rp, h.auth, h.cred, *assertionOpts)
	var proof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(t, json.Unmarshal([]byte(assertion), &proof))
	return f.submit(t, &api.FlowSubmitRequest{
		Action: "passkey",
		ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: api.NewOptString(challengeID),
			Method:      api.NewOptString("passkey"),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
		}),
	})
}

func allowCredentialIDs(t *testing.T, options map[string]any) []string {
	t.Helper()
	list, _ := options["allowCredentials"].([]any)
	ids := make([]string, 0, len(list))
	for _, item := range list {
		descriptor, ok := item.(map[string]any)
		require.True(t, ok)
		id, _ := descriptor["id"].(string)
		ids = append(ids, id)
	}
	return ids
}

// shape is the challenge without its random value: what a caller can compare
// between two users.
func shape(t *testing.T, options map[string]any) map[string]any {
	t.Helper()
	out := maps.Clone(options)
	delete(out, "challenge")
	return out
}

func TestPasskeyChallengeListsCredentialsOnlyAfterACheck(t *testing.T) {
	testServer := harness.EnsureTestServer(t)
	project, team := attemptProject(t)
	client := attemptClient(t, project)
	origin := passkeyOrigin(t, testServer.URL)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passkeyAfterIdentifierFlowDefinition(defaultSchemaURL()),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, helpers.MustMarshal(t, defResp))
	deployPrimary(t, project.ID)

	holder := seedPasskeyHolder(t, project, team)
	other := seedPasskeyHolder(t, project, team)
	withoutPasskey := passkeyHolder{id: "user_" + helpers.RandString(10), email: helpers.RandString(10) + "@example.com"}
	createAttemptUser(t, project, team, defaultSchemaURL(), withoutPasskey.id, map[string]string{"email": withoutPasskey.email})
	setAttemptPassword(t, project, withoutPasskey.id, enumPassword)

	t.Run("identifier alone lists no credential ids, the same for every user", func(t *testing.T) {
		withFlow := startEnumFlow(t, client, project, origin)
		withFlow.identify(t, holder.email)
		_, withOptions := withFlow.issuePasskey(t)

		withoutFlow := startEnumFlow(t, client, project, origin)
		withoutFlow.identify(t, withoutPasskey.email)
		_, withoutOptions := withoutFlow.issuePasskey(t)

		assert.Empty(t, allowCredentialIDs(t, withOptions), "a user with a passkey")
		assert.Empty(t, allowCredentialIDs(t, withoutOptions), "a user without a passkey")
		assert.Equal(t, shape(t, withoutOptions), shape(t, withOptions))
	})

	t.Run("identified user signs in with their own discoverable passkey", func(t *testing.T) {
		flow := startEnumFlow(t, client, project, origin)
		flow.identify(t, holder.email)
		challengeID, options := flow.issuePasskey(t)

		resp := flow.assertWith(t, challengeID, options, holder)
		token, ok := resp.HandoffToken.Get()
		require.True(t, ok, "expected a handoff token: %s", helpers.MustMarshal(t, resp))
		require.NotEmpty(t, token)
	})

	t.Run("another user's valid passkey fails and signs no one in", func(t *testing.T) {
		flow := startEnumFlow(t, client, project, origin)
		flow.identify(t, holder.email)
		challengeID, options := flow.issuePasskey(t)

		resp := flow.assertWith(t, challengeID, options, other)
		_, handedOff := resp.HandoffToken.Get()
		require.False(t, handedOff, "another user's passkey signed someone in: %s", helpers.MustMarshal(t, resp))
		require.Equal(t, "password", resp.Step.Name, "the flow stays on the step")
		rejected, _ := resp.Step.Error.Get()

		// An invalid passkey of the identified user's own looks the same.
		invalid := flow.assertWith(t, challengeID, options, passkeyHolder{
			id: holder.id, auth: holder.auth, cred: virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
		})
		invalidErr, _ := invalid.Step.Error.Get()
		require.NotEmpty(t, invalidErr)
		require.Equal(t, invalidErr, rejected, "another user's passkey must fail like an invalid one")
	})

	t.Run("after a completed password check the challenge lists the user's credential ids", func(t *testing.T) {
		flow := startEnumFlow(t, client, project, origin)
		flow.identify(t, holder.email)
		flow.password(t)
		challengeID, options := flow.issuePasskey(t)

		ids := allowCredentialIDs(t, options)
		assert.True(t, slices.Contains(ids, base64.RawURLEncoding.EncodeToString(holder.cred.ID)), "allowCredentials %v", ids)
		assert.Len(t, ids, 1)

		resp := flow.assertWith(t, challengeID, options, holder)
		_, ok := resp.HandoffToken.Get()
		require.True(t, ok, "expected a handoff token: %s", helpers.MustMarshal(t, resp))
	})

	// A security key that is not discoverable answers only a challenge that
	// lists its credential ID: it cannot sign in right after the identifier,
	// and works as the second check after the password.
	t.Run("a non-discoverable key works only after a completed check", func(t *testing.T) {
		key := seedSecurityKeyHolder(t, project, team)

		before := startEnumFlow(t, client, project, origin)
		before.identify(t, key.email)
		challengeID, options := before.issuePasskey(t)
		resp := before.assertWith(t, challengeID, options, key)
		_, handedOff := resp.HandoffToken.Get()
		require.False(t, handedOff, "a non-discoverable key signed in on the identifier alone: %s", helpers.MustMarshal(t, resp))
		require.Equal(t, "password", resp.Step.Name)

		after := startEnumFlow(t, client, project, origin)
		after.identify(t, key.email)
		after.password(t)
		challengeID, options = after.issuePasskey(t)
		require.Equal(t, []string{base64.RawURLEncoding.EncodeToString(key.cred.ID)}, allowCredentialIDs(t, options))
		resp = after.assertWith(t, challengeID, options, key)
		_, ok := resp.HandoffToken.Get()
		require.True(t, ok, "expected a handoff token: %s", helpers.MustMarshal(t, resp))
	})
}

// The auth attempt API issues the same challenge as a flow.
func TestAuthAttemptPasskeyChallengeListsCredentialsOnlyAfterACheck(t *testing.T) {
	project, team := attemptProject(t)
	client := attemptClient(t, project)
	holder := seedPasskeyHolder(t, project, team)
	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)

	issue := func(t *testing.T, attemptID api.AttemptID) []api.PasskeyChallengePayloadPublicKeyAllowedCredentialsItem {
		t.Helper()
		resp, err := client.CreateAuthAttemptChallenge(t.Context(), &api.IssueChallengeRequest{
			Method: api.ChallengeMethodPasskey,
			PasskeyOptions: api.NewOptIssueChallengeRequestPasskeyOptions(api.IssueChallengeRequestPasskeyOptions{
				RpID:      api.NewOptString(origin.Hostname()),
				RpOrigins: []url.URL{*origin},
			}),
		}, api.CreateAuthAttemptChallengeParams{ProjectID: client.ProjectID(t), AttemptID: attemptID})
		require.NoError(t, err)
		require.IsType(t, &api.ChallengeResponse{}, resp, helpers.MustMarshal(t, resp))
		payload, ok := resp.(*api.ChallengeResponse).Payload.Get()
		require.True(t, ok)
		return payload.PasskeyChallengePayload.PublicKey.AllowedCredentials
	}

	attemptID := newAttempt(t, client, project)
	verifyAttemptProof(t, client, attemptID, api.ChallengeMethodIdentifier, identifierProof(holder.email))
	assert.Empty(t, issue(t, attemptID), "identifier alone")

	verifyAttemptProof(t, client, attemptID, api.ChallengeMethodPassword, &api.VerifyChallengeRequest{
		OneOf: api.NewPasswordProofVerifyChallengeRequestSum(api.PasswordProof{Password: enumPassword}),
	})
	assert.Len(t, issue(t, attemptID), 1, "after a completed password check")
}

// A usernameless passkey proof names its user by a handle the client chose,
// before any signature check. A handle that cannot be a stored user ID (a NUL
// byte, invalid UTF-8) is a rejected proof, not a server error from the
// database refusing it.
func TestAuthAttemptPasskeyProofWithMalformedUserHandleIsRejected(t *testing.T) {
	project, _ := attemptProject(t)
	client := attemptClient(t, project)
	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)

	for name, handle := range map[string][]byte{
		"nul byte":     []byte("user\x00x"),
		"invalid utf8": {0xff, 0xfe, 'a'},
	} {
		t.Run(name, func(t *testing.T) {
			attemptID := newAttempt(t, client, project)
			resp, err := client.CreateAuthAttemptChallenge(t.Context(), &api.IssueChallengeRequest{
				Method: api.ChallengeMethodPasskey,
				PasskeyOptions: api.NewOptIssueChallengeRequestPasskeyOptions(api.IssueChallengeRequestPasskeyOptions{
					RpID:      api.NewOptString(origin.Hostname()),
					RpOrigins: []url.URL{*origin},
				}),
			}, api.CreateAuthAttemptChallengeParams{ProjectID: client.ProjectID(t), AttemptID: attemptID})
			require.NoError(t, err)
			require.IsType(t, &api.ChallengeResponse{}, resp, helpers.MustMarshal(t, resp))
			issued := resp.(*api.ChallengeResponse)
			payload, ok := issued.Payload.Get()
			require.True(t, ok)
			rawChallenge, err := base64.RawURLEncoding.DecodeString(payload.PasskeyChallengePayload.PublicKey.Challenge)
			require.NoError(t, err)

			auth := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: handle})
			cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
			auth.AddCredential(cred)
			rp := virtualwebauthn.RelyingParty{ID: origin.Hostname(), Name: "Test", Origin: origin.String()}
			assertion := virtualwebauthn.CreateAssertionResponse(rp, auth, cred, virtualwebauthn.AssertionOptions{
				Challenge:      rawChallenge,
				RelyingPartyID: origin.Hostname(),
			})
			var passkey api.PasskeyProofPasskey
			require.NoError(t, json.Unmarshal([]byte(assertion), &passkey.Assertion))

			verified, err := client.VerifyAuthAttemptChallenge(t.Context(), &api.VerifyChallengeRequest{
				OneOf: api.NewPasskeyProofVerifyChallengeRequestSum(api.PasskeyProof{Passkey: passkey}),
			}, api.VerifyAuthAttemptChallengeParams{ProjectID: client.ProjectID(t), AttemptID: attemptID, ChallengeID: issued.ChallengeID})
			require.NoError(t, err)
			// Named 409 (att.proof_rejected) decodes as the operation's 409 type;
			// the bug this pins answered a 500 instead.
			rejected, ok := verified.(*api.VerifyAuthAttemptChallengeConflict)
			require.True(t, ok, "expected a rejected proof, got %s", helpers.MustMarshal(t, verified))
			require.Equal(t, api.ErrorCode("att.proof_rejected"), api.ErrorCode(rejected.Type), helpers.MustMarshal(t, rejected))
		})
	}
}
