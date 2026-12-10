package domain

import (
	"cmp"
	"encoding/json"
	"time"
)

// Typed event payloads (deny-by-default allowlists). Keep in sync with
// docs/design/api/events-catalog.md and OpenAPI Event discriminator schemas.

type RequestAPIPayload struct {
	OperationID   string `json:"operation_id"`
	Method        string `json:"method"`
	RouteTemplate string `json:"route_template"`
	Status        int    `json:"status"`
	DurationMs    int64  `json:"duration_ms"`
}

// Indexed is what a request.api event is listed by beside its payload, the
// operation and the class of the response status (Event.OperationID and
// Event.StatusClass). A request refused before an operation ran names no
// operation. A status outside 100–599, which the payload's schema rules out,
// has no class, and then neither is set: a list by operation reads the
// operation's events one class at a time, so each indexed operation needs one.
func (p RequestAPIPayload) Indexed() (operationID *string, statusClass *HTTPStatusClass) {
	class, ok := HTTPStatusClassOf(p.Status)
	if !ok {
		return nil, nil
	}
	if p.OperationID != "" {
		id := p.OperationID
		operationID = &id
	}
	return operationID, &class
}

// ProjectPayload is shared by project.created (full snapshot) and
// project.updated (delta: only changed fields set).
type ProjectPayload struct {
	Name    string   `json:"name,omitempty"`
	Origins []Origin `json:"origins,omitempty"`
	// PasswordHashAlgorithm records a change to the method the project's
	// passwords are hashed with (ADR 029 §Hashing). It is a pointer so the
	// delta can tell "not touched" (absent) from "handed back to the deployment
	// default", which is the empty string: the project then names no algorithm
	// of its own, which is the same thing the row stores. The cost parameters
	// stay out of the audit trail -- the algorithm is what a reader is checking,
	// and the full method is readable from the project.
	PasswordHashAlgorithm *string `json:"password_hash_algorithm,omitempty"`
	// OwningTeamID is the team that now owns the project, when a person
	// claimed it (on-ramp.md §1).
	OwningTeamID string `json:"owning_team_id,omitempty"`
}

// OriginPayload is the allowlisted body for origin.added and origin.removed.
type OriginPayload struct {
	Pattern string     `json:"pattern"`
	Kind    OriginKind `json:"kind"`
}

// ProjectCreatedPayload is an alias kept for call-site clarity.
type ProjectCreatedPayload = ProjectPayload

// ProjectUpdatedPayload is an alias kept for call-site clarity.
type ProjectUpdatedPayload = ProjectPayload

// ProjectDeletedPayload says why a project was deleted: empty when someone
// deleted it, claim_window_lapsed when the claims.lapse job deleted it after
// its claim window ended unclaimed (on-ramp.md §1).
type ProjectDeletedPayload struct {
	Reason string `json:"reason,omitempty"`
}

// ProjectDeletedReasonClaimWindowLapsed is the reason the claims.lapse job
// records.
const ProjectDeletedReasonClaimWindowLapsed = "claim_window_lapsed"

// UserCreatedPayload omits user_id (envelope entity_id). Attribute values
// appear only for schema fields marked x-audit.
type UserCreatedPayload struct {
	SchemaID      string         `json:"schema_id,omitempty"`
	AttributeKeys []string       `json:"attribute_keys,omitempty"`
	Attributes    map[string]any `json:"attributes,omitempty"`
	// LifecycleOwnerTeamID is the team the user was created under the
	// lifecycle of (ADR 024), absent for a self-owned user.
	LifecycleOwnerTeamID string `json:"lifecycle_owner_team_id,omitempty"`
	// Source is EventSourceImport when importUsers created the user.
	Source string `json:"source,omitempty"`
}

// EventSourceImport marks the events importUsers writes.
const EventSourceImport = "import"

// UserUpdatedPayload lists keys touched; values only for x-audit fields.
// SchemaID is set only when the update moved the user to another schema.
type UserUpdatedPayload struct {
	SchemaID      string         `json:"schema_id,omitempty"`
	AttributeKeys []string       `json:"attribute_keys,omitempty"`
	Attributes    map[string]any `json:"attributes,omitempty"`
	// Source is EventSourceImport when importUsers updated the user.
	Source string `json:"source,omitempty"`
}

