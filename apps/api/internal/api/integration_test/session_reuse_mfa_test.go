//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/events"
	api "go.zitadel.com/zitadel/v5/api"
)

// A session signed in before mfa_enforced was deployed is reused: its checks
// count toward the policy, the missing ones are completed in the same
// session, and adding a passkey takes a check completed afresh (#3483, ADR 097
// §4.1 and §4.3).

const (
	reuseEmail    = "reuse@example.com"
	reusePassword = "correct-horse-battery-staple"
)

// reuseFixture is a user who signed in before the project deployed
// mfa_enforced, with a password and, when withPasskey is set, a passkey.
type reuseFixture struct {
	project *domain.Project
	client  *helpers.ApiClient
	userID  string
	origin  *url.URL
	rp      virtualwebauthn.RelyingParty
	// authenticator holds the user's passkey; nil without one.
	authenticator *virtualwebauthn.Authenticator
	credential    virtualwebauthn.Credential
}

// reusedSession is a session and the token that proves it.
type reusedSession struct {
	id    api.SessionID
	token string
}

func newReuseFixture(t *testing.T, withPasskey bool) *reuseFixture {
	t.Helper()
	project, team := attemptProject(t)
	f := &reuseFixture{
		project: project,
		client:  attemptClient(t, project),
		userID:  "user_" + helpers.RandString(10),
		origin:  passkeyOrigin(t, harness.EnsureTestServer(t).URL),
	}
	f.rp = virtualwebauthn.RelyingParty{ID: f.origin.Hostname(), Name: f.origin.Hostname(), Origin: f.origin.String()}
	createAttemptUser(t, project, team, defaultSchemaURL(), f.userID, map[string]string{"email": reuseEmail})
	setAttemptPassword(t, project, f.userID, reusePassword)
	if withPasskey {
		authenticator := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(f.userID)})
		f.credential = virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		f.credential.ID = []byte("reuse-cred-" + helpers.RandString(10))
		authenticator.AddCredential(f.credential)
		f.authenticator = &authenticator
		require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
			ProjectID:    project.ID,
			UserID:       f.userID,
			CredentialID: base64.RawURLEncoding.EncodeToString(f.credential.ID),
			PublicKey:    f.credential.Key.AttestationData(),
			AAGUID:       authenticator.Aaguid[:],
			Transports:   []string{},
			UserVerified: true,
		}))
	}
	return f
}

// deployMFAEnforced deploys mfa_enforced.
func (f *reuseFixture) deployMFAEnforced(t *testing.T) {
	t.Helper()
	publishMFAPolicies(t, f.project)
	deployPrimary(t, f.project.ID)
}

// signIn signs the user in through the attempt API with each method, in
// order, and exchanges the handoff for a new session.
func (f *reuseFixture) signIn(t *testing.T, methods ...api.ChallengeMethod) reusedSession {
	t.Helper()
	attemptID := newAttempt(t, f.client, f.project)
	verifyAttemptProof(t, f.client, attemptID, api.ChallengeMethodIdentifier, identifierProof(reuseEmail))
	for _, method := range methods {
		f.verify(t, attemptID, method)
	}
	exchanged := f.exchange(t, attemptID)
	return reusedSession{id: exchanged.Session.SessionID, token: exchanged.SessionToken}
}

