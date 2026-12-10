//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/go-faster/jx"
	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	api "go.zitadel.com/zitadel/v5/api"
)

// codeFlow drives one flow over the /flows API, carrying its cookie.
type codeFlow struct {
	client *helpers.ApiClient
	flowID string
	zflow  string
	step   api.FlowStep
}

func startCodeFlow(t *testing.T, client *helpers.ApiClient, projectID string, purpose api.CreateFlowRequestPurpose) *codeFlow {
	t.Helper()
	resp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		ProjectID: api.ProjectID(projectID),
		Purpose:   purpose,
	}, api.CreateFlowParams{})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	ok := resp.(*api.FlowResponseHeaders)
	return &codeFlow{client: client, flowID: ok.Response.ID, zflow: mustExtractZflow(t, ok.SetCookie), step: ok.Response.Step}
}

// submit sends action with fields and, when code is set, a code proof. It
// answers the response, which is also the flow's step from then on.
func (f *codeFlow) submit(t *testing.T, action string, fields map[string]string, code string, signup bool) *api.FlowResponse {
	t.Helper()
	req := &api.FlowSubmitRequest{Action: action}
	if len(fields) > 0 {
		raw := api.FlowSubmitRequestFields{}
		for name, value := range fields {
			raw[name] = jx.Raw(`"` + value + `"`)
		}
		req.Fields = api.NewOptFlowSubmitRequestFields(raw)
	}
	if signup {
		req.GateProofs = currentSignupProofs(t, f.client, f.flowID, f.zflow)
	}
	if code != "" {
		challenge := f.step.Challenge.Value
		req.ChallengeResponse = api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: challenge.ChallengeID,
			Method:      api.NewOptString(string(challenge.Method.Value)),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(api.FlowSubmitRequestChallengeResponseProof{"code": jx.Raw(`"` + code + `"`)}),
		})
	}
	resp, err := f.client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), f.zflow), req, api.SubmitFlowStepParams{FlowID: f.flowID})
	require.NoError(t, err)
	// A step error answers 400 with the step it keeps.
	if bad, isBad := resp.(*api.SubmitFlowStepBadRequestHeaders); isBad {
		step := badRequestStep(t, resp)
		f.zflow = mustExtractZflow(t, bad.SetCookie)
		f.step = step.Step
		return &step
	}
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	ok := resp.(*api.FlowResponseHeaders)
	f.zflow = mustExtractZflow(t, ok.SetCookie)
	f.step = ok.Response.Step
	return &ok.Response
}

func (f *codeFlow) requireCodeStep(t *testing.T, name string, method api.FlowStepChallengeMethod) {
	t.Helper()
	require.Equal(t, name, f.step.Name, helpers.MustMarshal(t, f.step))
	require.True(t, f.step.Challenge.Set, "the step carries no challenge: %s", helpers.MustMarshal(t, f.step))
	require.Equal(t, method, f.step.Challenge.Value.Method.Value)
}

func (f *codeFlow) requireError(t *testing.T, key string) {
	t.Helper()
	got, _ := f.step.Error.Get()
	require.Equal(t, key, got, helpers.MustMarshal(t, f.step))
}

// lastCode is the code of the newest message in the project's dev inbox.
func lastCode(t *testing.T, client *helpers.ApiClient, projectID string, template api.DevMessageTemplate) (string, int) {
	t.Helper()
	resp, err := client.ListDevMessages(t.Context(), api.ListDevMessagesParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	page, ok := resp.(*api.ListDevMessagesResponse)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	if len(page.Messages) == 0 {
		return "", 0
	}
	newest := page.Messages[0]
	require.Equal(t, template, newest.Template)
	code, _ := newest.Code.Get()
	return code, len(page.Messages)
}

// resetCode waits for the password reset mail, which goes out apart from
// the request, and returns its code.
func resetCode(t *testing.T, client *helpers.ApiClient, projectID string) string {
	t.Helper()
	var code string
	require.Eventually(t, func() bool {
		code, _ = lastCode(t, client, projectID, api.DevMessageTemplatePasswordReset)
		return code != ""
	}, 10*time.Second, 50*time.Millisecond, "no password reset mail arrived")
	return code
}

func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

type codeFlowFixture struct {
	project   *domain.Project
	client    *helpers.ApiClient
	schemaURL string
}

func newCodeFlowFixture(t *testing.T, definition func(schemaURL string) api.FlowDefinition) codeFlowFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	helpers.ApplyFlowDefinition(t, client, api.ProjectID(project.ID), definition(schemaURL))
	deployPrimary(t, project.ID)
	return codeFlowFixture{project: project, client: client, schemaURL: schemaURL}
}

