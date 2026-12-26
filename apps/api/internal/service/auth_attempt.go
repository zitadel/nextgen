package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/ianlancetaylor/jsonschema"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// ---- Service interface -------------------------------------------------------

// AuthAttemptService is the primary port for auth attempt operations.
// REST handler, OIDC server, SAML server and the flow engine all depend on this interface.
type AuthAttemptService interface {
	// Create and store a new auth attempt.
	//
	// If input.SessionID is set, the existing session's verified checks are copied
	// into the attempt for step-up authentication against an existing session.
	//
	// If input.RequiredChecks are nil, the project's default required checks are used.
	//
	// errors: domain.ErrAuthAttemptInvalidRequest, domain.ErrInternal
	Create(ctx context.Context, input CreateAuthAttemptInput) (*domain.AuthAttempt, error)

	// GetByID retrieves an auth attempt including all factors and challenges by its ID.
	//
	// errors: domain.ErrAuthAttemptNotFound, domain.ErrInternal
	GetByID(ctx context.Context, projectID, attemptID string) (*domain.AuthAttempt, error)

	// CheckRequirements evaluates the authentication policy of the release
	// the attempt was created under and sets attempt.RequirementsUnmet. Call
	// it before the attempt's state is reported. refusing reports that the
	// caller refuses its operation on a denial, which is then recorded as an
	// event. An attempt without a release, or one whose release has no
	// authentication policy, has no requirements.
	//
	// errors: domain.ErrInternal
	CheckRequirements(ctx context.Context, attempt *domain.AuthAttempt, refusing bool) error

	// ListCompletingMethods lists the methods the attempt's user has enrolled
	// whose check, added to the attempt's checks, would meet the
	// authentication policy (ADR 097 §3). It lists none unless
	// CheckRequirements set attempt.RequirementsUnmet, so before a verified
	// credential it never shows which methods a user has.
	//
	// errors: domain.ErrInternal
	ListCompletingMethods(ctx context.Context, attempt *domain.AuthAttempt) ([]domain.AuthCheckType, error)

	// IssueChallenge creates and returns a new challenge for the given check type.
	// An existing challenge of the same type will be overwritten.
	//
	// For passkey challenges, the user check must already be verified, so the user ID is known
	// for retrieving registered credentials.
	//
	// A passkey registration for an existing user takes a check verified in
	// the attempt; one the attempt inherited from its session does not count.
	//
	// errors: domain.ErrAuthAttemptNotFound, domain.ErrAuthAttemptInvalidRequest, domain.ErrAuthAttemptInvalidState, domain.ErrAuthAttemptAlreadyHandedOff, domain.ErrAuthAttemptUnmetAuthenticationRequirements, domain.ErrInternal
	IssueChallenge(ctx context.Context, input IssueChallengeInput) (*domain.AuthAttempt, error)

	// IssueSSOState mints the single-use state record an external sign-in
	// runs on and returns the minted values: State, OIDCNonce and
	// PKCEVerifier for the authorize request, BindingNonce for the browser's
	// cookie. The record keeps the state and the binding nonce as hashes,
	// the verifier as ciphertext and the OIDC nonce as issued. A record from
	// an earlier submission on the same attempt is replaced.
	//
	// errors: domain.ErrAuthAttemptNotFound, domain.ErrAuthAttemptInvalidState, domain.ErrAuthAttemptAlreadyHandedOff, domain.ErrInternal
	IssueSSOState(ctx context.Context, input IssueSSOStateInput) (*domain.SSOState, error)

	// ConsumeSSOState consumes the single-use SSO state record. It returns
	// what the submit step stored for the callback: the OIDC nonce, the
	// encrypted PKCE verifier, the redirect URI and the return target. The
	// binding cookie value must match the record. Every failure is
	// ErrSSOStateInvalid.
	//
	// errors: domain.ErrSSOStateInvalid, domain.ErrInternal
	ConsumeSSOState(ctx context.Context, projectID, state, bindingNonce string) (*domain.SSOCallbackCheck, error)

	// SetSSOCallbackResult stores the callback's outcome on the consumed
	// record, where the next flow render picks it up. It succeeds once per
	// issued state; a second write, or a write after a re-issue, returns
	// ErrSSOStateInvalid.
	//
	// The write emits eventType, the ceremony's outcome. The caller chooses it
	// because only the caller knows whether a code arrived: an error key alone
	// does not say. The bind later emits auth.check.succeeded for the user
	// factor it adds.
	//
	// errors: domain.ErrSSOStateInvalid, domain.ErrInternal
	SetSSOCallbackResult(ctx context.Context, projectID string, check *domain.SSOCallbackCheck, result *domain.SSOCallbackResult, eventType domain.EventType) error

	// BeginMyPasskeyEnrollment starts adding a passkey to the caller's own
	// account, once the named attempt proves it.
	//
	// errors: domain.ErrAuthAttemptUnmetAuthenticationRequirements, domain.ErrInternal
	BeginMyPasskeyEnrollment(ctx context.Context, input BeginMyPasskeyEnrollmentInput) (*BeginPasskeyEnrollmentOutput, error)

	// FinishMyPasskeyEnrollment stores the passkey of a ceremony the caller's
	// session started, once the named attempt still proves it.
	//
	// errors: domain.ErrAuthAttemptUnmetAuthenticationRequirements, domain.ErrAuthAttemptNotFound, domain.ErrInternal
	FinishMyPasskeyEnrollment(ctx context.Context, input FinishMyPasskeyEnrollmentInput) (*FinishPasskeyEnrollmentOutput, error)

	// VerifyProof verifies the submitted proof against the challenge identified by ChallengeID.
	//
	// On success, it persists the verification and marks the attempt complete if all
	// required checks are now satisfied.
	//
	// On failure, it records the failed attempt for rate-limiting purposes.
	//
	// The ChallengeID must match the ID returned by IssueChallenge to prevent use of
	// stale proofs after a challenge is re-issued.
	//
	// errors: domain.ErrAuthAttemptNotFound, domain.ErrAuthAttemptStaleChallenge, domain.ErrAuthAttemptInvalidRequest, domain.ErrAuthAttemptProofRejected, domain.ErrAuthAttemptInvalidState, domain.ErrAuthAttemptAlreadyHandedOff, domain.ErrAuthAttemptUnmetAuthenticationRequirements, domain.ErrInternal
	VerifyProof(ctx context.Context, input VerifyProofInput) (*domain.AuthAttempt, error)

	// Handoff mints a single-use handoff token for a completed attempt.
	//
	// The client exchanges the token at POST /sessions/exchange to create
	// a new session or add factors to an existing session.
	//
	// The attempt must be in a completed state and not expired.
	//
	// errors: domain.ErrAuthAttemptNotFound, domain.ErrAuthAttemptInvalidState, domain.ErrAuthAttemptNotCompleted, domain.ErrAuthAttemptAlreadyHandedOff, domain.ErrInternal
	Handoff(ctx context.Context, input HandoffInput) (*domain.AuthAttempt, error)

	// BeginPasskeyEnrollment starts a management-plane enrollment ceremony on
	// an internal attempt: the target user is pinned as a verified user
	// factor and a registration challenge is issued. RegistrationID is the
	// internal attempt's id, but the attempt is invisible on the attempt
	// surface — internal attempts cannot be read, handed off, or exchanged.
	//
	// errors: domain.ErrAuthAttemptInvalidRequest, domain.ErrInternal
	BeginPasskeyEnrollment(ctx context.Context, input BeginPasskeyEnrollmentInput) (*BeginPasskeyEnrollmentOutput, error)

	// FinishPasskeyEnrollment verifies the attestation against the ceremony
	// and persists the credential; the internal attempt is consumed in the
	// same transaction, so a completed ceremony cannot be replayed and no
	// best-effort cleanup is needed.
	//
	// errors: domain.ErrAuthAttemptNotFound, domain.ErrAuthAttemptStaleChallenge, domain.ErrAuthAttemptInvalidRequest, domain.ErrAuthAttemptProofRejected, domain.ErrInternal
	FinishPasskeyEnrollment(ctx context.Context, input FinishPasskeyEnrollmentInput) (*FinishPasskeyEnrollmentOutput, error)
}

// ---- Input types -------------------------------------------------------------

type CreateAuthAttemptInput struct {
	ProjectID string
	// SessionID is set for step-up auth against a session the caller proved it holds.
	SessionID *string
	// NewSession indicates SessionID was just created as an empty anonymous
	// shell in this request (zero factors), so Create skips loading it.
	NewSession bool
	// RequiredChecks overrides the project's default policy.
	// Used by the OIDC adapter (acr_values) and flow engine.
	// If nil the project's DefaultRequiredChecks are used.
	RequiredChecks []domain.AuthCheckType
	// Internal marks a server-orchestrated ceremony (see
	// [domain.AuthAttempt.Internal]). Never settable through the REST surface.
	Internal bool
	// DeploymentID and ReleaseID seal the runtime resolution, filled from
	// RuntimeResolutionFromContext when the caller leaves them empty.
	DeploymentID string
	ReleaseID    string
	// FlowID is the login flow creating the attempt. Never settable through
	// the REST surface.
	FlowID string
}

