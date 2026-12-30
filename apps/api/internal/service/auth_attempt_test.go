package service_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto"
	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func expectListUserPasskeys(stmts *mocks.MockAllStatements, keys []*domain.UserPasskey) {
	stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{Items: keys}, nil)
}

const (
	passkeyRPID   = "example.com"
	passkeyOrigin = "https://example.com"
	passkeyUserID = "user-1"
)

// passkeyFixture wires a virtual authenticator and its matching stored passkey so service
// tests can drive a real challenge -> signed assertion -> verify round-trip.
type passkeyFixture struct {
	rp      virtualwebauthn.RelyingParty
	auth    virtualwebauthn.Authenticator
	cred    virtualwebauthn.Credential
	passkey *domain.UserPasskey
	origins []url.URL
}

func newPasskeyFixture(t *testing.T) passkeyFixture {
	t.Helper()
	return newPasskeyFixtureFor(t, passkeyUserID)
}

// newPasskeyFixtureFor is [newPasskeyFixture] for a passkey of another user.
func newPasskeyFixtureFor(t *testing.T, userID string) passkeyFixture {
	t.Helper()

	rp := virtualwebauthn.RelyingParty{ID: passkeyRPID, Name: "Example", Origin: passkeyOrigin}
	auth := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{
		UserHandle: []byte(userID),
	})
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	cred.Counter = 1
	auth.AddCredential(cred)

	origin, err := url.Parse(passkeyOrigin)
	require.NoError(t, err)

	return passkeyFixture{
		rp:   rp,
		auth: auth,
		cred: cred,
		passkey: &domain.UserPasskey{
			ProjectID:    "proj",
			UserID:       userID,
			CredentialID: string(cred.ID),
			PublicKey:    cred.Key.AttestationData(),
			AAGUID:       auth.Aaguid[:],
		},
		origins: []url.URL{*origin},
	}
}

// challengeAttempt returns an attempt carrying a verified user factor and an issued passkey
// challenge with the given ID, plus the signed assertion bytes for that challenge.
func (f passkeyFixture) challengeAttempt(t *testing.T, challengeID string) (*domain.AuthAttempt, []byte) {
	t.Helper()

	challenge, err := domain.CreatePasskeyChallenge(passkeyUserID, []*domain.UserPasskey{f.passkey}, "preferred", passkeyRPID, f.origins)
	require.NoError(t, err)
	check := domain.SetAuthChallengePasskey(challengeID, time.Now(), time.Time{}, 0)
	check.PasskeyChallenge = challenge

	attempt := &domain.AuthAttempt{
		ProjectID: "proj",
		ID:        "att-1",
		Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}, check},
	}

	rawChallenge, err := base64.RawURLEncoding.DecodeString(challenge.Challenge)
	require.NoError(t, err)
	allowed := make([]string, 0, len(challenge.AllowedCredentialIDs))
	for _, id := range challenge.AllowedCredentialIDs {
		allowed = append(allowed, base64.RawURLEncoding.EncodeToString(id))
	}
	assertion := virtualwebauthn.CreateAssertionResponse(f.rp, f.auth, f.cred, virtualwebauthn.AssertionOptions{
		Challenge:        rawChallenge,
		RelyingPartyID:   challenge.RPID,
		AllowCredentials: allowed,
	})
	return attempt, []byte(assertion)
}

// discoverableChallengeAttempt returns an attempt that identified
// identifiedUserID but has no completed check, carrying a passkey challenge
// that lists no credentials, plus this fixture's signed assertion for it.
func (f passkeyFixture) discoverableChallengeAttempt(t *testing.T, challengeID, identifiedUserID string) (*domain.AuthAttempt, []byte) {
	t.Helper()

	challenge, err := domain.CreatePasskeyChallenge("", nil, "preferred", passkeyRPID, f.origins)
	require.NoError(t, err)
	require.False(t, challenge.IsIdentified())
	check := domain.SetAuthChallengePasskey(challengeID, time.Now(), time.Time{}, 0)
	check.PasskeyChallenge = challenge

	attempt := &domain.AuthAttempt{
		ProjectID: "proj",
		ID:        "att-1",
		Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: identifiedUserID}, check},
	}

	rawChallenge, err := base64.RawURLEncoding.DecodeString(challenge.Challenge)
	require.NoError(t, err)
	assertion := virtualwebauthn.CreateAssertionResponse(f.rp, f.auth, f.cred, virtualwebauthn.AssertionOptions{
		Challenge:      rawChallenge,
		RelyingPartyID: challenge.RPID,
	})
	return attempt, []byte(assertion)
}

func newAuthAttemptSvc(
	ctrl *gomock.Controller,
	stmts *mocks.MockAllStatements,
	sessions service.SessionResolver,
	users service.UserLookup,
) service.AuthAttemptService {
	return newAuthAttemptSvcWithHashers(ctrl, stmts, sessions, users, nil, nil)
}

func newAuthAttemptSvcWithHashers(
	ctrl *gomock.Controller,
	stmts *mocks.MockAllStatements,
	sessions service.SessionResolver,
	users service.UserLookup,
	hashers service.ProjectHasherResolver,
	defaultVerifier crypto.HashVerifier,
) service.AuthAttemptService {
	pool := mocks.NewMockPool(ctrl)
	statementer := mocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().
		Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).
		AnyTimes()
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	// The gate the server wires: the policy service resolves the revision the
	// release in the context pins, through the same statements.
	db := service.NewPool(pool)
	engine, err := policy.New()
	if err != nil {
		ctrl.T.Fatalf("policy engine: %v", err)
	}
	requirements, err := service.NewAuthenticationPolicy(service.NewPolicyGates(engine, service.NewPolicyService(db, engine), nil), domain.OperationAuthAttemptHandOff)
	if err != nil {
		ctrl.T.Fatalf("authentication policy: %v", err)
	}
	return service.NewAuthAttemptService(db, sessions, users, service.StatementsUserRefResolver{Pool: db}, hashers, defaultVerifier, requirements)
}