// seedUser creates a user with email and password, none when password is
// empty; verified records the email as verified.
func (f codeFlowFixture) seedUser(t *testing.T, userID, email, password string, verified bool) {
	t.Helper()
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: f.project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	emailAttr, err := domain.NewCreateAttribute("email", email, domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:               f.project.ID,
		SchemaURL:               f.schemaURL,
		ID:                      userID,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*emailAttr},
	}))
	if password != "" {
		hash, err := harness.EnsureHasher(t).Hash(t.Context(), password)
		require.NoError(t, err)
		require.NoError(t, harness.EnsureUserFixture(t).SetPassword(t.Context(), &domain.SetUserPassword{
			ProjectID: f.project.ID, UserID: userID, EncodedHash: hash,
		}))
	}
	if verified {
		require.NoError(t, service.SetUserVerifiedEmail(t.Context(), harness.EnsureServiceDB(t).Statements(), f.project.ID, userID, email))
	}
}

// seedTOTP enrolls an authenticator app for the user and answers its secret.
func (f codeFlowFixture) seedTOTP(t *testing.T, userID string) []byte {
	t.Helper()
	secret := make([]byte, 20)
	_, err := rand.Read(secret)
	require.NoError(t, err)
	crypter, err := harness.EnsureKeyService(t).GetProjectCrypter(t.Context(), f.project.ID, domain.EncryptionKeyPurposeSecret)
	require.NoError(t, err)
	encrypted, err := crypter.Encrypt(domain.EncodeTOTPSecret(secret))
	require.NoError(t, err)
	stmts := harness.EnsureServiceDB(t).Statements()
	require.NoError(t, stmts.CreateUserTOTP(t.Context(), &domain.CreateUserTOTP{ProjectID: f.project.ID, UserID: userID, Secret: []byte(encrypted)}))
	require.NoError(t, stmts.UpdateUserTOTP(t.Context(), database.And(
		database.Equal(database.Col(domain.UserTOTPFieldProjectID), f.project.ID),
		database.Equal(database.Col(domain.UserTOTPFieldUserID), userID),
	), &domain.UserTOTPVerifiedAtUpdate{VerifiedAt: time.Now()}))
	return secret
}

func (f codeFlowFixture) verifiedEmail(t *testing.T, userID string) string {
	t.Helper()
	email, err := harness.EnsureServiceDB(t).Statements().GetUserVerifiedEmail(t.Context(), f.project.ID, userID)
	require.NoError(t, err)
	return email
}

func (f codeFlowFixture) requirePassword(t *testing.T, userID, password string) {
	t.Helper()
	pw, err := harness.EnsureUserFixture(t).GetPasswordByUserID(t.Context(), f.project.ID, userID)
	require.NoError(t, err)
	_, err = pw.Verify(t.Context(), password, harness.EnsureHasherFactory(t).Default())
	require.NoError(t, err, "the password is not the one set")
}

