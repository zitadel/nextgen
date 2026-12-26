package domain

import (
	"slices"
	"time"
)

const (
	PrefixAuthAttempt      ResourcePrefix = "att"
	PrefixChallenge        ResourcePrefix = "ch"
	PrefixHandoffToken     ResourcePrefix = "handoff"
	HandoffTokenExpiration                = time.Minute
)

// ErrAuthAttemptNotFound returns an error indicating that the requested auth attempt was not found.
func ErrAuthAttemptNotFound() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("not_found"), "The auth attempt was not found.", nil, nil)
}

// ErrAuthAttemptInvalidRequest returns an error indicating that the request is invalid.
func ErrAuthAttemptInvalidRequest() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("invalid_request"), "invalid request", nil, nil)
}

// ErrAuthAttemptInvalidState returns an error indicating that the attempt is in an invalid state (e.g. expired).
func ErrAuthAttemptInvalidState() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("invalid_state"), "The auth attempt is in an invalid state for the intended change.", nil, nil)
}

// ErrAuthAttemptAlreadyCompleted returns an error indicating that the attempt is already completed.
func ErrAuthAttemptAlreadyCompleted() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("already_completed"), "The auth attempt is already completed and can no longer be changed.", nil, nil)
}

// ErrAuthAttemptNotCompleted returns an error indicating that the attempt is not completed.
func ErrAuthAttemptNotCompleted() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("not_completed"), "The auth attempt must be completed for any further action.", nil, nil)
}

// ErrAuthAttemptUnmetAuthenticationRequirements returns an error indicating
// that the verified checks do not meet the authentication policy of the
// release the attempt was created under (ADR 097 §4.1).
func ErrAuthAttemptUnmetAuthenticationRequirements() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("unmet_authentication_requirements"), "The verified checks do not meet the authentication policy. Verify another check on the auth attempt.", nil, nil)
}

// ErrAuthAttemptAlreadyHandedOff returns an error indicating that the attempt is already handed off.
func ErrAuthAttemptAlreadyHandedOff() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("already_handed_off"), "The auth attempt was already handed off. No new handoff can be created and the previous token will only be returned if the same Idempotency-Key header is provided.", nil, nil)
}

// ErrAuthAttemptInvalidProof returns an error indicating that the proof is invalid.
func ErrAuthAttemptInvalidProof() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("invalid_proof"), "The proof or request is invalid.", nil, nil)
}

// ErrAuthAttemptProofRejected returns an error indicating that the proof was rejected.
func ErrAuthAttemptProofRejected(err error) Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("proof_rejected"), "The proof was rejected.", nil, err)
}

// ErrAuthAttemptStaleChallenge returns an error indicating that the challenge is stale or has been re-issued.
func ErrAuthAttemptStaleChallenge() Error {
	return newError(PrefixAuthAttempt.ErrorCodePrefix("stale_challenge"), "The challenge is stale or was re-issued.", nil, nil)
}

// AuthAttempt represents the object defined [here](https://github.com/zitadel/nextgen/blob/15bd7f438d709fcd5205a163e24374f6f667b68f/docs/design/api/resource-map.md#auth-flows)
// It is short-lived and should therefore be stored near the client, do not store PII data in it.
//
// Two exceptions. The sso_callback check's result may hold the claims a provider
// asserted. They stay server side, since checksToAPI never renders that check,
// and they live at most the attempt TTL, are wiped by a re-issue and go with the
// attempt. See [AuthAttempt.SSOCallback]. A provisional passkey registration may
// hold the account it creates, encrypted. See [AuthAttempt.WaitingUser].
type AuthAttempt struct {
	// ProjectID links to [Project].
	ProjectID string
	// ID is the unique identifier for the auth attempt within the project.
	// The storage layer assigns this value on Create (dialect-minted prefixed opaque string).
	ID string

	// HandoffToken is the single-use token minted explicitly with the handoff call after all required factors are verified, used by the client to exchange for a session.
	HandoffToken *HandoffToken
	// HandedOffAt is the timestamp when the handoff token was generated after the attempt was completed.
	HandedOffAt *time.Time

	// Used to link an auth attempt to a session. Use case is step up auth.
	// In this case we need to copy the factors from the session back to the auth attempt.
	SessionID *string

	// Links to the [AuthCheck]s that belong to the auth attempt.
	// An auth attempt can have multiple checks (e.g. for multi-factor authentication), but a check can only belong to one auth attempt.
	Checks         []AuthCheck
	RequiredChecks []AuthCheckType

	// The time when the auth attempt was created, it must be set by the storage and is read-only.
	CreatedAt time.Time

	// TTL describes how long an auth attempt is valid, it should be set to a reasonable value (e.g. 5 minutes) to prevent abuse and to ensure that old auth attempts are cleaned up.
	// An auth attempt gets garbage collected after CreatedAt + TimeToLive, so it is important to set it to a reasonable value to prevent abuse and to ensure that old auth attempts are cleaned up.
	TimeToLive *time.Duration

	// Internal marks a server-orchestrated ceremony (e.g. management-plane
	// passkey enrollment, ADR 056) whose attempt row is only a state carrier:
	// it must never be handed off, exchanged, or read, challenged or verified
	// through the attempt API.
	Internal bool

	// DeploymentID and ReleaseID seal the runtime resolution for later
	// attempt ops; empty when create did not resolve a deployment.
	DeploymentID string
	ReleaseID    string

	// RequirementsUnmet reports that the authentication policy denied the
	// verified checks. It is not stored: the service sets it on an attempt it
	// evaluated. The zero value is "not denied", so a path that does not
	// evaluate relies on the handoff, which always does.
	RequirementsUnmet bool

	// CorrelationID is the chain of requests the attempt belongs to: the one
	// of the request that created it. A request that acts on the attempt
	// joins it, the provider's callback and the handoff exchange included
	// (ADR 048, amendment of 2026-11-26). Empty for an attempt stored before
	// chains.
	CorrelationID string

	// SignIn is what the sign-in calls keep between two calls; nil for an
	// attempt another surface started, which those calls do not continue. The
	// attempt API continues none that has it.
	SignIn *AttemptSignIn
}