func TestAuthAttemptService_Create(t *testing.T) {
	sessionID := "sess-1"
	createErr := errors.New("create failed")
	unexpectedSessionErr := errors.New("session lookup failed")

	t.Run("creates attempt without session", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		sessions := mocks.NewMockSessionResolver(ctrl)

		var created *domain.AuthAttempt
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().CreateAuthAttempt(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a *domain.AuthAttempt) error {
			created = a
			return nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, sessions, nil)
		got, err := svc.Create(t.Context(), service.CreateAuthAttemptInput{
			ProjectID:      "proj",
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypeUser},
		})

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Same(t, got, created, "Create must persist and return the same attempt instance")
	})

	t.Run("seals deployment and release from input", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		var created *domain.AuthAttempt
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().CreateAuthAttempt(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a *domain.AuthAttempt) error {
			created = a
			return nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, mocks.NewMockSessionResolver(ctrl), nil)
		got, err := svc.Create(t.Context(), service.CreateAuthAttemptInput{
			ProjectID:      "proj",
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypeUser},
			DeploymentID:   "dep_1",
			ReleaseID:      "rel_1",
		})
		require.NoError(t, err)
		require.Equal(t, "dep_1", got.DeploymentID)
		require.Equal(t, "rel_1", got.ReleaseID)
		require.Equal(t, "dep_1", created.DeploymentID)
		require.Equal(t, "rel_1", created.ReleaseID)
	})

	t.Run("seals deployment and release from runtime context", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		var created *domain.AuthAttempt
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().CreateAuthAttempt(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a *domain.AuthAttempt) error {
			created = a
			return nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, mocks.NewMockSessionResolver(ctrl), nil)
		ctx := service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{
			Deployment: &domain.Deployment{ID: "dep_ctx"},
			Release:    &domain.Release{ID: "rel_ctx"},
		})
		got, err := svc.Create(ctx, service.CreateAuthAttemptInput{
			ProjectID:      "proj",
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypeUser},
			FlowID:         "flow_ctx",
		})
		require.NoError(t, err)
		require.Equal(t, "flow_ctx", created.FlowID, "the stored attempt names its flow")
		require.Equal(t, "dep_ctx", got.DeploymentID)
		require.Equal(t, "rel_ctx", got.ReleaseID)
		require.Equal(t, "dep_ctx", created.DeploymentID)
		require.Equal(t, "rel_ctx", created.ReleaseID)
	})

	t.Run("copies flow_id from actor slot onto the event", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().CreateAuthAttempt(gomock.Any(), gomock.Any()).Return(nil)
		var gotEvent *domain.Event
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			gotEvent = ev
			return nil
		})
		pool := mocks.NewMockPool(ctrl)
		statementer := mocks.NewMockStatementer[service.AllStatements](ctrl)
		pool.EXPECT().Statements().Return(stmts).AnyTimes()
		pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
				return fn(ctx, statementer)
			},
		)
		statementer.EXPECT().Statements().Return(stmts).AnyTimes()
		svc := service.NewAuthAttemptService(service.NewPool(pool), nil, nil, nil, nil, nil, nil)

		ctx := audit.WithActorSlot(t.Context())
		audit.BindPublicRequest(ctx, "proj", "flow_1", "sess_1")
		_, err := svc.Create(ctx, service.CreateAuthAttemptInput{
			ProjectID:      "proj",
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypeUser},
		})
		require.NoError(t, err)
		require.NotNil(t, gotEvent)
		require.NotNil(t, gotEvent.FlowID)
		assert.Equal(t, "flow_1", *gotEvent.FlowID)
		require.NotNil(t, gotEvent.SessionID)
		assert.Equal(t, "sess_1", *gotEvent.SessionID)
		assert.Equal(t, domain.EventTypeAuthAttemptCreated, gotEvent.EventType)
	})

	t.Run("copies session factors for step-up", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		sessions := mocks.NewMockSessionResolver(ctrl)

		sessions.EXPECT().Get(gomock.Any(), "proj", sessionID).
			Return(&domain.Session{Factors: []domain.AuthFactor{&domain.AuthFactorUser{UserID: "user-1"}}}, nil)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().CreateAuthAttempt(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *domain.AuthAttempt) error { return nil })

		svc := newAuthAttemptSvc(ctrl, stmts, sessions, nil)
		got, err := svc.Create(t.Context(), service.CreateAuthAttemptInput{
			ProjectID:      "proj",
			SessionID:      &sessionID,
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		})

		require.NoError(t, err)
		require.NotNil(t, got.SessionID)
		assert.Equal(t, sessionID, *got.SessionID)
		_, ok := got.FactorByType(domain.AuthCheckTypeUser)
		assert.True(t, ok, "expected copied user factor from session")
	})

	t.Run("maps session not found to invalid request", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		sessions := mocks.NewMockSessionResolver(ctrl)

		sessions.EXPECT().Get(gomock.Any(), "proj", sessionID).
			Return(nil, domain.ErrSessionNotFound())

		svc := newAuthAttemptSvc(ctrl, mocks.NewMockAllStatements(ctrl), sessions, nil)
		got, err := svc.Create(t.Context(), service.CreateAuthAttemptInput{
			ProjectID:      "proj",
			SessionID:      &sessionID,
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptInvalidRequest())
	})

	t.Run("maps create repository failure to internal error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().CreateAuthAttempt(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *domain.AuthAttempt) error { return createErr })

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.Create(t.Context(), service.CreateAuthAttemptInput{
			ProjectID:      "proj",
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypeUser},
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrInternal(nil))
	})

	t.Run("maps unexpected session error to internal", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		sessions := mocks.NewMockSessionResolver(ctrl)

		sessions.EXPECT().Get(gomock.Any(), "proj", sessionID).
			Return(nil, unexpectedSessionErr)

		svc := newAuthAttemptSvc(ctrl, mocks.NewMockAllStatements(ctrl), sessions, nil)
		got, err := svc.Create(t.Context(), service.CreateAuthAttemptInput{
			ProjectID:      "proj",
			SessionID:      &sessionID,
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrInternal(nil))
	})
}

func TestAuthAttemptService_GetByID(t *testing.T) {
	attempt := &domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}
	repoErr := errors.New("repo get failed")

	t.Run("returns repository attempt", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, projectID, id string) (*domain.AuthAttempt, error) {
			assert.Equal(t, "proj", projectID)
			assert.Equal(t, "att-1", id)
			return attempt, nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.GetByID(t.Context(), "proj", "att-1")

		require.NoError(t, err)
		assert.Same(t, attempt, got)
	})

	t.Run("propagates repository auth attempt not found error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return nil, domain.ErrAuthAttemptNotFound()
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.GetByID(t.Context(), "proj", "att-1")

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
	})

	t.Run("maps repository error to internal error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return nil, repoErr
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.GetByID(t.Context(), "proj", "att-1")

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrInternal(repoErr))
	})
}

type unsupportedChallenge struct{}

func (unsupportedChallenge) ChallengeCheckType() domain.AuthCheckType {
	return domain.AuthCheckTypeUnspecified
}

func TestAuthAttemptService_IssueChallenge(t *testing.T) {
	repoErr := errors.New("set challenge failed")

	t.Run("issues user challenge", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		attempt := &domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}
		var setChallenge domain.AuthChallenge
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return attempt, nil
		})
		stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, c domain.AuthChallenge) error {
			setChallenge = c
			return nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj", AttemptID: "att-1", Challenge: service.UserChallenge{},
		})

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.IsType(t, &domain.AuthChallengeUser{}, setChallenge)
	})

	t.Run("issues password challenge when user factor exists", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		attempt := &domain.AuthAttempt{
			ProjectID: "proj",
			ID:        "att-1",
			Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: "user-1"}},
		}
		var setChallenge domain.AuthChallenge
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return attempt, nil
		})
		stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, c domain.AuthChallenge) error {
			setChallenge = c
			return nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj", AttemptID: "att-1", Challenge: service.PasswordChallenge{},
		})

		require.NoError(t, err)
		assert.IsType(t, &domain.AuthChallengePassword{}, setChallenge)
		assert.Same(t, attempt, got, "IssueChallenge must return loaded attempt")
	})

	t.Run("returns invalid request for unsupported challenge type", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		attempt := &domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return attempt, nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj", AttemptID: "att-1", Challenge: unsupportedChallenge{},
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptInvalidRequest())
	})

	t.Run("propagates set challenge error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		attempt := &domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return attempt, nil
		})
		stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string, domain.AuthChallenge) error {
			return repoErr
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj", AttemptID: "att-1", Challenge: service.UserChallenge{},
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, repoErr)
	})
}

func TestAuthAttemptService_IssueSSOState(t *testing.T) {
	input := service.IssueSSOStateInput{
		ProjectID:            "proj",
		AttemptID:            "att-1",
		ProviderSlug:         "google",
		ConnectionRevisionID: "idpr_1",
		RedirectURI:          "https://app.example.test/__nextgen/idp/google/callback",
		ReturnTarget:         "https://app.example.test/login",
	}

	t.Run("issues the record with an encrypted pkce verifier", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		encrypter := cryptomock.NewMockEncrypter(ctrl)
		encrypter.EXPECT().Encrypt(gomock.Any()).DoAndReturn(func(plain string) (string, error) { return "enc:" + plain, nil })
		var issued *domain.SSOCallbackCheck
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}, nil)
		stmts.EXPECT().IssueSSOState(gomock.Any(), "proj", "att-1", gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, check *domain.SSOCallbackCheck) error {
			issued = check
			return nil
		})

		withPKCE := input
		withPKCE.PKCEEncrypter = encrypter
		state, err := newAuthAttemptSvc(ctrl, stmts, nil, nil).IssueSSOState(t.Context(), withPKCE)

		require.NoError(t, err)
		require.NotNil(t, issued)
		assert.Same(t, state.Check, issued, "the record handed to storage is the one on the state")
		assert.NotEmpty(t, state.State)
		assert.NotEmpty(t, state.PKCEVerifier)
		assert.Equal(t, domain.HashSecret(state.State), issued.StateHash)
		assert.Equal(t, &domain.SSOStatePayload{
			ProviderSlug:          "google",
			ConnectionRevisionID:  "idpr_1",
			RedirectURI:           "https://app.example.test/__nextgen/idp/google/callback",
			BindingNonceHash:      domain.HashSecret(state.BindingNonce),
			EncryptedPKCEVerifier: "enc:" + state.PKCEVerifier,
			OIDCNonce:             state.OIDCNonce,
			ReturnTarget:          "https://app.example.test/login",
		}, issued.Pending)
	})

	t.Run("mints no verifier without an encrypter", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		var issued *domain.SSOCallbackCheck
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}, nil)
		stmts.EXPECT().IssueSSOState(gomock.Any(), "proj", "att-1", gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, check *domain.SSOCallbackCheck) error {
			issued = check
			return nil
		})

		state, err := newAuthAttemptSvc(ctrl, stmts, nil, nil).IssueSSOState(t.Context(), input)

		require.NoError(t, err)
		assert.Empty(t, state.PKCEVerifier)
		assert.Empty(t, issued.Pending.EncryptedPKCEVerifier)
	})

	// The guard is PrepareChallenge, covered in the domain tests; this
	// shows only that IssueSSOState runs it before minting.
	t.Run("refuses a handed off attempt before minting", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(&domain.AuthAttempt{
			ProjectID: "proj", ID: "att-1", HandoffToken: &domain.HandoffToken{},
		}, nil)

		_, err := newAuthAttemptSvc(ctrl, stmts, nil, nil).IssueSSOState(t.Context(), input)

		require.ErrorIs(t, err, domain.ErrAuthAttemptAlreadyHandedOff())
	})

	t.Run("passes the storage error through", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		issueErr := errors.New("issue failed")
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1"}, nil)
		stmts.EXPECT().IssueSSOState(gomock.Any(), "proj", "att-1", gomock.Any()).Return(issueErr)

		_, err := newAuthAttemptSvc(ctrl, stmts, nil, nil).IssueSSOState(t.Context(), input)

		require.ErrorIs(t, err, issueErr)
	})
}