// A sign-up step followed by a code step mails a code as the flow enters it;
// a wrong code keeps the step, and the right one verifies the new user's
// email.
func TestEmailCodeFlow_SignUpVerifiesEmail(t *testing.T) {
	f := newCodeFlowFixture(t, signUpWithVerificationDefinition)
	flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRegister)
	const email = "verify-me@example.com"

	flow.submit(t, "submit", map[string]string{"email": email, "x-auth-methods#password": "a-long-enough-password-1"}, "", true)
	flow.requireCodeStep(t, "verify", api.FlowStepChallengeMethodEmailCode)
	code, sent := lastCode(t, f.client, f.project.ID, api.DevMessageTemplateEmailVerification)
	require.Len(t, code, domain.EmailCodeDigits)
	require.Equal(t, 1, sent)

	flow.submit(t, "verify", nil, wrongCode(code), false)
	flow.requireCodeStep(t, "verify", api.FlowStepChallengeMethodEmailCode)
	flow.requireError(t, "error.code_invalid")

	// Asking again within the resend window keeps the code that was sent.
	flow.submit(t, "verify", nil, "", false)
	flow.requireCodeStep(t, "verify", api.FlowStepChallengeMethodEmailCode)
	_, sent = lastCode(t, f.client, f.project.ID, api.DevMessageTemplateEmailVerification)
	require.Equal(t, 1, sent, "a second code went out inside the resend window")

	resp := flow.submit(t, "verify", nil, code, false)
	require.Equal(t, "done", flow.step.Name, helpers.MustMarshal(t, flow.step))
	_, signedIn := resp.HandoffToken.Get()
	require.True(t, signedIn)

	user, err := harness.EnsureUserFixture(t).GetByAttributes(t.Context(), f.project.ID, []domain.Attribute{{Key: "email", Value: email}})
	require.NoError(t, err)
	require.Equal(t, email, f.verifiedEmail(t, user.ID))
}

// A forgotten password is reset with a code mailed to the verified address,
// and the new password signs the user in.
func TestEmailCodeFlow_ResetPassword(t *testing.T) {
	f := newCodeFlowFixture(t, passwordResetDefinition)
	const (
		userID = "user_reset01"
		email  = "reset@example.com"
	)
	f.seedUser(t, userID, email, "the-forgotten-password-1", true)

	flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRecovery)
	flow.submit(t, "send", map[string]string{"email": email}, "", false)
	flow.requireCodeStep(t, "forgot", api.FlowStepChallengeMethodEmailCode)
	code := resetCode(t, f.client, f.project.ID)
	require.Len(t, code, domain.EmailCodeDigits)

	flow.submit(t, "send", nil, code, false)
	require.Equal(t, "new_password", flow.step.Name, helpers.MustMarshal(t, flow.step))

	const newPassword = "a-brand-new-password-2"
	resp := flow.submit(t, "submit", map[string]string{"x-auth-methods#password": newPassword}, "", false)
	require.Equal(t, "done", flow.step.Name, helpers.MustMarshal(t, flow.step))
	_, signedIn := resp.HandoffToken.Get()
	require.True(t, signedIn, "the new password counts as a password check")
	f.requirePassword(t, userID, newPassword)
}

// A user with an authenticator app also enters its code before the new
// password is set (ADR 097 §4.4).
func TestEmailCodeFlow_ResetPasswordWithTOTP(t *testing.T) {
	f := newCodeFlowFixture(t, passwordResetDefinition)
	const (
		userID = "user_reset02"
		email  = "reset-totp@example.com"
	)
	f.seedUser(t, userID, email, "the-forgotten-password-1", true)
	secret := f.seedTOTP(t, userID)

	flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRecovery)
	flow.submit(t, "send", map[string]string{"email": email}, "", false)
	code := resetCode(t, f.client, f.project.ID)
	flow.submit(t, "send", nil, code, false)
	flow.requireCodeStep(t, "totp", api.FlowStepChallengeMethodTotp)

	totpCode := domain.TOTPCode(secret, time.Now())
	flow.submit(t, "check", nil, wrongCode(totpCode), false)
	flow.requireCodeStep(t, "totp", api.FlowStepChallengeMethodTotp)
	flow.requireError(t, "error.code_invalid")

	flow.submit(t, "check", nil, totpCode, false)
	require.Equal(t, "new_password", flow.step.Name, helpers.MustMarshal(t, flow.step))

	const newPassword = "a-brand-new-password-3"
	flow.submit(t, "submit", map[string]string{"x-auth-methods#password": newPassword}, "", false)
	require.Equal(t, "done", flow.step.Name, helpers.MustMarshal(t, flow.step))
	f.requirePassword(t, userID, newPassword)
}

