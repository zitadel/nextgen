//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/url"
	"testing"

	"github.com/descope/virtualwebauthn"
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

// enumAttempt is a sign-in through the auth attempt API, on a page at origin.
type enumAttempt struct {
	client *helpers.ApiClient
	id     api.AttemptID
	origin *url.URL
}

func startEnumAttempt(t *testing.T, client *helpers.ApiClient, project *domain.Project, email string) enumAttempt {
	t.Helper()
	a := enumAttempt{client: client, id: newAttempt(t, client, project), origin: passkeyOrigin(t, harness.EnsureTestServer(t).URL)}
	verifyAttemptProof(t, client, a.id, api.ChallengeMethodIdentifier, identifierProof(email))
	return a
}

func (a enumAttempt) password(t *testing.T) {
	t.Helper()
	verifyAttemptProof(t, a.client, a.id, api.ChallengeMethodPassword, &api.VerifyChallengeRequest{
		OneOf: api.NewPasswordProofVerifyChallengeRequestSum(api.PasswordProof{Password: enumPassword}),
	})
}

// issuePasskey asks for a passkey challenge.
func (a enumAttempt) issuePasskey(t *testing.T) (api.ChallengeID, api.PasskeyChallengePayloadPublicKey) {
	t.Helper()
	res, err := a.client.CreateAuthAttemptChallenge(t.Context(), &api.IssueChallengeRequest{
		Method: api.ChallengeMethodPasskey,
		PasskeyOptions: api.NewOptIssueChallengeRequestPasskeyOptions(api.IssueChallengeRequestPasskeyOptions{
			RpID:      api.NewOptString(a.origin.Hostname()),
			RpOrigins: []url.URL{*a.origin},
		}),
	}, api.CreateAuthAttemptChallengeParams{ProjectID: a.client.ProjectID(t), AttemptID: a.id})
	require.NoError(t, err)
	require.IsType(t, &api.ChallengeResponse{}, res, helpers.MustMarshal(t, res))
	challenge := res.(*api.ChallengeResponse)
	payload, ok := challenge.Payload.Get()
	require.True(t, ok)
	return challenge.ChallengeID, payload.PasskeyChallengePayload.PublicKey
}

// assertWith signs the challenge with h's authenticator and sends the proof.
func (a enumAttempt) assertWith(t *testing.T, id api.ChallengeID, options api.PasskeyChallengePayloadPublicKey, h passkeyHolder) api.VerifyAuthAttemptChallengeRes {
	t.Helper()
	challenge, err := base64.RawURLEncoding.DecodeString(options.Challenge)
	require.NoError(t, err)
	rp := virtualwebauthn.RelyingParty{ID: a.origin.Hostname(), Name: "Test", Origin: a.origin.String()}
	assertion := virtualwebauthn.CreateAssertionResponse(rp, h.auth, h.cred, virtualwebauthn.AssertionOptions{
		Challenge: challenge, RelyingPartyID: a.origin.Hostname(),
	})
	var passkey api.PasskeyProofPasskey
	require.NoError(t, json.Unmarshal([]byte(assertion), &passkey.Assertion))
	res, err := a.client.VerifyAuthAttemptChallenge(t.Context(), &api.VerifyChallengeRequest{
		OneOf: api.NewPasskeyProofVerifyChallengeRequestSum(api.PasskeyProof{Passkey: passkey}),
	}, api.VerifyAuthAttemptChallengeParams{ProjectID: a.client.ProjectID(t), AttemptID: a.id, ChallengeID: id})
	require.NoError(t, err)
	return res
}

func requireAttemptCompleted(t *testing.T, res api.VerifyAuthAttemptChallengeRes) {
	t.Helper()
	require.IsType(t, &api.AuthAttemptResponse{}, res, helpers.MustMarshal(t, res))
	require.Equal(t, api.AuthAttemptResponseStateCompleted, res.(*api.AuthAttemptResponse).State)
}

