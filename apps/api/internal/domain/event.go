package domain

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"
)

const PrefixEvent ResourcePrefix = "evt"

// EventCategory is the ADR 048 wide-event category.
type EventCategory string

const (
	EventCategoryRequest EventCategory = "request"
	EventCategoryAuth    EventCategory = "auth"
	EventCategorySession EventCategory = "session"
	EventCategoryAdmin   EventCategory = "admin"
	EventCategoryEntity  EventCategory = "entity"
	EventCategorySignal  EventCategory = "signal"
	EventCategoryPolicy  EventCategory = "policy"
	// EventCategoryAuthz holds the record of delegated authority: who acts
	// for whom.
	EventCategoryAuthz EventCategory = "authz"
)

// EventCategories lists every category an event is stored under. A read that
// is split by category (events.ListEach) and names none reads each of these,
// so a category added above joins this list.
func EventCategories() []EventCategory {
	return []EventCategory{
		EventCategoryRequest,
		EventCategoryAuth,
		EventCategorySession,
		EventCategoryAdmin,
		EventCategoryEntity,
		EventCategorySignal,
		EventCategoryPolicy,
		EventCategoryAuthz,
	}
}

// HTTPStatusClass is the class of an HTTP response status, named by its
// first digit (RFC 9110 §15).
type HTTPStatusClass string

const (
	HTTPStatusClassInformational HTTPStatusClass = "1xx"
	HTTPStatusClassSuccessful    HTTPStatusClass = "2xx"
	HTTPStatusClassRedirection   HTTPStatusClass = "3xx"
	HTTPStatusClassClientError   HTTPStatusClass = "4xx"
	HTTPStatusClassServerError   HTTPStatusClass = "5xx"
)

// HTTPStatusClasses lists every class a request.api event is stored under. A
// read by operation names a class for each of its ranges and reads each of
// these when the list names none, so a class added above joins this list.
func HTTPStatusClasses() []HTTPStatusClass {
	return []HTTPStatusClass{
		HTTPStatusClassInformational,
		HTTPStatusClassSuccessful,
		HTTPStatusClassRedirection,
		HTTPStatusClassClientError,
		HTTPStatusClassServerError,
	}
}

// HTTPStatusClassOf is the class of status, and false for a status outside
// 100–599, which HTTP defines no class for.
func HTTPStatusClassOf(status int) (HTTPStatusClass, bool) {
	if status < 100 || status > 599 {
		return "", false
	}
	return HTTPStatusClasses()[status/100-1], true
}

// EventActorType is who triggered the event.
type EventActorType string

const (
	EventActorTypeHuman   EventActorType = "human"
	EventActorTypeService EventActorType = "service"
	EventActorTypeSystem  EventActorType = "system"
	EventActorTypeAgent   EventActorType = "agent"
)

// EventType is a semantic event name (dot-separated), e.g. user.created.
type EventType string