// The ceremony's outcome is audited with its result, under the SSO check and
// in the attempt's login flow: the provider's redirect carries no flow cookie.
func TestAuthAttemptService_SetSSOCallbackResult(t *testing.T) {
	sessionID := "sess-1"
	check := &domain.SSOCallbackCheck{ID: "chk-1", StateHash: "state-hash", AuthAttemptID: "att-1"}
	tests := []struct {
		name     string
		result   *domain.SSOCallbackResult
		writeErr error
		wantErr  error
		// eventType is passed in and must be emitted unchanged.
		eventType domain.EventType
	}{
		{
			name:      "a failed result emits the given event",
			result:    &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOCancelled},
			eventType: domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			name:      "a successful result emits the given event",
			result:    &domain.SSOCallbackResult{Subject: "sub-1"},
			eventType: domain.EventTypeAuthSSOExchangeSucceeded,
		},
		{
			name:      "a refused write emits nothing",
			result:    &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			writeErr:  domain.ErrSSOStateInvalid(),
			wantErr:   domain.ErrSSOStateInvalid(),
			eventType: domain.EventTypeAuthSSOExchangeFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().SetSSOCallbackResult(gomock.Any(), "proj", "state-hash", tt.result).Return(tt.writeErr)
			var gotEvent *domain.Event
			if tt.writeErr == nil {
				stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1", SessionID: &sessionID, FlowID: "flow_1"}, nil)
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
					gotEvent = ev
					return nil
				})
			}
			pool := mocks.NewMockPool(ctrl)
			statementer := mocks.NewMockStatementer[service.AllStatements](ctrl)
			pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
					return fn(ctx, statementer)
				},
			)
			statementer.EXPECT().Statements().Return(stmts).AnyTimes()
			svc := service.NewAuthAttemptService(service.NewPool(pool), nil, nil, nil, nil, nil, nil)

			ctx := audit.WithActorSlot(t.Context())
			err := svc.SetSSOCallbackResult(ctx, "proj", check, tt.result, tt.eventType)

			correlation := middleware.CorrelationFromContext(ctx)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, correlation.Flow(), "a refused callback joins no flow")
				return
			}
			require.NoError(t, err)
			require.NotNil(t, gotEvent)
			require.NotNil(t, gotEvent.FlowID, "the event joins the attempt's flow")
			assert.Equal(t, "flow_1", *gotEvent.FlowID)
			assert.Equal(t, "flow_1", correlation.Flow(), "the callback's request event joins it too")
			assert.Equal(t, tt.eventType, gotEvent.EventType)
			assert.Equal(t, "proj", gotEvent.ProjectID)
			require.NotNil(t, gotEvent.EntityID)
			assert.Equal(t, "chk-1", *gotEvent.EntityID)
			require.NotNil(t, gotEvent.SessionID)
			assert.Equal(t, sessionID, *gotEvent.SessionID)
			assert.JSONEq(t, `{"check_id":"chk-1","check_type":"SSOCallback","auth_attempt_id":"att-1"}`, string(gotEvent.Payload))
		})
	}
}

func TestAuthAttemptService_VerifyProof(t *testing.T) {
	rejectErr := database.NewNoRowFoundError(nil)
	succeedErr := errors.New("persist succeeded check failed")

	newUserChallengeAttempt := func() *domain.AuthAttempt {
		challenge := domain.SetAuthChallengeUser("ch-1", time.Now(), time.Time{}, 0)
		return &domain.AuthAttempt{
			ProjectID: "proj",
			ID:        "att-1",
			Checks:    []domain.AuthCheck{challenge},
		}
	}

	userProof := service.UserProof{AttributeName: "email", LoginName: "u@example.com", UserSchemaURL: "sch_v2"}
	// lineage is every revision of the bound schema: users keep the revision
	// they were created under while the flow runs on the newest one.
	lineage := []string{"sch_v1", "sch_v2"}
	expectLineage := func(stmts *mocks.MockAllStatements) {
		stmts.EXPECT().ListUserSchemaRevisionURLs(gomock.Any(), "proj", "sch_v2").Return(lineage, nil)
	}

	t.Run("verifies user proof and persists success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		users := mocks.NewMockUserLookup(ctrl)

		var succeededFactor domain.AuthFactor
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return newUserChallengeAttempt(), nil
		})
		stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, factor domain.AuthFactor, _, _ string) error {
			succeededFactor = factor
			return nil
		})
		expectLineage(stmts)
		users.EXPECT().GetByAttributes(gomock.Any(), "proj", gomock.Any(), gomock.Any()).Return(&domain.User{ID: "user-1"}, nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, users)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-1", Proof: userProof,
		})

		require.NoError(t, err)
		require.NotNil(t, got)
		require.IsType(t, &domain.AuthFactorUser{}, succeededFactor, "ChallengeSucceeded factor must be *domain.AuthFactorUser")
		userFactor := succeededFactor.(*domain.AuthFactorUser)
		assert.Equal(t, "user-1", userFactor.UserID)
	})

	t.Run("flow path scopes the lookup to the lineage of the bound schema", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		users := mocks.NewMockUserLookup(ctrl)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return newUserChallengeAttempt(), nil
		})
		stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		expectLineage(stmts)
		users.EXPECT().GetByAttributes(gomock.Any(), "proj", lineage, []domain.Attribute{{Key: "email", Value: "u@example.com"}}).Return(&domain.User{ID: "user-1"}, nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, users)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-1", Proof: userProof,
		})

		require.NoError(t, err)
	})

	t.Run("unknown bound schema is an internal error, not a rejected proof", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		users := mocks.NewMockUserLookup(ctrl)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return newUserChallengeAttempt(), nil
		})
		// No AuthAttemptChallengeFailed: a server-side inconsistency is not a failed check.
		stmts.EXPECT().ListUserSchemaRevisionURLs(gomock.Any(), "proj", "sch_v2").Return(nil, new(database.NoRowFoundError))

		svc := newAuthAttemptSvc(ctrl, stmts, nil, users)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-1", Proof: userProof,
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrInternal(nil))
		assert.NotErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
	})

	t.Run("storage fault on the users read is an internal error, not a rejected proof", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		users := mocks.NewMockUserLookup(ctrl)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return newUserChallengeAttempt(), nil
		})
		// No AuthAttemptChallengeFailed: a fault on the server's side is not a failed check.
		expectLineage(stmts)
		users.EXPECT().GetByAttributes(gomock.Any(), "proj", gomock.Any(), gomock.Any()).Return(nil, errors.New("connection reset"))

		svc := newAuthAttemptSvc(ctrl, stmts, nil, users)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-1", Proof: userProof,
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrInternal(nil))
		assert.NotErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
	})

	t.Run("stale challenge returns error without recording failure", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		users := mocks.NewMockUserLookup(ctrl)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return newUserChallengeAttempt(), nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, users)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: "proj", AttemptID: "att-1", ChallengeID: "different", Proof: userProof,
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptStaleChallenge())
	})

	t.Run("user lookup rejection returns proof rejected and records failure", func(t *testing.T) {
		for _, tt := range []struct {
			name       string
			register   bool
			wantEvents []domain.EventType
		}{
			// A sign-in with an unknown login name is a failed sign-in.
			{name: "sign-in", wantEvents: []domain.EventType{domain.EventTypeAuthCheckFailed}},
			// A sign-up asks whether the login name is free: no match is its
			// answer, so the failure counts for rate limiting and writes no event.
			{name: "sign-up", register: true},
		} {
			t.Run(tt.name, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				users := mocks.NewMockUserLookup(ctrl)

				var failedChallenge domain.AuthChallenge
				stmts := mocks.NewMockAllStatements(ctrl)
				stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
					return newUserChallengeAttempt(), nil
				})
				stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, c domain.AuthChallenge) error {
					failedChallenge = c
					return nil
				})
				var events []domain.EventType
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
					events = append(events, ev.EventType)
					return nil
				}).AnyTimes()
				expectLineage(stmts)
				users.EXPECT().GetByAttributes(gomock.Any(), "proj", gomock.Any(), gomock.Any()).Return(nil, rejectErr)

				proof := userProof
				proof.Register = tt.register
				svc := newAuthAttemptSvc(ctrl, stmts, nil, users)
				got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
					ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-1", Proof: proof,
				})

				assert.Nil(t, got)
				assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(rejectErr))
				assert.IsType(t, &domain.AuthChallengeUser{}, failedChallenge)
				assert.Equal(t, tt.wantEvents, events)
			})
		}
	})

	t.Run("propagates challenge succeeded persistence error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		users := mocks.NewMockUserLookup(ctrl)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return newUserChallengeAttempt(), nil
		})
		// ChallengeFailed must not be called: a persistence failure is not a proof rejection.
		stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string, domain.AuthFactor, string, string) error {
			return succeedErr
		})
		expectLineage(stmts)
		users.EXPECT().GetByAttributes(gomock.Any(), "proj", gomock.Any(), gomock.Any()).Return(&domain.User{ID: "user-1"}, nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, users)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-1", Proof: userProof,
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, succeedErr)
	})
}