// AttemptSignIn is written when the attempt is created. Only ShownClient changes
// after that, and Session is added at the handoff.
type AttemptSignIn struct {
	// Can are the actions the login page has screens for.
	Can []SignInActionType `json:"can,omitempty"`
	// Schema names the user schema a new account gets, as a release pins it;
	// empty when the page named none and the project has several.
	Schema string `json:"schema,omitempty"`
	// AuthRequestID is the authorization request of another application that the
	// sign-in answers, empty for a sign-in to the page's own.
	AuthRequestID string `json:"auth_request_id,omitempty"`
	// ShownClient is the client the person was last asked to agree to, by its
	// digest, so an answer never counts for a client that changed since.
	ShownClient string `json:"shown_client,omitempty"`
	// MaxAge is how long before this sign-in the person of the session it
	// continues may last have proven who they are, nil for no limit.
	MaxAge *time.Duration `json:"max_age,omitempty"`
	// Session is the one the exchange creates, for a sign-in that continues none.
	// The caller of the exchange knows neither.
	Session *AttemptSession `json:"session,omitempty"`
}

// AttemptSession is what is known about a session before it exists.
type AttemptSession struct {
	// ID is set when something was bound to the session already, such as the code
	// another application gets; otherwise the storage mints it.
	ID        string     `json:"id,omitempty"`
	UserAgent *UserAgent `json:"user_agent,omitempty"`
}

const AuthAttemptTTL = 15 * time.Minute

// PasskeyRegistrationChallengeTTL bounds the registration ceremony: the
// attestation must come back within this window even though the attempt
// itself lives longer.
const PasskeyRegistrationChallengeTTL = 5 * time.Minute

type AuthAttemptOption func(*AuthAttempt)

// WithSession sets the session ID and copies existing factors from the session to the attempt.
func WithSession(sessionID *string, authFactors ...AuthFactor) AuthAttemptOption {
	checks := make([]AuthCheck, len(authFactors))
	for i, factor := range authFactors {
		checks[i] = factor
	}
	return func(a *AuthAttempt) {
		a.SessionID = sessionID
		a.Checks = checks
	}
}

func NewAuthAttempt(projectID string, requiredChecks []AuthCheckType, opts ...AuthAttemptOption) (*AuthAttempt, error) {
	attempt := &AuthAttempt{
		ProjectID:      projectID,
		RequiredChecks: requiredChecks,
		TimeToLive:     new(AuthAttemptTTL),
	}

	for _, opt := range opts {
		opt(attempt)
	}

	return attempt, nil
}

// CheckAs retrieves a check of the given type from the attempt and casts it to a specific AuthFactor type, returning the typed factor and true if it exists and matches the type.
func CheckAs[T AuthFactor](attempt *AuthAttempt, typ AuthCheckType) (T, bool) {
	check, ok := attempt.FactorByType(typ)
	if !ok {
		var zero T
		return zero, false
	}
	typedCheck, ok := check.(T)
	return typedCheck, ok
}

