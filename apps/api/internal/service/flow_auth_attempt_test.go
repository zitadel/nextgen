package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// fakeAuthAttempts captures the AuthAttemptService calls FlowAuthAttempts
// drives so tests can assert the issue-then-verify sequencing.
type fakeAuthAttempts struct {
	// requirementsUnmet is what CheckRequirements sets on the attempt.
	requirementsUnmet bool
	// refusing is what the last CheckRequirements was called with.
	refusing         bool
	createIn         service.CreateAuthAttemptInput
	createAttempt    *domain.AuthAttempt
	createErr        error
	issueIn          service.IssueChallengeInput
	issueAttempt     *domain.AuthAttempt
	issueErr         error
	verifyIn         service.VerifyProofInput
	verifyAttempt    *domain.AuthAttempt
	verifyErr        error
	handoffIn        service.HandoffInput
	handoffAttempt   *domain.AuthAttempt
	handoffErr       error
	getByIDProjectID string
	getByIDAttemptID string
	issueSSOStateIn  service.IssueSSOStateInput
	issueSSOState    *domain.SSOState
	issueSSOStateErr error
	consumeState     string
	consumeNonce     string
	consumeCheck     *domain.SSOCallbackCheck
	consumeErr       error
	setResultCheck   *domain.SSOCallbackCheck
	setResult        *domain.SSOCallbackResult
	setResultEvent   domain.EventType
	// setResultErrs answers SetSSOCallbackResult calls in order; a call past
	// the end succeeds.
	setResultErrs []error
}

func (f *fakeAuthAttempts) Create(_ context.Context, in service.CreateAuthAttemptInput) (*domain.AuthAttempt, error) {
	f.createIn = in
	return f.createAttempt, f.createErr
}

func (f *fakeAuthAttempts) GetByID(_ context.Context, projectID, attemptID string) (*domain.AuthAttempt, error) {
	f.getByIDProjectID, f.getByIDAttemptID = projectID, attemptID
	return f.createAttempt, nil
}

func (f *fakeAuthAttempts) CheckRequirements(_ context.Context, attempt *domain.AuthAttempt, refusing bool) error {
	f.refusing = refusing
	attempt.RequirementsUnmet = f.requirementsUnmet
	return nil
}

// ListCompletingMethods fails: a flow lists no completing methods, so it
// must not pay for their reads.
func (f *fakeAuthAttempts) ListCompletingMethods(context.Context, *domain.AuthAttempt) ([]domain.AuthCheckType, error) {
	return nil, errors.New("flows list no completing methods")
}

func (f *fakeAuthAttempts) IssueChallenge(_ context.Context, in service.IssueChallengeInput) (*domain.AuthAttempt, error) {
	f.issueIn = in
	return f.issueAttempt, f.issueErr
}

func (f *fakeAuthAttempts) VerifyProof(_ context.Context, in service.VerifyProofInput) (*domain.AuthAttempt, error) {
	f.verifyIn = in
	return f.verifyAttempt, f.verifyErr
}

func (f *fakeAuthAttempts) Handoff(_ context.Context, in service.HandoffInput) (*domain.AuthAttempt, error) {
	f.handoffIn = in
	return f.handoffAttempt, f.handoffErr
}

func (f *fakeAuthAttempts) IssueSSOState(_ context.Context, in service.IssueSSOStateInput) (*domain.SSOState, error) {
	f.issueSSOStateIn = in
	return f.issueSSOState, f.issueSSOStateErr
}

func (f *fakeAuthAttempts) ConsumeSSOState(_ context.Context, _, state, bindingNonce string) (*domain.SSOCallbackCheck, error) {
	f.consumeState, f.consumeNonce = state, bindingNonce
	return f.consumeCheck, f.consumeErr
}

func (f *fakeAuthAttempts) SetSSOCallbackResult(_ context.Context, _ string, check *domain.SSOCallbackCheck, result *domain.SSOCallbackResult, eventType domain.EventType) error {
	f.setResultCheck, f.setResult, f.setResultEvent = check, result, eventType
	if len(f.setResultErrs) == 0 {
		return nil
	}
	err := f.setResultErrs[0]
	f.setResultErrs = f.setResultErrs[1:]
	return err
}