// Path A / Path B event types with live producers
// (see docs/design/api/events-catalog.md). Deferred types live only in the
// catalog Deferred section until follow-up issues land.
const (
	EventTypeRequestAPI EventType = "request.api"

	EventTypeProjectCreated EventType = "project.created"
	EventTypeProjectUpdated EventType = "project.updated"
	EventTypeProjectDeleted EventType = "project.deleted"

	EventTypeUserCreated      EventType = "user.created"
	EventTypeUserCreateFailed EventType = "user.create.failed"
	EventTypeUserUpdated      EventType = "user.updated"
	EventTypeUserDeleted      EventType = "user.deleted"
	// A cascade deactivated the user: the team that owns their lifecycle was
	// deactivated (ADR 024).
	EventTypeUserDeactivated EventType = "user.deactivated"

	EventTypeTeamCreated           EventType = "team.created"
	EventTypeTeamUpdated           EventType = "team.updated"
	EventTypeTeamDeactivated       EventType = "team.deactivated"
	EventTypeTeamMembershipUpdated EventType = "team.membership.updated"

	// A client was given a user's authority: an identity assertion was
	// exchanged for a token.
	EventTypeAuthzDelegationCreated EventType = "authz.delegation.created"
	// A delegation ended before it expired.
	EventTypeAuthzDelegationRevoked EventType = "authz.delegation.revoked"

	EventTypeAuthTokenIssued  EventType = "auth.token.issued"
	EventTypeAuthTokenRevoked EventType = "auth.token.revoked"

	EventTypeSessionEstablished EventType = "session.established"
	EventTypeSessionDeleted     EventType = "session.deleted"
	EventTypeSessionExpired     EventType = "session.expired"

	EventTypeSignupChallengeIssued   EventType = "flow.signup_challenge.issued"
	EventTypeSignupChallengeConsumed EventType = "flow.signup_challenge.consumed"
	EventTypeAuthAttemptCreated      EventType = "auth.attempt.created"
	EventTypeAuthAttemptHandedOff    EventType = "auth.attempt.handed_off"
	EventTypeAuthCheckFailed         EventType = "auth.check.failed"
	EventTypeAuthCheckSucceeded      EventType = "auth.check.succeeded"
	EventTypeAuthRequestCreated      EventType = "auth.request.created"
	// A check refused a code that was redeemed, which consumed it. An unknown
	// code consumes nothing and writes no event.
	EventTypeAuthRequestExchangeFailed EventType = "auth.request.exchange.failed"
	// The login flow answered an authorization request with an error instead
	// of a code: the person declined, or the request could not be answered
	// (`prompt=none` with no session, for example).
	EventTypeAuthRequestRefused EventType = "auth.request.refused"
	// A person consented to a third-party client in the login flow, and the
	// answer is remembered for the next request (ADR 082 §8).
	EventTypeAuthConsentGranted EventType = "auth.consent.granted"

	// The SSO callback's outcome, separate from auth.check.*: a succeeded
	// exchange is not a sign-in, since the identity may still match no account.
	// An authorization failure is the provider's error response, or a callback
	// with no code; an exchange failure is anything after a code arrived. A
	// callback refused before its exchange, on another connection's path or
	// with a foreign `iss`, follows the same split.
	EventTypeAuthSSOAuthorizationFailed EventType = "auth.sso.authorization.failed"
	EventTypeAuthSSOExchangeSucceeded   EventType = "auth.sso.exchange.succeeded"
	EventTypeAuthSSOExchangeFailed      EventType = "auth.sso.exchange.failed"

	EventTypeFlowdefCreated EventType = "flowdef.created"
	// Retired, no producer. Kept so stored rows decode.
	// TODO(grvijayan): remove both, their OpenAPI event types and the
	// gen_event_schemas entries once the rows have aged out of retention.
	EventTypeFlowdefUpdated EventType = "flowdef.updated"
	EventTypeFlowdefDeleted EventType = "flowdef.deleted"

	EventTypeSchemaCreated EventType = "schema.created"

	EventTypeBrandingCreated EventType = "branding.created"

	EventTypeOAuthSettingsCreated EventType = "oauth_settings.created"

	EventTypePolicyCreated EventType = "policy.created"
	EventTypePolicyUpdated EventType = "policy.updated"

	EventTypePolicyEvaluateDenied  EventType = "policy.evaluate.denied"
	EventTypePolicyEvaluateAllowed EventType = "policy.evaluate.allowed"

	EventTypeReleaseCreated EventType = "release.created"
	EventTypeReleaseRevoked EventType = "release.revoked"

	EventTypeApplicationCreated             EventType = "application.created"
	EventTypeApplicationUpdated             EventType = "application.updated"
	EventTypeApplicationClientSecretRotated EventType = "application.client_secret.rotated"

	EventTypeIDPCreated EventType = "connection.created"
	EventTypeIDPUpdated EventType = "connection.updated"

	EventTypeIDPIdentityLinkCreated EventType = "connection.identity_link.created"
	EventTypeIDPIdentityLinkDeleted EventType = "connection.identity_link.deleted"

	EventTypeDeploymentCreated EventType = "deployment.created"

	EventTypeOriginAdded   EventType = "origin.added"
	EventTypeOriginRemoved EventType = "origin.removed"

	EventTypeVariableSet     EventType = "variable.set"
	EventTypeVariableRemoved EventType = "variable.removed"

	EventTypePreviewRemoved EventType = "preview.removed"

	EventTypeRoleAssignmentCreated EventType = "role_assignment.created"
	EventTypeRoleAssignmentDeleted EventType = "role_assignment.deleted"

	EventTypeInvitationCreated   EventType = "invitation.created"
	EventTypeInvitationAccepted  EventType = "invitation.accepted"
	EventTypeInvitationRejected  EventType = "invitation.rejected"
	EventTypeInvitationCancelled EventType = "invitation.cancelled"

	EventTypeAuthFactorPasswordSet     EventType = "auth.factor.password.set"
	EventTypeAuthFactorPasskeyEnrolled EventType = "auth.factor.passkey.enrolled"
	// An auth attempt refused to enroll a passkey for an existing user whose
	// checks in the attempt do not allow it (ADR 097 §4.3, rule 1).
	EventTypeAuthFactorPasskeyEnrollmentRefused EventType = "auth.factor.passkey.enrollment_refused"
	EventTypeAuthFactorPasskeyRemoved           EventType = "auth.factor.passkey.removed"
	EventTypeAuthFactorPasskeyRenamed           EventType = "auth.factor.passkey.renamed"

	// A project's claim started: a challenge the person claiming it answers
	// in the console (ADR 046).
	EventTypeClaimChallengeCreated EventType = "claim.challenge_created"
	// A project's claim finished: the challenge completed and the owning team
	// grant was written (ADR 046).
	EventTypeClaimCompleted EventType = "claim.completed"

	EventTypeWebhookCreated       EventType = "webhook.created"
	EventTypeWebhookUpdated       EventType = "webhook.updated"
	EventTypeWebhookDeleted       EventType = "webhook.deleted"
	EventTypeWebhookSecretRotated EventType = "webhook.secret_rotated"
	EventTypeWebhookDisabled      EventType = "webhook.disabled"
)