// BeginPasskeyEnrollmentInput starts a management-plane enrollment ceremony
// for an existing user.
type BeginPasskeyEnrollmentInput struct {
	ProjectID   string
	UserID      string
	Username    string
	DisplayName string
	RPID        string
	RPOrigins   []url.URL
}

type BeginPasskeyEnrollmentOutput struct {
	// RegistrationID identifies the ceremony on finish.
	RegistrationID string
	// Options is the PublicKeyCredentialCreationOptions JSON.
	Options []byte
}

type FinishPasskeyEnrollmentInput struct {
	ProjectID      string
	RegistrationID string
	// UserID must match the user the ceremony was begun for.
	UserID      string
	Attestation []byte
	// Name optionally labels the credential; empty derives a name.
	Name string
	// Guard optionally runs first in the transaction that stores the
	// credential. Its error stores nothing.
	Guard func(ctx context.Context, stmts AllStatements) error
}

type FinishPasskeyEnrollmentOutput struct {
	PasskeyID string
	Name      string
	CreatedAt time.Time
}

type IssueChallengeInput struct {
	ProjectID string
	AttemptID string
	// Challenge is a discriminated union — use one of the Challenge* types below.
	Challenge Challenge
}

// IssueSSOStateInput pins what the callback needs to finish an external
// sign-in: the connection revision the authorize request is built from and
// the page the browser returns to. PKCEEncrypter nil means the connection
// runs without PKCE; otherwise it encrypts the verifier for storage.
type IssueSSOStateInput struct {
	ProjectID            string
	AttemptID            string
	ProviderSlug         string
	ConnectionRevisionID string
	RedirectURI          string
	ReturnTarget         string
	PKCEEncrypter        crypto.Encrypter
}

type VerifyProofInput struct {
	ProjectID string
	AttemptID string
	// ChallengeID must match the ID returned by IssueChallenge.
	// Prevents use of stale proofs after a challenge is re-issued.
	ChallengeID string
	// Proof is a discriminated union — use one of the Proof* types below.
	Proof Proof
}

type HandoffInput struct {
	ProjectID      string
	AttemptID      string
	IdempotencyKey *string
}

// ---- Challenge types (discriminated union) --------------------------------------

// Challenge is implemented by each check-type-specific challenge value.
type Challenge interface {
	ChallengeCheckType() domain.AuthCheckType
}

// UserChallenge identifies the user by login name (email, username, phone).
type UserChallenge struct{}

func (UserChallenge) ChallengeCheckType() domain.AuthCheckType { return domain.AuthCheckTypeUser }

// PasswordChallenge asks for the password of the user the attempt identified.
type PasswordChallenge struct {
	// withOwner is set when the [PasswordProof] brings the user along.
	withOwner bool
}

func (PasswordChallenge) ChallengeCheckType() domain.AuthCheckType {
	return domain.AuthCheckTypePassword
}

// PasskeyChallenge carries the raw WebAuthn assertion response bytes.
// UserSchemaURL is the user schema revision of the flow that asks; empty
// outside a flow.
type PasskeyChallenge struct {
	UserVerification string
	UserSchemaURL    string
	RPID             string
	RPOrigins        []url.URL
}

func (PasskeyChallenge) ChallengeCheckType() domain.AuthCheckType { return domain.AuthCheckTypePasskey }

// PasskeyRegistrationChallenge starts a WebAuthn credential-enrollment ceremony.
// UserID targets an existing user (must match a pinned user factor when one
// exists); empty UserID on an attempt without a user factor makes the ceremony
// provisional: a user handle is minted and the user row is created when the
// attestation is verified.
//
// UserSchemaURL is the user schema revision of the flow that asks; empty
// outside a flow.
//
// SSOReauthFollows: the caller sends the user to the provider again on a
// refusal for an external sign-in that is not recent, so that refusal writes
// no event.
type PasskeyRegistrationChallenge struct {
	UserID        string
	Username      string
	DisplayName   string
	UserSchemaURL string
	RPID          string
	RPOrigins     []url.URL
	// WaitingUser is kept on a provisional challenge for the caller that
	// verifies it; see [domain.AuthChallengePasskeyRegistration].
	WaitingUser      string
	SSOReauthFollows bool
}

func (PasskeyRegistrationChallenge) ChallengeCheckType() domain.AuthCheckType {
	return domain.AuthCheckTypePasskeyRegistration
}

// ---- Proof types (discriminated union) --------------------------------------

// Proof is implemented by each check-type-specific proof value.
type Proof interface {
	proofCheckType() domain.AuthCheckType
}

// UserProof identifies the user by login name.
//
// AttributeName names the property the login name is a value of. The flow path
// sets it from the step it rendered, and sets UserSchemaURL to the schema the
// flow is bound to: the login name then matches only users of that schema's
// revisions (ADR 058 §5). Left empty, the direct-API path, which renders
// nothing, resolves the login name against the designated identifier of every
// user schema in the project instead, and must match exactly one user. A
// direct-API caller never chooses the property. See resolveIdentifier.
//
// Register marks the lookup of a sign-up, which asks whether the login name is
// free: matching no user is the answer a sign-up expects, so it counts against
// the challenge's failures but writes no auth.check.failed. A sign-in with an
// unknown login name still writes one.
type UserProof struct {
	AttributeName string
	LoginName     string
	UserSchemaURL string
	Register      bool
}

func (UserProof) proofCheckType() domain.AuthCheckType { return domain.AuthCheckTypeUser }

// PasswordProof carries the plaintext password for verification.
type PasswordProof struct {
	Password string
	// owner is whose password it is, when the login name came together with it.
	// The attempt keeps the user only once the password is right: one kept after
	// a wrong password would tell whoever continues the attempt that somebody
	// has the login name.
	owner *passwordOwner
}

// passwordOwner is who a login name names.
type passwordOwner struct {
	// userID is empty when the login name names nobody.
	userID string
	// refused is set for a user who may not sign in with a password. The proof
	// is then rejected whatever the password is, at the cost of a wrong one.
	refused bool
}

func (PasswordProof) proofCheckType() domain.AuthCheckType { return domain.AuthCheckTypePassword }

// PasskeyProof carries the raw WebAuthn assertion response bytes.
type PasskeyProof struct {
	AssertionResponse []byte
}

func (PasskeyProof) proofCheckType() domain.AuthCheckType { return domain.AuthCheckTypePasskey }

// PasskeyRegistrationProof carries the raw WebAuthn attestation response bytes.
type PasskeyRegistrationProof struct {
	AttestationResponse []byte
	// Name labels the credential in passkey management surfaces. Optional:
	// when empty, a name is derived from the credential itself
	// ([domain.GeneratePasskeyCredentialName]).
	Name string
	// CreateUser, when set, builds the actions that create the ceremony's
	// user inside the success transaction, so user creation, credential
	// persistence, and check success land atomically. The service invokes it
	// with the stored challenge's authoritative user handle — a caller cannot
	// create a row under a different id than the credential binds to. Only
	// consulted for provisional ceremonies, once the attestation verified and
	// before anything is written, so it is where a caller refuses the user:
	// its error fails the verification without recording a failed check.
	CreateUser func(ctx context.Context, userID string) ([]UserAction, error)
}

func (PasskeyRegistrationProof) proofCheckType() domain.AuthCheckType {
	return domain.AuthCheckTypePasskeyRegistration
}

// ---- Secondary ports -------------------------------------------------------------

type SessionResolver interface {
	Get(ctx context.Context, projectID, sessionID string) (*domain.Session, error)
}

type UserLookup interface {
	GetByAttributes(ctx context.Context, projectID string, schemaURLs []string, attrs []domain.Attribute) (*domain.User, error)
}

// ---- Implementation ----------------------------------------------------------

type authAttemptService struct {
	stmts    StatementPool
	sessions SessionResolver
	users    UserLookup
	userRefs UserRefResolver
	hashers  ProjectHasherResolver
	// defaultVerifier verifies when a project's hasher cannot be resolved.
	defaultVerifier crypto.HashVerifier
	requirements    *AuthenticationPolicy
}

// verifyOnly checks a password without computing a new hash, for a verifier
// whose rehash would not be stored.
type verifyOnly struct{ crypto.HashVerifier }

func (v verifyOnly) VerifyAndRehash(ctx context.Context, encoded, target string) (string, error) {
	return "", v.VerifyHash(ctx, encoded, target)
}

func NewAuthAttemptService(
	stmts StatementPool,
	sessions SessionResolver,
	users UserLookup,
	userRefs UserRefResolver,
	hashers ProjectHasherResolver,
	defaultVerifier crypto.HashVerifier,
	requirements *AuthenticationPolicy,
) AuthAttemptService {
	return &authAttemptService{
		stmts:           stmts,
		sessions:        sessions,
		users:           users,
		userRefs:        userRefs,
		hashers:         hashers,
		defaultVerifier: defaultVerifier,
		requirements:    requirements,
	}
}