func (f *fakeAuthAttempts) BeginPasskeyEnrollment(context.Context, service.BeginPasskeyEnrollmentInput) (*service.BeginPasskeyEnrollmentOutput, error) {
	return nil, errors.New("not used by FlowAuthAttempts")
}

func (f *fakeAuthAttempts) FinishPasskeyEnrollment(context.Context, service.FinishPasskeyEnrollmentInput) (*service.FinishPasskeyEnrollmentOutput, error) {
	return nil, errors.New("not used by FlowAuthAttempts")
}

func attemptWithUserChallenge(id string) *domain.AuthAttempt {
	att := &domain.AuthAttempt{}
	ch := att.SetUserChallenge()
	ch.SetID(id)
	return att
}

func attemptWithUserFactor(challengeID, userID string) *domain.AuthAttempt {
	att := attemptWithUserChallenge(challengeID)
	user := &domain.User{ID: userID}
	att.SetUserFactor(user)
	return att
}

func attemptWithPasswordChallenge(challengeID string) *domain.AuthAttempt {
	att := &domain.AuthAttempt{}
	ch := att.SetPasswordChallenge()
	ch.SetID(challengeID)
	return att
}

func TestFlowAuthAttempts_Start_ReturnsAttemptID(t *testing.T) {
	fake := &fakeAuthAttempts{
		createAttempt: &domain.AuthAttempt{ProjectID: "proj-1", ID: "att-1"},
	}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	id, userID, err := flowAttempts.Start(context.Background(), flowengine.CreateAttemptInput{
		ProjectID: "proj-1",
		FlowID:    "flow-1",
	})
	require.NoError(t, err)
	assert.Equal(t, "att-1", id)
	assert.Empty(t, userID, "an attempt without a session carries no user")
	assert.Equal(t, "proj-1", fake.createIn.ProjectID)
	assert.Equal(t, "flow-1", fake.createIn.FlowID)
}

// An attempt for a signed-in session starts with the session's checks. Start
// reports the session's user to the flow only when the flow's definition
// signs in users like them: active, and of its schema (ADR 058 §5).
func TestFlowAuthAttempts_Start_ReportsTheSessionUserOfTheFlowSchema(t *testing.T) {
	const schemaURL = "https://example.com/schemas/human/v1"
	sessionAttempt := func() *domain.AuthAttempt {
		return &domain.AuthAttempt{ProjectID: "proj-1", ID: "att-1", SessionID: new("ses-1"), Checks: []domain.AuthCheck{
			&domain.AuthFactorUser{UserID: "user-1"}, &domain.AuthFactorPassword{},
		}}
	}
	for name, tc := range map[string]struct {
		schemaURL string
		// user is what the active-user read returns; nil for none.
		user *domain.User
		want string
	}{
		"a user of the flow's schema":                 {schemaURL: schemaURL, user: &domain.User{ID: "user-1", SchemaURL: schemaURL}, want: "user-1"},
		"a user of another schema":                    {schemaURL: schemaURL, user: &domain.User{ID: "user-1", SchemaURL: "https://example.com/schemas/employee/v1"}},
		"a user who is no longer active":              {schemaURL: schemaURL},
		"a flow that names no schema asks for no one": {},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			pool.EXPECT().Statements().Return(stmts).AnyTimes()
			if tc.schemaURL != "" {
				if tc.user != nil {
					stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(tc.user, nil)
					stmts.EXPECT().ListUserSchemaRevisionURLs(gomock.Any(), "proj-1", schemaURL).Return([]string{schemaURL}, nil)
				} else {
					stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, new(database.NoRowFoundError))
				}
			}
			flowAttempts := service.NewFlowAuthAttempts(&fakeAuthAttempts{createAttempt: sessionAttempt()}, service.NewPool(pool), nil, nil)

			attemptID, userID, err := flowAttempts.Start(context.Background(), flowengine.CreateAttemptInput{
				ProjectID:     "proj-1",
				SessionID:     new("ses-1"),
				UserSchemaURL: tc.schemaURL,
			})
			require.NoError(t, err)
			assert.Equal(t, "att-1", attemptID)
			assert.Equal(t, tc.want, userID)
		})
	}
}