// verify completes a password or a passkey check on the attempt.
func (f *reuseFixture) verify(t *testing.T, attemptID api.AttemptID, method api.ChallengeMethod) *api.AuthAttemptResponse {
	t.Helper()
	if method == api.ChallengeMethodPassword {
		return verifyAttemptProof(t, f.client, attemptID, method, &api.VerifyChallengeRequest{
			OneOf: api.NewPasswordProofVerifyChallengeRequestSum(api.PasswordProof{Password: reusePassword}),
		})
	}
	require.Equal(t, api.ChallengeMethodPasskey, method)
	require.NotNil(t, f.authenticator, "the user has no passkey")
	issued, err := f.client.CreateAuthAttemptChallenge(t.Context(), &api.IssueChallengeRequest{
		Method: api.ChallengeMethodPasskey,
		PasskeyOptions: api.NewOptIssueChallengeRequestPasskeyOptions(api.IssueChallengeRequestPasskeyOptions{
			RpID:      api.NewOptString(f.rp.ID),
			RpOrigins: []url.URL{*f.origin},
		}),
	}, api.CreateAuthAttemptChallengeParams{ProjectID: api.ProjectID(f.project.ID), AttemptID: attemptID})
	require.NoError(t, err)
	require.IsType(t, &api.ChallengeResponse{}, issued, helpers.MustMarshal(t, issued))
	challenge := issued.(*api.ChallengeResponse)
	payload, ok := challenge.Payload.Get()
	require.True(t, ok, "a passkey challenge carries its options")
	rawChallenge, err := base64.RawURLEncoding.DecodeString(payload.PasskeyChallengePayload.PublicKey.Challenge)
	require.NoError(t, err)
	assertion := virtualwebauthn.CreateAssertionResponse(f.rp, *f.authenticator, f.credential,
		virtualwebauthn.AssertionOptions{Challenge: rawChallenge, RelyingPartyID: f.rp.ID})
	var raw api.PasskeyProofPasskeyAssertion
	require.NoError(t, json.Unmarshal([]byte(assertion), &raw))
	verified, err := f.client.VerifyAuthAttemptChallenge(t.Context(), &api.VerifyChallengeRequest{
		OneOf: api.NewPasskeyProofVerifyChallengeRequestSum(api.PasskeyProof{
			Passkey: api.PasskeyProofPasskey{Assertion: raw},
		}),
	}, api.VerifyAuthAttemptChallengeParams{ProjectID: api.ProjectID(f.project.ID), AttemptID: attemptID, ChallengeID: challenge.ChallengeID})
	require.NoError(t, err)
	require.IsType(t, &api.AuthAttemptResponse{}, verified, helpers.MustMarshal(t, verified))
	return verified.(*api.AuthAttemptResponse)
}

// exchange hands the attempt off and exchanges the token.
func (f *reuseFixture) exchange(t *testing.T, attemptID api.AttemptID) api.SessionWithTokenResponse {
	t.Helper()
	handoff, err := f.client.CreateAuthAttemptHandoff(t.Context(), api.CreateAuthAttemptHandoffParams{ProjectID: api.ProjectID(f.project.ID), AttemptID: attemptID})
	require.NoError(t, err)
	require.IsType(t, &api.HandoffResponse{}, handoff, helpers.MustMarshal(t, handoff))
	exchanged, err := f.client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: handoff.(*api.HandoffResponse).HandoffToken},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, helpers.MustMarshal(t, exchanged))
	return exchanged.(*api.SessionWithTokenResponseHeaders).Response
}

// attemptFor starts an attempt for the session.
func (f *reuseFixture) attemptFor(t *testing.T, session reusedSession) *api.AuthAttemptResponse {
	t.Helper()
	created, err := f.client.CreateAuthAttempt(t.Context(), &api.CreateAuthAttemptRequest{
		SessionID:    api.NewOptNilSessionID(session.id),
		SessionToken: api.NewOptSessionProofToken(api.SessionProofToken(session.token)),
	}, api.CreateAuthAttemptParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.AuthAttemptResponse{}, created, helpers.MustMarshal(t, created))
	return created.(*api.AuthAttemptResponse)
}

// sessionMethods reads the session with the project's secret and returns
// the methods of its factors.
func (f *reuseFixture) sessionMethods(t *testing.T, session reusedSession) []api.FactorMethod {
	t.Helper()
	read, err := f.client.GetSession(t.Context(), api.GetSessionParams{ProjectID: api.ProjectID(f.project.ID), SessionID: session.id})
	require.NoError(t, err)
	require.IsType(t, &api.SessionResponse{}, read, helpers.MustMarshal(t, read))
	methods := make([]api.FactorMethod, 0)
	for _, factor := range read.(*api.SessionResponse).Factors {
		methods = append(methods, factor.Method)
	}
	return methods
}