// Create creates a new auth attempt.
// If input.SessionID is set, the existing session's verified checks are copied
// into the attempt for step-up auth — no new session is created.
func (s *authAttemptService) Create(ctx context.Context, input CreateAuthAttemptInput) (res *domain.AuthAttempt, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.Create")
	defer end(&err)

	requiredChecks := input.RequiredChecks
	// A nil RequiredChecks means no explicit policy was pinned: the project
	// default-required-checks policy is not wired yet. This does not fall open
	// — [domain.AuthAttempt.IsCompleted] still requires a verified
	// credential-class factor before handoff/exchange, so the bare identifier
	// cannot complete an attempt — so leaving the list nil is safe. Populate it
	// here once the policy engine lands (TODO).

	opts := make([]domain.AuthAttemptOption, 0, 1)
	if input.SessionID != nil {
		if input.NewSession {
			opts = append(opts, domain.WithSession(input.SessionID))
		} else {
			session, err := s.sessions.Get(ctx, input.ProjectID, *input.SessionID)
			if err != nil {
				if errors.Is(err, domain.ErrSessionNotFound()) {
					return nil, domain.ErrAuthAttemptInvalidRequest().WithParent(err).WithMessage("The session was not found.")
				}
				return nil, domain.ErrInternal(err).WithMessage("Failed to load the session.")
			}
			opts = append(opts, domain.WithSession(input.SessionID, session.Factors...))
		}
	}

	attempt, err := domain.NewAuthAttempt(input.ProjectID, requiredChecks, opts...)
	if err != nil {
		return nil, err
	}
	attempt.Internal = input.Internal
	attempt.DeploymentID = input.DeploymentID
	attempt.ReleaseID = input.ReleaseID
	attempt.FlowID = input.FlowID
	// The attempt is a carrier: the provider's callback and the handoff
	// exchange reach their chain through it.
	if attempt.CorrelationID, err = audit.EnsureCorrelation(ctx); err != nil {
		return nil, err
	}
	if resolution := RuntimeResolutionFromContext(ctx); resolution != nil {
		if attempt.DeploymentID == "" && resolution.Deployment != nil {
			attempt.DeploymentID = resolution.Deployment.ID
		}
		if attempt.ReleaseID == "" && resolution.Release != nil {
			attempt.ReleaseID = resolution.Release.ID
		}
	}

	if err = s.stmts.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().CreateAuthAttempt(ctx, attempt); err != nil {
			return err
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthAttemptCreated,
			Category:   domain.EventCategoryAuth,
			ProjectID:  attempt.ProjectID,
			EntityType: "auth_attempt",
			EntityID:   attempt.ID,
			UserID:     attempt.ResolvedUserID(),
			SessionID:  attempt.SessionID,
			Payload:    domain.AuthAttemptCreatedPayload{},
		})
	}); err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("Failed to create the auth attempt.")
	}
	return attempt, nil
}

// GetByID retrieves an auth attempt by its ID and all its factors and challenges.
func (s *authAttemptService) GetByID(ctx context.Context, projectID, attemptID string) (_ *domain.AuthAttempt, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.GetByID")
	defer end(&err)

	attempt, err := loadAuthAttempt(ctx, s.stmts.Statements(), projectID, attemptID)
	if err != nil {
		if errors.Is(err, domain.ErrAuthAttemptNotFound()) {
			return nil, err
		}
		return nil, domain.ErrInternal(err).WithMessage("Failed to load the auth attempt.")
	}
	return attempt, nil
}

func (s *authAttemptService) CheckRequirements(ctx context.Context, attempt *domain.AuthAttempt, refusing bool) (err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.CheckRequirements")
	defer end(&err)

	// Every call decides afresh: a denial an earlier evaluation set on the
	// same attempt would otherwise make it look incomplete and skip this one,
	// and with it the decision a refusing caller records.
	attempt.RequirementsUnmet = false
	// Only an attempt that would complete has a decision to report, so an
	// attempt in progress costs no read. A handed-off attempt passed the
	// evaluation of its handoff.
	if attempt.ReleaseID == "" || attempt.Internal || attempt.IsExpired() || attempt.IsHandedOff() || !attempt.IsCompleted() {
		return nil
	}
	// The attempt's release, not the request's: a deployment made after the
	// attempt was created does not change its requirements. As for the
	// passkey challenge, the release is read even when revoked.
	release, err := s.stmts.Statements().GetReleaseByID(ctx, attempt.ProjectID, attempt.ReleaseID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to get the release of the auth attempt")
	}
	decision, err := s.requirements.Check(WithRuntimeResolution(ctx, &RuntimeResolution{Release: release}), attempt.ProjectID, attempt.ResolvedUserID(), attempt.Checks, refusing)
	if err != nil {
		return err
	}
	attempt.RequirementsUnmet = !decision.Allow
	return nil
}

// ListCompletingMethods counts a passkey with user verification, which a
// passkey challenge under mfa_enforced asks for, so a passkey checked without
// it is listed again. The order is passkey, then password.
func (s *authAttemptService) ListCompletingMethods(ctx context.Context, attempt *domain.AuthAttempt) (_ []domain.AuthCheckType, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.ListCompletingMethods")
	defer end(&err)

	userID := attempt.ResolvedUserID()
	if !attempt.RequirementsUnmet || attempt.IsExpired() || userID == "" {
		return nil, nil
	}
	// The release CheckRequirements evaluated under; it is read again so the
	// flows, which list no methods, do not pay for this read.
	release, err := s.stmts.Statements().GetReleaseByID(ctx, attempt.ProjectID, attempt.ReleaseID)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to get the release of the auth attempt")
	}
	ctx = WithRuntimeResolution(ctx, &RuntimeResolution{Release: release})
	passkeys, err := s.stmts.Statements().ListUserPasskeys(ctx, (&database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), attempt.ProjectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
	}).WithLimit(1))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list the passkeys of the user")
	}
	// A password the attempt holds is part of the checks just refused: trying
	// it again gives the same checks, so it is neither read nor tried.
	_, passwordChecked := attempt.FactorByType(domain.AuthCheckTypePassword)
	hasPassword := false
	if !passwordChecked {
		_, err = s.stmts.Statements().GetUserPassword(ctx, database.And(
			database.Equal(database.Col(domain.UserPasswordFieldProjectID), attempt.ProjectID),
			database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
		))
		if err != nil && !isNoRowFound(err) {
			return nil, domain.ErrInternal(err).WithMessage("failed to get the password of the user")
		}
		hasPassword = err == nil
	}

	var enrolled []domain.AuthFactor
	if len(passkeys.Items) > 0 {
		enrolled = append(enrolled, &domain.AuthFactorPasskey{UserID: userID, UserVerified: true})
	}
	if hasPassword {
		enrolled = append(enrolled, &domain.AuthFactorPassword{})
	}
	var methods []domain.AuthCheckType
	for _, factor := range enrolled {
		// A check repeated on the attempt replaces the earlier one, as
		// SetCheck does when the proof is verified.
		next := domain.AuthAttempt{Checks: slices.Clone(attempt.Checks)}
		next.SetCheck(factor)
		decision, err := s.requirements.Check(ctx, attempt.ProjectID, userID, next.Checks, false)
		if err != nil {
			return nil, err
		}
		if decision.Allow {
			methods = append(methods, factor.Type())
		}
	}
	return methods, nil
}

type requestAttemptCacheKey struct{}

// requestAttemptCache holds one auth attempt loaded during a single
// FlowService.Submit call so Usable -> IssueChallenge -> VerifyProof -> Handoff
// reuse the same attempt instead of re-reading it from the database on each
// call. Only FlowService.Submit attaches it to ctx; every direct write or error
// invalidates it. The cached attempt mirrors the stored row: a caller that only
// reports on it evaluates a copy, so no request-local decision leaks into the
// calls after it.
type requestAttemptCache struct {
	projectID string
	attemptID string
	attempt   *domain.AuthAttempt
}

func withRequestAttemptCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, requestAttemptCacheKey{}, &requestAttemptCache{})
}

func invalidateRequestAttemptCache(ctx context.Context) {
	if c, ok := ctx.Value(requestAttemptCacheKey{}).(*requestAttemptCache); ok && c != nil {
		c.projectID = ""
		c.attemptID = ""
		c.attempt = nil
	}
}

// loadAuthAttempt reads the attempt a request acts on and puts the request
// into the attempt's chain, before the request writes anything.
func loadAuthAttempt(ctx context.Context, stmts AuthAttemptStatements, projectID, attemptID string) (*domain.AuthAttempt, error) {
	c, _ := ctx.Value(requestAttemptCacheKey{}).(*requestAttemptCache)
	if c != nil && c.attempt != nil && c.projectID == projectID && c.attemptID == attemptID {
		audit.JoinCorrelation(ctx, c.attempt.CorrelationID)
		return c.attempt, nil
	}
	attempt, err := stmts.GetAuthAttemptByID(ctx, projectID, attemptID)
	if err != nil {
		return nil, err
	}
	if c != nil {
		c.projectID = projectID
		c.attemptID = attemptID
		c.attempt = attempt
	}
	audit.JoinCorrelation(ctx, attempt.CorrelationID)
	return attempt, nil
}