// An address with no account, or one never verified, shows the same code
// step and mails nothing.
func TestEmailCodeFlow_ResetIsBlindForUnknownAndUnverified(t *testing.T) {
	f := newCodeFlowFixture(t, passwordResetDefinition)
	f.seedUser(t, "user_reset03", "unverified@example.com", "some-password-123", false)

	for _, email := range []string{"nobody@example.com", "unverified@example.com"} {
		flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRecovery)
		flow.submit(t, "send", map[string]string{"email": email}, "", false)
		flow.requireCodeStep(t, "forgot", api.FlowStepChallengeMethodEmailCode)
		flow.requireError(t, "")

		flow.submit(t, "send", nil, "123456", false)
		flow.requireError(t, "error.code_invalid")
	}
	_, sent := lastCode(t, f.client, f.project.ID, api.DevMessageTemplatePasswordReset)
	require.Zero(t, sent, "a code went to an address that is not verified")
}

// A code takes five wrong tries; the next one asks for a new code.
func TestEmailCodeFlow_CodeRunsOutOfTries(t *testing.T) {
	f := newCodeFlowFixture(t, passwordResetDefinition)
	f.seedUser(t, "user_reset04", "tries@example.com", "some-password-123", true)

	flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRecovery)
	flow.submit(t, "send", map[string]string{"email": "tries@example.com"}, "", false)
	code := resetCode(t, f.client, f.project.ID)
	for range domain.EmailCodeMaxTries {
		flow.submit(t, "send", nil, wrongCode(code), false)
		flow.requireError(t, "error.code_invalid")
	}
	flow.submit(t, "send", nil, code, false)
	flow.requireError(t, "error.code_expired")
	require.False(t, flow.step.Challenge.Set, "a spent code stays on the step")
}

// set_password refuses a new password without the recovery check.
func TestEmailCodeFlow_SetPasswordNeedsRecovery(t *testing.T) {
	f := newCodeFlowFixture(t, resetWithoutCodeDefinition)
	f.seedUser(t, "user_reset05", "skip@example.com", "some-password-123", true)

	flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRecovery)
	flow.submit(t, "submit", map[string]string{"email": "skip@example.com"}, "", false)
	require.Equal(t, "new_password", flow.step.Name, helpers.MustMarshal(t, flow.step))
	flow.submit(t, "submit", map[string]string{"x-auth-methods#password": "a-brand-new-password-4"}, "", false)
	flow.requireError(t, "error.recovery_required")
	f.requirePassword(t, "user_reset05", "some-password-123")
}

// A reset for an address with an account answers no sooner than one for an
// address without: the mail goes out apart from the request, and both wait
// the same answer time.
func TestEmailCodeFlow_ResetAnswersInTheSameTime(t *testing.T) {
	f := newCodeFlowFixture(t, passwordResetDefinition)
	f.seedUser(t, "user_reset06", "timing@example.com", "some-password-123", true)

	for _, email := range []string{"timing@example.com", "nobody-timing@example.com"} {
		flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRecovery)
		started := time.Now()
		flow.submit(t, "send", map[string]string{"email": email}, "", false)
		took := time.Since(started)
		flow.requireCodeStep(t, "forgot", api.FlowStepChallengeMethodEmailCode)
		require.GreaterOrEqual(t, took, service.RecoveryAnswerAfter, "the reset for %s answered early", email)
	}
	require.NotEmpty(t, resetCode(t, f.client, f.project.ID), "the address with an account got no mail")
}