// attemptDB answers one read of the attempt att-1 in project proj.
func attemptDB(t *testing.T, attempt *domain.AuthAttempt, readErr error) *service.DB {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(attempt, readErr).Times(1)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	return service.NewPool(pool)
}

func TestFlowAuthAttempts_Usable(t *testing.T) {
	readFailed := errors.New("read failed")
	for _, tc := range []struct {
		name    string
		attempt *domain.AuthAttempt
		readErr error
		wantErr error
		usable  bool
	}{
		{name: "live", attempt: &domain.AuthAttempt{ProjectID: "proj", ID: "att-1", CreatedAt: time.Now(), TimeToLive: new(time.Hour)}, usable: true},
		{name: "expired", attempt: &domain.AuthAttempt{ProjectID: "proj", ID: "att-1", CreatedAt: time.Now().Add(-time.Hour), TimeToLive: new(time.Minute)}},
		{name: "handed off", attempt: &domain.AuthAttempt{ProjectID: "proj", ID: "att-1", HandoffToken: &domain.HandoffToken{}}},
		{name: "deleted", readErr: domain.ErrAuthAttemptNotFound()},
		{name: "read fails", readErr: readFailed, wantErr: readFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flowAttempts := service.NewFlowAuthAttempts(&fakeAuthAttempts{}, attemptDB(t, tc.attempt, tc.readErr), nil, nil)

			usable, err := flowAttempts.Usable(t.Context(), "proj", "att-1")
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.usable, usable)
		})
	}
}

// The enrollment waits for a passkey check only for a user who signed in
// during the attempt, has a passkey and has no passkey check with user
// verification in it. The passkeys of a user the attempt only identified are
// not read.
func TestFlowAuthAttempts_PasskeyEnrollmentNeedsPasskeyCheck(t *testing.T) {
	now := time.Now()
	verified := func(factor domain.AuthFactor) domain.AuthCheck {
		factor.SetLastVerifiedAt(now)
		return factor
	}
	user := &domain.AuthFactorUser{UserID: "user-1"}
	existing := []*domain.UserPasskey{{ProjectID: "proj", UserID: "user-1", CredentialID: "ZXhpc3Rpbmc"}}
	for _, tc := range []struct {
		name     string
		checks   []domain.AuthCheck
		passkeys []*domain.UserPasskey
		readsKey bool
		want     bool
	}{
		{name: "no user"},
		{name: "identified only", checks: []domain.AuthCheck{user}},
		{name: "password, user with a passkey", checks: []domain.AuthCheck{user, verified(&domain.AuthFactorPassword{})}, passkeys: existing, readsKey: true, want: true},
		{name: "password, user without a passkey", checks: []domain.AuthCheck{user, verified(&domain.AuthFactorPassword{})}, readsKey: true},
		{name: "user verified passkey", checks: []domain.AuthCheck{user, verified(&domain.AuthFactorPasskey{UserID: "user-1", UserVerified: true})}, passkeys: existing, readsKey: true},
		// A trip to the provider could not end in an enrollment for a user who
		// has a passkey, so the step does not offer the registration.
		{name: "external sign-in that is not recent, user with a passkey", checks: []domain.AuthCheck{user, verified(&domain.AuthFactorSSO{LinkID: "l"})}, passkeys: existing, readsKey: true, want: true},
		{name: "external sign-in that is not recent, user without a passkey", checks: []domain.AuthCheck{user, verified(&domain.AuthFactorSSO{LinkID: "l"})}, readsKey: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			pool.EXPECT().Statements().Return(stmts).AnyTimes()
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
				Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1", Checks: tc.checks}, nil)
			if tc.readsKey {
				expectListUserPasskeys(stmts, tc.passkeys)
			}
			flowAttempts := service.NewFlowAuthAttempts(&fakeAuthAttempts{}, service.NewPool(pool), nil, nil)

			needsCheck, err := flowAttempts.PasskeyEnrollmentNeedsPasskeyCheck(t.Context(), "proj", "att-1")
			require.NoError(t, err)
			assert.Equal(t, tc.want, needsCheck)
		})
	}
}