// IssueChallenge issues a challenge for the given check type on an existing attempt.
// For passkey, the user check must already be verified so the user ID is known.
func (s *authAttemptService) IssueChallenge(ctx context.Context, input IssueChallengeInput) (_ *domain.AuthAttempt, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.IssueChallenge")
	defer end(&err)

	attempt, err := loadAuthAttempt(ctx, s.stmts.Statements(), input.ProjectID, input.AttemptID)
	if err != nil {
		return nil, err
	}

	challenge, err := s.buildChallenge(ctx, attempt, input.Challenge)
	if err != nil {
		invalidateRequestAttemptCache(ctx)
		return nil, err
	}

	if err := s.stmts.Statements().SetAuthAttemptChallenge(ctx, input.ProjectID, input.AttemptID, challenge); err != nil {
		invalidateRequestAttemptCache(ctx)
		return nil, err
	}

	return attempt, nil
}

// IssueSSOState mints the state record on an existing attempt. The attempt
// is guarded the way a challenge issue is: expired or handed off attempts
// cannot start an external sign-in.
func (s *authAttemptService) IssueSSOState(ctx context.Context, input IssueSSOStateInput) (res *domain.SSOState, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.IssueSSOState")
	defer end(&err)

	attempt, err := loadAuthAttempt(ctx, s.stmts.Statements(), input.ProjectID, input.AttemptID)
	if err != nil {
		return nil, err
	}
	if err := attempt.PrepareChallenge(domain.AuthCheckTypeSSOCallback); err != nil {
		return nil, err
	}
	state, err := domain.NewSSOState(input.ProjectID, input.ProviderSlug, input.ConnectionRevisionID, input.RedirectURI, input.ReturnTarget, input.PKCEEncrypter)
	if err != nil {
		return nil, err
	}
	invalidateRequestAttemptCache(ctx)
	if err := s.stmts.Statements().IssueSSOState(ctx, input.ProjectID, input.AttemptID, state.Check); err != nil {
		return nil, err
	}
	return state, nil
}

// ConsumeSSOState implements [AuthAttemptService]. The record is stored under
// the state's hash, so the plain state is hashed here and never compared raw.
func (s *authAttemptService) ConsumeSSOState(ctx context.Context, projectID, state, bindingNonce string) (_ *domain.SSOCallbackCheck, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.ConsumeSSOState")
	defer end(&err)

	return s.stmts.Statements().ConsumeSSOState(ctx, projectID, domain.HashSecret(state), bindingNonce)
}

// SetSSOCallbackResult implements [AuthAttemptService]. check is the record
// ConsumeSSOState returned.
func (s *authAttemptService) SetSSOCallbackResult(ctx context.Context, projectID string, check *domain.SSOCallbackCheck, result *domain.SSOCallbackResult, eventType domain.EventType) (err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.SetSSOCallbackResult")
	defer end(&err)

	return s.stmts.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().SetSSOCallbackResult(ctx, projectID, check.StateHash, result); err != nil {
			return err
		}
		// The session and the login flow the event carries live on the attempt.
		attempt, err := loadAuthAttempt(ctx, tx.Statements(), projectID, check.AuthAttemptID)
		if err != nil {
			return err
		}
		// The provider's redirect reaches the callback without the flow's
		// cookie, so the request joins the flow and its chain only through
		// the attempt. Bound before the emit, so the event and the
		// callback's request event carry them alike.
		audit.BindFlow(ctx, attempt.FlowID)
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       eventType,
			Category:   domain.EventCategoryAuth,
			ProjectID:  projectID,
			EntityType: "check",
			EntityID:   check.ID,
			UserID:     attempt.ResolvedUserID(),
			SessionID:  attempt.SessionID,
			Payload: domain.AuthCheckPayload{
				CheckID:       check.ID,
				CheckType:     check.Type().String(),
				AuthAttemptID: check.AuthAttemptID,
			},
		})
	})
}

// VerifyProof verifies the submitted proof against the challenge identified by ChallengeID.
// On success, it persists the verification and marks the attempt complete if all
// required checks are now satisfied.
// On failure, it records the failed attempt for rate-limiting purposes.
func (s *authAttemptService) VerifyProof(ctx context.Context, input VerifyProofInput) (res *domain.AuthAttempt, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.VerifyProof")
	defer end(&err)
	if input.Proof != nil {
		if check, ok := authChecks[input.Proof.proofCheckType()]; ok {
			// err is the named result, so this sees the outcome of every return below.
			defer func() { metrics.RecordAuthOutcome(ctx, check, authResult(err)) }()
		}
	}

	attempt, err := loadAuthAttempt(ctx, s.stmts.Statements(), input.ProjectID, input.AttemptID)
	if err != nil {
		return nil, err
	}
	challenge, factor, txExtra, err := s.verify(ctx, attempt, input.Proof, input.ChallengeID)
	if err != nil {
		invalidateRequestAttemptCache(ctx)
		userProof, ok := input.Proof.(UserProof)
		s.recordProofFailure(ctx, attempt, challenge, !ok || !userProof.Register)
		return nil, err
	}

	err = s.stmts.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		// txExtra carries proof-type-specific writes that must commit atomically
		// with the check success (e.g. registration persists the user row and
		// credential). It runs first so FK ordering holds.
		if txExtra != nil {
			if err := txExtra(ctx, tx.Statements()); err != nil {
				return err
			}
		}
		if err := tx.Statements().AuthAttemptChallengeSucceeded(ctx, input.ProjectID, input.AttemptID, factor, challenge.GetID(), checkUserID(attempt, factor)); err != nil {
			return err
		}
		return emitAuthCheck(ctx, tx.Statements(), attempt, challenge, factor)
	})
	if err != nil {
		invalidateRequestAttemptCache(ctx)
		if guarded := attemptUserGuardError(err); guarded != nil {
			return nil, guarded
		}
		// A provisional registration's create-user action can lose the
		// uniqueness race inside the transaction. Surfacing the stable code
		// explicitly also puts user.already_exists into the generated error
		// unions: erroranalysis cannot look into the txExtra closure.
		if errors.Is(err, domain.ErrUserAlreadyExists()) {
			if unique, ok := errors.AsType[*database.UniqueError](err); ok {
				emitUserCreateFailedBestEffort(ctx, s.stmts.Statements(), input.ProjectID, unique)
			}
			return nil, domain.ErrUserAlreadyExists().WithParent(err)
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, err
	}
	attempt.SetCheck(factor) // Update the attempt with the successful factor for accurate state in the response
	if txExtra != nil {
		invalidateRequestAttemptCache(ctx)
	}

	return attempt, nil
}

// Handoff mints a single-use handoff token for a completed attempt.
// The client exchanges the token at POST /sessions/exchange.
func (s *authAttemptService) Handoff(ctx context.Context, input HandoffInput) (_ *domain.AuthAttempt, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.Handoff")
	defer end(&err)

	attempt, err := loadAuthAttempt(ctx, s.stmts.Statements(), input.ProjectID, input.AttemptID)
	if err != nil {
		return nil, err
	}

	if err := s.CheckRequirements(ctx, attempt, true); err != nil {
		return nil, err
	}
	if err := attempt.PrepareHandoff(); err != nil {
		invalidateRequestAttemptCache(ctx)
		return nil, err
	}

	err = s.stmts.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().HandoffAuthAttempt(ctx, attempt); err != nil {
			return err
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeAuthAttemptHandedOff,
			Category:   domain.EventCategoryAuth,
			ProjectID:  attempt.ProjectID,
			EntityType: "auth_attempt",
			EntityID:   attempt.ID,
			UserID:     attempt.ResolvedUserID(),
			SessionID:  attempt.SessionID,
			Payload:    domain.AuthAttemptHandedOffPayload{},
		})
	})
	if err != nil {
		invalidateRequestAttemptCache(ctx)
		return nil, err
	}
	return attempt, nil
}

// recordDirectAuthFactor upserts a proof-equivalent factor on the attempt and
// emits its auth.check.succeeded event, inside the caller's transaction. A
// direct write is legitimate only when the fact was just established by other
// verified means in the same transaction: a created user during sign-up, a
// user resolved cryptographically from a discoverable assertion, or one whose
// password was right. userID is the user the factor belongs to; storage refuses
// the write with a [*database.GuardError] when the attempt's user does not allow
// it.
func recordDirectAuthFactor(ctx context.Context, stmts AllStatements, attempt *domain.AuthAttempt, factor domain.AuthFactor, userID string) (string, error) {
	invalidateRequestAttemptCache(ctx)
	checkID, err := stmts.SetAuthAttemptFactor(ctx, attempt.ProjectID, attempt.ID, factor, userID)
	if err != nil {
		return "", err
	}
	return checkID, emitDirectAuthFactor(ctx, stmts, attempt, factor, checkID)
}

// bindUser is the write that records the user a verified proof names, for the
// transaction that records the proof's success.
func bindUser(attempt *domain.AuthAttempt, user *domain.AuthFactorUser) func(context.Context, AllStatements) error {
	return func(ctx context.Context, stmts AllStatements) error {
		_, err := recordDirectAuthFactor(ctx, stmts, attempt, user, user.UserID)
		return err
	}
}