// SSOCallback returns the attempt's SSO state record, if it has one.
// [CheckAs] cannot reach it: that helper is constrained to [AuthFactor] and
// the record is deliberately not one.
//
// Its Result is the PII exception documented on [AuthAttempt]; the attempt
// delete that the session exchange runs is what cascades it away.
func (a *AuthAttempt) SSOCallback() (*SSOCallbackCheck, bool) {
	for _, check := range a.Checks {
		if ssoCheck, ok := check.(*SSOCallbackCheck); ok {
			return ssoCheck, true
		}
	}
	return nil, false
}

// IsExpired returns true if the attempt's TTL has elapsed. Returns false if the attempt is not yet initialized (zero CreatedAt) or TTL is nil.
func (a *AuthAttempt) IsExpired() bool {
	if a.CreatedAt.IsZero() || a.TimeToLive == nil {
		return false
	}
	return time.Now().After(a.ExpiresAt())
}

// ExpiresAt returns the timestamp when the attempt expires.
func (a *AuthAttempt) ExpiresAt() time.Time {
	if a.CreatedAt.IsZero() || a.TimeToLive == nil {
		return time.Time{}
	}
	return a.CreatedAt.Add(*a.TimeToLive)
}

// IsCompleted reports whether the attempt has verified enough to mint a
// session. Every required check must be satisfied by a verified factor of its
// class (matching is by class, so a completed passkey enrollment satisfies a
// required passkey check), and — fail closed — the attempt must carry at least
// one verified credential-class factor (password, passkey, or SSO).
//
// Identifier resolution alone (the user factor) proves only who the caller
// claims to be, never that they are that user, so it never completes an
// attempt. This holds even when RequiredChecks is empty, which it is on every
// attempt the REST paths create today: the project
// default-required-checks policy is not wired yet (see the [NewAuthAttempt]
// callers), and an empty list must not let the identifier alone complete an
// attempt and mint a session through handoff/exchange.
func (a *AuthAttempt) IsCompleted() bool {
	for _, requiredCheck := range a.RequiredChecks {
		_, ok := a.FactorByClass(requiredCheck)
		if !ok {
			return false
		}
	}
	return !a.RequirementsUnmet && a.hasVerifiedCredential()
}

// hasVerifiedCredential reports whether a verified credential-class factor
// (password, passkey, or SSO — never the bare user identifier) is present on
// the attempt. See [AuthCheckType.IsCredential].
func (a *AuthAttempt) hasVerifiedCredential() bool {
	for _, check := range a.Checks {
		factor, ok := check.(AuthFactor)
		if ok && factor.Type().IsCredential() {
			return true
		}
	}
	return false
}

// IsHandedOff returns true if a handoff token has been generated.
func (a *AuthAttempt) IsHandedOff() bool {
	return a.HandoffToken != nil
}

// ResolvedUserID is the user the attempt has identified, from its verified
// user factor; empty until an identifier resolved to one.
func (a *AuthAttempt) ResolvedUserID() string {
	userCheck, ok := CheckAs[*AuthFactorUser](a, AuthCheckTypeUser)
	if !ok {
		return ""
	}
	return userCheck.UserID
}

// FactorByClass returns a verified factor whose type competes in typ's class
// (see [AuthCheckType.Class]), if one exists on the attempt.
func (a *AuthAttempt) FactorByClass(typ AuthCheckType) (AuthFactor, bool) {
	for _, check := range a.Checks {
		factor, ok := check.(AuthFactor)
		if ok && factor.Type().Class() == typ.Class() {
			return factor, true
		}
	}
	return nil, false
}

// FactorByType returns the verified factor of the given type, if it exists on the attempt.
func (a *AuthAttempt) FactorByType(typ AuthCheckType) (AuthFactor, bool) {
	for _, check := range a.Checks {
		challenge, ok := check.(AuthFactor)
		if ok && challenge.Type() == typ {
			return challenge, true
		}
	}
	return nil, false
}

// ChallengeByType returns the challenge of the given type, if it exists on the attempt.
func (a *AuthAttempt) ChallengeByType(typ AuthCheckType) (AuthChallenge, bool) {
	for _, check := range a.Checks {
		challenge, ok := check.(AuthChallenge)
		if ok && challenge.Type() == typ {
			return challenge, true
		}
	}
	return nil, false
}

// ChallengeByID returns the check with the given challenge ID.
// Used to validate that a client's challenge ID is current before accepting a proof.
func (a *AuthAttempt) ChallengeByID(id string) (AuthChallenge, bool) {
	for _, check := range a.Checks {
		challenge, ok := check.(AuthChallenge)
		if ok && challenge.GetID() == id {
			return challenge, true
		}
	}
	return nil, false
}