func TestAuthAttemptService_VerifyProof_Password(t *testing.T) {
	lookupErr := database.NewNoRowFoundError(nil)

	newPasswordChallengeAttempt := func() *domain.AuthAttempt {
		return &domain.AuthAttempt{
			ProjectID: "proj",
			ID:        "att-1",
			Checks: []domain.AuthCheck{
				&domain.AuthFactorUser{UserID: "user-1"},
				domain.SetAuthChallengePassword("ch-pass", time.Now(), time.Time{}, 0),
			},
		}
	}

	// The password matches in every row, so every row signs in; they differ in
	// whether a new hash is stored.
	successTests := map[string]struct {
		updated   string
		verifyErr error
		storeErr  error
		wantStore bool
	}{
		"a current hash is not rewritten": {},
		"an outdated hash is stored":      {updated: "rehashed", wantStore: true},
		"a failed store still signs in":   {updated: "rehashed", storeErr: errors.New("db down"), wantStore: true},
		"a failed rehash still signs in": {
			verifyErr: fmt.Errorf("%w: too long", crypto.ErrRehashFailed),
		},
	}
	for name, tt := range successTests {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			projectHasher := cryptomock.NewMockPasswordHasher(ctrl)
			hashers := mocks.NewMockProjectHasherResolver(ctrl)
			var succeededFactor domain.AuthFactor
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
				return newPasswordChallengeAttempt(), nil
			})
			password := &domain.UserPassword{
				ProjectID:   "proj",
				UserID:      "user-1",
				EncodedHash: domaintest.Hashed(t, "encoded"),
			}
			stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(password, nil)
			hashers.EXPECT().HasherForProject(gomock.Any(), "proj").Return(projectHasher, nil)
			projectHasher.EXPECT().VerifyAndRehash(gomock.Any(), "encoded", "secret").Return(tt.updated, tt.verifyErr)
			if tt.wantStore {
				stmts.EXPECT().UpdateUserPasswordHash(gomock.Any(), password, domaintest.Hashed(t, tt.updated)).Return(tt.storeErr)
			}
			stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, factor domain.AuthFactor, _, _ string) error {
				succeededFactor = factor
				return nil
			})

			svc := newAuthAttemptSvcWithHashers(ctrl, stmts, nil, nil, hashers, nil)
			got, err := svc.VerifyProof(sampledRequest(t), service.VerifyProofInput{
				ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-pass",
				Proof: service.PasswordProof{Password: "secret"},
			})

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.IsType(t, &domain.AuthFactorPassword{}, succeededFactor)
			span := spanNamed(t, "password.Verify")
			assert.Equal(t, sdktrace.Status{}, span.Status)
			assert.Empty(t, span.Attributes)
		})
	}

	// No UpdateUserPasswordHash expectation: the default's method is the wrong
	// one for the project, so it computes no rehash and nothing is stored.
	t.Run("an unresolvable hasher verifies with the default and stores nothing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defaultVerifier := cryptomock.NewMockHashVerifier(ctrl)
		hashers := mocks.NewMockProjectHasherResolver(ctrl)
		var succeededFactor domain.AuthFactor
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return newPasswordChallengeAttempt(), nil
		})
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(&domain.UserPassword{EncodedHash: domaintest.Hashed(t, "encoded")}, nil)
		hashers.EXPECT().HasherForProject(gomock.Any(), "proj").Return(nil, errors.New("policy unavailable"))
		defaultVerifier.EXPECT().VerifyHash(gomock.Any(), "encoded", "secret").Return(nil)
		stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, factor domain.AuthFactor, _, _ string) error {
			succeededFactor = factor
			return nil
		})

		svc := newAuthAttemptSvcWithHashers(ctrl, stmts, nil, nil, hashers, defaultVerifier)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-pass",
			Proof: service.PasswordProof{Password: "secret"},
		})

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.IsType(t, &domain.AuthFactorPassword{}, succeededFactor)
	})

	t.Run("missing or wrong password returns proof rejected and records failure", func(t *testing.T) {
		for _, tt := range []struct {
			name         string
			expectChecks func(*mocks.MockAllStatements, *cryptomock.MockPasswordHasher)
		}{
			{
				name: "missing",
				expectChecks: func(stmts *mocks.MockAllStatements, hasher *cryptomock.MockPasswordHasher) {
					stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, lookupErr)
					// One hash, so the refusal takes as long as that of a wrong password.
					hasher.EXPECT().Hash(gomock.Any(), "secret").Return("", nil)
				},
			},
			{
				name: "wrong",
				expectChecks: func(stmts *mocks.MockAllStatements, hasher *cryptomock.MockPasswordHasher) {
					stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(&domain.UserPassword{EncodedHash: domaintest.Hashed(t, "encoded")}, nil)
					hasher.EXPECT().VerifyAndRehash(gomock.Any(), "encoded", "secret").Return("", crypto.ErrHashMismatch)
				},
			},
		} {
			t.Run(tt.name, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				var (
					failedChallenge domain.AuthChallenge
					events          []domain.EventType
				)
				stmts := mocks.NewMockAllStatements(ctrl)
				stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(newPasswordChallengeAttempt(), nil)
				stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, c domain.AuthChallenge) error {
					failedChallenge = c
					return nil
				})
				// Registered before the service's catch-all InsertEvent so it sees every event.
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
					events = append(events, ev.EventType)
					return nil
				}).AnyTimes()
				hasher := cryptomock.NewMockPasswordHasher(ctrl)
				tt.expectChecks(stmts, hasher)

				svc := newAuthAttemptSvcWithHashers(ctrl, stmts, nil, nil, service.FixedProjectHasherResolver{Hasher: hasher}, nil)
				got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
					ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-pass",
					Proof: service.PasswordProof{Password: "secret"},
				})

				assert.Nil(t, got)
				assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
				assert.IsType(t, &domain.AuthChallengePassword{}, failedChallenge)
				assert.Equal(t, []domain.EventType{domain.EventTypeAuthCheckFailed}, events)
			})
		}
	})

	t.Run("storage fault on the password read is a server fault, not a rejected proof", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		dbErr := errors.New("connection reset")
		var events []domain.EventType
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(newPasswordChallengeAttempt(), nil)
		// No AuthAttemptChallengeFailed: nobody checked the password.
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, dbErr)
		// Registered before the service's catch-all InsertEvent so it sees every event.
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			events = append(events, ev.EventType)
			return nil
		}).AnyTimes()

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: "proj", AttemptID: "att-1", ChallengeID: "ch-pass",
			Proof: service.PasswordProof{Password: "secret"},
		})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, dbErr)
		assert.NotErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
		assert.True(t, domain.IsServerFault(err), "expected a server fault, got %v", err)
		assert.Empty(t, events)
	})
}