// WrittenEventTypes is every event type the server writes: the Path A and
// Path B types of docs/design/api/events-catalog.md. A retired type is not in
// it, since nothing writes it any more. A webhook's filter is checked against
// it (ADR 103 §1). The catalog's producer test keeps it in step with the
// catalog.
func WrittenEventTypes() []EventType {
	return []EventType{
		EventTypeRequestAPI,
		EventTypeProjectCreated, EventTypeProjectUpdated, EventTypeProjectDeleted,
		EventTypeUserCreated, EventTypeUserCreateFailed, EventTypeUserUpdated, EventTypeUserDeleted, EventTypeUserDeactivated,
		EventTypeTeamCreated, EventTypeTeamUpdated, EventTypeTeamDeactivated, EventTypeTeamMembershipUpdated,
		EventTypeAuthTokenIssued, EventTypeAuthTokenRevoked,
		EventTypeSessionEstablished, EventTypeSessionDeleted, EventTypeSessionExpired,
		EventTypeSignupChallengeIssued, EventTypeSignupChallengeConsumed,
		EventTypeAuthAttemptCreated, EventTypeAuthAttemptHandedOff,
		EventTypeAuthCheckFailed, EventTypeAuthCheckSucceeded,
		EventTypeAuthSSOAuthorizationFailed, EventTypeAuthSSOExchangeSucceeded, EventTypeAuthSSOExchangeFailed,
		EventTypeFlowdefCreated,
		EventTypeSchemaCreated,
		EventTypeBrandingCreated,
		EventTypePolicyCreated, EventTypePolicyUpdated,
		EventTypePolicyEvaluateDenied, EventTypePolicyEvaluateAllowed,
		EventTypeReleaseCreated, EventTypeReleaseRevoked,
		EventTypeIDPCreated, EventTypeIDPUpdated,
		EventTypeIDPIdentityLinkCreated, EventTypeIDPIdentityLinkDeleted,
		EventTypeDeploymentCreated,
		EventTypeOriginAdded, EventTypeOriginRemoved,
		EventTypeVariableSet, EventTypeVariableRemoved,
		EventTypePreviewRemoved,
		EventTypeRoleAssignmentCreated, EventTypeRoleAssignmentDeleted,
		EventTypeAuthzDelegationCreated, EventTypeAuthzDelegationRevoked,
		EventTypeAuthFactorPasswordSet, EventTypeAuthFactorPasskeyEnrolled, EventTypeAuthFactorPasskeyEnrollmentRefused,
		EventTypeAuthFactorPasskeyRemoved, EventTypeAuthFactorPasskeyRenamed,
		EventTypeApplicationCreated, EventTypeApplicationUpdated, EventTypeApplicationClientSecretRotated,
		EventTypeAuthRequestCreated, EventTypeAuthRequestExchangeFailed, EventTypeAuthRequestRefused,
		EventTypeAuthConsentGranted, EventTypeOAuthSettingsCreated,
		EventTypeInvitationCreated, EventTypeInvitationAccepted, EventTypeInvitationRejected, EventTypeInvitationCancelled,
		EventTypeClaimChallengeCreated, EventTypeClaimCompleted,
		EventTypeWebhookCreated, EventTypeWebhookUpdated, EventTypeWebhookDeleted, EventTypeWebhookSecretRotated,
		EventTypeWebhookDisabled,
	}
}