// PrepareChallenge validates that a challenge can be issued for the given check type.
func (a *AuthAttempt) PrepareChallenge(typ AuthCheckType) error {
	if a.IsExpired() {
		return ErrAuthAttemptInvalidState()
	}
	if a.IsHandedOff() {
		return ErrAuthAttemptAlreadyHandedOff()
	}
	//found := slices.Contains(a.RequiredChecks, typ). TODO: do we need to restrict this?
	//if !found {
	//	return ErrAuthAttemptInvalidRequest()
	//}
	return nil
}

// PrepareUserChallenge validates that a user challenge can be issued.
// It's prohibited if the auth attempt is linked to a session with a verified user as this could lead to security issues.
// Also, as soon as there are more factors verified than the user (e.g. password) we'll not allow to change the user anymore.
// We'll probably change the latter in the future and reset all factors as soon as the new user challenge succeeded.
func (a *AuthAttempt) PrepareUserChallenge() error {
	if err := a.PrepareChallenge(AuthCheckTypeUser); err != nil {
		return err
	}
	if a.SessionID != nil {
		_, ok := CheckAs[*AuthFactorUser](a, AuthCheckTypeUser)
		if ok {
			return ErrAuthAttemptInvalidRequest().WithMessage("The user was already authenticated.")
		}
		return nil
	}
	for _, check := range a.Checks {
		if _, ok := check.(AuthFactor); ok && check.Type() != AuthCheckTypeUser {
			return ErrAuthAttemptInvalidRequest().WithMessage("The user must not be changed after it was authenticated.")
		}
	}
	return nil
}

// PreparePasswordChallenge validates that a password challenge can be issued,
// which requires that a user was already identified to prevent issuing password challenges without a known user.
func (a *AuthAttempt) PreparePasswordChallenge() error {
	if err := a.PrepareChallenge(AuthCheckTypePassword); err != nil {
		return err
	}
	_, ok := CheckAs[*AuthFactorUser](a, AuthCheckTypeUser)
	if !ok {
		return ErrAuthAttemptInvalidRequest().WithMessage("password challenge requires user verification first")
	}
	return nil
}

// PreparePasskeyChallenge validates that a passkey challenge can be issued
// and returns the user whose passkeys the challenge may list as
// allowCredentials, or "" for a challenge that lists none.
//
// An identified user's passkeys are listed only after a completed check
// ([AuthAttempt.hasCompletedCheck]). Before that, the user factor is only an
// identifier, and listing the passkeys would tell anyone who knows a login
// name whether that user has a passkey, how many, and their credential IDs.
// The challenge then has the same shape for every user; the verification
// still accepts only a passkey of the identified user (see
// [VerifyPasskeyChallenge]). An internal attempt gets no exception: it carries
// a management-plane enrollment, never a passkey sign-in.
func (a *AuthAttempt) PreparePasskeyChallenge() (string, error) {
	if err := a.PrepareChallenge(AuthCheckTypePasskey); err != nil {
		return "", err
	}
	userCheck, ok := CheckAs[*AuthFactorUser](a, AuthCheckTypeUser)
	if !ok {
		return "", nil
	}
	if !a.hasCompletedCheck() {
		return "", nil
	}
	return userCheck.UserID, nil
}

// hasCompletedCheck reports whether the identified user completed a check in
// the attempt: a password, a passkey, or an external sign-in through a
// connection the user has an identity link for. The identifier is no check,
// and neither is an external sign-in that matched the user by a unique
// attribute without a link. Listing a user's passkeys
// ([AuthAttempt.PreparePasskeyChallenge]) asks this; enrolling one on an
// existing user ([AuthAttempt.PasskeyEnrollmentRefusal]) asks the same
// of the checks completed in the attempt itself, and counts an external
// sign-in only when it is recent.
//
// The binding of such a collision records only the user factor today, but the
// link is checked here as well, so a later writer of an unlinked SSO factor
// cannot turn it into a check.
func (a *AuthAttempt) hasCompletedCheck() bool {
	for _, check := range a.Checks {
		factor, ok := check.(AuthFactor)
		if !ok || !factor.Type().IsCredential() {
			continue
		}
		if sso, isSSO := factor.(*AuthFactorSSO); isSSO && sso.LinkID == "" {
			continue
		}
		return true
	}
	return false
}