// An attempt deleted under a running flow, by a passkey removal or a password
// change, restarts the flow when a step that offers passkey_register renders.
func TestFlowAuthAttempts_PasskeyEnrollmentNeedsPasskeyCheck_DeletedAttemptRestarts(t *testing.T) {
	flowAttempts := service.NewFlowAuthAttempts(&fakeAuthAttempts{}, attemptDB(t, nil, domain.ErrAuthAttemptNotFound()), nil, nil)

	_, err := flowAttempts.PasskeyEnrollmentNeedsPasskeyCheck(t.Context(), "proj", "att-1")
	require.ErrorIs(t, err, domain.ErrFlowRestartRequired())
}

func TestFlowAuthAttempts_SubmitIdentifier_HappyPath(t *testing.T) {
	fake := &fakeAuthAttempts{
		issueAttempt:  attemptWithUserChallenge("ch-user"),
		verifyAttempt: attemptWithUserFactor("ch-user", "user-1"),
	}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	userID, err := flowAttempts.SubmitIdentifier(context.Background(), flowengine.SubmitIdentifierInput{
		ProjectID:     "proj-1",
		AttemptID:     "att-1",
		AttributeName: "email",
		Value:         "alice@example.com",
		UserSchemaURL: "sch_human",
	})
	require.NoError(t, err)
	assert.Equal(t, "user-1", userID)

	assert.Equal(t, "proj-1", fake.issueIn.ProjectID)
	assert.Equal(t, "att-1", fake.issueIn.AttemptID)
	assert.IsType(t, service.UserChallenge{}, fake.issueIn.Challenge, "expected a UserChallenge")

	require.Equal(t, "ch-user", fake.verifyIn.ChallengeID)
	require.IsType(t, service.UserProof{}, fake.verifyIn.Proof, "expected a UserProof")
	proof := fake.verifyIn.Proof.(service.UserProof)
	assert.Equal(t, "email", proof.AttributeName)
	assert.Equal(t, "alice@example.com", proof.LoginName)
	assert.Equal(t, "sch_human", proof.UserSchemaURL)
}

func TestFlowAuthAttempts_SubmitIdentifier_ProofRejectedSurfaces(t *testing.T) {
	fake := &fakeAuthAttempts{
		issueAttempt: attemptWithUserChallenge("ch-user"),
		verifyErr:    domain.ErrAuthAttemptProofRejected(errors.New("no such user")),
	}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	_, err := flowAttempts.SubmitIdentifier(context.Background(), flowengine.SubmitIdentifierInput{
		ProjectID:     "proj-1",
		AttemptID:     "att-1",
		AttributeName: "email",
		Value:         "ghost@example.com",
	})
	assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
}

func TestFlowAuthAttempts_SubmitPassword_HappyPath(t *testing.T) {
	fake := &fakeAuthAttempts{
		issueAttempt:  attemptWithPasswordChallenge("ch-pw"),
		verifyAttempt: &domain.AuthAttempt{},
	}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	err := flowAttempts.SubmitPassword(context.Background(), flowengine.SubmitPasswordInput{
		ProjectID: "proj-1",
		AttemptID: "att-1",
		Plain:     "correct-horse-battery-staple",
	})
	require.NoError(t, err)

	assert.IsType(t, service.PasswordChallenge{}, fake.issueIn.Challenge, "expected a PasswordChallenge")

	require.Equal(t, "ch-pw", fake.verifyIn.ChallengeID)
	require.IsType(t, service.PasswordProof{}, fake.verifyIn.Proof, "expected a PasswordProof")
	proof := fake.verifyIn.Proof.(service.PasswordProof)
	assert.Equal(t, "correct-horse-battery-staple", proof.Password)
}

