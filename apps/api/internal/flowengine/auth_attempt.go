package flowengine

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// AuthAttemptService is the [StateMachine]'s narrow view of the
// auth-attempt domain. Submit* calls collapse the underlying
// issue-then-verify cycle so the state machine never sees challenge
// IDs. Identifier no-match and password failure surface as
// [domain.ErrAuthAttemptProofRejected] (use [errors.Is]).
//
// A two-phase ceremony (a passkey sign-in or registration) cannot collapse
// issue and verify into one call: [IssueChallenge] mints what the client
// runs, and [VerifyChallenge] checks the proof it returns. Both are generic
// over the check type, so a new ceremony adds a [ChallengeParams], not a
// method. The state machine threads the challenge id between the two via
// [State.PendingChallenge].
type AuthAttemptService interface {
	// Start creates the attempt the flow runs on. sessionUserID is the user
	// the attempt carries from its session when that user is active and of
	// in.UserSchemaURL; it is empty otherwise, and always when
	// in.UserSchemaURL is.
	Start(ctx context.Context, in CreateAttemptInput) (attemptID, sessionUserID string, err error)
	// Usable reports whether the attempt still takes submissions: it exists,
	// has not expired and has not been handed off.
	Usable(ctx context.Context, projectID, attemptID string) (bool, error)
	// Completed reports whether the attempt has proven who the person is: it
	// is usable, and a handoff of it would succeed. It returns
	// ErrFlowRestartRequired when the attempt is deleted.
	Completed(ctx context.Context, projectID, attemptID string) (bool, error)
	// HasCompletedCheck reports whether the attempt verified anything beyond
	// identifier binding (password, passkey, SSO, invitation). Enrollment
	// narrowing waits for this so a caller with only an email cannot infer
	// enrolled methods (ADR 097).
	HasCompletedCheck(ctx context.Context, projectID, attemptID string) (bool, error)
	SubmitIdentifier(ctx context.Context, in SubmitIdentifierInput) (userID string, err error)
	SubmitPassword(ctx context.Context, in SubmitPasswordInput) error
	// SubmitInvitation redeems a pending user_activation invitation token,
	// pins the invited user on the attempt, and records a non-credential
	// invitation factor. The invitation stays pending until a later
	// credential mutation accepts it.
	SubmitInvitation(ctx context.Context, in SubmitInvitationInput) (userID string, err error)
	// IssueChallenge mints a challenge of the params' check type on the
	// attempt and returns its id plus the options the client runs the
	// ceremony with.
	IssueChallenge(ctx context.Context, in IssueChallengeInput) (IssuedChallenge, error)
	// VerifyChallenge verifies the proof against the issued challenge and
	// returns the user it authenticated; a check whose user is bound at
	// issue returns none. Rejection surfaces as
	// [domain.ErrAuthAttemptProofRejected], an expired challenge as
	// [domain.ErrAuthAttemptStaleChallenge], and a ceremony whose new user
	// conflicts with an existing one as [domain.ErrUserAlreadyExists].
	VerifyChallenge(ctx context.Context, in VerifyChallengeInput) (userID string, err error)
	// Handoff mints the single-use token the client exchanges for a
	// session. Called by the state machine on the terminal step.
	Handoff(ctx context.Context, in HandoffInput) (HandoffOutput, error)
}

// CreateAttemptInput is the bootstrap input to
// [AuthAttemptService.Start]. SessionID carries the session the flow runs
// against — the anonymous one minted at start, or an existing one for step-up
// — so exchange can upgrade it in place; RequiredChecks overrides the project
// default when pinned.
type CreateAttemptInput struct {
	ProjectID      string
	FlowID         string
	SessionID      *string
	NewSession     bool
	RequiredChecks []domain.AuthCheckType
	// UserSchemaURL is the schema the flow signs in. Set, Start reports the
	// session's user when they are of it.
	UserSchemaURL string
}