// PreparePasskeyRegistrationChallenge validates that a passkey registration
// challenge can be issued and resolves the user handle for the ceremony.
// Unlike password, no prior user factor is required: registration is how a
// user comes to exist in the first place.
//
// With a pinned user factor the enrollment targets that user (requestedUserID
// must match when set) and the ceremony is not provisional, which takes a
// proven user ([AuthAttempt.requireProvenUserForEnrollment]). Without one the
// ceremony is provisional: every authenticated path persists a user factor —
// including discoverable passkey login — so an unpinned attempt has no user.
// A non-empty requestedUserID is kept by the caller only when
// [AuthAttempt.HasProvisionalRegistrationHandle] confirms it is the handle of
// the attempt's own in-flight ceremony (a re-issued challenge); any other
// handle must be replaced by a fresh mint, so a caller-chosen id never
// becomes a user id. An empty handle signals the caller to mint a fresh one.
//
// userHasPasskey tells whether the attempt's user already has a passkey; it is
// read only for a pinned user.
func (a *AuthAttempt) PreparePasskeyRegistrationChallenge(requestedUserID string, userHasPasskey bool) (userID string, provisional bool, err error) {
	if err := a.PrepareChallenge(AuthCheckTypePasskeyRegistration); err != nil {
		return "", false, err
	}
	userCheck, ok := CheckAs[*AuthFactorUser](a, AuthCheckTypeUser)
	if ok {
		if requestedUserID != "" && requestedUserID != userCheck.UserID {
			return "", false, ErrAuthAttemptInvalidRequest().WithMessage("The registration user must match the authenticated user.")
		}
		if err := a.requireProvenUserForEnrollment(userHasPasskey); err != nil {
			return "", false, err
		}
		return userCheck.UserID, false, nil
	}
	return requestedUserID, true, nil
}

// Reasons a passkey enrollment for an existing user is refused, as the
// details of [ErrAuthAttemptUnmetAuthenticationRequirements] and the payload
// of [EventTypeAuthFactorPasskeyEnrollmentRefused] carry them.
const (
	// PasskeyEnrollmentRefusedNoCheck: the attempt has no credential the
	// user verified in it.
	PasskeyEnrollmentRefusedNoCheck = "no_check"
	// PasskeyEnrollmentRefusedNoUserVerifiedPasskey: the user has a passkey,
	// and the attempt has no passkey check with user verification.
	PasskeyEnrollmentRefusedNoUserVerifiedPasskey = "no_user_verified_passkey"
	// PasskeyEnrollmentRefusedExternalSignInNotRecent: the user has no
	// passkey and made no check in the attempt other than an external sign-in,
	// and the provider did not report that the user authenticated there during
	// the attempt.
	PasskeyEnrollmentRefusedExternalSignInNotRecent = "external_sign_in_not_recent"
)

// externalSignInClockSkew is the clock difference allowed between a provider
// and the server when an external sign-in's auth_time is compared.
const externalSignInClockSkew = time.Minute

// PasskeyEnrollmentRefusal is the reason a passkey enrollment for the
// attempt's existing user is refused, one of the PasskeyEnrollmentRefused*
// values, or "" when it is allowed.
//
// An identifier names an account without proving anything, and the enrolled
// passkey would itself count as the credential that completes the sign-in:
// whoever typed someone's login name could add their own passkey to that
// account and be signed in as its owner. So a non-provisional enrollment takes
// a credential verified in the attempt (password, passkey, or an external
// sign-in linked to the user), or an internal attempt, whose management caller
// vouched for the target user.
//
// A provider can return a user from an older session of its own without a
// prompt, so an external sign-in counts only when the provider's auth_time
// falls in the attempt, or when the sign-in created the user (ADR 097 §4.5,
// rule 5). A missing auth_time does not count.
//
// A credential the attempt inherited from its session does not count (ADR
// 097 §4.3, rule 1): whoever holds a signed-in browser would otherwise add a
// passkey without proving anything.
//
// A user who has a passkey adds another only after a passkey check with user
// verification in the attempt (ADR 097 §4.3, rule 1): a password alone, or a
// passkey that did not verify the user, is not enough. The rule for any
// credential is checked first, so a refusal names no passkey of a user the
// attempt has not proven.
func (a *AuthAttempt) PasskeyEnrollmentRefusal(userHasPasskey bool) string {
	if a.Internal {
		return ""
	}
	proven, staleExternalSignIn := false, false
	for _, check := range a.Checks {
		factor, ok := check.(AuthFactor)
		if !ok || !factor.Type().IsCredential() || !a.verifiedInAttempt(factor) {
			continue
		}
		if sso, isSSO := factor.(*AuthFactorSSO); isSSO {
			if sso.LinkID == "" {
				continue
			}
			// An attempt without its creation time cannot tell an old sign-in
			// from a new one. An auth_time later than the user's return counts
			// as the return (ADR 097 §4.5, rule 4), which is in the attempt.
			recent := !a.CreatedAt.IsZero() && !sso.AuthTime.Before(a.CreatedAt.Add(-externalSignInClockSkew))
			if !sso.UserCreated && !recent {
				staleExternalSignIn = true
				continue
			}
		}
		proven = true
		break
	}
	if !proven && staleExternalSignIn {
		// A new sign-in at the provider would still leave the passkey check
		// open, so the user is not sent there. The refusal shows no more than
		// a passkey challenge does after the same sign-in
		// ([AuthAttempt.hasCompletedCheck]).
		if userHasPasskey {
			return PasskeyEnrollmentRefusedNoUserVerifiedPasskey
		}
		return PasskeyEnrollmentRefusedExternalSignInNotRecent
	}
	if !proven {
		return PasskeyEnrollmentRefusedNoCheck
	}
	if !userHasPasskey {
		return ""
	}
	passkey, ok := CheckAs[*AuthFactorPasskey](a, AuthCheckTypePasskey)
	if ok && passkey.UserVerified && a.verifiedInAttempt(passkey) {
		return ""
	}
	return PasskeyEnrollmentRefusedNoUserVerifiedPasskey
}

