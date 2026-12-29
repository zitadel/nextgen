//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"go.zitadel.com/zitadel/v5"
	api "go.zitadel.com/zitadel/v5/api"
)

// A login page an app draws itself signs people in through one SDK call, also
// when the project asks for a second factor.
func TestSDKSignsIn(t *testing.T) {
	t.Parallel()

	const email, password = "ada@example.com", "correct horse battery staple"
	app := newLoginApp(t, api.UserCreateConfig{
		Challenge: api.NewOptUserCreateConfigChallenge(api.UserCreateConfigChallengeTurnstile),
	}, publishMFAPolicies)
	app.setCaptchaSecret(t)
	rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
	authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	signUp := app.asks(t, app.signUp(t, email, password, helpers.TurnstileToken+"sdk"), api.SignInActionTypePasskeyRegister)

	client, err := zitadel.New(harness.EnsureTestServer(t).URL, harness.ProjectSecret(t, app.project))
	require.NoError(t, err)
	project := zitadel.Project{ID: app.project.ID}

	_, err = client.SignIn(t.Context(), project, zitadel.SignInInput{Origin: app.origin, Identifier: email, Password: "wrong"})
	var refused *zitadel.Error
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, "sign_in.refused", refused.Code)

	creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, signUp.Actions[0].Options))
	require.NoError(t, err)
	registered, err := client.SignIn(t.Context(), project, zitadel.SignInInput{
		Origin: app.origin, Attempt: string(signUp.AttemptID.Value),
		Passkey: []byte(virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)),
	})
	require.NoError(t, err)
	assert.NotEmpty(t, registered.SessionToken)
	authenticator.AddCredential(credential)

	first, err := client.SignIn(t.Context(), project, zitadel.SignInInput{Origin: app.origin, Identifier: email, Password: password})
	require.NoError(t, err)
	assert.Empty(t, first.SessionToken)
	require.Len(t, first.Actions, 1)
	assert.Equal(t, "passkey", first.Actions[0].Type)

	request, err := virtualwebauthn.ParseAssertionOptions(string(first.Actions[0].Options))
	require.NoError(t, err)
	second, err := client.SignIn(t.Context(), project, zitadel.SignInInput{
		Origin: app.origin, Attempt: first.Attempt,
		Passkey: []byte(virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)),
	})
	require.NoError(t, err)
	assert.NotEmpty(t, second.SessionToken)
	assert.Empty(t, second.Actions)
}