func TestAuthAttemptService_Handoff(t *testing.T) {
	repoErr := errors.New("handoff persist failed")

	completedAttempt := func() *domain.AuthAttempt {
		return &domain.AuthAttempt{
			ProjectID:      "proj",
			ID:             "att-1",
			RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			Checks:         []domain.AuthCheck{&domain.AuthFactorPassword{}},
		}
	}

	t.Run("creates and persists handoff for completed attempt", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		var handed *domain.AuthAttempt
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return completedAttempt(), nil
		})
		stmts.EXPECT().HandoffAuthAttempt(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a *domain.AuthAttempt) error {
			handed = a
			return nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.Handoff(t.Context(), service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.NotNil(t, got.HandoffToken, "HandoffToken must be generated")
		assert.Same(t, got, handed, "Handoff must persist the mutated attempt")
	})

	t.Run("returns not completed when required factors are missing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return &domain.AuthAttempt{
				ProjectID:      "proj",
				ID:             "att-1",
				RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			}, nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.Handoff(t.Context(), service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptNotCompleted())
	})

	t.Run("propagates repository handoff failure", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return completedAttempt(), nil
		})
		stmts.EXPECT().HandoffAuthAttempt(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *domain.AuthAttempt) error {
			return repoErr
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.Handoff(t.Context(), service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})

		assert.Nil(t, got)
		assert.ErrorIs(t, err, repoErr)
	})

	// The authentication policy of the release stored on the attempt decides,
	// and only for an attempt that has a verified credential.
	const releaseID, policyRevID = "rel-1", "polrev-1"
	policyPin := domain.ReleasePointer{Kind: domain.ReleasePointerKindPolicy, Handle: domain.PolicyAuthentication, RevisionID: policyRevID}
	for _, tc := range []struct {
		name     string
		checks   []domain.AuthCheck
		pointers []domain.ReleasePointer
		// config is the pinned policy's; empty when the test expects no read of it.
		config  string
		wantErr error
	}{
		{
			name:     "refuses a password alone under mfa_enforced",
			checks:   []domain.AuthCheck{&domain.AuthFactorPassword{}},
			pointers: []domain.ReleasePointer{policyPin},
			config:   `{"mfa_enforced": true}`,
			wantErr:  domain.ErrAuthAttemptUnmetAuthenticationRequirements(),
		},
		{
			name:     "hands off a passkey with user verification under mfa_enforced",
			checks:   []domain.AuthCheck{&domain.AuthFactorPasskey{UserVerified: true}},
			pointers: []domain.ReleasePointer{policyPin},
			config:   `{"mfa_enforced": true}`,
		},
		{
			name:     "refuses a passkey without user verification under mfa_enforced",
			checks:   []domain.AuthCheck{&domain.AuthFactorPasskey{}},
			pointers: []domain.ReleasePointer{policyPin},
			config:   `{"mfa_enforced": true}`,
			wantErr:  domain.ErrAuthAttemptUnmetAuthenticationRequirements(),
		},
		{
			name:     "hands off a password and a passkey without user verification under mfa_enforced",
			checks:   []domain.AuthCheck{&domain.AuthFactorPassword{}, &domain.AuthFactorPasskey{}},
			pointers: []domain.ReleasePointer{policyPin},
			config:   `{"mfa_enforced": true}`,
		},
		{
			name:     "hands off a password alone when mfa_enforced is false",
			checks:   []domain.AuthCheck{&domain.AuthFactorPassword{}},
			pointers: []domain.ReleasePointer{policyPin},
			config:   `{"mfa_enforced": false}`,
		},
		{
			name:   "hands off a password alone when the release has no authentication policy",
			checks: []domain.AuthCheck{&domain.AuthFactorPassword{}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1", ReleaseID: releaseID, Checks: tc.checks}, nil)
			stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(&domain.Release{ID: releaseID, Pointers: tc.pointers}, nil)
			if tc.config != "" {
				stmts.EXPECT().GetPolicyRevision(gomock.Any(), "proj", policyRevID).
					Return(&domain.Policy{Name: domain.PolicyAuthentication, RevisionID: policyRevID, Config: []byte(tc.config)}, nil)
			}
			if tc.wantErr == nil {
				stmts.EXPECT().HandoffAuthAttempt(gomock.Any(), gomock.Any()).Return(nil)
			}

			svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
			got, err := svc.Handoff(t.Context(), service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})

			if tc.wantErr != nil {
				assert.Nil(t, got)
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, got.HandoffToken)
		})
	}

	// A policy that cannot be read refuses the handoff as a server fault.
	t.Run("returns an internal error when the policy cannot be read", func(t *testing.T) {
		password := &domain.AuthAttempt{ProjectID: "proj", ID: "att-1", ReleaseID: releaseID, Checks: []domain.AuthCheck{&domain.AuthFactorPassword{}}}
		pinned := &domain.Release{ID: releaseID, Pointers: []domain.ReleasePointer{policyPin}}
		for name, expect := range map[string]func(*mocks.MockAllStatements){
			"the release read fails": func(stmts *mocks.MockAllStatements) {
				stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(nil, errors.New("no rows"))
			},
			"the revision read fails": func(stmts *mocks.MockAllStatements) {
				stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(pinned, nil)
				stmts.EXPECT().GetPolicyRevision(gomock.Any(), "proj", policyRevID).Return(nil, errors.New("no rows"))
			},
			"the config is malformed": func(stmts *mocks.MockAllStatements) {
				stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(pinned, nil)
				stmts.EXPECT().GetPolicyRevision(gomock.Any(), "proj", policyRevID).
					Return(&domain.Policy{Name: domain.PolicyAuthentication, RevisionID: policyRevID, Config: []byte(`{"mfa_enforced": "yes"}`)}, nil)
			},
		} {
			t.Run(name, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				stmts := mocks.NewMockAllStatements(ctrl)
				stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(password, nil)
				expect(stmts)

				svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
				got, err := svc.Handoff(t.Context(), service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})

				assert.Nil(t, got)
				assert.ErrorIs(t, err, domain.ErrInternal(nil))
			})
		}
	})

	// A handed-off attempt passed the evaluation of its handoff: no release is
	// read for it again.
	t.Run("returns already handed off without reading the release", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1", ReleaseID: releaseID, HandoffToken: &domain.HandoffToken{}, Checks: []domain.AuthCheck{&domain.AuthFactorPassword{}}}, nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.Handoff(t.Context(), service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})

		assert.ErrorIs(t, err, domain.ErrAuthAttemptAlreadyHandedOff())
	})

	// An identifier alone is not a sign-in the policy can refuse: the handoff
	// reads no release for it.
	t.Run("returns not completed for an identifier alone under a release", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1", ReleaseID: releaseID, Checks: []domain.AuthCheck{&domain.AuthFactorUser{UserID: "user-1"}}}, nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.Handoff(t.Context(), service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})

		assert.ErrorIs(t, err, domain.ErrAuthAttemptNotCompleted())
	})
}