// requireProvenUserForEnrollment returns the error of
// [AuthAttempt.PasskeyEnrollmentRefusal], with its reason as the details.
func (a *AuthAttempt) requireProvenUserForEnrollment(userHasPasskey bool) error {
	switch reason := a.PasskeyEnrollmentRefusal(userHasPasskey); reason {
	case "":
		return nil
	case PasskeyEnrollmentRefusedNoCheck:
		return ErrAuthAttemptUnmetAuthenticationRequirements().
			WithMessage("A passkey can be added to an existing user only after the user completed a check in the same auth attempt.").
			WithDetails(map[string]any{"reason": reason})
	case PasskeyEnrollmentRefusedExternalSignInNotRecent:
		return ErrAuthAttemptUnmetAuthenticationRequirements().
			WithMessage("A passkey can be added after an external sign-in only when the provider reports that the user authenticated there during the same auth attempt.").
			WithDetails(map[string]any{"reason": reason})
	default:
		return ErrAuthAttemptUnmetAuthenticationRequirements().
			WithMessage("A passkey can be added to a user who has one only after a passkey check with user verification in the same auth attempt.").
			WithDetails(map[string]any{"reason": reason})
	}
}

// verifiedInAttempt reports whether the factor was verified in the attempt
// rather than inherited from its session. An inherited factor keeps the time
// its session verified it, which is before the attempt was created; a check
// verified in the attempt is stamped when it succeeds. An attempt for a
// session without its creation time cannot tell the two apart, so none of
// its factors count.
func (a *AuthAttempt) verifiedInAttempt(factor AuthFactor) bool {
	if a.SessionID == nil {
		return true
	}
	return !a.CreatedAt.IsZero() && !factor.GetLastVerifiedAt().Before(a.CreatedAt)
}

// HasProvisionalRegistrationHandle reports whether the attempt's current
// registration challenge is provisional and carries the given user handle.
// This is the only situation in which a caller-supplied handle is known to be
// server-minted, so a re-issued challenge may keep it; any other unknown
// handle must be replaced by a fresh mint, never adopted.
func (a *AuthAttempt) HasProvisionalRegistrationHandle(userID string) bool {
	challenge, ok := a.ChallengeByType(AuthCheckTypePasskeyRegistration)
	if !ok {
		return false
	}
	registration, ok := challenge.(*AuthChallengePasskeyRegistration)
	return ok && registration.Provisional && registration.UserID == userID
}

// WaitingUser is the encrypted account a sign-up creates with its passkey,
// empty when none waits or the attempt meanwhile identified somebody else.
func (a *AuthAttempt) WaitingUser() string {
	challenge, ok := a.ChallengeByType(AuthCheckTypePasskeyRegistration)
	if !ok || a.ResolvedUserID() != "" {
		return ""
	}
	registration, ok := challenge.(*AuthChallengePasskeyRegistration)
	if !ok || !registration.Provisional {
		return ""
	}
	return registration.WaitingUser
}

// SetUserChallenge registers a new user challenge on the attempt, replacing any existing challenge of the same type.
func (a *AuthAttempt) SetUserChallenge() *AuthChallengeUser {
	challenge := &AuthChallengeUser{}
	a.SetCheck(challenge)
	return challenge
}

// SetPasswordChallenge registers a new password challenge on the attempt, replacing any existing challenge of the same type.
func (a *AuthAttempt) SetPasswordChallenge() *AuthChallengePassword {
	challenge := &AuthChallengePassword{}
	a.SetCheck(challenge)
	return challenge
}

func (a *AuthAttempt) SetPasskeyChallenge(passkeyChallenge *PasskeyChallenge) *AuthChallengePasskey {
	challenge := &AuthChallengePasskey{
		PasskeyChallenge: passkeyChallenge,
	}
	a.SetCheck(challenge)
	return challenge
}