type UserCreateFailedPayload struct {
	KeyName string `json:"key_name,omitempty"`
}

type UserDeactivatedPayload struct {
	Reason string `json:"reason,omitempty"`
}

// UserDeactivatedReasonTeamDeactivated is the reason of a user deactivated
// because the team that owns their lifecycle was (deactivateTeam).
const UserDeactivatedReasonTeamDeactivated = "team_deactivated"

type UserDeletedPayload struct{}

// TeamPayload is shared by team.created and team.updated (delta on update).
type TeamPayload struct {
	Name string `json:"name,omitempty"`
}

type TeamCreatedPayload = TeamPayload
type TeamUpdatedPayload = TeamPayload

type TeamDeactivatedPayload struct{}

type TeamMembershipUpdatedPayload struct {
	UserID string `json:"user_id"`
	TeamID string `json:"team_id"`
	Status string `json:"status"`
}

type AuthTokenIssuedPayload struct {
	Scopes []string `json:"scopes,omitempty"`
	// ClientID is the client an authorization code or a refresh token was
	// exchanged by; empty for every other token.
	ClientID string `json:"client_id,omitempty"`
	// GrantType is the OAuth grant the access token was issued on; empty
	// for a session's token, a refresh token and a personal access token.
	GrantType string `json:"grant_type,omitempty"`
	// Type is the kind of token, for a personal access token only
	// ("personal_access_token", ADR 095 §6).
	Type string `json:"type,omitempty"`
	// ExpiresAt is when a personal access token stops working; empty for
	// every other token.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// AuthTokenRevokedPayload is empty for one revoked token. When a password
// set ended a person's personal access tokens (ADR 095 §3) it says so: one
// event stands for all of them, and names how many.
type AuthTokenRevokedPayload struct {
	// Reason is why the tokens ended: "password_set", "apps_disconnected",
	// "app_disconnected", "admin_revoked", "client_revoked" or "user_deleted".
	Reason string `json:"reason,omitempty"`
	// Type is the kind of token that ended: "personal_access_token".
	Type string `json:"type,omitempty"`
	// Count is how many tokens ended that had not expired.
	Count int64 `json:"count,omitempty"`
}

// AuthTokenRevokedReasonPasswordSet is the reason of the event that ends a
// person's personal access tokens when their password is set.
const AuthTokenRevokedReasonPasswordSet = "password_set"

// AuthTokenRevokedReasonAppsDisconnected is the reason of the event that
// ends a person's refresh grants when they disconnect every app at once.
const AuthTokenRevokedReasonAppsDisconnected = "apps_disconnected"

// AuthTokenRevokedReasonAppDisconnected is the reason of the event that ends
// a person's consent to one app, with the refresh grants and unredeemed codes
// that app holds for them (revokeMyConsent).
const AuthTokenRevokedReasonAppDisconnected = "app_disconnected"

// AuthTokenRevokedReasonAdminRevoked is the reason of the event that ends
// a person's refresh grants when an administrator revokes them
// (revokeUserConsents).
const AuthTokenRevokedReasonAdminRevoked = "admin_revoked"

// AuthTokenRevokedReasonClientRevoked is the reason of the event that ends
// a refresh grant when its client presents one of its tokens to the
// revocation endpoint (RFC 7009).
const AuthTokenRevokedReasonClientRevoked = "client_revoked"

// AuthTokenRevokedReasonUserDeleted is the reason of the events that end a
// deleted user's tokens, sessions and refresh grants with them.
const AuthTokenRevokedReasonUserDeleted = "user_deleted"

// AuthTokenRevokedReasonConfigUndone is the reason of the events that end
// the tokens and refresh grants issued under a login config version an undo
// took back (agent-authority.md §7).
const AuthTokenRevokedReasonConfigUndone = "config_undone"

type SessionEstablishedPayload struct {
	UserID string `json:"user_id,omitempty"`
}

type SessionDeletedPayload struct {
	Reason string `json:"reason,omitempty"`
}

// SessionDeletedReasonRevoked is the reason of a session deleted through the
// API (revokeSession, revokeMySession).
const SessionDeletedReasonRevoked = "revoked"

// SessionDeletedReasonUserDeleted is the reason of a session deleted with its
// user (deleteUser).
const SessionDeletedReasonUserDeleted = "user_deleted"

// SessionDeletedReasonConfigUndone is the reason of a session signed in
// under a login config version that an undo took back, when that version let
// more in: a sign-in method, an identity provider, a client or an API.
const SessionDeletedReasonConfigUndone = "config_undone"

type SessionExpiredPayload struct{}

// AuthAttemptCreatedPayload is empty; flow_id/session_id live on event columns.
type AuthAttemptCreatedPayload struct{}

// AuthAttemptHandedOffPayload is empty; session_id lives on the event column.
type AuthAttemptHandedOffPayload struct{}

// AuthRequestCreatedPayload names the OAuth client. State, the code
// challenge and the redirect URI come from the request and stay out.
type AuthRequestCreatedPayload struct {
	ClientID string `json:"client_id"`
}

// Reasons on auth.request.exchange.failed: the check that refused the code.
const (
	AuthRequestExchangeReasonClientMismatch         = "client_mismatch"
	AuthRequestExchangeReasonCodeExpired            = "code_expired"
	AuthRequestExchangeReasonRedirectURIMismatch    = "redirect_uri_mismatch"
	AuthRequestExchangeReasonCodeVerifierMissing    = "code_verifier_missing"
	AuthRequestExchangeReasonCodeVerifierInvalid    = "code_verifier_invalid"
	AuthRequestExchangeReasonCodeVerifierUnexpected = "code_verifier_unexpected"
	AuthRequestExchangeReasonResourceMismatch       = "resource_mismatch"
	AuthRequestExchangeReasonReleaseRevoked         = "release_revoked"
	AuthRequestExchangeReasonSessionNotActive       = "session_not_active"
	AuthRequestExchangeReasonUserNotActive          = "user_not_active"
)

// AuthRequestExchangeFailedPayload names the client that presented the code
// and why it was refused. The code, its hash, the verifier and the redirect
// URI stay out.
type AuthRequestExchangeFailedPayload struct {
	ClientID string `json:"client_id"`
	Reason   string `json:"reason"`
}

type AuthCheckPayload struct {
	CheckID       string `json:"check_id"`
	CheckType     string `json:"check_type,omitempty"`
	AuthAttemptID string `json:"auth_attempt_id,omitempty"`
	// ClientID is the client that vouched, on a Vouch check alone.
	ClientID string `json:"client_id,omitempty"`
}

// ClaimChallengeCreatedPayload is the claim.challenge_created payload. The
// challenge's token never appears; entity_id is its stored hash.
type ClaimChallengeCreatedPayload struct {
	ExpiresAt time.Time `json:"expires_at"`
}

// AuthRequestRefusedPayload is the auth.request.refused payload: the OAuth
// error the client was sent back (RFC 6749 §4.1.2.1). The envelope's
// client_id names the client.
type AuthRequestRefusedPayload struct {
	Error string `json:"error"`
}

// AuthConsentGrantedPayload is the auth.consent.granted payload: the scopes
// the person granted the client, and those they declined. The envelope's
// client_id names the client.
type AuthConsentGrantedPayload struct {
	Scopes   []string `json:"scopes"`
	Declined []string `json:"declined,omitempty"`
}

type ClaimCompletedPayload struct {
	TeamID string `json:"team_id,omitempty"`
}

// SchemaCreatedPayload is the allowlisted snapshot for schema.created. The
// document itself is omitted — it is customer-authored and unbounded, and the
// event's entity_id already identifies which schema this was.
type SchemaCreatedPayload struct {
	Kind       string `json:"kind,omitempty"`
	ObjectType string `json:"object_type,omitempty"`
}

// SchemaCreatedPayloadSnapshot builds the schema.created payload.
func SchemaCreatedPayloadSnapshot(schema *JSONSchema) SchemaCreatedPayload {
	if schema == nil {
		return SchemaCreatedPayload{}
	}
	payload := SchemaCreatedPayload{Kind: schema.Kind.String()}
	if schema.ObjectType != nil {
		payload.ObjectType = *schema.ObjectType
	}
	return payload
}

// FlowdefPayload is the flowdef.created snapshot. Retired flowdef.updated rows
// carry a delta in the same shape. Steps are intentionally omitted (large graph).
type FlowdefPayload struct {
	Name       string                  `json:"name,omitempty"`
	UserSchema string                  `json:"user_schema,omitempty"`
	Purposes   map[string]string       `json:"purposes,omitempty"`
	Audience   *FlowdefAudiencePayload `json:"audience,omitempty"`
}

// FlowdefAudiencePayload is the allowlisted audience snapshot for flowdef events.
type FlowdefAudiencePayload struct {
	AppIDs  []string `json:"app_ids,omitempty"`
	TeamIDs []string `json:"team_ids,omitempty"`
}

// FlowdefPayloadSnapshot is the allowlisted create snapshot for flowdef events.
func FlowdefPayloadSnapshot(fd *FlowDefinition) FlowdefPayload {
	if fd == nil {
		return FlowdefPayload{}
	}
	return FlowdefPayload{
		Name:       fd.Name,
		UserSchema: fd.UserSchema,
		Purposes:   flowdefPurposesWire(fd.Purposes),
		Audience:   flowdefAudiencePayload(fd.Audience),
	}
}

func flowdefPurposesWire(in map[FlowDefinitionPurpose]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for purpose, step := range in {
		out[purpose.String()] = step
	}
	return out
}

func flowdefAudiencePayload(a FlowDefinitionAudience) *FlowdefAudiencePayload {
	if len(a.AppIDs) == 0 && len(a.TeamIDs) == 0 {
		return nil
	}
	return &FlowdefAudiencePayload{
		AppIDs:  append([]string(nil), a.AppIDs...),
		TeamIDs: append([]string(nil), a.TeamIDs...),
	}
}

type BrandingPayload struct {
	Layout  string `json:"layout,omitempty"`
	LogoURL string `json:"logo_url,omitempty"`
	FontURL string `json:"font_url,omitempty"`
	HeroURL string `json:"hero_url,omitempty"`
}

// BrandingCreatedPayload is an alias for branding.created.
type BrandingCreatedPayload = BrandingPayload

// OAuthSettingsPayload records a published OAuth settings revision for
// oauth_settings.created. The revision id is the event's entity_id; Enabled
// is the whole of the settings, a configuration value and never user data.
type OAuthSettingsPayload struct {
	Enabled bool `json:"enabled"`
}

// EmailSettingsPayload records a published email settings revision for
// email_settings.created: the provider, the sender and the SMTP server.
// Secrets are references to variables and never appear.
type EmailSettingsPayload struct {
	Provider string `json:"provider"`
	From     string `json:"from"`
	SMTPHost string `json:"smtp_host,omitempty"`
	SMTPPort int    `json:"smtp_port,omitempty"`
}

// EmailPayload is the email.sent and email.failed payload: which provider
// sent which kind of message. The recipient is the event's user_id; the
// address and any code or link never appear. Status and Reason say why a
// message failed: the provider's status or reply code, and what refused it.
type EmailPayload struct {
	// Provider is resend, smtp, or dev_inbox for a message kept in the
	// project's dev inbox.
	Provider string `json:"provider"`
	Template string `json:"template"`
	Status   int    `json:"status,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// PolicyPayload records a published policy revision for policy.created (the
// first publish of a policy) and policy.updated (every later one). The
// policy id is the event's entity_id. Config holds the instance's settings,
// which are configuration values, never user data.
type PolicyPayload struct {
	Name       string          `json:"policy"`
	RevisionID string          `json:"revision_id"`
	Config     json.RawMessage `json:"config"`
}

// PolicyDecisionPayload records the decision of a policy evaluation for
// policy.evaluate.denied and policy.evaluate.allowed. The policy id is the
// event's entity_id. Violations is each failed rule of that revision with
// its setting, never a value derived from the input.
type PolicyDecisionPayload struct {
	Operation  string         `json:"operation"`
	RevisionID string         `json:"revision_id"`
	Violations map[string]any `json:"violations,omitempty"`
}

// ReleasePayload records what a release pinned, so the audit stream answers
// "what changed" without a join back to the releases table. ContentHash
// identifies the pinned set; Pointers spell it out.
//
// GitDirty is always encoded. For the string fields an empty value and an
// absent one mean the same thing — the caller supplied nothing — but false is
// an assertion the audit record has to carry: it says the working tree was
// clean, so git_sha describes this release exactly.
type ReleasePayload struct {
	ContentHash string                  `json:"content_hash,omitempty"`
	Message     string                  `json:"message,omitempty"`
	GitSHA      string                  `json:"git_sha,omitempty"`
	GitDirty    bool                    `json:"git_dirty"`
	Pointers    []ReleasePointerPayload `json:"pointers,omitempty"`
}

type ReleasePointerPayload struct {
	Kind       string `json:"kind,omitempty"`
	Handle     string `json:"handle,omitempty"`
	RevisionID string `json:"revision_id,omitempty"`
}

type ReleaseCreatedPayload = ReleasePayload

type ReleaseRevokedPayload struct {
	ContentHash string `json:"content_hash"`
}

// ReleasePayloadSnapshot is the allowlisted create snapshot for release events.
func ReleasePayloadSnapshot(rel *Release) ReleasePayload {
	if rel == nil {
		return ReleasePayload{}
	}
	payload := ReleasePayload{
		ContentHash: rel.ContentHash,
		GitDirty:    rel.Metadata.GitDirty,
		Pointers:    make([]ReleasePointerPayload, 0, len(rel.Pointers)),
	}
	if rel.Metadata.Message != nil {
		payload.Message = *rel.Metadata.Message
	}
	if rel.Metadata.GitSHA != nil {
		payload.GitSHA = *rel.Metadata.GitSHA
	}
	for _, pointer := range rel.Pointers {
		payload.Pointers = append(payload.Pointers, ReleasePointerPayload{
			Kind:       pointer.Kind.String(),
			Handle:     pointer.Handle,
			RevisionID: pointer.RevisionID,
		})
	}
	return payload
}

// DeploymentPayload records what went live where (ADR 035, ADR 068).
type DeploymentPayload struct {
	ReleaseID  string   `json:"release_id,omitempty"`
	Targets    []string `json:"targets,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	Message    string   `json:"message,omitempty"`
	RollbackTo string   `json:"rollback_to,omitempty"`
}

type DeploymentCreatedPayload = DeploymentPayload

// DeploymentPayloadSnapshot is the allowlisted create snapshot for deployment
// events.
func DeploymentPayloadSnapshot(dep *Deployment) DeploymentPayload {
	if dep == nil {
		return DeploymentPayload{}
	}
	payload := DeploymentPayload{
		ReleaseID: dep.ReleaseID,
		Targets:   dep.Origins(),
		Reason:    dep.Metadata.Reason.String(),
	}
	if dep.Metadata.Message != nil {
		payload.Message = *dep.Metadata.Message
	}
	if dep.Metadata.RollbackTo != nil {
		payload.RollbackTo = *dep.Metadata.RollbackTo
	}
	return payload
}

// VariableSetPayload is the record of one variable row written: variable.set
// covers entering and replacing alike, since the write cannot tell them apart
// and the value would be the only difference. The name is the entity id; the
// kind is the rest of the row's key, which the envelope has no column for.
// The secret flag says whether the value is held encrypted. The value itself
// never appears, plain or as ciphertext: a plain value may be a pasted secret
// the caller forgot to flag, and the ciphertext names the key that wrote it
// (ADR 062).
type VariableSetPayload struct {
	Kind   string `json:"kind"`
	Secret bool   `json:"secret"`
}

// VariableRemovedPayload is the record of one variable row removed. It
// carries no secret flag: a removal learns nothing about the row it deleted,
// and reading it first would be a round-trip spent on the audit record alone.
type VariableRemovedPayload struct {
	Kind string `json:"kind"`
}

type AuthzGrantedPayload struct {
	PrincipalType string `json:"principal_type,omitempty"`
	PrincipalID   string `json:"principal_id,omitempty"`
	Relation      string `json:"relation,omitempty"`
	// API is the identifier of the API an approver grant names.
	API string `json:"api,omitempty"`
}

type AuthzRevokedPayload struct {
	PrincipalType string `json:"principal_type,omitempty"`
	PrincipalID   string `json:"principal_id,omitempty"`
	Relation      string `json:"relation,omitempty"`
	// API is the identifier of the API an approver grant names.
	API string `json:"api,omitempty"`
}

// InvitationProjectMemberPayload is the project_member object of an
// invitation event: the relation its link grants.
type InvitationProjectMemberPayload struct {
	Relation string `json:"relation"`
}

// InvitationTeamMemberPayload is the team_member object of an invitation
// event: the team its link joins, and the role there.
type InvitationTeamMemberPayload struct {
	TeamID string `json:"team_id"`
	Role   string `json:"role"`
}

// InvitationCreatedPayload sets only the object Type names. Invitation
// payloads never carry the metadata or the token (ADR 086 §5).
type InvitationCreatedPayload struct {
	Type                 string                          `json:"type"`
	ProjectMember        *InvitationProjectMemberPayload `json:"project_member,omitempty"`
	TeamMember           *InvitationTeamMemberPayload    `json:"team_member,omitempty"`
	JourneyID            string                          `json:"journey_id"`
	ReplacesInvitationID string                          `json:"replaces_invitation_id,omitempty"`
	ExpiresAt            time.Time                       `json:"expires_at"`
}

// InvitationAcceptedPayload names the accepting user. Grant events written on
// accept carry this event's request_id; there are none when the user already
// holds an identical active grant.
type InvitationAcceptedPayload struct {
	Type          string                          `json:"type"`
	ProjectMember *InvitationProjectMemberPayload `json:"project_member,omitempty"`
	TeamMember    *InvitationTeamMemberPayload    `json:"team_member,omitempty"`
	JourneyID     string                          `json:"journey_id"`
	UserID        string                          `json:"user_id"`
}

type InvitationRejectedPayload struct {
	JourneyID string `json:"journey_id"`
	UserID    string `json:"user_id"`
}

// Reasons on invitation.cancelled: an administrator's cancel, or a replace.
const (
	InvitationCancelReasonCancelled = "cancelled"
	InvitationCancelReasonReplaced  = "replaced"
)

type InvitationCancelledPayload struct {
	JourneyID              string `json:"journey_id"`
	Reason                 string `json:"reason"`
	ReplacedByInvitationID string `json:"replaced_by_invitation_id,omitempty"`
}

type AuthFactorPayload struct {
	UserID   string `json:"user_id"`
	FactorID string `json:"factor_id,omitempty"`
	// Source is EventSourceImport when importUsers set the password from an
	// encoded hash; the hash is never part of an event.
	Source string `json:"source,omitempty"`
}

// IDPConnectionPayload is shared by idp.created (snapshot) and idp.updated
// (delta). revision_id is on both: it is the revision the write appended, a
// secondary id, since entity_id is the connection. The document body stays
// out, so client_secret references and endpoints never reach the audit trail.
//
// Template is a pointer so the delta can tell "unchanged" (absent) from
// "removed" (the empty string).
type IDPConnectionPayload struct {
	Slug        string  `json:"slug,omitempty"`
	Protocol    string  `json:"protocol,omitempty"`
	Template    *string `json:"template,omitempty"`
	DisplayName string  `json:"display_name,omitempty"`
	RevisionID  string  `json:"revision_id"`
}

// IDPIdentityLinkCreatedPayload is the create snapshot for
// idp.identity_link.created. The link id is the event's entity_id; the
// connection and user ids are secondary ids. The provider's subject is never
// included: it identifies the person at the provider.
type IDPIdentityLinkCreatedPayload struct {
	ConnectionID string `json:"connection_id,omitempty"`
	// Source is the link's source, "app:<application slug>", for an
	// application's link; empty for a provider's.
	Source string `json:"source,omitempty"`
	UserID string `json:"user_id"`
}

// IDPConnectionPayloadSnapshot is the allowlisted create snapshot for idp.created.
func IDPConnectionPayloadSnapshot(connection *IDPConnection) (IDPConnectionPayload, error) {
	doc, err := ParseIDPConnectionDocument(connection.Document)
	if err != nil {
		return IDPConnectionPayload{}, err
	}
	payload := IDPConnectionPayload{
		Slug:        connection.Slug,
		Template:    doc.Template,
		DisplayName: doc.DisplayName,
		RevisionID:  connection.RevisionID,
	}
	if doc.Protocol != nil {
		payload.Protocol = *doc.Protocol
	}
	return payload, nil
}

// IDPConnectionPayloadDelta is the idp.updated payload: the new revision id,
// plus display_name and template when they differ from previous. Slug and
// protocol are fixed for the life of the connection, so they never change.
func IDPConnectionPayloadDelta(previous, next *IDPConnection) (IDPConnectionPayload, error) {
	before, err := ParseIDPConnectionDocument(previous.Document)
	if err != nil {
		return IDPConnectionPayload{}, err
	}
	after, err := ParseIDPConnectionDocument(next.Document)
	if err != nil {
		return IDPConnectionPayload{}, err
	}
	payload := IDPConnectionPayload{RevisionID: next.RevisionID}
	if before.DisplayName != after.DisplayName {
		payload.DisplayName = after.DisplayName
	}
	if !sameString(before.Template, after.Template) {
		payload.Template = cmp.Or(after.Template, new(""))
	}
	return payload, nil
}

// SignupChallengePayload is empty: challenge and flow IDs live on event columns.
type SignupChallengePayload struct{}

// ApplicationPayload is shared by application.created (snapshot),
// application.updated (delta) and application.client_secret.rotated.
// ClientIDs are the clients the write created: a registered application's
// each got a secret, a declared one's name a variable. A rotation lists the
// clients whose secrets it replaced, and when the secrets they held before
// stop working. The document body and the secrets stay out.
type ApplicationPayload struct {
	Slug                 string     `json:"slug,omitempty"`
	Name                 string     `json:"name,omitempty"`
	ClientIDs            []string   `json:"client_ids,omitempty"`
	RevisionID           string     `json:"revision_id"`
	PreviousSecretsEndAt *time.Time `json:"previous_secrets_end_at,omitempty"`
}

// ApplicationPayloadSnapshot is the application.created payload. clients must
// hold the client_ids storage filled in.
func ApplicationPayloadSnapshot(app *Application, doc ApplicationDocument, clients []*ApplicationClient) ApplicationPayload {
	return ApplicationPayload{Slug: app.Slug, Name: doc.Name, ClientIDs: applicationClientIDs(clients), RevisionID: app.RevisionID}
}

// ApplicationPayloadDelta is the application.updated payload: the new revision
// id, the name when it differs from previous, and the clients the revision
// added. The slug is fixed for the life of the application.
func ApplicationPayloadDelta(previous, next ApplicationDocument, app *Application, clients []*ApplicationClient) ApplicationPayload {
	payload := ApplicationPayload{ClientIDs: applicationClientIDs(clients), RevisionID: app.RevisionID}
	if previous.Name != next.Name {
		payload.Name = next.Name
	}
	return payload
}

func applicationClientIDs(clients []*ApplicationClient) []string {
	ids := make([]string, 0, len(clients))
	for _, client := range clients {
		ids = append(ids, client.ClientID)
	}
	return ids
}

// DestinationPayload is the record of a destination created or deleted: its
// name, how it receives events and where. The signing secret never appears.
type DestinationPayload struct {
	Name string `json:"name"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

// AuthzDelegationCreatedPayload is the authz.delegation.created payload. The
// envelope names the user acted for (`user_id`), who acts (`client_id`),
// the delegation (`delegation_id`, also the entity) and its grantor.
type AuthzDelegationCreatedPayload struct {
	Type     DelegationType `json:"type"`
	Resource string         `json:"resource,omitempty"`
	Scopes   []string       `json:"scopes"`
	ParentID string         `json:"parent_id,omitempty"`
	// Issuer is the issuer of the identity assertion an id_jag delegation
	// was granted on.
	Issuer    string    `json:"issuer,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

// AuthzDelegationRevokedPayload is the authz.delegation.revoked payload:
// why the delegation ended, and how many delegations below it ended with it.
type AuthzDelegationRevokedPayload struct {
	Reason          string `json:"reason"`
	RevokedChildren int    `json:"revoked_children"`
}

// AuthzRelationPayload is the authz.relation.written and
// authz.relation.deleted payload: the relation, as writeRelations takes it.
type AuthzRelationPayload struct {
	Object   string `json:"object"`
	Relation string `json:"relation"`
	Subject  string `json:"subject"`
}

// AuthzModelUpdatedPayload is the authz.model.updated payload: the login
// config version that made the model live, and the model's revision; empty
// when that version carries no model.
type AuthzModelUpdatedPayload struct {
	LoginConfigVersion string `json:"login_config_version"`
	ModelID            string `json:"model_id,omitempty"`
}