func allowCredentialIDs(options api.PasskeyChallengePayloadPublicKey) []string {
	ids := make([]string, 0, len(options.AllowedCredentials))
	for _, credential := range options.AllowedCredentials {
		ids = append(ids, credential.ID)
	}
	return ids
}

func TestPasskeyChallengeListsCredentialsOnlyAfterACheck(t *testing.T) {
	project, team := attemptProject(t)
	client := attemptClient(t, project)
	holder := seedPasskeyHolder(t, project, team)
	other := seedPasskeyHolder(t, project, team)
	withoutPasskey := passkeyHolder{id: "user_" + helpers.RandString(10), email: helpers.RandString(10) + "@example.com"}
	createAttemptUser(t, project, team, defaultSchemaURL(), withoutPasskey.id, map[string]string{"email": withoutPasskey.email})
	setAttemptPassword(t, project, withoutPasskey.id, enumPassword)

	t.Run("identifier alone lists no credential ids, the same for every user", func(t *testing.T) {
		_, with := startEnumAttempt(t, client, project, holder.email).issuePasskey(t)
		_, without := startEnumAttempt(t, client, project, withoutPasskey.email).issuePasskey(t)
		assert.Empty(t, allowCredentialIDs(with), "a user with a passkey")
		// All a caller can compare between two users but the random value.
		with.Challenge, without.Challenge = "", ""
		assert.Equal(t, without, with)
	})

	t.Run("identified user signs in with their own discoverable passkey", func(t *testing.T) {
		attempt := startEnumAttempt(t, client, project, holder.email)
		id, options := attempt.issuePasskey(t)
		requireAttemptCompleted(t, attempt.assertWith(t, id, options, holder))
	})

	t.Run("another user's valid passkey fails like an invalid one", func(t *testing.T) {
		attempt := startEnumAttempt(t, client, project, holder.email)
		id, options := attempt.issuePasskey(t)
		requireRejection(t, attempt.assertWith(t, id, options, other))
		requireRejection(t, attempt.assertWith(t, id, options, passkeyHolder{
			id: holder.id, auth: holder.auth, cred: virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
		}))
	})

	t.Run("after a completed password check the challenge lists the user's credential ids", func(t *testing.T) {
		attempt := startEnumAttempt(t, client, project, holder.email)
		attempt.password(t)
		id, options := attempt.issuePasskey(t)
		assert.Equal(t, []string{base64.RawURLEncoding.EncodeToString(holder.cred.ID)}, allowCredentialIDs(options))
		requireAttemptCompleted(t, attempt.assertWith(t, id, options, holder))
	})

	// A security key that is not discoverable answers only a challenge that
	// lists its credential ID: it cannot sign in right after the identifier,
	// and works as the second check after the password.
	t.Run("a non-discoverable key works only after a completed check", func(t *testing.T) {
		key := seedSecurityKeyHolder(t, project, team)
		attempt := startEnumAttempt(t, client, project, key.email)
		id, options := attempt.issuePasskey(t)
		requireRejection(t, attempt.assertWith(t, id, options, key))

		attempt = startEnumAttempt(t, client, project, key.email)
		attempt.password(t)
		id, options = attempt.issuePasskey(t)
		require.Equal(t, []string{base64.RawURLEncoding.EncodeToString(key.cred.ID)}, allowCredentialIDs(options))
		requireAttemptCompleted(t, attempt.assertWith(t, id, options, key))
	})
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
			// The bug this pins answered a 500 instead.
			requireRejection(t, verified)
		})
	}
}

// passkeyOrigin is the Origin a browser sends for the test server when it is
// opened at localhost. WebAuthn takes no IP address as a relying-party id, so
// a passkey test sends this rather than the server's 127.0.0.1 address.
func passkeyOrigin(t *testing.T, serverURL string) *url.URL {
	t.Helper()
	u, err := url.Parse(serverURL)
	require.NoError(t, err)
	u.Host = net.JoinHostPort("localhost", u.Port())
	return u
}