// SubmitIdentifierInput names the submitted identifier field
// (AttributeName, e.g. "email") and the user-entered value the
// auth-attempt service resolves to a user. UserSchemaURL is the schema the
// flow is bound to: the lookup matches only users of its revisions.
// Register is set when the flow is signing someone up: the lookup then asks
// whether the identifier is free, and no match is not a failed sign-in.
type SubmitIdentifierInput struct {
	ProjectID     string
	AttemptID     string
	AttributeName string
	Value         string
	UserSchemaURL string
	Register      bool
}

type SubmitPasswordInput struct {
	ProjectID string
	AttemptID string
	Plain     string
}

// SubmitInvitationInput carries the invitation redeem token from the
// reserved invitation field. UserSchemaURL is the flow's bound schema so
// redeem refuses a user outside that revision family.
type SubmitInvitationInput struct {
	ProjectID     string
	AttemptID     string
	Token         string
	UserSchemaURL string
}

// IssueChallengeInput names the attempt a ceremony runs on and what the
// challenge is issued with.
type IssueChallengeInput struct {
	ProjectID string
	AttemptID string
	Params    ChallengeParams
}

// ChallengeParams is what one check type's ceremony is issued with.
type ChallengeParams interface {
	CheckType() domain.AuthCheckType
}

// PasskeyChallengeParams carries the WebAuthn relying-party parameters
// the engine derives from the request. RPOrigins are the allowed origins;
// UserVerification is the requirement (empty defaults to the library
// default). RP params are needed only at issue time — verification re-reads
// them from the persisted challenge. UserSchemaURL is the flow's user schema
// revision, which can raise UserVerification under mfa_enabled.
type PasskeyChallengeParams struct {
	RPID             string
	RPOrigins        []string
	UserVerification string
	UserSchemaURL    string
}

func (PasskeyChallengeParams) CheckType() domain.AuthCheckType {
	return domain.AuthCheckTypePasskey
}

// PasskeyRegistrationChallengeParams carries the relying-party
// parameters and the user context needed to begin a registration ceremony.
// UserID is the stable WebAuthn user handle (empty on a fresh sign-up: the
// attempt service mints a provisional one); Username and DisplayName are
// browser-visible labels when the flow has a collected identifier.
type PasskeyRegistrationChallengeParams struct {
	UserID      string
	Username    string
	DisplayName string
	RPID        string
	RPOrigins   []string
}

func (PasskeyRegistrationChallengeParams) CheckType() domain.AuthCheckType {
	return domain.AuthCheckTypePasskeyRegistration
}

// IssuedChallenge is the issued challenge. Options is the JSON the client
// hands to its authenticator (for passkey, the PublicKeyCredential request or
// creation options); ChallengeID binds the later proof to this issue. UserID
// is the user a check binds at issue: a registration's WebAuthn user handle,
// minted by the attempt service when the params had none. Provisional is true
// when verifying the proof creates that user.
type IssuedChallenge struct {
	ChallengeID string
	UserID      string
	Options     []byte
	Provisional bool
}

// VerifyChallengeInput carries the client's Proof for the challenge
// ChallengeID of type Check. SignUp is set for a check whose verification may
// create the attempt's user.
type VerifyChallengeInput struct {
	ProjectID   string
	AttemptID   string
	Check       domain.AuthCheckType
	ChallengeID string
	Proof       []byte
	SignUp      *ChallengeSignUp
}

// ChallengeSignUp feeds the user creation that runs inside the verify
// transaction when the ceremony is provisional. That creation is a sign-up:
// it first spends the proof submitted under [domain.SignupGate] in GateProofs, bound
// to the flow in State.
type ChallengeSignUp struct {
	UserSchemaURL  string
	UserAttributes map[string]any
	State          *State
	GateProofs     map[string]string
}

type HandoffInput struct {
	ProjectID string
	AttemptID string
}

type HandoffOutput struct {
	Token     string
	ExpiresAt time.Time
}
