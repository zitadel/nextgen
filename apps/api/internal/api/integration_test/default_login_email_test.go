//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// newDefaultLoginFixture is a new project as it is created, with the login
// config it starts with and no email provider: its mail lands in the dev
// inbox.
func newDefaultLoginFixture(t *testing.T) codeFlowFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	deployPrimary(t, project.ID)
	return codeFlowFixture{
		project:   project,
		client:    client,
		schemaURL: apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
	}
}

// A sign-up through a new project's default login verifies the address with
// the code from the dev inbox before it signs the user in.
func TestDefaultLogin_SignUpVerifiesEmail(t *testing.T) {
	f := newDefaultLoginFixture(t)
	const email = "default-signup@example.com"

	flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRegister)
	require.Equal(t, "register", flow.step.Name)
	flow.submit(t, "submit", map[string]string{"email": email}, "", false)
	require.Equal(t, "register-password", flow.step.Name, helpers.MustMarshal(t, flow.step))

	flow.submit(t, "submit", map[string]string{"x-auth-methods#password": "a-long-enough-password-1"}, "", true)
	flow.requireCodeStep(t, "verify", api.FlowStepChallengeMethodEmailCode)
	code, sent := lastCode(t, f.client, f.project.ID, api.DevMessageTemplateEmailVerification)
	require.Equal(t, 1, sent)

	resp := flow.submit(t, "verify", nil, code, false)
	require.Equal(t, "done", flow.step.Name, helpers.MustMarshal(t, flow.step))
	_, signedIn := resp.HandoffToken.Get()
	require.True(t, signedIn)

	user, err := harness.EnsureUserFixture(t).GetByAttributes(t.Context(), f.project.ID, []domain.Attribute{{Key: "email", Value: email}})
	require.NoError(t, err)
	require.Equal(t, email, f.verifiedEmail(t, user.ID))
}

// "Forgot password?" on a new project's password step switches the sign-in
// to recovery; the code from the dev inbox lets the user set a new password,
// and "Back to sign in" leaves recovery again.
func TestDefaultLogin_ResetsPasswordFromSignIn(t *testing.T) {
	f := newDefaultLoginFixture(t)
	const (
		userID = "user_dfreset1"
		email  = "default-reset@example.com"
	)
	f.seedUser(t, userID, email, "the-forgotten-password-1", true)

	flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeLogin)
	flow.submit(t, "submit", map[string]string{"email": email}, "", false)
	require.Equal(t, "password", flow.step.Name, helpers.MustMarshal(t, flow.step))

	flow.submit(t, "recover", nil, "", false)
	require.Equal(t, "forgot", flow.step.Name, helpers.MustMarshal(t, flow.step))
	flow.submit(t, "sign_in", nil, "", false)
	require.Equal(t, "identifier", flow.step.Name, helpers.MustMarshal(t, flow.step))

	flow.submit(t, "submit", map[string]string{"email": email}, "", false)
	flow.submit(t, "recover", nil, "", false)
	flow.submit(t, "send", map[string]string{"email": email}, "", false)
	flow.requireCodeStep(t, "forgot", api.FlowStepChallengeMethodEmailCode)
	flow.submit(t, "send", nil, resetCode(t, f.client, f.project.ID), false)
	require.Equal(t, "new_password", flow.step.Name, helpers.MustMarshal(t, flow.step))

	const newPassword = "a-brand-new-password-3"
	resp := flow.submit(t, "submit", map[string]string{"x-auth-methods#password": newPassword}, "", false)
	require.Equal(t, "done", flow.step.Name, helpers.MustMarshal(t, flow.step))
	_, signedIn := resp.HandoffToken.Get()
	require.True(t, signedIn)
	f.requirePassword(t, userID, newPassword)
}