// attemptUserGuardError answers a factor write storage refused because the
// attempt's user does not allow it as the in-memory checks do
// ([domain.AuthAttempt.PrepareUserVerification]): the attempt this request
// read was stale, a concurrent request verified a factor for another user.
// It returns nil for any other error.
func attemptUserGuardError(err error) error {
	if !errors.Is(err, &database.GuardError{Guard: database.GuardAuthAttemptUser}) {
		return nil
	}
	return domain.ErrAuthAttemptInvalidRequest().WithParent(err).WithMessage("The user must not be changed after it was authenticated.")
}

// emitDirectAuthFactor records the audit event for a factor written without a
// challenge/proof cycle.
func emitDirectAuthFactor(ctx context.Context, stmts EventStatements, attempt *domain.AuthAttempt, factor domain.AuthFactor, checkID string) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthCheckSucceeded,
		Category:   domain.EventCategoryAuth,
		ProjectID:  attempt.ProjectID,
		EntityType: "check",
		EntityID:   checkID,
		UserID:     checkUserID(attempt, factor),
		SessionID:  attempt.SessionID,
		Payload: domain.AuthCheckPayload{
			CheckID:       checkID,
			CheckType:     factor.Type().String(),
			AuthAttemptID: attempt.ID,
		},
	})
}

// checkUserID is the user a check's event concerns: the one the check itself
// resolved, when its factor names one, else the one the attempt already had.
// factor is nil for a check that failed.
func checkUserID(attempt *domain.AuthAttempt, factor domain.AuthFactor) string {
	var userID string
	switch f := factor.(type) {
	case *domain.AuthFactorUser:
		userID = f.UserID
	case *domain.AuthFactorPasskey:
		userID = f.UserID
	case *domain.AuthFactorPasskeyRegistration:
		userID = f.UserID
	}
	if userID != "" {
		return userID
	}
	return attempt.ResolvedUserID()
}

// emitAuthCheck records a check's outcome. factor is the verified factor of a
// check that succeeded, nil for one that failed.
func emitAuthCheck(ctx context.Context, stmts EventStatements, attempt *domain.AuthAttempt, challenge domain.AuthChallenge, factor domain.AuthFactor) error {
	eventType := domain.EventTypeAuthCheckFailed
	if factor != nil {
		eventType = domain.EventTypeAuthCheckSucceeded
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       eventType,
		Category:   domain.EventCategoryAuth,
		ProjectID:  attempt.ProjectID,
		EntityType: "check",
		EntityID:   challenge.GetID(),
		UserID:     checkUserID(attempt, factor),
		SessionID:  attempt.SessionID,
		Payload: domain.AuthCheckPayload{
			CheckID:       challenge.GetID(),
			CheckType:     challenge.Type().String(),
			AuthAttemptID: attempt.ID,
		},
	})
}

const passkeyRegistrationDefaultUsername = "Passkey account"

// passkeyRegistrationLabels normalizes the browser-visible labels for a
// registration ceremony: a neutral default when no identifier was collected,
// and the username doubling as display name when only it is known.
func passkeyRegistrationLabels(username, displayName string) (string, string) {
	username = strings.TrimSpace(username)
	displayName = strings.TrimSpace(displayName)
	if username == "" {
		return passkeyRegistrationDefaultUsername, ""
	}
	if displayName == "" {
		displayName = username
	}
	return username, displayName
}

// passkeyRegistrationUsername is the username a registration ceremony shows:
// the caller's, or else the designated identifier of the existing user a flow enrolls.
func (s *authAttemptService) passkeyRegistrationUsername(ctx context.Context, attempt *domain.AuthAttempt, userID string, provisional bool, username string) (string, error) {
	if provisional || attempt.Internal || strings.TrimSpace(username) != "" {
		return username, nil
	}
	refs, err := s.userRefs.ResolveUserRefs(ctx, attempt.ProjectID, []string{userID})
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to resolve the user's identifier")
	}
	// A user deleted mid-attempt is absent and keeps the default label.
	return refs[userID].Identifier, nil
}

func parseOrigins(raw []string) ([]url.URL, error) {
	origins := make([]url.URL, 0, len(raw))
	for _, o := range raw {
		u, err := url.Parse(o)
		if err != nil {
			return nil, fmt.Errorf("parse origin %q: %w", o, err)
		}
		origins = append(origins, *u)
	}
	return origins, nil
}

// passkeyUserVerification is the user verification a passkey ceremony, a
// sign-in or a registration, asks for: the requested one, unless the release
// the attempt was created under sets mfa_enforced in its authentication policy.
// Then the user schema decides, in the revision that release pins. The flow
// names its schema (schemaURL), and otherwise the attempt's user does. The
// release is read even when revoked.
func (s *authAttemptService) passkeyUserVerification(ctx context.Context, attempt *domain.AuthAttempt, userID, requested, schemaURL string) (string, error) {
	if attempt.ReleaseID == "" {
		return requested, nil
	}
	stmts := s.stmts.Statements()
	release, err := stmts.GetReleaseByID(ctx, attempt.ProjectID, attempt.ReleaseID)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to get the release of the auth attempt")
	}
	pin, ok := release.Pins(domain.ReleasePointerKindPolicy)[domain.PolicyAuthentication]
	if !ok {
		return requested, nil
	}
	policy, err := stmts.GetPolicyRevision(ctx, attempt.ProjectID, pin.RevisionID)
	if err != nil {
		return "", domain.ErrInternal(err).WithMessage("failed to get the authentication policy")
	}
	mfaEnforced, err := domain.PolicyMFAEnforced(policy)
	if err != nil {
		return "", err
	}
	if !mfaEnforced {
		return requested, nil
	}
	// A passkey check, an enrollment included, that leaves the attempt short
	// of two factor types verified no user: another passkey helps only with
	// user verification, and required_factors lists the passkey for that.
	// Asking less would let the same authenticator skip it again. With a
	// password the attempt has both types, so a step-up keeps the schema's
	// value and a security key without a PIN still works.
	if _, ok := attempt.FactorByClass(domain.AuthCheckTypePasskey); ok && domain.FactorTypes(attempt.Checks) < 2 {
		return string(protocol.VerificationRequired), nil
	}
	if schemaURL == "" && userID != "" {
		user, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), attempt.ProjectID),
			database.Equal(database.Col(domain.UserFieldID), userID),
		), UserQueryOptions{})
		// A user deleted after the identifier check has no schema to read:
		// the challenge goes on as for a user not known yet.
		switch {
		case isNoRowFound(err):
		case err != nil:
			return "", domain.ErrInternal(err).WithMessage("failed to get user from database")
		default:
			schemaURL = user.SchemaURL
		}
	}
	var document *jsonschema.Schema
	if schemaURL != "" {
		pinned, declared, err := pinnedUserSchema(ctx, stmts, release.Pins(domain.ReleasePointerKindSchema), attempt.ProjectID, schemaURL)
		if err != nil {
			return "", err
		}
		if !declared {
			return "", domain.ErrInternal(domain.ErrJSONSchemaNotFound()).WithMessage("failed to get the user schema")
		}
		document = pinned
	}
	return domain.PasskeyUserVerificationUnderMFA(requested, document)
}

