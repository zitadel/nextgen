package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
)

const (
	PrefixClaim          ResourcePrefix = "claim"
	PrefixClaimChallenge ResourcePrefix = "claim_challenge"
)

// ClaimWindow is how long after creation an unclaimed project can still be
// claimed. A claim challenge lives as long as the window: it expires when the
// window ends (docs/design/api/on-ramp.md §1, amending ADR 046 §3's ten
// minutes).
const ClaimWindow = 14 * 24 * time.Hour

// ClaimGrace is how long a project stays stopped after its claim window ended
// unclaimed before the claims.lapse job deletes it (on-ramp.md §1).
const ClaimGrace = 7 * 24 * time.Hour

// ClaimStatus is where an anonymously created project is in its claim
// lifecycle, as getProject reports it.
type ClaimStatus string

const (
	// ClaimStatusUnclaimed: created without a credential, window still open.
	ClaimStatusUnclaimed ClaimStatus = "unclaimed"
	// ClaimStatusClaimed: owned by a team, or never needed a claim (created
	// for a person, the platform project).
	ClaimStatusClaimed ClaimStatus = "claimed"
	// ClaimStatusStopped: the window ended unclaimed; the project answers
	// claim.project_stopped until the job deletes it.
	ClaimStatusStopped ClaimStatus = "stopped"
)

// ProjectClaim is a project's claim lifecycle at one instant.
type ProjectClaim struct {
	Status ClaimStatus
	// WindowEndsAt and DeletesAt are set while the project is unclaimed or
	// stopped, and zero once it is claimed.
	WindowEndsAt time.Time
	DeletesAt    time.Time
}

// Claim reports the project's claim lifecycle at now. The window column is the
// lifecycle's own record: set when the project was created without a
// credential, cleared when a person claimed it.
func (p *Project) Claim(now time.Time) ProjectClaim {
	if p.ClaimWindowEndsAt == nil {
		return ProjectClaim{Status: ClaimStatusClaimed}
	}
	end := *p.ClaimWindowEndsAt
	claim := ProjectClaim{Status: ClaimStatusUnclaimed, WindowEndsAt: end, DeletesAt: end.Add(ClaimGrace)}
	if !now.Before(end) {
		claim.Status = ClaimStatusStopped
	}
	return claim
}

// CheckRunning refuses a request to a project whose claim window ended
// unclaimed (claim.project_stopped).
func (p *Project) CheckRunning(now time.Time) error {
	if claim := p.Claim(now); claim.Status == ClaimStatusStopped {
		return ErrClaimProjectStopped(claim.WindowEndsAt, claim.DeletesAt)
	}
	return nil
}

// ErrClaimRequired answers an operation that needs a claimed project, on an
// unclaimed one (on-ramp.md §1). Its details carry the link a person opens to
// claim; after the claim the caller sends the same request again.
func ErrClaimRequired(details ClaimRequiredDetails) Error {
	return newError(PrefixClaim.ErrorCodePrefix("required"), "A person must claim this project first.", details, nil)
}

