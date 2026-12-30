package flowengine

import (
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// State is the runtime state of a single in-flight flow. The handler
// JSON-encodes it as the payload of the sealed `_zflow` cookie on every
// response and decodes it back on every incoming request.
//
// State embeds Progress: the active progress (definition, step,
// history, collected data) sits at the root, and any paused parents
// live on PivotStack. The remaining fields are session/OIDC context
// that only makes sense at the top level.
type State struct {
	// ID is the flow handle minted at Start. The handler verifies it
	// matches the path (`/flows/{flow_id}/...`) to reject path/cookie mismatches.
	ID string

	// ProjectID scopes the flow to a single tenant.
	ProjectID string

	// UserSchemaURL is the user schema this flow validates against,
	// captured at Start time so a mid-flow default change doesn't
	// reshape in-flight data.
	UserSchemaURL string

	// DeploymentID and ReleaseID are what the request resolved to when the
	// flow started: every later step reads release-pinned configuration and
	// the deployment's frozen values from them, so a deploy landing
	// mid-attempt leaves the attempt on what it started with.
	DeploymentID string
	ReleaseID    string

	// Progress is the user's current progress: which definition is
	// running, which step is being shown, and what's been collected so
	// far. Promoted to the top level so callers read e.g.
	// state.CurrentStep directly.
	Progress

	// IssuedAt is when this state was last sealed into the cookie. The
	// handler refuses to open a state older than the configured max-age,
	// bounding how long a stolen cookie remains replayable. Refreshed on
	// every advance.
	IssuedAt time.Time

	// SessionID is the stable identifier of the user session backing this
	// flow. It survives pivots — child and parent flows share it.
	SessionID string

	// SessionVersion pins the session row version observed when this flow
	// was last advanced. The state machine refuses to process a submit
	// against a stale version (e.g. another tab logged out the session).
	SessionVersion int64

	// SessionUserID is the user of the session the flow was started for,
	// when the flow's definition signs in users like them. A password step
	// checks the password against this user; only that check makes them the
	// flow's user, as the session's own checks do not sign the flow in.
	SessionUserID string `json:",omitempty"`

	// StepVersion pins the step revision observed when CurrentStep was
	// emitted. If the definition is republished mid-flow, the state
	// machine surfaces an integrity error rather than silently applying
	// the new step shape to in-flight data.
	StepVersion int64

	// PivotStack records parent-flow resume points. When a flow pivots
	// into another flow, the parent's Progress is pushed; on the
	// child's completion the state machine pops and re-renders the
	// parent's next step. Empty for non-stacked flows.
	PivotStack []Progress

	// CorrelationID is the chain of requests the flow belongs to: the one of
	// the authorization request it was created for, else its own. Every
	// request of the flow joins it (ADR 048, amendment of 2026-11-26). Empty
	// in a state sealed before chains.
	CorrelationID string

	// AuthRequestID, when set, identifies the OIDC authorization request
	// this flow is fulfilling. Nil for flows started outside an OIDC
	// context (e.g. standalone registration or recovery).
	AuthRequestID *string

	// RequestingClient is the client that sent AuthRequestID, as it stood
	// when the flow started: every response of the flow names it (ADR 081
	// §8.6). Nil when AuthRequestID is.
	RequestingClient *RequestingClient `json:",omitempty"`

	// Consent is where the flow stands with the consent step the engine
	// inserts before it answers AuthRequestID (ADR 081 §11). While it is
	// [ConsentShown] the flow stands on its terminal step and shows the
	// consent step instead.
	Consent ConsentProgress `json:",omitempty"`

	// ConsentScopes are the scopes the person granted on the consent step,
	// which the request's code is issued for. Nil until the person accepts,
	// and when no consent was asked.
	ConsentScopes []string `json:",omitempty"`

	// ConsentDigest is the digest of the client the consent step showed,
	// which an answer is remembered for only while the client is unchanged
	// (ADR 082, amendment of 2026-12-02).
	ConsentDigest string `json:",omitempty"`

	// LoginHint is the identifier the flow was started with: an
	// authorization request's `login_hint`, or the page's
	// `hint.login_name`. It fills the identifier field until the user types
	// one, and is never submitted for them (ADR 081 §8.5).
	LoginHint string `json:",omitempty"`

	// RedirectURI is the terminal redirect destination for `complete:
	// redirect` flows (typically the OIDC callback). Nil for `complete:
	// show` flows that end on a success screen.
	RedirectURI *string

	// RequestedACR is the Authentication Context Class Reference asked
	// for by the relying party. The implicit policy evaluator compares
	// it against the session's assurance levels to decide whether the
	// flow can complete.
	RequestedACR *string

	// PendingChallenge binds an outstanding ceremony (passkey today,
	// other methods later) to the current step. Set by the state
	// machine when entering a step that declares a challenge; cleared
	// once the matching ChallengeResponse verifies. Nil when no
	// ceremony is in flight.
	PendingChallenge *PendingChallenge

	// AuthAttemptID names the auth_attempts row this flow is collecting
	// factors against. Created at Start; completed intrinsically by the
	// last successful Submit* call; handed off by the API handler at
	// the OIDC redirect boundary.
	AuthAttemptID string

	// SSOResolvedCheckID is the id of the last parked SSO callback row the
	// engine resolved. A render resolves a parked row only when its id differs,
	// so a reload never resolves the same result twice. The id is re-minted on
	// every SSO state issue, so a new provider round trip always resolves.
	SSOResolvedCheckID string `json:",omitempty"`

	// SSOProviderID is the provider whose sign-in is bound to the flow's
	// user. A passkey enrollment refused because that sign-in is not recent
	// sends the user there again, and SSOReauth marks that trip: its return is
	// bound on the step the user left. That bind clears both, so it happens
	// once. SSOTripProviderID is the provider the user last left for: a trip
	// that binds nothing does not change where the user is sent.
	SSOProviderID     string `json:",omitempty"`
	SSOTripProviderID string `json:",omitempty"`
	SSOReauth         bool   `json:",omitempty"`
}

// PendingChallenge records the server-issued challenge the next
// submit must satisfy. The binding (id + method) is threaded through the
// cookie so the verify step can locate it; Options carries the
// client-facing ceremony options so a GET /flows re-render can re-emit
// them without re-issuing.
type PendingChallenge struct {
	// ID is the challenge identifier returned by the auth-attempt
	// service at issue time. The client echoes it back in
	// ChallengeResponse.
	ID string

	// Method names the ceremony kind (e.g. "passkey"). The state
	// machine uses it to route verification to the right service.
	Method string

	// Options is the client-facing ceremony options JSON (for passkey,
	// the PublicKeyCredentialRequestOptions). Surfaced on the rendered
	// step's challenge so the browser can run the ceremony; persisted in
	// the cookie so a re-render re-emits it.
	Options []byte

	// IssuedAt is when the challenge was minted. The auth-attempt
	// service enforces its own freshness window; this field is kept for
	// diagnostics and for the state machine to short-circuit obviously
	// stale challenges before calling Verify.
	IssuedAt time.Time

	// Provisional is true when verifying the proof creates the flow's user,
	// as the issued challenge said.
	Provisional bool `json:",omitempty"`
}

// Progress captures the user's position within a single flow
// definition: which definition is running, the current step, the
// history of steps visited so far, and the data submitted along the
// way. It is embedded in State for the active flow and pushed onto
// State.PivotStack for paused parents.
type Progress struct {
	// DefinitionID is the flow definition currently being executed. On
	// pivot it changes to the child definition; on pop it is restored
	// from the parent entry on PivotStack.
	DefinitionID string

	// Purpose is the kind of flow (login, signup, recovery, …). The
	// handler uses it to surface a coarse classification without parsing
	// the definition.
	Purpose domain.FlowDefinitionPurpose

	// CurrentPurpose is the dynamic dispatch mode. Flips on identifier
	// outcomes; Purpose stays pinned for telemetry / ACR.
	CurrentPurpose domain.FlowDefinitionPurpose

	// CurrentStep is the name of the step the user is currently on
	// within DefinitionID. The next submit is interpreted against this
	// step.
	CurrentStep string

	// History is the append-only audit trail of visited steps.
	History []string

	// BackStack maintains the history of visited steps, but gets
	// cleared after an irreversible action.
	// The engine also uses it to decide when an action.back should
	// be injected into the response.
	BackStack []BackEntry

	// CollectedData accumulates submitted field values for this
	// progress entry, keyed by schema property name. A child flow's
	// CollectedData is discarded when its progress is popped.
	CollectedData CollectedData
}

// BackEntry holds an entry to be pushed into BackStack.
type BackEntry struct {
	StepName string
	// Purpose is kept in the history so the flow returns with the current purpose.
	Purpose domain.FlowDefinitionPurpose
}

// ClearBackStack drops any accumulated back-navigation entries. Called
// past irreversible mutations and at flow termination.
func (s *State) ClearBackStack() {
	s.BackStack = nil
}

// PeekBackStack returns the top BackStack entry without mutating the
// state. Returns false when the stack is empty.
func (s *State) PeekBackStack() (BackEntry, bool) {
	n := len(s.BackStack) - 1
	if n < 0 {
		return BackEntry{}, false
	}
	return s.BackStack[n], true
}

// PopBackStack removes and returns the top BackStack entry. Returns
// false when the stack is empty, leaving the state untouched.
func (s *State) PopBackStack() (BackEntry, bool) {
	prev, ok := s.PeekBackStack()
	if !ok {
		return BackEntry{}, false
	}
	s.BackStack = s.BackStack[:len(s.BackStack)-1]
	return prev, true
}

// DropProvisionalUser forgets the user a pending provisional registration
// would create. Called before [State.ClearPendingChallenge] when the ceremony
// ends without creating them, so the flow does not take them for a real user.
func (s *State) DropProvisionalUser() {
	if s.PendingChallenge != nil && s.PendingChallenge.Provisional {
		s.CollectedData.UserID = ""
	}
}

// verifiesPassword reports whether a password submitted now is checked
// against the one the user has. A sign-in always checks it. A sign-up checks
// it once the flow has its user, such as one a provider signed in: until then
// the password is the one the new user chooses. A provisional user does not
// exist yet, so they have none to check.
func (s *State) verifiesPassword() bool {
	switch s.CurrentPurpose {
	case domain.FlowDefinitionPurposeLogin:
		return true
	case domain.FlowDefinitionPurposeRegister:
		provisional := s.PendingChallenge != nil && s.PendingChallenge.Provisional
		return s.CollectedData.UserID != "" && !provisional
	default:
		return false
	}
}

// ClearPendingChallenge drops any outstanding ceremony binding on the
// state. Called when the challenge is superseded (verify succeeded, or
// the user navigated away).
func (s *State) ClearPendingChallenge() {
	s.PendingChallenge = nil
}

type CollectedData struct {
	UserData map[string]any
	UserID   string
	// AuthMethods holds the credentials submitted for `x-auth-methods`
	// fields, keyed by method name (e.g. [domain.AuthMethodPassword]).
	AuthMethods map[string]string `json:",omitempty"`
	// SSOConflictConnectionID is the connection whose sign-in collided with
	// the bound user (user_already_exists from an external identity). The
	// steps shown to that user leave this provider out: choosing it again
	// collides again. Cleared with the bound user.
	SSOConflictConnectionID string `json:",omitempty"`
}