// SetPasskeyRegistrationChallenge registers a new passkey registration challenge on the attempt, replacing any existing challenge of the same type.
func (a *AuthAttempt) SetPasskeyRegistrationChallenge(registrationChallenge *PasskeyRegistrationChallenge, provisional bool) *AuthChallengePasskeyRegistration {
	challenge := &AuthChallengePasskeyRegistration{
		PasskeyRegistrationChallenge: registrationChallenge,
		Provisional:                  provisional,
	}
	a.SetCheck(challenge)
	return challenge
}

// PrepareVerification verifies that the attempt is not expired or handed off, that the given challenge ID exists (preventing stale proofs), and that the proof type matches the challenge's type.
func (a *AuthAttempt) PrepareVerification(challengeID string, checkType AuthCheckType) (AuthChallenge, error) {
	if a.IsExpired() {
		return nil, ErrAuthAttemptInvalidState()
	}
	if a.IsHandedOff() {
		return nil, ErrAuthAttemptAlreadyHandedOff()
	}
	// Validate the challenge ID is current — prevents stale proofs
	check, ok := a.ChallengeByID(challengeID)
	if !ok {
		return nil, ErrAuthAttemptStaleChallenge()
	}

	// Proof type must match the challenge's check type
	if check.Type() != checkType {
		return nil, ErrAuthAttemptInvalidRequest()
	}
	return check, nil
}

// PrepareUserVerification validates that the attempt is in a state where
// a user (identifier) proof can be submitted.
func (a *AuthAttempt) PrepareUserVerification(challengeID string) (AuthChallenge, error) {
	challenge, err := a.PrepareVerification(challengeID, AuthCheckTypeUser)
	if err != nil {
		return nil, err
	}
	for _, check := range a.Checks {
		if _, ok := check.(AuthFactor); ok && check.Type() != AuthCheckTypeUser {
			return nil, ErrAuthAttemptInvalidRequest().WithMessage("The user must not be changed after it was authenticated.")
		}
	}
	return challenge, nil
}

// PreparePasswordVerification validates that a password proof can be submitted
// and returns the user ID to verify against.
func (a *AuthAttempt) PreparePasswordVerification(challengeID string) (AuthChallenge, *AuthFactorUser, error) {
	challenge, err := a.PrepareVerification(challengeID, AuthCheckTypePassword)
	if err != nil {
		return nil, nil, err
	}
	userCheck, ok := CheckAs[*AuthFactorUser](a, AuthCheckTypeUser)
	if !ok {
		return nil, nil, ErrAuthAttemptInvalidRequest()
	}
	return challenge, userCheck, nil
}

// PreparePasskeyVerification validates that a passkey proof can be submitted.
// It returns the already-identified user when one is pinned (identified login),
// or a nil user factor for a discoverable/usernameless login where the user is
// resolved cryptographically from the assertion's user handle.
//
// Allowing a nil user factor is safe because subject-switching is structurally
// prevented: when a user is already pinned, verification accepts only that
// user's credentials — on an identified challenge through allowCredentials, on
// a discoverable one (issued before a completed check) by refusing any other
// user handle — so an assertion from any other credential simply fails. A nil
// user factor only occurs on a clean attempt (a password factor cannot exist
// without a user factor), so discoverable login cannot override an
// authenticated subject.
func (a *AuthAttempt) PreparePasskeyVerification(challengeID string) (AuthChallenge, *AuthFactorUser, error) {
	challenge, err := a.PrepareVerification(challengeID, AuthCheckTypePasskey)
	if err != nil {
		return nil, nil, err
	}
	// userCheck is nil for a discoverable login; the caller resolves and binds
	// the user from the verified assertion in that case.
	userCheck, _ := CheckAs[*AuthFactorUser](a, AuthCheckTypeUser)
	return challenge, userCheck, nil
}