func TestFlowAuthAttempts_SubmitPassword_ProofRejectedSurfaces(t *testing.T) {
	fake := &fakeAuthAttempts{
		issueAttempt: attemptWithPasswordChallenge("ch-pw"),
		verifyErr:    domain.ErrAuthAttemptProofRejected(errors.New("hash mismatch")),
	}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	err := flowAttempts.SubmitPassword(context.Background(), flowengine.SubmitPasswordInput{
		ProjectID: "proj-1",
		AttemptID: "att-1",
		Plain:     "wrong-password",
	})
	assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
}

// recordingSignupProtection records what each Consume spends.
type recordingSignupProtection struct {
	stubSignupProtection
	consumed []string
	state    *flowengine.State
}

func (r *recordingSignupProtection) Consume(_ context.Context, state *flowengine.State, proof string) error {
	r.consumed = append(r.consumed, proof)
	r.state = state
	return r.err
}

// submitRegistration runs a passkey registration through FlowAuthAttempts and
// returns the create-user factory it handed the attempt service, which calls
// it only for a provisional ceremony.
func submitRegistration(t *testing.T, protection service.SignupProtection, in flowengine.VerifyChallengeInput) func(context.Context, string) ([]service.UserAction, error) {
	t.Helper()
	fake := &fakeAuthAttempts{verifyAttempt: &domain.AuthAttempt{}}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, protection)
	userID, err := flowAttempts.VerifyChallenge(t.Context(), in)
	require.NoError(t, err)
	require.Empty(t, userID, "a registration's user is the one bound at issue")
	require.Equal(t, "ch-reg", fake.verifyIn.ChallengeID)
	proof, ok := fake.verifyIn.Proof.(service.PasskeyRegistrationProof)
	require.True(t, ok, "expected a PasskeyRegistrationProof")
	require.NotNil(t, proof.CreateUser)
	return proof.CreateUser
}

func registrationInput(state *flowengine.State) flowengine.VerifyChallengeInput {
	return flowengine.VerifyChallengeInput{
		ProjectID:   "proj-1",
		AttemptID:   "att-1",
		Check:       domain.AuthCheckTypePasskeyRegistration,
		ChallengeID: "ch-reg",
		Proof:       []byte(`{}`),
		SignUp: &flowengine.ChallengeSignUp{
			UserSchemaURL:  "sch_human",
			UserAttributes: map[string]any{"email": "alice@example.com"},
			State:          state,
			GateProofs:     map[string]string{domain.SignupGate: "proof-1"},
		},
	}
}

// A passkey registration that creates its user is a sign-up: the user is
// built only after the flow's proof is spent.
func TestFlowAuthAttempts_VerifyPasskeyRegistration_SpendsTheSignupProof(t *testing.T) {
	state := &flowengine.State{ID: "flow-1", ProjectID: "proj-1"}
	protection := &recordingSignupProtection{}
	createUser := submitRegistration(t, protection, registrationInput(state))
	assert.Empty(t, protection.consumed, "verification decides whether the ceremony creates a user")

	actions, err := createUser(t.Context(), "user_minted")
	require.NoError(t, err)
	assert.Len(t, actions, 1)
	assert.Equal(t, []string{"proof-1"}, protection.consumed)
	assert.Same(t, state, protection.state, "the proof is bound to the flow it was issued for")
}

func TestFlowAuthAttempts_VerifyPasskeyRegistration_RefusedProofBuildsNoUser(t *testing.T) {
	protection := &recordingSignupProtection{err: domain.ErrFlowProofInvalid()}
	createUser := submitRegistration(t, protection, registrationInput(&flowengine.State{ID: "flow-1", ProjectID: "proj-1"}))

	actions, err := createUser(t.Context(), "user_minted")
	require.ErrorIs(t, err, domain.ErrFlowProofInvalid())
	assert.Empty(t, actions)
}