// buildChallenge constructs the challenge for the given check type.
func (s *authAttemptService) buildChallenge(ctx context.Context, attempt *domain.AuthAttempt, challenge Challenge) (domain.AuthChallenge, error) {
	switch typ := challenge.(type) {
	case UserChallenge:
		if err := attempt.PrepareUserChallenge(); err != nil {
			return nil, err
		}
		return attempt.SetUserChallenge(), nil

	case PasswordChallenge:
		prepare := attempt.PreparePasswordChallenge
		if typ.withOwner {
			prepare = attempt.PrepareUserChallenge
		}
		if err := prepare(); err != nil {
			return nil, err
		}
		return attempt.SetPasswordChallenge(), nil

	case PasskeyChallenge:
		// userID is set only after a completed check: before one, the
		// challenge lists no credentials. The user verification still follows
		// the identified user's schema.
		userID, err := attempt.PreparePasskeyChallenge()
		if err != nil {
			return nil, err
		}
		var passkeys []*domain.UserPasskey
		if userID != "" {
			passkeys, err = s.listUserPasskeys(ctx, attempt.ProjectID, userID)
			if err != nil {
				return nil, domain.ErrInternal(err).WithMessage("failed to load user passkeys")
			}
		}
		verification, err := s.passkeyUserVerification(ctx, attempt, attempt.ResolvedUserID(), typ.UserVerification, typ.UserSchemaURL)
		if err != nil {
			return nil, err
		}
		passkeyChallenge, err := domain.CreatePasskeyChallenge(userID, passkeys, verification, typ.RPID, typ.RPOrigins)
		if err != nil {
			return nil, err
		}
		return attempt.SetPasskeyChallenge(passkeyChallenge), nil

	case PasskeyRegistrationChallenge:
		// The passkeys of a pinned user decide which checks the enrollment
		// takes, and the ceremony excludes them. A provisional ceremony has
		// no user yet, so it lists none.
		var passkeys []*domain.UserPasskey
		pinned, ok := domain.CheckAs[*domain.AuthFactorUser](attempt, domain.AuthCheckTypeUser)
		if ok {
			var err error
			passkeys, err = s.listUserPasskeys(ctx, attempt.ProjectID, pinned.UserID)
			if err != nil {
				return nil, domain.ErrInternal(err).WithMessage("failed to load user passkeys")
			}
		}
		userID, provisional, err := attempt.PreparePasskeyRegistrationChallenge(typ.UserID, len(passkeys) > 0)
		if err != nil {
			if ok {
				s.recordPasskeyEnrollmentRefusal(ctx, attempt, pinned.UserID, err, typ.SSOReauthFollows)
			}
			return nil, err
		}
		// A provisional handle becomes a user id at verification, so it must
		// be server-minted: a caller-supplied handle is kept only when it
		// matches the attempt's own in-flight provisional ceremony (a
		// re-issued challenge); any other handle is replaced by a fresh mint.
		// Enrollment for an existing user always rides a verified user factor
		// on the attempt — every authenticated path persists one, including
		// discoverable passkey login — so store-existence is never consulted.
		// The user factor alone is an identifier; the domain also requires a
		// verified credential beside it, or an internal attempt.
		if provisional && userID != "" && !attempt.HasProvisionalRegistrationHandle(userID) {
			userID = ""
		}
		if userID == "" {
			userID, err = s.stmts.Statements().NewManagedID(string(domain.PrefixUser))
			if err != nil {
				return nil, domain.ErrInternal(err).WithMessage("failed to mint user id")
			}
		}
		verification, err := s.passkeyUserVerification(ctx, attempt, userID, "", typ.UserSchemaURL)
		if err != nil {
			return nil, err
		}
		username, err := s.passkeyRegistrationUsername(ctx, attempt, userID, provisional, typ.Username)
		if err != nil {
			return nil, err
		}
		username, displayName := passkeyRegistrationLabels(username, typ.DisplayName)
		registrationChallenge, err := domain.CreatePasskeyRegistrationChallenge(userID, username, displayName, passkeys, verification, typ.RPID, typ.RPOrigins)
		if err != nil {
			// The WebAuthn library rejects malformed relying-party
			// configuration (empty rp id, bad origins) — caller input, not a
			// server fault.
			return nil, domain.ErrAuthAttemptInvalidRequest().WithParent(err).WithMessage("invalid relying-party configuration")
		}
		check := attempt.SetPasskeyRegistrationChallenge(registrationChallenge, provisional)
		check.WaitingUser = typ.WaitingUser
		return check, nil

	default:
		return nil, domain.ErrAuthAttemptInvalidRequest()
	}
}

// resolveIdentifier finds the user a login name identifies.
//
// With an attribute name, the flow path, it looks the value up in that
// property among the users of every revision of the flow's bound schema (ADR
// 058 §5). Users keep the revision they were created under while the flow runs
// on the newest one, and a same-named property on another schema can neither
// match nor collide. The bound schema comes from the stored flow, so one the
// project does not hold is an internal error, not a rejected proof. So is a
// users read that fails for any reason other than finding no user or several.
//
// Without one, the direct-API path, the value resolves against the designated
// identifiers of every schema in the project. Any status, as the flow path:
// whether a login may reach an inactive user is decided with status
// enforcement, not here.
func (s *authAttemptService) resolveIdentifier(ctx context.Context, projectID string, p UserProof) (*domain.User, error) {
	if p.AttributeName != "" {
		schemaURLs, err := userSchemaRevisionURLs(ctx, s.stmts.Statements(), projectID, p.UserSchemaURL)
		if errors.Is(err, domain.ErrJSONSchemaNotFound()) {
			return nil, domain.ErrInternal(err).WithMessage("user schema revision not found")
		}
		if err != nil {
			return nil, err
		}
		user, err := s.users.GetByAttributes(ctx, projectID, schemaURLs, []domain.Attribute{{
			Key:   domain.AttributeKey(p.AttributeName),
			Value: p.LoginName,
		}})
		_, noRow := errors.AsType[*database.NoRowFoundError](err)
		_, manyRows := errors.AsType[*database.MultipleRowsFoundError](err)
		if err != nil && !noRow && !manyRows {
			return nil, domain.ErrInternal(err).WithMessage("failed to look up the user")
		}
		return user, err
	}
	return resolveDesignatedUser(ctx, s.stmts.Statements(), projectID, p.LoginName, false, "auth_attempt")
}