// PreparePasskeyRegistrationVerification validates that a registration proof
// can be submitted. Beyond the generic checks it enforces the ceremony's own
// window ([PasskeyRegistrationChallengeTTL]), which is tighter than the
// attempt TTL, and that the attempt's user state still matches what the
// challenge was issued for: an authentication that happened after the issue
// supersedes the ceremony. Without this, a provisional attestation could
// create a second user on an attempt that meanwhile authenticated user A —
// overwriting the user check A→H while A's other factors survive, so the
// handoff would mint a session for H carrying factors verified against A.
//
// userHasPasskey tells whether the challenge's user already has a passkey; it
// is read only for a ceremony that is not provisional.
func (a *AuthAttempt) PreparePasskeyRegistrationVerification(challengeID string, userHasPasskey bool) (*AuthChallengePasskeyRegistration, error) {
	challenge, err := a.PrepareVerification(challengeID, AuthCheckTypePasskeyRegistration)
	if err != nil {
		return nil, err
	}
	registrationChallenge, ok := challenge.(*AuthChallengePasskeyRegistration)
	if !ok {
		return nil, ErrAuthAttemptInvalidRequest()
	}
	if time.Since(registrationChallenge.GetLastChallengedAt()) > PasskeyRegistrationChallengeTTL {
		return nil, ErrAuthAttemptStaleChallenge()
	}
	userCheck, hasUserFactor := CheckAs[*AuthFactorUser](a, AuthCheckTypeUser)
	if registrationChallenge.Provisional && hasUserFactor {
		return nil, ErrAuthAttemptStaleChallenge()
	}
	if !registrationChallenge.Provisional && hasUserFactor && userCheck.UserID != registrationChallenge.UserID {
		return nil, ErrAuthAttemptStaleChallenge()
	}
	if !registrationChallenge.Provisional {
		if err := a.requireProvenUserForEnrollment(userHasPasskey); err != nil {
			return nil, err
		}
	}
	return registrationChallenge, nil
}

// SetUserFactor registers a verified user factor on the attempt, overwriting existing factors of the same type and clearing any associated challenges.
func (a *AuthAttempt) SetUserFactor(user *User) *AuthFactorUser {
	factor := &AuthFactorUser{
		UserID: user.ID,
	}
	a.SetCheck(factor)
	return factor
}

// SetPasswordFactor registers a verified password factor on the attempt, overwriting existing factors of the same type and clearing any associated challenges.
func (a *AuthAttempt) SetPasswordFactor() *AuthFactorPassword {
	factor := &AuthFactorPassword{}
	a.SetCheck(factor)
	return factor
}

// SetPasskeyRegistrationFactor records a completed passkey enrollment as a
// verified factor on the attempt, replacing the registration challenge.
func (a *AuthAttempt) SetPasskeyRegistrationFactor(passkey *CreateUserPasskey) *AuthFactorPasskeyRegistration {
	factor := &AuthFactorPasskeyRegistration{
		UserVerified:   passkey.UserVerified,
		UserID:         passkey.UserID,
		CredentialID:   passkey.CredentialID,
		BackupEligible: passkey.BackupEligible,
		BackupState:    passkey.BackupState,
	}
	a.SetCheck(factor)
	return factor
}

func (a *AuthAttempt) SetPasskeyFactor(passkeyVerification *PasskeyVerification) *AuthFactorPasskey {
	factor := &AuthFactorPasskey{
		UserVerified:   passkeyVerification.UserVerified,
		UserID:         passkeyVerification.UserID,
		CredentialID:   passkeyVerification.CredentialID,
		BackupEligible: passkeyVerification.BackupEligible,
		BackupState:    passkeyVerification.BackupState,
	}
	a.SetCheck(factor)
	return factor
}

// PrepareHandoff validates that a handoff can be issued.
// And will generate and store the handoff token.
// Note: The HandoffToken is generated using a crypto/rand token and stored in a hashed way for security reasons.
func (a *AuthAttempt) PrepareHandoff() error {
	if a.Internal {
		// An internal ceremony's attempt never becomes a session: reporting
		// not-found keeps it invisible on the attempt surface.
		return ErrAuthAttemptNotFound()
	}
	if a.IsExpired() {
		return ErrAuthAttemptInvalidState()
	}
	if a.RequirementsUnmet {
		return ErrAuthAttemptUnmetAuthenticationRequirements()
	}
	if !a.IsCompleted() {
		return ErrAuthAttemptNotCompleted()
	}
	if a.IsHandedOff() {
		return ErrAuthAttemptAlreadyHandedOff()
	}

	token, err := newHandoffToken()
	if err != nil {
		return err
	}
	a.HandoffToken = token
	return nil
}

// SetCheck sets a check to the given check.
// In the case of an AuthChallenge, it will overwrite an existing challenge of the same type but keep factors of the same type.
// In the case of an AuthFactor, it will overwrite an existing factor of the same type and remove challenges of the same type.
func (a *AuthAttempt) SetCheck(check AuthCheck) {
	for i, c := range a.Checks {
		if c.Type() != check.Type() {
			continue
		}
		if _, ok := check.(AuthChallenge); ok {
			if _, ok := c.(AuthChallenge); ok {
				a.Checks[i] = check
				return
			}
		}
		if _, ok := check.(AuthFactor); ok {
			a.Checks[i] = check
			a.Checks = slices.DeleteFunc(a.Checks, func(c AuthCheck) bool {
				if c.Type() != check.Type() {
					return false
				}
				_, ok := c.(AuthChallenge)
				return ok
			})
			return
		}
	}
	a.Checks = append(a.Checks, check)
}