// After a denial the session API lists the methods the user has enrolled
// whose check would meet the policy; the rows are those of #3753.
func TestAuthAttemptService_ListCompletingMethods(t *testing.T) {
	const releaseID, policyRevID, userID = "rel-1", "polrev-1", "user-1"
	pinned := &domain.Release{ID: releaseID, Pointers: []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindPolicy, Handle: domain.PolicyAuthentication, RevisionID: policyRevID},
	}}
	user := &domain.AuthFactorUser{UserID: userID}
	// The reads name the project too: a user id alone is not unique.
	ownPasskeys := gomock.Cond(func(opts *database.ListOptions[domain.UserPasskeyField]) bool {
		return opts.Filter.Restricts(database.Col(domain.UserPasskeyFieldProjectID)) && opts.Filter.Restricts(database.Col(domain.UserPasskeyFieldUserID))
	})
	ownPassword := gomock.Cond(func(filter database.Filter[domain.UserPasswordField]) bool {
		return filter.Restricts(database.Col(domain.UserPasswordFieldProjectID)) && filter.Restricts(database.Col(domain.UserPasswordFieldUserID))
	})
	for _, tc := range []struct {
		name   string
		checks []domain.AuthCheck
		// config is the pinned policy's; empty for a release without it.
		config string
		// passkey and password are the methods the user has enrolled; nil
		// when the test expects no read of them.
		passkey, password *bool
		// policyReads is one for the decision and one for each method tried.
		policyReads   int
		wantCompleted bool
		want          []domain.AuthCheckType
	}{
		{
			name:   "an identifier alone reads no method",
			checks: []domain.AuthCheck{user},
			config: `{"mfa_enforced": true}`,
		},
		{
			name:        "a password lists the passkey, and is not tried again",
			checks:      []domain.AuthCheck{user, &domain.AuthFactorPassword{}},
			config:      `{"mfa_enforced": true}`,
			passkey:     new(true),
			policyReads: 2,
			want:        []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:        "a password lists nothing for a user without a passkey",
			checks:      []domain.AuthCheck{user, &domain.AuthFactorPassword{}},
			config:      `{"mfa_enforced": true}`,
			passkey:     new(false),
			policyReads: 1,
		},
		{
			name:        "a passkey without user verification lists the passkey and the password",
			checks:      []domain.AuthCheck{user, &domain.AuthFactorPasskey{UserID: userID}},
			config:      `{"mfa_enforced": true}`,
			passkey:     new(true),
			password:    new(true),
			policyReads: 3,
			want:        []domain.AuthCheckType{domain.AuthCheckTypePasskey, domain.AuthCheckTypePassword},
		},
		{
			name:        "a passkey without user verification lists the passkey for a user without a password",
			checks:      []domain.AuthCheck{user, &domain.AuthFactorPasskey{UserID: userID}},
			config:      `{"mfa_enforced": true}`,
			passkey:     new(true),
			password:    new(false),
			policyReads: 2,
			want:        []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:          "a password and a passkey complete",
			checks:        []domain.AuthCheck{user, &domain.AuthFactorPassword{}, &domain.AuthFactorPasskey{UserID: userID}},
			config:        `{"mfa_enforced": true}`,
			policyReads:   1,
			wantCompleted: true,
		},
		{
			name:          "a passkey with user verification completes",
			checks:        []domain.AuthCheck{user, &domain.AuthFactorPasskey{UserID: userID, UserVerified: true}},
			config:        `{"mfa_enforced": true}`,
			policyReads:   1,
			wantCompleted: true,
		},
		{
			name:          "a password completes when mfa_enforced is false",
			checks:        []domain.AuthCheck{user, &domain.AuthFactorPassword{}},
			config:        `{"mfa_enforced": false}`,
			policyReads:   1,
			wantCompleted: true,
		},
		{
			name:          "a password completes under a release without the policy",
			checks:        []domain.AuthCheck{user, &domain.AuthFactorPassword{}},
			wantCompleted: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			stmts := mocks.NewMockAllStatements(ctrl)
			release := &domain.Release{ID: releaseID}
			if tc.config != "" {
				release = pinned
				stmts.EXPECT().GetPolicyRevision(gomock.Any(), "proj", policyRevID).
					Return(&domain.Policy{Name: domain.PolicyAuthentication, RevisionID: policyRevID, Config: []byte(tc.config)}, nil).Times(tc.policyReads)
			}
			// Once for CheckRequirements, and once more to list after a denial.
			stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(release, nil).MaxTimes(2)
			if tc.passkey != nil {
				var keys []*domain.UserPasskey
				if *tc.passkey {
					keys = []*domain.UserPasskey{{UserID: userID}}
				}
				stmts.EXPECT().ListUserPasskeys(gomock.Any(), ownPasskeys).Return(&database.ListResult[*domain.UserPasskey]{Items: keys}, nil)
			}
			if tc.password != nil {
				var err error
				if !*tc.password {
					err = database.NewNoRowFoundError(nil)
				}
				stmts.EXPECT().GetUserPassword(gomock.Any(), ownPassword).Return(&domain.UserPassword{}, err)
			}

			attempt := &domain.AuthAttempt{ProjectID: "proj", ID: "att-1", ReleaseID: releaseID, Checks: slices.Clone(tc.checks)}
			svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
			require.NoError(t, svc.CheckRequirements(t.Context(), attempt, false))
			methods, err := svc.ListCompletingMethods(t.Context(), attempt)
			require.NoError(t, err)

			assert.Equal(t, tc.wantCompleted, attempt.IsCompleted())
			assert.Equal(t, tc.want, methods)
			// The methods are tried on a copy: the response renders these checks.
			assert.Equal(t, tc.checks, attempt.Checks)
		})
	}

	t.Run("returns an internal error when the methods cannot be read", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(pinned, nil)
		expectListUserPasskeys(stmts, nil)
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, errors.New("connection reset"))

		attempt := &domain.AuthAttempt{
			ProjectID: "proj", ID: "att-1", ReleaseID: releaseID, RequirementsUnmet: true,
			Checks: []domain.AuthCheck{user, &domain.AuthFactorPasskey{UserID: userID}},
		}
		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)

		_, err := svc.ListCompletingMethods(t.Context(), attempt)
		assert.ErrorIs(t, err, domain.ErrInternal(nil))
	})
}

func TestAuthAttemptService_IssuePasskeyChallenge(t *testing.T) {
	issue := func(t *testing.T, ctrl *gomock.Controller, stmts *mocks.MockAllStatements, attempt *domain.AuthAttempt, origins []url.URL) *domain.AuthChallengePasskey {
		t.Helper()
		var setChallenge domain.AuthChallenge
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return attempt, nil
		})
		stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, c domain.AuthChallenge) error {
			setChallenge = c
			return nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
			ProjectID: "proj",
			AttemptID: "att-1",
			Challenge: service.PasskeyChallenge{UserVerification: "preferred", RPID: passkeyRPID, RPOrigins: origins},
		})
		require.NoError(t, err)

		require.IsType(t, &domain.AuthChallengePasskey{}, setChallenge, "SetChallenge must receive a *domain.AuthChallengePasskey")
		challenge := setChallenge.(*domain.AuthChallengePasskey)
		assert.NotEmpty(t, challenge.Challenge, "issued passkey challenge must carry a WebAuthn challenge")
		assert.Equal(t, passkeyRPID, challenge.RPID)
		return challenge
	}

	// The identifier alone is no check: the challenge must not tell whether the
	// user has a passkey, so the user's passkeys are not even read (the mock
	// fails on an unexpected ListUserPasskeys).
	t.Run("identified user without a completed check gets no credential ids", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		f := newPasskeyFixture(t)
		stmts := mocks.NewMockAllStatements(ctrl)

		challenge := issue(t, ctrl, stmts, &domain.AuthAttempt{
			ProjectID: "proj",
			ID:        "att-1",
			Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}},
		}, f.origins)

		assert.Empty(t, challenge.AllowedCredentialIDs)
		assert.False(t, challenge.IsIdentified())
	})

	t.Run("completed check lists the user's credential ids", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		f := newPasskeyFixture(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		expectListUserPasskeys(stmts, []*domain.UserPasskey{f.passkey})

		challenge := issue(t, ctrl, stmts, &domain.AuthAttempt{
			ProjectID: "proj",
			ID:        "att-1",
			Checks:    []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}, &domain.AuthFactorPassword{}},
		}, f.origins)

		assert.Equal(t, [][]byte{f.cred.ID}, challenge.AllowedCredentialIDs)
		assert.True(t, challenge.IsIdentified())
	})
}

