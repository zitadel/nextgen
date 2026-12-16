package cell

import (
	"encoding/json"
	"errors"
	"time"
)

// Paths of the server-to-server calls. They are outside the public OpenAPI
// document; ADR 102 is their reference, and they change with the release
// that serves both sides.
const (
	PathJoin            = "/_cp/v1/cells/join"
	PathRotateKey       = "/_cp/v1/cells/{cell_id}/keys"
	PathAuthorize       = "/_cp/v1/authorize"
	PathClaimComplete   = "/_cp/v1/claims/complete"
	PathProjectSummary  = "/_cp/v1/projects/{project_id}/summary"
	PathProjectDeletion = "/_cp/v1/projects/{project_id}/deletion"
	PathEvents          = "/_cp/v1/events"
)

// AssertionHeader carries the sender's signed assertion on every call.
const AssertionHeader = "X-Zitadel-Cell-Assertion"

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
	ProjectID string    `json:"project_id"`
	Name      string    `json:"name"`
	Origins   []string  `json:"origins,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ClaimCompleteRequest completes a claim on the platform: the person's
// credential, the team that will hold the project, and the project's
// summary for the registry.
type ClaimCompleteRequest struct {
	Credential    string         `json:"credential"`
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

// Event is one request.api event of a platform person, which belongs to
// the person's home project on the platform (ADR 102 §4).
type Event struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

// EventsBatch is a batch of events from a cell's outbox.
type EventsBatch struct {
	Events []Event `json:"events"`
}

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
	// platform does not accept it (ADR 102 §7).
	ErrCodeAssertionRefused = "cell.assertion_refused"
)

// ErrJoinRefused is the platform's "no" to a join; it answers it with 401
// [ErrCodeJoinRefused].
var ErrJoinRefused = errors.New("cell: the platform refused the join")