// Event is one append-only wide-event row (ADR 048).
type Event struct {
	ProjectID  string
	ID         string
	EventType  EventType
	Category   EventCategory
	OccurredAt time.Time
	CreatedAt  time.Time

	TeamID *string

	ActorID   *string
	ActorType *EventActorType

	EntityType *string
	EntityID   *string

	// UserID is the user the event concerns, whoever acted: the user a
	// session, a token, a sign-in check or a credential belongs to, and the
	// user a change was made to. Nil on an event that concerns no user.
	UserID *string

	ClientID       string
	TokenID        string
	DelegationType string
	DelegationID   string
	Grantor        string
	Fingerprint    string

	RequestID *string
	SessionID *string
	FlowID    *string

	// CorrelationID is the chain the event belongs to: the requests one piece
	// of work took, whoever sent them. A request inherits it from the stored
	// thing that brought it, a carrier, and never from a header (ADR 048,
	// amendment of 2026-11-26). Nil on an event whose request is the whole of
	// its work; RequestID joins those.
	CorrelationID *string

	// OperationID and StatusClass copy what a request.api event's payload
	// records, the operation and the class of the response status, into
	// columns GET /events reads them from by index
	// (RequestAPIPayload.Indexed). Nil on every other event. The operation is
	// stored with its class, as one key (events.OperationStatus).
	OperationID *string
	StatusClass *HTTPStatusClass

	Payload  json.RawMessage
	Metadata json.RawMessage

	// OccurredAtWait is an insert-only hint for Path A batching: dialects set
	// occurred_at = created_at - wait (DB clock or equivalent; Spanner, whose
	// created_at is the commit timestamp, subtracts it from the time of the
	// insert). Path A wait is time since HTTP request start so request.api
	// sorts first on request_id. Zero means Path B (occurred_at = created_at,
	// or the time of the insert on Spanner). Not a persisted column.
	OccurredAtWait time.Duration
}