// Under a release whose authentication policy sets mfa_enforced, the user
// schema of the challenge decides its user verification. The release is the
// one stored on the attempt.
func TestAuthAttemptService_IssuePasskeyChallenge_UserVerification(t *testing.T) {
	const (
		releaseID      = "rel-1"
		policyRevID    = "polrev-1"
		userSchemaID   = "sch-user"
		pinnedSchema   = "sch-pinned"
		schemaHandle   = "human-user"
		withPassword   = `{"type": "object", "x-auth-methods": {"password": {"enabled": true}, "passkey": {"enabled": true}}}`
		passkeyOnly    = `{"type": "object", "x-auth-methods": {"passkey": {"enabled": true}}}`
		mfaEnforced    = `{"mfa_enforced": true}`
		mfaNotEnforced = `{"mfa_enforced": false}`
	)
	readErr := errors.New("read failed")
	policyPin := domain.ReleasePointer{Kind: domain.ReleasePointerKindPolicy, Handle: domain.PolicyAuthentication, RevisionID: policyRevID}
	schemaPin := domain.ReleasePointer{Kind: domain.ReleasePointerKindSchema, Handle: schemaHandle, RevisionID: pinnedSchema}
	release := func(pointers ...domain.ReleasePointer) func(*mocks.MockAllStatements) {
		return func(stmts *mocks.MockAllStatements) {
			stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(&domain.Release{ID: releaseID, Pointers: pointers}, nil)
		}
	}
	policy := func(config string) func(*mocks.MockAllStatements) {
		return func(stmts *mocks.MockAllStatements) {
			stmts.EXPECT().GetPolicyRevision(gomock.Any(), "proj", policyRevID).
				Return(&domain.Policy{Name: domain.PolicyAuthentication, RevisionID: policyRevID, Config: []byte(config)}, nil)
		}
	}
	schema := func(id, document string) func(*mocks.MockAllStatements) {
		return func(stmts *mocks.MockAllStatements) {
			stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj", id).
				Return(&domain.JSONSchema{URL: id, ObjectType: new(schemaHandle), Schema: []byte(document)}, nil)
		}
	}
	user := func(stmts *mocks.MockAllStatements) {
		stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&domain.User{ProjectID: "proj", ID: passkeyUserID, SchemaURL: userSchemaID}, nil)
		// The identifier alone is no check: the user's schema decides the user
		// verification, but their passkeys are not listed (nor read).
	}

	tests := []struct {
		name      string
		releaseID string
		withUser  bool
		// earlier are checks the attempt holds already, besides the user.
		earlier       []domain.AuthCheck
		userSchemaURL string
		requested     string
		expect        []func(*mocks.MockAllStatements)
		want          string
		wantErr       error
	}{
		{
			name:      "no release keeps the caller's value",
			requested: "discouraged",
			want:      "discouraged",
		},
		{
			name:      "no release keeps an empty value empty",
			requested: "",
			want:      "",
		},
		{
			name:      "no authentication policy keeps the caller's value",
			releaseID: releaseID,
			requested: "discouraged",
			expect:    []func(*mocks.MockAllStatements){release(schemaPin)},
			want:      "discouraged",
		},
		{
			name:      "mfa_enforced false keeps the caller's value",
			releaseID: releaseID,
			requested: "discouraged",
			expect:    []func(*mocks.MockAllStatements){release(policyPin, schemaPin), policy(mfaNotEnforced)},
			want:      "discouraged",
		},
		{
			name:      "mfa_enforced without a user raises discouraged to preferred",
			releaseID: releaseID,
			requested: "discouraged",
			expect:    []func(*mocks.MockAllStatements){release(policyPin, schemaPin), policy(mfaEnforced)},
			want:      "preferred",
		},
		{
			name:      "mfa_enforced with a schema the release does not pin raises discouraged to preferred",
			releaseID: releaseID,
			withUser:  true,
			requested: "discouraged",
			expect:    []func(*mocks.MockAllStatements){release(policyPin), policy(mfaEnforced), user, schema(userSchemaID, passkeyOnly)},
			want:      "preferred",
		},
		{
			name:      "mfa_enforced reads the revision the release pins, not the user's",
			releaseID: releaseID,
			withUser:  true,
			requested: "preferred",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced), user,
				schema(userSchemaID, withPassword), schema(pinnedSchema, passkeyOnly),
			},
			want: "required",
		},
		{
			name:          "mfa_enforced reads the flow's schema without a user",
			releaseID:     releaseID,
			userSchemaURL: pinnedSchema,
			requested:     "preferred",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced),
				func(stmts *mocks.MockAllStatements) {
					stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj", pinnedSchema).Times(2).
						Return(&domain.JSONSchema{URL: pinnedSchema, ObjectType: new(schemaHandle), Schema: []byte(passkeyOnly)}, nil)
				},
			},
			want: "required",
		},
		{
			name:          "mfa_enforced reads the flow's schema, not the user's",
			releaseID:     releaseID,
			withUser:      true,
			userSchemaURL: pinnedSchema,
			requested:     "preferred",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced),
				func(stmts *mocks.MockAllStatements) {
					stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj", pinnedSchema).Times(2).
						Return(&domain.JSONSchema{URL: pinnedSchema, ObjectType: new(schemaHandle), Schema: []byte(withPassword)}, nil)
				},
			},
			want: "preferred",
		},
		{
			name:      "mfa_enforced after a passkey without user verification requires it",
			releaseID: releaseID,
			withUser:  true,
			earlier:   []domain.AuthCheck{&domain.AuthFactorPasskey{UserID: passkeyUserID}},
			requested: "preferred",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced),
				func(stmts *mocks.MockAllStatements) { expectListUserPasskeys(stmts, nil) },
			},
			want: "required",
		},
		{
			name:      "mfa_enforced after a passkey enrolled without user verification requires it",
			releaseID: releaseID,
			withUser:  true,
			earlier:   []domain.AuthCheck{&domain.AuthFactorPasskeyRegistration{UserID: passkeyUserID}},
			requested: "preferred",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced),
				func(stmts *mocks.MockAllStatements) { expectListUserPasskeys(stmts, nil) },
			},
			want: "required",
		},
		{
			name:      "mfa_enforced false after a passkey without user verification keeps the caller's value",
			releaseID: releaseID,
			withUser:  true,
			earlier:   []domain.AuthCheck{&domain.AuthFactorPasskey{UserID: passkeyUserID}},
			requested: "discouraged",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaNotEnforced),
				func(stmts *mocks.MockAllStatements) { expectListUserPasskeys(stmts, nil) },
			},
			want: "discouraged",
		},
		{
			// A password and the passkey prove both factor types: a step-up
			// with the same security key must not have to verify the user.
			name:      "mfa_enforced after a password and a passkey without user verification lets the schema decide",
			releaseID: releaseID,
			withUser:  true,
			earlier:   []domain.AuthCheck{&domain.AuthFactorPassword{}, &domain.AuthFactorPasskey{UserID: passkeyUserID}},
			requested: "discouraged",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced), user,
				schema(userSchemaID, withPassword), schema(pinnedSchema, withPassword),
				func(stmts *mocks.MockAllStatements) { expectListUserPasskeys(stmts, nil) },
			},
			want: "preferred",
		},
		{
			// The schema enables password, so only the earlier passkey could
			// raise the value to required.
			name:      "mfa_enforced after a passkey with user verification lets the schema decide",
			releaseID: releaseID,
			withUser:  true,
			earlier:   []domain.AuthCheck{&domain.AuthFactorPasskey{UserID: passkeyUserID, UserVerified: true}},
			requested: "discouraged",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced), user,
				schema(userSchemaID, withPassword), schema(pinnedSchema, withPassword),
				func(stmts *mocks.MockAllStatements) { expectListUserPasskeys(stmts, nil) },
			},
			want: "preferred",
		},
		{
			name:      "mfa_enforced with a user row not found treats the schema as not known",
			releaseID: releaseID,
			withUser:  true,
			requested: "discouraged",
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced),
				func(stmts *mocks.MockAllStatements) {
					stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, new(database.NoRowFoundError))
				},
			},
			want: "preferred",
		},
		{
			name:      "a failed user read is an internal error",
			releaseID: releaseID,
			withUser:  true,
			expect: []func(*mocks.MockAllStatements){
				release(policyPin, schemaPin), policy(mfaEnforced),
				func(stmts *mocks.MockAllStatements) {
					stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, readErr)
				},
			},
			wantErr: domain.ErrInternal(nil),
		},
		{
			name:      "a failed release read is an internal error",
			releaseID: releaseID,
			expect: []func(*mocks.MockAllStatements){func(stmts *mocks.MockAllStatements) {
				stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(nil, readErr)
			}},
			wantErr: domain.ErrInternal(nil),
		},
		{
			name:      "a failed policy read is an internal error",
			releaseID: releaseID,
			expect: []func(*mocks.MockAllStatements){release(policyPin), func(stmts *mocks.MockAllStatements) {
				stmts.EXPECT().GetPolicyRevision(gomock.Any(), "proj", policyRevID).Return(nil, readErr)
			}},
			wantErr: domain.ErrInternal(nil),
		},
		{
			name:      "a failed schema read is an internal error",
			releaseID: releaseID,
			withUser:  true,
			expect: []func(*mocks.MockAllStatements){release(policyPin, schemaPin), policy(mfaEnforced), user, schema(userSchemaID, passkeyOnly), func(stmts *mocks.MockAllStatements) {
				stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj", pinnedSchema).Return(nil, readErr)
			}},
			wantErr: domain.ErrInternal(nil),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			attempt := &domain.AuthAttempt{ProjectID: "proj", ID: "att-1", ReleaseID: tt.releaseID}
			if tt.withUser {
				attempt.Checks = []domain.AuthCheck{&domain.AuthFactorUser{UserID: passkeyUserID}}
			}
			attempt.Checks = append(attempt.Checks, tt.earlier...)
			var setChallenge domain.AuthChallenge
			stmts := mocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(attempt, nil)
			stmts.EXPECT().SetAuthAttemptChallenge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, _, _ string, c domain.AuthChallenge) error {
					setChallenge = c
					return nil
				}).MaxTimes(1)
			for _, expect := range tt.expect {
				expect(stmts)
			}

			svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
			_, err := svc.IssueChallenge(t.Context(), service.IssueChallengeInput{
				ProjectID: "proj",
				AttemptID: "att-1",
				Challenge: service.PasskeyChallenge{
					UserVerification: tt.requested,
					UserSchemaURL:    tt.userSchemaURL,
					RPID:             passkeyRPID,
					RPOrigins:        []url.URL{{Scheme: "https", Host: passkeyRPID}},
				},
			})
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, setChallenge)
				return
			}
			require.NoError(t, err)
			require.IsType(t, &domain.AuthChallengePasskey{}, setChallenge)
			assert.Equal(t, tt.want, setChallenge.(*domain.AuthChallengePasskey).UserVerification)
		})
	}
}

