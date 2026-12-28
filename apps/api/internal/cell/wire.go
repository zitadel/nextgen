package cell

import (
	"encoding/json"
	"errors"
	"time"
)

// Paths of the server-to-server calls. They are outside the public OpenAPI
// document; ADR 103 is their reference, and they change with the release
// that serves both sides.
const (
	PathJoin            = "/_cp/v1/cells/join"
	PathRotateKey       = "/_cp/v1/cells/{cell_id}/keys"
	PathAuthorize       = "/_cp/v1/authorize"
	PathClaimComplete   = "/_cp/v1/claims/complete"
	PathProjectSummary  = "/_cp/v1/projects/{project_id}/summary"
	PathProjectDeletion = "/_cp/v1/projects/{project_id}/deletion"
	PathEvents          = "/_cp/v1/events"
	PathProjectHolders  = "/_cp/v1/projects/holders"
	PathCellState       = "/_cp/v1/cells/state"
)

// AssertionHeader carries the sender's signed assertion on every call.
const AssertionHeader = "X-Zitadel-Cell-Assertion"

// VouchHeader carries a cell's [Vouch] on an API request it forwards to the
// platform: base64url (no padding) of the vouch's JSON. The request's
// assertion signs its SHA-256, so it is the cell's word (ADR 103 §5).
const VouchHeader = "X-Zitadel-Cell-Vouch"