// EventClientMetadata is Path A requestor context on events.metadata.client.
type EventClientMetadata struct {
	IP        string `json:"ip,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	Origin    string `json:"origin,omitempty"`
}

// EventMetadata is the events.metadata JSON object.
type EventMetadata struct {
	// TraceID is the OpenTelemetry trace ID of the request, on a request.api
	// event whose trace was sampled: it leads from the event to the trace in
	// the operator's backend. Observed context, as Client is, and no
	// correlation: with instrumentation.trace.trust_remote_spans the caller
	// chooses it (ADR 080).
	TraceID string               `json:"trace_id,omitempty"`
	Client  *EventClientMetadata `json:"client,omitempty"`
	// InvokedBy names what made a request.api event's request for its
	// caller, when it was no client's own HTTP request: "mcp" for a call the
	// MCP endpoint made (ADR 092 §2). Set by the server, never by a header.
	InvokedBy string `json:"invoked_by,omitempty"`
	// MCP is the MCP client that made the tool call, on a request.api event
	// whose InvokedBy is "mcp": what the client says it is, the protocol
	// revision it speaks, and whether its user confirmed the call. Observed
	// context, as Client is: the client names itself (ADR 092 §2).
	MCP           *EventMCPMetadata           `json:"mcp,omitempty"`
	Authorization *EventAuthorizationMetadata `json:"authorization,omitempty"`
}

// EventMCPMetadata is events.metadata.mcp: the MCP client behind a tool call.
type EventMCPMetadata struct {
	// ClientName and ClientVersion are the clientInfo the client sent, as it
	// sent them: nothing verifies them.
	ClientName    string `json:"client_name,omitempty"`
	ClientVersion string `json:"client_version,omitempty"`
	// ProtocolVersion is the MCP revision the call was made in.
	ProtocolVersion string `json:"protocol_version,omitempty"`
	// Confirmed says the client sent the call again with its user's yes to
	// the endpoint's question (ADR 092 §6).
	Confirmed bool `json:"confirmed,omitempty"`
}

// EventAuthorizationMetadata is events.metadata.authorization: the path that
// authorized the request, when it was not a grant on the protected project
// (ADR 053 §8, ADR 075 §5).
type EventAuthorizationMetadata struct {
	Path               string `json:"path"`
	ActorHomeProjectID string `json:"actor_home_project_id,omitempty"`
}

// EventAuthorizationPathPlatformAdmin marks a request the platform admin
// relation authorized (ADR 075 §5).
const EventAuthorizationPathPlatformAdmin = "platform_admin"

// EventField enumerates filterable/sortable Event columns.
type EventField uint8

const (
	EventFieldUnspecified EventField = iota
	EventFieldProjectID
	EventFieldID
	EventFieldEventType
	EventFieldCategory
	EventFieldOccurredAt
	EventFieldCreatedAt
	EventFieldTeamID
	EventFieldActorID
	EventFieldActorType
	EventFieldEntityType
	EventFieldEntityID
	EventFieldClientID
	EventFieldTokenID
	EventFieldFingerprint
	EventFieldRequestID
	EventFieldSessionID
	EventFieldFlowID
	EventFieldOperationStatus
	EventFieldStatusClass
	EventFieldUserID
	EventFieldCorrelationID
)

// CorrelationIDPrefix starts the ID of a chain, as req starts a request's
// (ADR 047 §5): it names no resource, but the ID says what it is.
const CorrelationIDPrefix = "corr"

// NewCorrelationID mints the ID of a chain: corr_ and 16 random bytes as 32
// hex digits. The digits have the shape of a W3C trace ID, so an export can
// use them as one; the prefix tells the ID from the request's own trace ID in
// metadata.trace_id, which has that shape too.
func NewCorrelationID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", ErrInternal(err).WithMessage("failed to mint a correlation id")
	}
	return CorrelationIDPrefix + "_" + hex.EncodeToString(id[:]), nil
}

func ErrEventNotFound() Error {
	return newError(PrefixEvent.ErrorCodePrefix("not_found"), "event: not found", nil, nil)
}

func ErrEventPermissionDenied() Error {
	return newError(PrefixEvent.ErrorCodePrefix("permission_denied"), "event: permission denied", nil, nil)
}

func ErrEventInvalid(details any, parent error) Error {
	return newError(PrefixEvent.ErrorCodePrefix("invalid"), "event: invalid", details, parent)
}