func TestAuthAttemptService_VerifyPasskeyProof(t *testing.T) {
	t.Run("verifies assertion and persists success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		f := newPasskeyFixture(t)
		attempt, assertion := f.challengeAttempt(t, "ch-1")

		var succeededFactor domain.AuthFactor
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return attempt, nil
		})
		stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, factor domain.AuthFactor, _, _ string) error {
			succeededFactor = factor
			return nil
		})

		expectListUserPasskeys(stmts, []*domain.UserPasskey{f.passkey})
		var persistedSignCount int64
		stmts.EXPECT().UpdateUserPasskey(
			gomock.Any(),
			gomock.Any(),
			gomock.Any(),
			gomock.Any(),
			gomock.Any(),
		).DoAndReturn(func(_ context.Context, _ database.Filter[domain.UserPasskeyField], updates ...domain.UserPasskeyUpdate) error {
			for _, u := range updates {
				if sc, ok := u.(*domain.UserPasskeySignCountUpdate); ok {
					persistedSignCount = sc.SignCount
				}
			}
			return nil
		})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-1",
			Proof:       service.PasskeyProof{AssertionResponse: assertion},
		})

		require.NoError(t, err)
		require.NotNil(t, got)
		require.IsType(t, &domain.AuthFactorPasskey{}, succeededFactor, "ChallengeSucceeded factor must be *domain.AuthFactorPasskey")
		factor := succeededFactor.(*domain.AuthFactorPasskey)
		assert.Equal(t, passkeyUserID, factor.UserID, "verified passkey factor must carry the user")
		assert.Equal(t, f.cred.ID, factor.CredentialID)
		assert.Equal(t, int64(1), persistedSignCount)
	})

	t.Run("rejects invalid assertion and records failure", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		f := newPasskeyFixture(t)
		attempt, _ := f.challengeAttempt(t, "ch-1")

		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
			return attempt, nil
		})
		stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, string, domain.AuthChallenge) error {
			return nil
		})
		expectListUserPasskeys(stmts, []*domain.UserPasskey{f.passkey})

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-1",
			Proof:       service.PasskeyProof{AssertionResponse: []byte("not-a-valid-assertion")},
		})

		assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
	})

	// A challenge issued after the identifier alone lists no credentials; the
	// identified user still signs in with their own discoverable passkey.
	t.Run("identified user signs in on a challenge without credential ids", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		f := newPasskeyFixture(t)
		attempt, assertion := f.discoverableChallengeAttempt(t, "ch-1", passkeyUserID)

		var succeededFactor domain.AuthFactor
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(attempt, nil)
		stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ string, factor domain.AuthFactor, _, _ string) error {
			succeededFactor = factor
			return nil
		})
		expectListUserPasskeys(stmts, []*domain.UserPasskey{f.passkey})
		stmts.EXPECT().UpdateUserPasskey(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-1",
			Proof:       service.PasskeyProof{AssertionResponse: assertion},
		})

		require.NoError(t, err)
		require.IsType(t, &domain.AuthFactorPasskey{}, succeededFactor)
		assert.Equal(t, passkeyUserID, succeededFactor.(*domain.AuthFactorPasskey).UserID)
	})

	// The other user's passkey is valid, but not for this attempt: it fails like
	// an invalid passkey, and that user's passkeys are never read.
	t.Run("another user's passkey fails on an identified attempt", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		other := newPasskeyFixtureFor(t, "user-2")
		attempt, assertion := other.discoverableChallengeAttempt(t, "ch-1", passkeyUserID)

		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(attempt, nil)
		stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID:   "proj",
			AttemptID:   "att-1",
			ChallengeID: "ch-1",
			Proof:       service.PasskeyProof{AssertionResponse: assertion},
		})

		assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
		assert.ErrorIs(t, err, domain.ErrPasskeyOtherUser)
		_, bound := domain.CheckAs[*domain.AuthFactorPasskey](attempt, domain.AuthCheckTypePasskey)
		assert.False(t, bound, "no passkey factor may land on the attempt")
		assert.Equal(t, passkeyUserID, attempt.ResolvedUserID(), "the identified user stays")
	})

	// An outage is not a wrong passkey: the lookup's failure stays a server
	// fault and is not recorded against the challenge (the mock fails on an
	// unexpected AuthAttemptChallengeFailed), for an identified user as for a
	// usernameless login.
	t.Run("a failing passkey lookup is a server fault, not a rejected proof", func(t *testing.T) {
		for name, identified := range map[string]bool{"usernameless": false, "identified user": true} {
			t.Run(name, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				f := newPasskeyFixture(t)
				attempt, assertion := f.discoverableChallengeAttempt(t, "ch-1", passkeyUserID)
				if !identified {
					attempt.Checks = attempt.Checks[1:]
				}

				stmts := mocks.NewMockAllStatements(ctrl)
				stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), gomock.Any(), gomock.Any()).Return(attempt, nil)
				stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(nil, errors.New("db down"))

				svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
				_, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
					ProjectID:   "proj",
					AttemptID:   "att-1",
					ChallengeID: "ch-1",
					Proof:       service.PasskeyProof{AssertionResponse: assertion},
				})

				require.Error(t, err)
				assert.NotErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
				assert.True(t, domain.IsServerFault(err), "expected a server fault, got %v", err)
			})
		}
	})
}

// Within one Submit the flow asks whether the attempt completed and then
// hands it off, both on the request's cached attempt. The report-only check
// must not decide for the handoff: the handoff evaluates again and records
// the denial it refuses on, exactly once.
func TestAuthAttemptService_HandoffAfterCompletedRecordsTheDenialWithTheAttemptCache(t *testing.T) {
	const releaseID, policyRevID = "rel-1", "polrev-1"
	ctrl := gomock.NewController(t)
	stmts := mocks.NewMockAllStatements(ctrl)
	var denials int
	// Registered before the services' catch-all InsertEvent so it sees every event.
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		if ev.EventType == domain.EventTypePolicyEvaluateDenied {
			denials++
		}
		return nil
	}).AnyTimes()
	// One read: Completed and Handoff share the cached attempt.
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj", "att-1").
		Return(&domain.AuthAttempt{ProjectID: "proj", ID: "att-1", ReleaseID: releaseID, Checks: []domain.AuthCheck{&domain.AuthFactorPassword{}}}, nil).
		Times(1)
	stmts.EXPECT().GetReleaseByID(gomock.Any(), "proj", releaseID).Return(&domain.Release{ID: releaseID, Pointers: []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindPolicy, Handle: domain.PolicyAuthentication, RevisionID: policyRevID},
	}}, nil).AnyTimes()
	stmts.EXPECT().GetPolicyRevision(gomock.Any(), "proj", policyRevID).
		Return(&domain.Policy{ID: "pol-1", Name: domain.PolicyAuthentication, RevisionID: policyRevID, Config: []byte(`{"mfa_enforced": true}`)}, nil).AnyTimes()

	pool := mocks.NewMockPool(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	db := service.NewPool(pool)
	engine, err := policy.New()
	require.NoError(t, err)
	recorder := service.NewPolicyDecisionRecorder(service.PolicyEventsConfig{Decisions: service.PolicyDecisionsDeny}, db)
	requirements, err := service.NewAuthenticationPolicy(service.NewPolicyGates(engine, service.NewPolicyService(db, engine), recorder), domain.OperationAuthAttemptHandOff)
	require.NoError(t, err)
	attempts := service.NewAuthAttemptService(db, nil, nil, nil, nil, nil, requirements)
	flowAttempts := service.NewFlowAuthAttempts(attempts, db, nil, nil)

	ctx := service.WithRequestAttemptCache(t.Context())
	completed, err := flowAttempts.Completed(ctx, "proj", "att-1")
	require.NoError(t, err)
	assert.False(t, completed, "a password alone does not meet mfa_enforced")
	assert.Zero(t, denials, "a report-only check records nothing")

	got, err := attempts.Handoff(ctx, service.HandoffInput{ProjectID: "proj", AttemptID: "att-1"})
	assert.Nil(t, got)
	require.ErrorIs(t, err, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	assert.Equal(t, 1, denials, "the handoff records the denial it refuses on")
}