func TestFlowAuthAttempts_VerifyPasskeyRegistration_NeedsItsFlow(t *testing.T) {
	for name, state := range map[string]*flowengine.State{
		"no flow":         nil,
		"another project": {ID: "flow-1", ProjectID: "proj-2"},
	} {
		t.Run(name, func(t *testing.T) {
			protection := &recordingSignupProtection{}
			createUser := submitRegistration(t, protection, registrationInput(state))
			_, err := createUser(t.Context(), "user_minted")
			require.ErrorIs(t, err, domain.ErrFlowIntegrity())
			assert.Empty(t, protection.consumed)
		})
	}
	t.Run("no sign-up", func(t *testing.T) {
		protection := &recordingSignupProtection{}
		in := registrationInput(&flowengine.State{ID: "flow-1", ProjectID: "proj-1"})
		in.SignUp = nil
		createUser := submitRegistration(t, protection, in)
		_, err := createUser(t.Context(), "user_minted")
		require.ErrorIs(t, err, domain.ErrFlowIntegrity())
		assert.Empty(t, protection.consumed)
	})
}

// A passkey sign-in is issued as a PasskeyChallenge carrying the relying
// party, and answers with the request options the browser signs.
func TestFlowAuthAttempts_IssueChallenge_Passkey(t *testing.T) {
	attempt := &domain.AuthAttempt{}
	attempt.SetPasskeyChallenge(&domain.PasskeyChallenge{Challenge: "Y2hhbGxlbmdl"}).SetID("ch-pk")
	fake := &fakeAuthAttempts{issueAttempt: attempt}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	out, err := flowAttempts.IssueChallenge(t.Context(), flowengine.IssueChallengeInput{
		ProjectID: "proj-1",
		AttemptID: "att-1",
		Params: flowengine.PasskeyChallengeParams{
			RPID:             "example.com",
			RPOrigins:        []string{"https://example.com"},
			UserVerification: "preferred",
			UserSchemaURL:    "sch-1",
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "ch-pk", out.ChallengeID)
	assert.Empty(t, out.UserID)
	assert.JSONEq(t, `{"challenge":"Y2hhbGxlbmdl"}`, string(out.Options), "the options are built from the stored challenge")

	assert.Equal(t, "att-1", fake.issueIn.AttemptID)
	challenge, ok := fake.issueIn.Challenge.(service.PasskeyChallenge)
	require.True(t, ok, "expected a PasskeyChallenge")
	assert.Equal(t, "example.com", challenge.RPID)
	assert.Equal(t, "preferred", challenge.UserVerification)
	assert.Equal(t, "sch-1", challenge.UserSchemaURL)
	require.Len(t, challenge.RPOrigins, 1)
	assert.Equal(t, "https://example.com", challenge.RPOrigins[0].String())
}

// A passkey registration is issued as a PasskeyRegistrationChallenge, and
// answers with the user handle the challenge is bound to.
func TestFlowAuthAttempts_IssueChallenge_PasskeyRegistration(t *testing.T) {
	attempt := &domain.AuthAttempt{}
	attempt.SetPasskeyRegistrationChallenge(&domain.PasskeyRegistrationChallenge{
		Challenge: "Y2hhbGxlbmdl",
		RPID:      "example.com",
		UserID:    "user_minted",
		Username:  "alice@example.com",
	}, true).SetID("ch-reg")
	fake := &fakeAuthAttempts{issueAttempt: attempt}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	out, err := flowAttempts.IssueChallenge(t.Context(), flowengine.IssueChallengeInput{
		ProjectID: "proj-1",
		AttemptID: "att-1",
		Params: flowengine.PasskeyRegistrationChallengeParams{
			Username:    "alice@example.com",
			DisplayName: "alice@example.com",
			RPID:        "example.com",
			RPOrigins:   []string{"https://example.com"},
		},
		SSOReauthFollows: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "ch-reg", out.ChallengeID)
	assert.Equal(t, "user_minted", out.UserID)
	assert.NotEmpty(t, out.Options)

	challenge, ok := fake.issueIn.Challenge.(service.PasskeyRegistrationChallenge)
	require.True(t, ok, "expected a PasskeyRegistrationChallenge")
	assert.Empty(t, challenge.UserID)
	assert.Equal(t, "alice@example.com", challenge.Username)
	assert.Equal(t, "example.com", challenge.RPID)
	assert.True(t, challenge.SSOReauthFollows)
}

// A flow enrolls no passkey for the root account: configuration manages its
// credentials (ADR 098 §2).
func TestFlowAuthAttempts_IssueChallenge_PasskeyRegistrationRefusesRoot(t *testing.T) {
	attempt := &domain.AuthAttempt{}
	attempt.SetPasskeyRegistrationChallenge(&domain.PasskeyRegistrationChallenge{
		Challenge: "Y2hhbGxlbmdl",
		RPID:      "example.com",
		UserID:    "user_root",
		Username:  "root@example.com",
	}, true).SetID("ch-reg")
	fake := &fakeAuthAttempts{issueAttempt: attempt}
	flowAttempts := service.FlowAuthAttemptsWithRoot(service.NewFlowAuthAttempts(fake, nil, nil, nil),
		domain.RootAccount{ProjectID: "proj-1", UserID: "user_root"})

	_, err := flowAttempts.IssueChallenge(t.Context(), flowengine.IssueChallengeInput{
		ProjectID: "proj-1",
		AttemptID: "att-1",
		Params: flowengine.PasskeyRegistrationChallengeParams{
			UserID:    "user_root",
			RPID:      "example.com",
			RPOrigins: []string{"https://example.com"},
		},
	})
	require.ErrorIs(t, err, domain.ErrUserRootProtected())
}

// A passkey sign-in's proof is verified as an assertion, and the user it
// authenticated comes back.
func TestFlowAuthAttempts_VerifyChallenge_Passkey(t *testing.T) {
	fake := &fakeAuthAttempts{verifyAttempt: attemptWithUserFactor("ch-user", "user-1")}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	userID, err := flowAttempts.VerifyChallenge(t.Context(), flowengine.VerifyChallengeInput{
		ProjectID:   "proj-1",
		AttemptID:   "att-1",
		Check:       domain.AuthCheckTypePasskey,
		ChallengeID: "ch-pk",
		Proof:       []byte(`{"id":"x"}`),
	})
	require.NoError(t, err)
	assert.Equal(t, "user-1", userID)
	assert.Equal(t, "ch-pk", fake.verifyIn.ChallengeID)
	assert.Equal(t, service.PasskeyProof{AssertionResponse: []byte(`{"id":"x"}`)}, fake.verifyIn.Proof)
}

func TestFlowAuthAttempts_VerifyChallenge_RejectionSurfaces(t *testing.T) {
	fake := &fakeAuthAttempts{verifyErr: domain.ErrAuthAttemptProofRejected(errors.New("bad signature"))}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	_, err := flowAttempts.VerifyChallenge(t.Context(), flowengine.VerifyChallengeInput{
		Check:       domain.AuthCheckTypePasskey,
		ChallengeID: "ch-pk",
	})
	assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
}

// A check without a two-phase ceremony reaches neither leg of the attempt
// service.
func TestFlowAuthAttempts_UnsupportedChallenge(t *testing.T) {
	fake := &fakeAuthAttempts{}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	_, err := flowAttempts.IssueChallenge(t.Context(), flowengine.IssueChallengeInput{})
	require.Error(t, err)
	_, err = flowAttempts.VerifyChallenge(t.Context(), flowengine.VerifyChallengeInput{Check: domain.AuthCheckTypePassword})
	require.Error(t, err)
	assert.Nil(t, fake.issueIn.Challenge)
	assert.Nil(t, fake.verifyIn.Proof)
}

// The consent step is asked only of an attempt a handoff would accept, so an
// attempt the authentication policy denies is not completed.
func TestFlowAuthAttempts_Completed(t *testing.T) {
	for name, tc := range map[string]struct {
		readErr           error
		wantErr           error
		requirementsUnmet bool
		want              bool
	}{
		"a verified password":                   {want: true},
		"a verified password the policy denies": {requirementsUnmet: true},
		"a deleted attempt":                     {readErr: domain.ErrAuthAttemptNotFound(), wantErr: domain.ErrFlowRestartRequired()},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj-1", "att-1").
				Return(&domain.AuthAttempt{Checks: []domain.AuthCheck{&domain.AuthFactorPassword{}}}, tc.readErr)
			pool := servicemocks.NewMockPool(ctrl)
			pool.EXPECT().Statements().Return(stmts)
			fake := &fakeAuthAttempts{requirementsUnmet: tc.requirementsUnmet}
			flowAttempts := service.NewFlowAuthAttempts(fake, pool, nil, nil)

			got, err := flowAttempts.Completed(t.Context(), "proj-1", "att-1")

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.False(t, fake.refusing, "a read of the state records no denial")
		})
	}
}

func attemptWithHandoff(t *testing.T, handedOffAt time.Time) *domain.AuthAttempt {
	t.Helper()
	// A completed attempt carries a verified credential-class factor; the bare
	// identifier never completes one (see domain.AuthAttempt.IsCompleted).
	att := &domain.AuthAttempt{Checks: []domain.AuthCheck{domain.SetAuthFactorPassword(time.Now())}}
	require.NoError(t, att.PrepareHandoff())
	att.HandedOffAt = &handedOffAt
	return att
}

func TestFlowAuthAttempts_Handoff_HappyPath(t *testing.T) {
	handedOffAt := time.Unix(1700000000, 0).UTC()
	attempt := attemptWithHandoff(t, handedOffAt)
	fake := &fakeAuthAttempts{handoffAttempt: attempt}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	out, err := flowAttempts.Handoff(context.Background(), flowengine.HandoffInput{
		ProjectID: "proj-1",
		AttemptID: "att-1",
	})
	require.NoError(t, err)
	assert.Equal(t, attempt.HandoffToken.Plain(), out.Token)
	assert.Equal(t, attempt.HandoffToken.ExpiresAt(&handedOffAt), out.ExpiresAt)
	assert.Equal(t, "proj-1", fake.handoffIn.ProjectID)
	assert.Equal(t, "att-1", fake.handoffIn.AttemptID)
}

func TestFlowAuthAttempts_Handoff_NilTokenIsError(t *testing.T) {
	fake := &fakeAuthAttempts{handoffAttempt: &domain.AuthAttempt{}}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	_, err := flowAttempts.Handoff(context.Background(), flowengine.HandoffInput{
		ProjectID: "proj-1",
		AttemptID: "att-1",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "handoff token missing")
}

func TestFlowAuthAttempts_Handoff_PropagatesServiceError(t *testing.T) {
	fake := &fakeAuthAttempts{handoffErr: errors.New("boom")}
	flowAttempts := service.NewFlowAuthAttempts(fake, nil, nil, nil)

	_, err := flowAttempts.Handoff(context.Background(), flowengine.HandoffInput{
		ProjectID: "proj-1",
		AttemptID: "att-1",
	})
	require.EqualError(t, err, "boom")
}

func (f *fakeAuthAttempts) BeginMyPasskeyEnrollment(context.Context, service.BeginMyPasskeyEnrollmentInput) (*service.BeginPasskeyEnrollmentOutput, error) {
	return nil, errors.New("not used by FlowAuthAttempts")
}

func (f *fakeAuthAttempts) FinishMyPasskeyEnrollment(context.Context, service.FinishMyPasskeyEnrollmentInput) (*service.FinishPasskeyEnrollmentOutput, error) {
	return nil, errors.New("not used by FlowAuthAttempts")
}