// ClaimRequiredDetails is the details body of claim.required.
type ClaimRequiredDetails struct {
	ClaimURL    string    `json:"claim_url"`
	ChallengeID string    `json:"challenge_id"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// ErrClaimOriginNeedsClaim refuses a non-loopback origin on a project created
// without a credential: it only serves loopback origins until a person claims
// it (on-ramp.md §1).
func ErrClaimOriginNeedsClaim(origin string) Error {
	return newError(
		PrefixClaim.ErrorCodePrefix("origin_needs_claim"),
		"A project created without an account serves only loopback origins (localhost, 127.0.0.1, [::1]) until a person claims it; add this origin after the claim.",
		map[string]string{"origin": origin},
		nil,
	)
}

// ErrClaimProjectStopped answers every request to a project whose claim window
// ended unclaimed, except getProject and getProjectClaimWindow.
func ErrClaimProjectStopped(windowEndedAt, deletesAt time.Time) Error {
	return newError(
		PrefixClaim.ErrorCodePrefix("project_stopped"),
		"The project was not claimed within its claim window and is stopped; it is deleted at deletes_at.",
		ClaimStoppedDetails{WindowEndedAt: windowEndedAt, DeletesAt: deletesAt},
		nil,
	)
}

// ClaimStoppedDetails is the details body of claim.project_stopped.
type ClaimStoppedDetails struct {
	WindowEndedAt time.Time `json:"window_ended_at"`
	DeletesAt     time.Time `json:"deletes_at"`
}

// NewClaimChallengeToken mints the plaintext challenge token and the stored
// challenge id (handoff-token pattern, ADR 046 §3): 128 bits of crypto/rand,
// prefixed and base64url-encoded. Only the id — the SHA-256 of the plaintext —
// is ever persisted; the plaintext travels in the claim_url and the CLI poll.
//
// The plaintext uses the wire prefix "ch_" (challenge-id.yaml pins
// ^ch_[a-zA-Z0-9_-]+$, shared with the api-mock and CLI, and ogen validates it
// on input and output). PrefixClaimChallenge stays for error codes only; the
// stored id is an unprefixed hex digest either way.
func NewClaimChallengeToken() (plain, id string, err error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", "", ErrInternal(err).WithMessage("failed to generate claim challenge token")
	}
	plain = "ch_" + base64.RawURLEncoding.EncodeToString(b)
	return plain, HashClaimChallengeToken(plain), nil
}

// HashClaimChallengeToken derives the stored challenge id from a presented
// plaintext token. The claim_challenges.id column is TEXT, so unlike the
// handoff token's raw []byte hash this one is hex-encoded.
func HashClaimChallengeToken(plain string) string {
	return HashSecret(plain)
}

// HashSecret is the proof-of-possession hash of a presented bearer string
// (ADR 029): hex-encoded SHA-256. HandleOAuth2 stores it on claim init and the
// claim service compares it on claim/status with a constant-time compare, so
// the handler, domain, and tests must all derive it from this one definition.
func HashSecret(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// ClaimConflictDetails is the client-facing details body of the 409
// already_claimed response: the owning team and where to manage the project.
type ClaimConflictDetails struct {
	TeamID       string `json:"team_id"`
	DashboardURL string `json:"dashboard_url"`
}

// ErrClaimNoPersonalTeam covers a claim/complete session user without an
// active personal team. Impossible once #527's registration auto-creates it;
// until then it guards manually seeded platform projects.
func ErrClaimNoPersonalTeam() Error {
	return newError(PrefixClaim.ErrorCodePrefix("no_personal_team"), "The user has no active personal team in the platform project.", nil, nil)
}

// ErrPersonalTeamNotActive covers a platform user whose personal team exists
// but is not active: the membership was flipped, or the team was deactivated
// and cascaded the membership to removed.
//
// Deliberately distinct from ErrClaimNoPersonalTeam. "You hold no membership"
// is provisioned automatically on the next sign-in, while a membership that is
// not active will not be provisioned around, so a UI has to say different
// things about them.
//
// What clears it depends on the status, which is why Details carries it rather
// than the message summarising one cause: `removed` follows a team or user
// deactivation and needs an administrator, while `pending` is an invitation
// the user can still accept.
func ErrPersonalTeamNotActive(status string) Error {
	return newError(
		PrefixClaim.ErrorCodePrefix("personal_team_not_active"),
		"The user's personal team in the platform project is not active.",
		PersonalTeamNotActiveDetails{MembershipStatus: status},
		nil,
	)
}

// PersonalTeamNotActiveDetails names the membership state that blocked the
// personal-team resolution.
type PersonalTeamNotActiveDetails struct {
	MembershipStatus string `json:"membership_status"`
}

// The claim session sentinels are internal diagnostics for the claim/complete
// session precondition (ADR 046 §2). On the wire they are always wrapped in
// auth.unauthorized (401): the caller learns only that the session credential
// was rejected. They exist as distinct values so logs and Claim E2's tests can
// tell the failure modes apart.

func ErrClaimSessionWrongProject() Error {
	return newError(PrefixClaim.ErrorCodePrefix("session_wrong_project"), "The session does not belong to the platform project.", nil, nil)
}

func ErrClaimSessionExpired() Error {
	return newError(PrefixClaim.ErrorCodePrefix("session_expired"), "The session has expired.", nil, nil)
}

func ErrClaimSessionNotActive() Error {
	return newError(PrefixClaim.ErrorCodePrefix("session_not_active"), "The session is not active: it has no verified factor or no resolved user.", nil, nil)
}

// ClaimChallengeStatus is the lifecycle state of a claim challenge. It mirrors
// the DB CHECK on claim_challenges.status.
type ClaimChallengeStatus string

const (
	ClaimChallengeStatusPending   ClaimChallengeStatus = "pending"
	ClaimChallengeStatusCompleted ClaimChallengeStatus = "completed"
)

func (s ClaimChallengeStatus) String() string { return string(s) }

func ErrClaimChallengeInvalid() Error {
	return newError(PrefixClaimChallenge.ErrorCodePrefix("invalid"), "The claim challenge is invalid. Expected a non-empty id, project id, and initiating secret hash.", nil, nil)
}

func ErrClaimChallengeNotFound() Error {
	return newError(PrefixClaimChallenge.ErrorCodePrefix("not_found"), "claim challenge not found", nil, nil)
}

// ClaimChallenge is the ephemeral proof-of-possession record for a project
// claim (ADR 046). Its ID is the SHA-256 hash of a handoff-token-style
// challenge token minted by the caller: the plaintext travels outside the
// system, only the hash is stored.
type ClaimChallenge struct {
	// ID is the SHA-256 hash of the challenge token. It is the primary key and
	// is supplied by the caller, not minted here.
	ID string
	// ProjectID links to [Project].
	ProjectID string
	// InitiatingSecretHash is the SHA-256 of the project secret that initiated
	// the claim; it proves possession on claim/status (see Claim E1).
	InitiatingSecretHash string
	Status               ClaimChallengeStatus
	ExpiresAt            time.Time
	CreatedAt            time.Time
	// TokenEncrypted is the plaintext token, encrypted with the project's
	// secret key, so the open challenge's link can be handed out again
	// (one open challenge per project, on-ramp.md §1).
	TokenEncrypted string
	// CorrelationID is the chain of requests the claim takes: the init that
	// created the challenge, the polls for its status and the completion in
	// the browser join it (ADR 048, amendment of 2026-11-26). Empty for a
	// challenge stored before chains.
	CorrelationID string
}

// NewClaimChallenge builds a pending claim challenge. Unlike managed resources
// the ID is not minted here: it is the externally computed SHA-256 hash of the
// challenge token (handoff-token pattern, ADR 046 §3).
func NewClaimChallenge(id, projectID, initiatingSecretHash string, expiresAt time.Time) (*ClaimChallenge, error) {
	if id == "" || projectID == "" || initiatingSecretHash == "" {
		return nil, ErrClaimChallengeInvalid()
	}
	return &ClaimChallenge{
		ID:                   id,
		ProjectID:            projectID,
		InitiatingSecretHash: initiatingSecretHash,
		Status:               ClaimChallengeStatusPending,
		ExpiresAt:            expiresAt,
	}, nil
}