func TestSessionReuseMFA_Attempt(t *testing.T) {
	t.Run("a passkey with user verification completes the attempt at creation", func(t *testing.T) {
		f := newReuseFixture(t, true)
		session := f.signIn(t, api.ChallengeMethodPasskey)
		f.deployMFAEnforced(t)

		attempt := f.attemptFor(t, session)
		assert.Equal(t, api.AuthAttemptResponseStateCompleted, attempt.State)
		handoff, err := f.client.CreateAuthAttemptHandoff(t.Context(), api.CreateAuthAttemptHandoffParams{ProjectID: api.ProjectID(f.project.ID), AttemptID: attempt.AttemptID})
		require.NoError(t, err)
		require.IsType(t, &api.HandoffResponse{}, handoff, helpers.MustMarshal(t, handoff))
		assert.NotEmpty(t, handoff.(*api.HandoffResponse).HandoffToken)
	})

	t.Run("a password and a passkey complete the attempt at creation", func(t *testing.T) {
		f := newReuseFixture(t, true)
		session := f.signIn(t, api.ChallengeMethodPassword, api.ChallengeMethodPasskey)
		f.deployMFAEnforced(t)

		assert.Equal(t, api.AuthAttemptResponseStateCompleted, f.attemptFor(t, session).State)
	})

	t.Run("a password alone is completed with a passkey in the same session", func(t *testing.T) {
		f := newReuseFixture(t, true)
		session := f.signIn(t, api.ChallengeMethodPassword)
		f.deployMFAEnforced(t)

		attempt := f.attemptFor(t, session)
		require.Equal(t, api.AuthAttemptResponseStateInProgress, attempt.State)
		verified := f.verify(t, attempt.AttemptID, api.ChallengeMethodPasskey)
		require.Equal(t, api.AuthAttemptResponseStateCompleted, verified.State)

		exchanged := f.exchange(t, attempt.AttemptID)
		assert.Equal(t, session.id, exchanged.Session.SessionID, "the user is not signed out")
		assert.ElementsMatch(t, []api.FactorMethod{api.FactorMethodIdentifier, api.FactorMethodPassword, api.FactorMethodPasskey},
			f.sessionMethods(t, session))
	})

	t.Run("a password alone completes the attempt without the policy", func(t *testing.T) {
		f := newReuseFixture(t, false)
		session := f.signIn(t, api.ChallengeMethodPassword)

		assert.Equal(t, api.AuthAttemptResponseStateCompleted, f.attemptFor(t, session).State)
	})
}

// A deployment with mfa_enforced does not interrupt a signed-in user: the
// session is still read with a password alone.
func TestSessionReuseMFA_SessionReadKeepsWorking(t *testing.T) {
	f := newReuseFixture(t, false)
	session := f.signIn(t, api.ChallengeMethodPassword)
	f.deployMFAEnforced(t)

	assert.ElementsMatch(t, []api.FactorMethod{api.FactorMethodIdentifier, api.FactorMethodPassword}, f.sessionMethods(t, session))

	own, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	own.SetSessionToken(session.token)
	mine, err := own.GetMySession(t.Context(), api.GetMySessionParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionResponseHeaders{}, mine, helpers.MustMarshal(t, mine))
	assert.Equal(t, session.id, mine.(*api.SessionResponseHeaders).Response.SessionID)
}