// verify dispatches proof verification to the appropriate secondary port.
// Returns the checker to persist (always, even on failure), an optional
// closure with extra writes that must commit atomically with the check
// success, and any error.
func (s *authAttemptService) verify(ctx context.Context, attempt *domain.AuthAttempt, proof Proof, challengeID string) (domain.AuthChallenge, domain.AuthFactor, func(context.Context, AllStatements) error, error) {
	switch p := proof.(type) {
	case UserProof:
		userChallenge, err := attempt.PrepareUserVerification(challengeID)
		if err != nil {
			return nil, nil, nil, err
		}
		user, err := s.resolveIdentifier(ctx, attempt.ProjectID, p)
		if errors.Is(err, domain.ErrInternal(nil)) {
			// A fault on the server's side says nothing about the login name:
			// no failed check, and the flow must not route it as user not found.
			return nil, nil, nil, err
		}
		if err != nil {
			return userChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(err)
		}
		return userChallenge, attempt.SetUserFactor(user), nil, nil

	case PasswordProof:
		var (
			refused bool
			txExtra func(context.Context, AllStatements) error
		)
		if p.owner != nil {
			if err := attempt.PrepareUserChallenge(); err != nil {
				return nil, nil, nil, err
			}
			refused = p.owner.refused
			// Set in memory at once, because the event of a wrong password names
			// the user too.
			txExtra = bindUser(attempt, attempt.SetUserFactor(&domain.User{ID: p.owner.userID}))
		}
		passwordChallenge, userFactor, err := attempt.PreparePasswordVerification(challengeID)
		if err != nil {
			return nil, nil, nil, err
		}
		password, err := s.stmts.Statements().GetUserPassword(ctx, database.And(
			database.Equal(database.Col(domain.UserPasswordFieldProjectID), attempt.ProjectID),
			database.Equal(database.Col(domain.UserPasswordFieldUserID), userFactor.UserID),
		))
		if err != nil && !isNoRowFound(err) {
			// As for a fault of the user lookup above: nobody checked the
			// password, so no failed check.
			return nil, nil, nil, domain.ErrInternal(err).WithMessage("failed to read the user's password")
		}
		if err != nil || refused {
			if busy := spendPasswordCheck(ctx, s.hashers, attempt.ProjectID, p.Password); busy != nil {
				return nil, nil, nil, busy
			}
			return passwordChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(err)
		}
		// Verifying with the project's hasher moves an outdated hash to the
		// project's method. When the policy no longer resolves, the default
		// verifies instead: it reads what the project's hasher would. A hash
		// above the limits, or whose algorithm was removed from the verifiers,
		// stays unreadable, as it is for any project.
		// The default's method is not the project's, so it computes no rehash.
		hasher, resolveErr := s.hashers.HasherForProject(ctx, attempt.ProjectID)
		var verifier crypto.RehashingVerifier = hasher
		if resolveErr != nil {
			getLoggingContext(ctx, "auth_attempt").WarnContext(ctx, "resolving the project's password hasher failed, verifying with the default and not storing a rehash",
				slog.String("project_id", attempt.ProjectID),
				slog.Any("error", resolveErr),
			)
			verifier = verifyOnly{s.defaultVerifier}
		}
		// A variable of its own: err is returned as is above, and the error
		// response generator would count a wrong password as returnable there.
		verifyCtx, end := startSpan(ctx, "password.Verify")
		start := time.Now()
		updated, verifyErr := password.Verify(verifyCtx, p.Password, verifier)
		spanErr := verifyErr
		if errors.Is(spanErr, crypto.ErrRehashFailed) {
			// The password matched; the warning below logs the failed rehash.
			spanErr = nil
		}
		end(&spanErr)
		metrics.RecordPasswordVerification(ctx, metrics.PasswordLogin, passwordResult(updated, verifyErr), time.Since(start))
		switch {
		case errors.Is(verifyErr, crypto.ErrRehashFailed):
			getLoggingContext(ctx, "auth_attempt").WarnContext(ctx, "the password matched but could not be rehashed",
				slog.String("project_id", attempt.ProjectID),
				slog.String("user_id", userFactor.UserID),
				slog.Any("error", verifyErr),
			)
		case errors.Is(verifyErr, domain.ErrUserPasswordInvalid()):
			if errors.Is(verifyErr, crypto.ErrBoundsError) {
				// Answered like a wrong password, so only the log tells.
				getLoggingContext(ctx, "auth_attempt").WarnContext(ctx, "the stored password hash is above password_hasher.limits, so it was not checked",
					slog.String("project_id", password.ProjectID),
					slog.String("user_id", password.UserID),
					slog.Any("error", verifyErr),
				)
				if busy := spendPasswordCheck(ctx, s.hashers, attempt.ProjectID, p.Password); busy != nil {
					return nil, nil, nil, busy
				}
			}
			return passwordChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(verifyErr)
		case errors.Is(verifyErr, domain.ErrUserPasswordHashingBusy()):
			// The check never ran: no failed check, as for a fault above, or
			// the server's load would lock the user out. Rebuilt rather than
			// returned as is, so the generator does not count the wrong
			// password Verify also answers with as returnable here.
			return nil, nil, nil, domain.ErrUserPasswordHashingBusy().WithParent(verifyErr)
		case verifyErr != nil:
			// The caller gave up while the check waited for its slot.
			return nil, nil, nil, domain.ErrInternal(verifyErr)
		case !updated.IsZero():
			// Best-effort: the password already matched, and the next sign-in
			// rehashes again.
			if err := s.stmts.Statements().UpdateUserPasswordHash(ctx, password, updated); err != nil {
				getLoggingContext(ctx, "auth_attempt").WarnContext(ctx, "storing the password rehash failed",
					slog.String("project_id", password.ProjectID),
					slog.String("user_id", password.UserID),
					slog.Any("error", err),
				)
			}
		}
		return passwordChallenge, attempt.SetPasswordFactor(), txExtra, nil

	case PasskeyProof:
		challenge, userFactor, err := attempt.PreparePasskeyVerification(challengeID)
		if err != nil {
			return nil, nil, nil, err
		}
		passkeyChallenge := challenge.(*domain.AuthChallengePasskey)
		// userID is empty for a discoverable (usernameless) login; the user is then resolved
		// from the assertion's user handle inside VerifyPasskeyChallenge. An identified user
		// on a discoverable challenge (issued before a completed check, so it listed no
		// credentials) restricts that resolution to the identified user. The user's passkeys
		// are loaded up front only for a challenge that listed them.
		var (
			userID   string
			passkeys []*domain.UserPasskey
		)
		if userFactor != nil {
			userID = userFactor.UserID
		}
		if userID != "" && passkeyChallenge.IsIdentified() {
			passkeys, err = s.listUserPasskeys(ctx, attempt.ProjectID, userID)
			if err != nil {
				return nil, nil, nil, err
			}
		}
		verification, err := domain.VerifyPasskeyChallenge(
			passkeyChallenge.PasskeyChallenge,
			p.AssertionResponse,
			userID,
			passkeys,
			func(userID string) ([]*domain.UserPasskey, error) {
				return s.listUserPasskeys(ctx, attempt.ProjectID, userID)
			},
		)
		if err != nil {
			// A domain error is the passkey lookup failing, not the proof: it
			// stays a server fault and is not recorded against the challenge.
			if _, fault := errors.AsType[domain.Error](err); fault {
				return nil, nil, nil, err
			}
			return passkeyChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(err)
		}
		// Fail closed: an identified attempt is signed in only by its own user's passkey.
		if userID != "" && verification.UserID != userID {
			return passkeyChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(domain.ErrPasskeyOtherUser)
		}
		// Discoverable login resolves the user cryptographically from the assertion; bind it onto
		// the attempt — including the persisted user check row, which downstream consumers
		// (exchange user binding, password step-up, enrollment targeting) key on — so the
		// subject is pinned and the session/handoff carries the user id. For an identified
		// login the user factor is already present and unchanged.
		var txExtra func(context.Context, AllStatements) error
		if userFactor == nil && verification.UserID != "" {
			txExtra = bindUser(attempt, attempt.SetUserFactor(&domain.User{ID: verification.UserID}))
		}
		// Use the verified user as the source of truth: it is set for both identified and
		// discoverable logins, whereas userFactor is nil in the discoverable case.
		s.recordPasskeyUsage(ctx, attempt.ProjectID, verification)
		return passkeyChallenge, attempt.SetPasskeyFactor(verification), txExtra, nil

	case PasskeyRegistrationProof:
		userHasPasskey := false
		pinned, ok := domain.CheckAs[*domain.AuthFactorUser](attempt, domain.AuthCheckTypeUser)
		if ok {
			opts := &database.ListOptions[domain.UserPasskeyField]{
				Filter: database.And(
					database.Equal(database.Col(domain.UserPasskeyFieldProjectID), attempt.ProjectID),
					database.Equal(database.Col(domain.UserPasskeyFieldUserID), pinned.UserID),
				),
			}
			passkeys, err := s.stmts.Statements().ListUserPasskeys(ctx, opts.WithLimit(1))
			if err != nil {
				return nil, nil, nil, domain.ErrInternal(err).WithMessage("failed to load user passkeys")
			}
			userHasPasskey = len(passkeys.Items) > 0
		}
		registrationChallenge, err := attempt.PreparePasskeyRegistrationVerification(challengeID, userHasPasskey)
		if err != nil {
			if ok {
				s.recordPasskeyEnrollmentRefusal(ctx, attempt, pinned.UserID, err, false)
			}
			return nil, nil, nil, err
		}
		newPasskey, err := domain.VerifyPasskeyRegistration(registrationChallenge.PasskeyRegistrationChallenge, p.AttestationResponse, p.Name)
		if err != nil {
			return registrationChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(err)
		}
		// The stored challenge is authoritative for the credential's owner.
		newPasskey.ProjectID = attempt.ProjectID
		newPasskey.UserID = registrationChallenge.UserID
		var createActions []UserAction
		if registrationChallenge.Provisional && p.CreateUser != nil {
			// The factory receives the challenge's handle, so the created row
			// cannot diverge from the user the credential binds to. A refusal
			// returns no challenge: the attestation verified, so no failure is
			// recorded against it.
			createActions, err = p.CreateUser(ctx, registrationChallenge.UserID)
			if err != nil {
				return nil, nil, nil, err
			}
			for _, action := range createActions {
				if err := action.Prepare(ctx); err != nil {
					return nil, nil, nil, err
				}
			}
		}
		// Captured before the in-memory pin below: writing the user check
		// without a proof is only legitimate when no user factor exists yet
		// (provisional sign-up, or enrollment for a user pinned in flow state
		// only). Re-enrolling on an authenticated attempt must not rewrite
		// the proof-backed user check or emit a synthetic check event.
		_, hadUserFactor := domain.CheckAs[*domain.AuthFactorUser](attempt, domain.AuthCheckTypeUser)
		factor := attempt.SetPasskeyRegistrationFactor(newPasskey)
		userFactor := attempt.SetUserFactor(&domain.User{ID: registrationChallenge.UserID})
		txExtra := func(ctx context.Context, stmts AllStatements) error {
			for _, action := range createActions {
				if err := action.Apply(ctx, stmts); err != nil {
					return err
				}
			}
			if err := stmts.CreateUserPasskey(ctx, newPasskey); err != nil {
				return fmt.Errorf("passkey registration: store credential: %w", err)
			}
			// The credential row's identity rides on the factor so the caller
			// can answer from the verify result without a read-back.
			factor.PasskeyID = newPasskey.ID
			factor.Name = newPasskey.Name
			if !hadUserFactor {
				if _, err := recordDirectAuthFactor(ctx, stmts, attempt, userFactor, userFactor.UserID); err != nil {
					return err
				}
			}
			return audit.Emit(ctx, stmts, audit.EmitSpec{
				Type:       domain.EventTypeAuthFactorPasskeyEnrolled,
				Category:   domain.EventCategoryAuth,
				ProjectID:  attempt.ProjectID,
				EntityType: "user_passkey",
				EntityID:   newPasskey.ID,
				UserID:     registrationChallenge.UserID,
				SessionID:  attempt.SessionID,
				Payload: domain.AuthFactorPayload{
					UserID:   registrationChallenge.UserID,
					FactorID: newPasskey.ID,
				},
			})
		}
		return registrationChallenge, factor, txExtra, nil

	default:
		return nil, nil, nil, domain.ErrAuthAttemptInvalidRequest().WithMessage("unsupported proof type")
	}
}

// recordProofFailure records a failed proof for rate limiting — best effort,
// never shadowing the original error — and, when emit is set, its
// auth.check.failed. Skipped when verify could not identify a challenge row.
func (s *authAttemptService) recordProofFailure(ctx context.Context, attempt *domain.AuthAttempt, challenge domain.AuthChallenge, emit bool) {
	if challenge == nil {
		return
	}
	_ = s.stmts.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().AuthAttemptChallengeFailed(ctx, attempt.ProjectID, attempt.ID, challenge); err != nil {
			return err
		}
		if !emit {
			return nil
		}
		return emitAuthCheck(ctx, tx.Statements(), attempt, challenge, nil)
	})
}