// Vouch is a cell's word, on a request it forwards to the platform, about
// the secret the request carries: a secret of a project on the cell, which
// only the cell can open (its keys never leave it). The cell opened it and
// says what it holds; the platform serves the request as from that secret,
// on that project's access paths only (role assignments, members,
// invitations).
type Vouch struct {
	// CredentialSHA256 is domain.HashSecret of the bearer the request
	// carries: the vouch is for that credential and no other.
	CredentialSHA256 string `json:"credential_sha256"`
	// ProjectID is the secret's project, which the request's path names.
	ProjectID string `json:"project_id"`
	// TokenID, Scopes and ExpiresAt are the secret's, for the platform's
	// scope check and the event's actor.
	TokenID   string     `json:"token_id,omitempty"`
	TokenType string     `json:"token_type"`
	Scopes    []string   `json:"scopes,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// CellState is where a cell is in its life.
type CellState string

const (
	CellPending  CellState = "pending"
	CellActive   CellState = "active"
	CellDraining CellState = "draining"
	CellRetired  CellState = "retired"
)

// JoinRequest enrolls a cell with the one-time join token an admin got
// from POST /api/v1/platform/cells, and the cell's Ed25519 public key.
type JoinRequest struct {
	CellID    string `json:"cell_id"`
	JoinToken string `json:"join_token"`
	PublicKey []byte `json:"public_key"`
}

// JoinResponse confirms the enrollment.
type JoinResponse struct {
	CellID       string    `json:"cell_id"`
	Jurisdiction string    `json:"jurisdiction"`
	State        CellState `json:"state"`
}

// RotateKeyRequest adds a new key; it is signed with the current one.
type RotateKeyRequest struct {
	PublicKey []byte `json:"public_key"`
	// RetireAfter is when the old key stops being accepted.
	RetireAfter time.Time `json:"retire_after"`
}

// ProjectSummary is what the platform shows of a project in lists
// (listMyProjects) without asking its cell.
type ProjectSummary struct {
	ProjectID string   `json:"project_id"`
	Name      string   `json:"name"`
	Origins   []string `json:"origins,omitempty"`
	// OriginKinds are the kinds of Origins, in their order (primary or
	// preview); a missing kind is primary.
	OriginKinds []string  `json:"origin_kinds,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ClaimCompleteRequest completes a claim on the platform: the person's
// credential, the team that will hold the project, and the project's
// summary for the registry.
type ClaimCompleteRequest struct {
	Credential string `json:"credential"`
	// Endpoint is the surface the credential arrived through, as in an
	// AuthorizeRequest: a token issued for the MCP endpoint alone claims the
	// project created with it there. Empty is EndpointAPI.
	Endpoint      Endpoint       `json:"endpoint,omitempty"`
	TeamID        string         `json:"team_id,omitempty"`
	ClientAddress string         `json:"client_address,omitempty"`
	Project       ProjectSummary `json:"project"`
}

// ClaimCompleteResponse is the platform's record of the claim.
type ClaimCompleteResponse struct {
	ProjectID string    `json:"project_id"`
	TeamID    string    `json:"team_id"`
	ClaimedAt time.Time `json:"claimed_at"`
}

// ProjectDeletion tells the platform a project is gone, so it drops the
// registry entry and every role on it. Sent through the cell's outbox.
type ProjectDeletion struct {
	ProjectID string    `json:"project_id"`
	DeletedAt time.Time `json:"deleted_at"`
}

// ProjectHoldersRequest asks the platform which team holds each of the
// calling cell's projects ProjectIDs names, at most MaxProjectHolders: the
// cell checks a project it believes unclaimed before it deletes it, and
// learns of a claim whose answer it lost (ADR 103 §11).
type ProjectHoldersRequest struct {
	ProjectIDs []string `json:"project_ids"`
}

// ProjectHoldersResponse lists a holder for each project of the request a
// team holds on the platform; a project it does not list nobody holds.
type ProjectHoldersResponse struct {
	Holders []ProjectHolder `json:"holders"`
}

// ProjectHolder is the team that holds a project, and since when: what a
// claim's completion answers.
type ProjectHolder struct {
	ProjectID string    `json:"project_id"`
	TeamID    string    `json:"team_id"`
	ClaimedAt time.Time `json:"claimed_at"`
}

// MaxProjectHolders is the most projects one holders question names.
const MaxProjectHolders = 100

// Event is one request.api event of a platform person, which belongs to
// the person's home project on the platform (ADR 103 §4). It carries the
// columns the platform's event list answers with; the cell made it, and the
// platform keeps its id, so a batch sent again stores nothing twice.
type Event struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
	// ProjectID is the person's home project: the platform project.
	ProjectID      string          `json:"project_id"`
	Category       string          `json:"category,omitempty"`
	ActorID        string          `json:"actor_id,omitempty"`
	ActorType      string          `json:"actor_type,omitempty"`
	UserID         string          `json:"user_id,omitempty"`
	ClientID       string          `json:"client_id,omitempty"`
	TokenID        string          `json:"token_id,omitempty"`
	DelegationType string          `json:"delegation_type,omitempty"`
	DelegationID   string          `json:"delegation_id,omitempty"`
	RequestID      string          `json:"request_id,omitempty"`
	SessionID      string          `json:"session_id,omitempty"`
	CorrelationID  string          `json:"correlation_id,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
}

// EventsBatch is a batch of events from a cell's outbox.
type EventsBatch struct {
	Events []Event `json:"events"`
}

// MaxEventsBatch is the most events one batch carries.
const MaxEventsBatch = 100

// Error codes new to the cell contract.
const (
	ErrCodeMisdirected  = "cell.misdirected"     // 421: the id names another cell
	ErrCodeNotPlaced    = "cell.not_placed"      // 403: the project is not on the calling cell
	ErrCodeUnavailable  = "platform.unavailable" // 503: the platform did not answer in time
	ErrCodeCellMismatch = "cell.id_mismatch"     // start-up: config and database name different cells
)

// Error codes of the server-to-server calls, outside the public API.
const (
	// ErrCodeJoinRefused (401): the join token is unknown, wrong, used or
	// expired, or the cell is not pending. One code for all, so a caller
	// learns nothing about which.
	ErrCodeJoinRefused = "cell.join_refused"
	// ErrCodeAssertionRefused (401): the call's assertion is missing, or the
	// platform does not accept it (ADR 103 §7).
	ErrCodeAssertionRefused = "cell.assertion_refused"
)

// ErrJoinRefused is the platform's "no" to a join; it answers it with 401
// [ErrCodeJoinRefused].
var ErrJoinRefused = errors.New("cell: the platform refused the join")

// CellStateResponse is the platform's answer to a cell asking about itself
// (PathCellState): where the cell is in its life, and the cells the platform
// takes new projects in (its active ones). A cell that is not active takes
// no new project, not even an anonymous one (ADR 103 §11).
type CellStateResponse struct {
	CellID      string    `json:"cell_id"`
	State       CellState `json:"state"`
	Residencies []string  `json:"residencies"`
}