// A user who signs in only with passkeys gets no password from a reset: the
// mailbox alone would then be enough to take the account over.
func TestEmailCodeFlow_ResetRefusesPasskeyOnlyUser(t *testing.T) {
	f := newCodeFlowFixture(t, passwordResetDefinition)
	const (
		userID = "user_reset07"
		email  = "passkey-only@example.com"
	)
	f.seedUser(t, userID, email, "", true)
	publicKey := make([]byte, 32)
	_, err := rand.Read(publicKey)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
		ProjectID:    f.project.ID,
		UserID:       userID,
		CredentialID: "passkey-only-" + helpers.RandString(8),
		PublicKey:    publicKey,
		AAGUID:       make([]byte, 16),
		Transports:   []string{},
	}))

	flow := startCodeFlow(t, f.client, f.project.ID, api.CreateFlowRequestPurposeRecovery)
	flow.submit(t, "send", map[string]string{"email": email}, "", false)
	flow.submit(t, "send", nil, resetCode(t, f.client, f.project.ID), false)
	require.Equal(t, "new_password", flow.step.Name, helpers.MustMarshal(t, flow.step))
	flow.submit(t, "submit", map[string]string{"x-auth-methods#password": "a-brand-new-password-5"}, "", false)
	flow.requireError(t, "error.recovery_required")
	_, err = harness.EnsureUserFixture(t).GetPasswordByUserID(t.Context(), f.project.ID, userID)
	require.Error(t, err, "a passkey-only user got a password")
}

func signUpWithVerificationDefinition(schemaURL string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "sign-up-verify",
		UserSchema: schemaURL,
		Purposes:   api.FlowDefinitionPurposes{"register": "signup"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:      "signup",
				Fields:    []string{"email", "x-auth-methods#password"},
				OnSuccess: api.NewOptFlowDefinitionStepOnSuccess(api.FlowDefinitionStepOnSuccessCreateUser),
				Actions:   []api.StepAction{{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)}},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("verify")},
				}),
			},
			{
				Name:    "verify",
				Actions: []api.StepAction{{Name: "verify", Kind: api.StepActionKindEmailCode, Primary: api.NewOptBool(true)}},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"verify": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}

func passwordResetDefinition(schemaURL string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "password-reset",
		UserSchema: schemaURL,
		Purposes:   api.FlowDefinitionPurposes{"recovery": "forgot"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:    "forgot",
				Fields:  []string{"email"},
				Actions: []api.StepAction{{Name: "send", Kind: api.StepActionKindEmailCode, Primary: api.NewOptBool(true)}},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"send":          api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("new_password")},
					"totp_required": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("totp")},
				}),
			},
			{
				Name:    "totp",
				Actions: []api.StepAction{{Name: "check", Kind: api.StepActionKindTotp, Primary: api.NewOptBool(true)}},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"check": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("new_password")},
				}),
			},
			{
				Name:      "new_password",
				Fields:    []string{"x-auth-methods#password"},
				OnSuccess: api.NewOptFlowDefinitionStepOnSuccess(api.FlowDefinitionStepOnSuccessSetPassword),
				Actions:   []api.StepAction{{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)}},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}

func resetWithoutCodeDefinition(schemaURL string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "password-reset-unsafe",
		UserSchema: schemaURL,
		Purposes:   api.FlowDefinitionPurposes{"recovery": "forgot"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:    "forgot",
				Fields:  []string{"email"},
				Actions: []api.StepAction{{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)}},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("new_password")},
				}),
			},
			{
				Name:      "new_password",
				Fields:    []string{"x-auth-methods#password"},
				OnSuccess: api.NewOptFlowDefinitionStepOnSuccess(api.FlowDefinitionStepOnSuccessSetPassword),
				Actions:   []api.StepAction{{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)}},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}