// recordPasskeyEnrollmentRefusal writes auth.factor.passkey.enrollment_refused
// when err refuses a passkey enrollment for the user, best effort and outside
// any transaction: the refusal writes nothing else, and a failed emit never
// shadows err. Any other error writes nothing.
//
// A flow's attempt records each reason once: a visitor who resubmits
// passkey_register would otherwise write an event, and send a webhook, on
// every click. The events of one flow are a range of their own index.
//
// With ssoReauthFollows the caller sends the user to the provider again when
// the external sign-in is not recent. That refusal is a step of an enrollment
// that can still succeed, so it writes no event.
func (s *authAttemptService) recordPasskeyEnrollmentRefusal(ctx context.Context, attempt *domain.AuthAttempt, userID string, err error, ssoReauthFollows bool) {
	refusal, ok := errors.AsType[domain.Error](err)
	if !ok || !errors.Is(err, domain.ErrAuthAttemptUnmetAuthenticationRequirements()) {
		return
	}
	details, _ := refusal.Details.(map[string]any)
	reason, _ := details["reason"].(string)
	if reason == "" || ssoReauthFollows && reason == domain.PasskeyEnrollmentRefusedExternalSignInNotRecent {
		return
	}
	stmts := s.stmts.Statements()
	if attempt.FlowID != "" {
		audit.BindFlow(ctx, attempt.FlowID)
		recorded, err := stmts.ListEvents(ctx, &database.ListOptions[domain.EventField]{
			Filter: database.And(
				database.Equal(database.Col(domain.EventFieldProjectID), attempt.ProjectID),
				database.Equal(database.Col(domain.EventFieldFlowID), attempt.FlowID),
				database.Equal(database.Col(domain.EventFieldEventType), domain.EventTypeAuthFactorPasskeyEnrollmentRefused),
			),
			Pagination: database.Page[domain.EventField]{Limit: 10, OrderBy: events.CreatedAtDesc()},
		})
		if err != nil {
			getLoggingContext(ctx, "auth_attempt").WarnContext(ctx, "failed to read earlier auth.factor.passkey.enrollment_refused", slog.Any("error", err))
			return
		}
		for _, event := range recorded.Items {
			var payload domain.AuthFactorPasskeyEnrollmentRefusedPayload
			if json.Unmarshal(event.Payload, &payload) == nil && payload.AuthAttemptID == attempt.ID && payload.Reason == reason {
				return
			}
		}
	}
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthFactorPasskeyEnrollmentRefused,
		Category:   domain.EventCategoryAuth,
		ProjectID:  attempt.ProjectID,
		EntityType: "user",
		EntityID:   userID,
		UserID:     userID,
		SessionID:  attempt.SessionID,
		Payload: domain.AuthFactorPasskeyEnrollmentRefusedPayload{
			AuthAttemptID: attempt.ID,
			Reason:        reason,
		},
	}); err != nil {
		getLoggingContext(ctx, "auth_attempt").WarnContext(ctx, "failed to emit auth.factor.passkey.enrollment_refused", slog.Any("error", err))
	}
}

// BeginPasskeyEnrollment starts a management-plane enrollment ceremony on an
// internal attempt (see the interface doc).
func (s *authAttemptService) BeginPasskeyEnrollment(ctx context.Context, input BeginPasskeyEnrollmentInput) (_ *BeginPasskeyEnrollmentOutput, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.BeginPasskeyEnrollment")
	defer end(&err)

	return s.beginPasskeyEnrollment(ctx, input, nil)
}

// beginPasskeyEnrollment starts an enrollment ceremony on an internal attempt,
// bound to sessionID when the user asks for it themselves. NewSession keeps the
// session's checks out of the attempt.
func (s *authAttemptService) beginPasskeyEnrollment(ctx context.Context, input BeginPasskeyEnrollmentInput, sessionID *string) (*BeginPasskeyEnrollmentOutput, error) {
	attempt, err := s.Create(ctx, CreateAuthAttemptInput{ProjectID: input.ProjectID, Internal: true, SessionID: sessionID, NewSession: sessionID != nil})
	if err != nil {
		return nil, err
	}
	// Pin the target user before issuing: the management caller (user.write)
	// vouches for the enrollment target, and the pinned factor is what makes
	// the ceremony non-provisional.
	userFactor := attempt.SetUserFactor(&domain.User{ID: input.UserID})
	if err := s.stmts.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		_, err := recordDirectAuthFactor(ctx, tx.Statements(), attempt, userFactor, userFactor.UserID)
		return err
	}); err != nil {
		return nil, err
	}

	issued, err := s.IssueChallenge(ctx, IssueChallengeInput{
		ProjectID: input.ProjectID,
		AttemptID: attempt.ID,
		Challenge: PasskeyRegistrationChallenge{
			UserID:      input.UserID,
			Username:    input.Username,
			DisplayName: input.DisplayName,
			RPID:        input.RPID,
			RPOrigins:   input.RPOrigins,
		},
	})
	if err != nil {
		return nil, err
	}
	check, ok := issued.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
	if !ok {
		return nil, domain.ErrInternal(nil).WithMessage("registration challenge missing after issue")
	}
	registrationCh, ok := check.(*domain.AuthChallengePasskeyRegistration)
	if !ok {
		return nil, domain.ErrInternal(nil).WithMessage("unexpected registration challenge type")
	}
	options, err := domain.BuildPasskeyCreationOptions(registrationCh)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to build creation options")
	}
	return &BeginPasskeyEnrollmentOutput{RegistrationID: attempt.ID, Options: options}, nil
}

// FinishPasskeyEnrollment verifies the attestation and consumes the internal
// attempt atomically (see the interface doc).
func (s *authAttemptService) FinishPasskeyEnrollment(ctx context.Context, input FinishPasskeyEnrollmentInput) (_ *FinishPasskeyEnrollmentOutput, err error) {
	ctx, end := startSpan(ctx, "AuthAttemptService.FinishPasskeyEnrollment")
	defer end(&err)

	attempt, err := loadAuthAttempt(ctx, s.stmts.Statements(), input.ProjectID, input.RegistrationID)
	if err != nil {
		return nil, err
	}
	if !attempt.Internal {
		// An ordinary attempt id must not be consumable as an enrollment
		// ceremony; report it like a consumed one.
		return nil, domain.ErrAuthAttemptNotFound()
	}
	check, ok := attempt.ChallengeByType(domain.AuthCheckTypePasskeyRegistration)
	if !ok {
		return nil, domain.ErrAuthAttemptStaleChallenge()
	}
	registrationCh, ok := check.(*domain.AuthChallengePasskeyRegistration)
	if !ok {
		return nil, domain.ErrInternal(nil).WithMessage("unexpected registration challenge type")
	}
	if registrationCh.UserID != input.UserID {
		return nil, domain.ErrAuthAttemptInvalidRequest().WithMessage("The registration does not belong to this user.")
	}

	proof := PasskeyRegistrationProof{AttestationResponse: input.Attestation, Name: input.Name}
	challenge, factor, txExtra, err := s.verify(ctx, attempt, proof, check.GetID())
	if err != nil {
		s.recordProofFailure(ctx, attempt, challenge, true)
		return nil, err
	}
	err = s.stmts.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if input.Guard != nil {
			if err := input.Guard(ctx, tx.Statements()); err != nil {
				return err
			}
		}
		if txExtra != nil {
			if err := txExtra(ctx, tx.Statements()); err != nil {
				return err
			}
		}
		if err := tx.Statements().AuthAttemptChallengeSucceeded(ctx, attempt.ProjectID, attempt.ID, factor, challenge.GetID(), checkUserID(attempt, factor)); err != nil {
			return err
		}
		if err := emitAuthCheck(ctx, tx.Statements(), attempt, challenge, factor); err != nil {
			return err
		}
		// Consume the internal attempt in the same transaction: the ceremony
		// outcome is fully audited by the check and enrollment events, and
		// the row must never be read, replayed, or handed off (same
		// no-attempt-event precedent as the exchange's delete).
		return tx.Statements().DeleteAuthAttemptByID(ctx, attempt.ProjectID, attempt.ID)
	})
	if err != nil {
		invalidateRequestAttemptCache(ctx)
		if guarded := attemptUserGuardError(err); guarded != nil {
			return nil, guarded
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, err
	}
	registrationFactor, ok := factor.(*domain.AuthFactorPasskeyRegistration)
	if !ok || registrationFactor.PasskeyID == "" {
		return nil, domain.ErrInternal(nil).WithMessage("registration factor missing after verify")
	}
	return &FinishPasskeyEnrollmentOutput{
		PasskeyID: registrationFactor.PasskeyID,
		Name:      registrationFactor.Name,
		CreatedAt: registrationFactor.GetLastVerifiedAt(),
	}, nil
}

// recordPasskeyUsage persists sign count, backup state, and last-used time after a
// successful assertion. Best-effort: write failure must not reject an otherwise valid proof.
func (s *authAttemptService) recordPasskeyUsage(ctx context.Context, projectID string, v *domain.PasskeyVerification) {
	_ = s.stmts.Statements().UpdateUserPasskey(
		ctx,
		userPasskeyKeyFilter(projectID, v.UserID, domain.EncodePasskeyCredentialID(v.CredentialID)),
		&domain.UserPasskeySignCountUpdate{SignCount: int64(v.SignCount)},
		&domain.UserPasskeyBackupStateUpdate{BackupState: v.BackupState},
		&domain.UserPasskeyLastUsedAtUpdate{LastUsedAt: time.Now()},
	)
}

func (s *authAttemptService) listUserPasskeys(ctx context.Context, projectID, userID string) ([]*domain.UserPasskey, error) {
	result, err := s.stmts.Statements().ListUserPasskeys(ctx, &database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
	})
	if err != nil {
		return nil, err
	}
	return result.Items, nil
}

func userPasskeyKeyFilter(projectID, userID, credentialID string) database.Filter[domain.UserPasskeyField] {
	return database.And(
		database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		database.Equal(database.Col(domain.UserPasskeyFieldCredentialID), credentialID),
	)
}

var _ AuthAttemptService = (*authAttemptService)(nil)