// A passkey is added in an attempt that proved the user, and for a user who has
// one only after a passkey check with user verification in the same attempt: what
// a session brought along does not count (ADR 097 §4.3, rule 1).
func TestPasskeyEnrollmentCheck(t *testing.T) {
	type proof struct {
		method     api.ChallengeMethod
		unverified bool
	}
	password, passkey := proof{method: api.ChallengeMethodPassword}, proof{method: api.ChallengeMethodPasskey}
	unverified := proof{method: api.ChallengeMethodPasskey, unverified: true}
	for name, tc := range map[string]struct {
		withPasskey bool
		// session is how the user signed in to the session the attempt is for;
		// without one the attempt names its user.
		session api.ChallengeMethod
		checks  []proof
		// refused is the reason of the refusal, empty when the passkey is added.
		refused string
	}{
		"a login name alone": {refused: domain.PasskeyEnrollmentRefusedNoCheck},
		"a password":         {checks: []proof{password}},
		"a password of a user with a passkey": {
			withPasskey: true, checks: []proof{password}, refused: domain.PasskeyEnrollmentRefusedNoUserVerifiedPasskey,
		},
		"a passkey that did not verify its user": {
			withPasskey: true, checks: []proof{unverified}, refused: domain.PasskeyEnrollmentRefusedNoUserVerifiedPasskey,
		},
		"a password and a passkey that did not verify its user": {
			withPasskey: true, checks: []proof{password, unverified}, refused: domain.PasskeyEnrollmentRefusedNoUserVerifiedPasskey,
		},
		"a passkey": {withPasskey: true, checks: []proof{passkey}},
		"the password of the session": {
			session: api.ChallengeMethodPassword, refused: domain.PasskeyEnrollmentRefusedNoCheck,
		},
		"the password of the session, entered again": {session: api.ChallengeMethodPassword, checks: []proof{password}},
		"the passkey of the session": {
			withPasskey: true, session: api.ChallengeMethodPasskey, refused: domain.PasskeyEnrollmentRefusedNoCheck,
		},
		"the passkey of the session, used again": {withPasskey: true, session: api.ChallengeMethodPasskey, checks: []proof{passkey}},
	} {
		for _, mfa := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, mfa_enforced %t", name, mfa), func(t *testing.T) {
				f := newReuseFixture(t, tc.withPasskey)
				var session reusedSession
				if tc.session != "" {
					session = f.signIn(t, tc.session)
				}
				if mfa {
					f.deployMFAEnforced(t)
				}
				var attempt api.AttemptID
				if tc.session != "" {
					attempt = f.attemptFor(t, session).AttemptID
				} else {
					attempt = newAttempt(t, f.client, f.project)
					verifyAttemptProof(t, f.client, attempt, api.ChallengeMethodIdentifier, identifierProof(reuseEmail))
				}
				for _, check := range tc.checks {
					if f.authenticator != nil {
						f.authenticator.Options.UserNotVerified = check.unverified
					}
					f.verify(t, attempt, check.method)
				}

				_, err := harness.EnsureAuthAttemptService(t).IssueChallenge(t.Context(), service.IssueChallengeInput{
					ProjectID: f.project.ID,
					AttemptID: string(attempt),
					Challenge: service.PasskeyRegistrationChallenge{RPID: f.rp.ID, RPOrigins: []url.URL{*f.origin}},
				})

				refusals := enrollmentRefusals(t, f.project.ID)
				if tc.refused == "" {
					require.NoError(t, err)
					assert.Empty(t, refusals)
					return
				}
				require.ErrorIs(t, err, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
				require.Len(t, refusals, 1)
				assert.Equal(t, new(f.userID), refusals[0].UserID)
				assert.Equal(t, new(f.userID), refusals[0].EntityID)
				var payload domain.AuthFactorPasskeyEnrollmentRefusedPayload
				require.NoError(t, json.Unmarshal(refusals[0].Payload, &payload))
				assert.Equal(t, tc.refused, payload.Reason)
			})
		}
	}
}

// enrollmentRefusals returns the project's
// auth.factor.passkey.enrollment_refused events.
func enrollmentRefusals(t *testing.T, projectID string) []*domain.Event {
	t.Helper()
	listed, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), events.ListOptions(projectID, 100))
	require.NoError(t, err)
	return slices.DeleteFunc(listed.Items, func(ev *domain.Event) bool {
		return ev.EventType != domain.EventTypeAuthFactorPasskeyEnrollmentRefused
	})
}
