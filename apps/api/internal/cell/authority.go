package cell

import (
	"context"
	"errors"
	"time"
)

// Endpoint is the surface a platform credential arrived through. A token
// issued for a project's MCP endpoint is accepted only there (ADR 104 §3).
type Endpoint string

const (
	// EndpointAPI is the REST API, /api/v1/….
	EndpointAPI Endpoint = "api"
	// EndpointMCP is a project's MCP endpoint, /api/v1/projects/{id}/mcp.
	EndpointMCP Endpoint = "mcp"
)

// GrantPath says how a platform principal holds a relation on a project.
// The values are those of the events' metadata.authorization.path.
type GrantPath string

const (
	// GrantPathDirect: the principal holds the role on the project itself.
	GrantPathDirect GrantPath = "direct"
	// GrantPathTeam: a team the principal is a member of holds the role.
	GrantPathTeam GrantPath = "team"
	// GrantPathOwningTeam: the principal holds a role on the team that
	// holds the project.
	GrantPathOwningTeam GrantPath = "owning_team"
	// GrantPathPlatformAdmin: the principal is a platform admin.
	GrantPathPlatformAdmin GrantPath = "platform_admin"
)

// Grant is one row of a principal's grant set on a project, already reduced
// to a relation on the project. The cell's catalog turns it into what it
// allows on the project's resources.
type Grant struct {
	Relation  string     `json:"relation"`
	Path      GrantPath  `json:"path"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	// Scope narrows the grant to part of the project: "team" for the
	// resources of the team ScopeID, "resource" for the resource ScopeID;
	// empty for the whole project. Roles granted through the API are
	// project-wide; a narrower one is a role assignment written on the
	// project itself, which a check of the project honors as before.
	Scope   string `json:"scope,omitempty"`
	ScopeID string `json:"scope_id,omitempty"`
}

// Principal is who a platform credential stands for.
type Principal struct {
	// UserID is the platform user or agent the credential belongs to; empty
	// for a credential that names no person: a session nobody has signed in
	// to yet, or a secret of the platform project.
	UserID string `json:"user_id"`
	// HomeProjectID is the project the credential belongs to: the platform
	// project.
	HomeProjectID string `json:"home_project_id"`
	// Active is false for a deactivated user; such a principal is refused.
	Active bool `json:"active"`
	// TokenID and TokenType name the credential for the event's actor.
	TokenID   string `json:"token_id"`
	TokenType string `json:"token_type"`
	// ClientID is the OAuth client an access token was issued to, for the
	// event's actor; empty for any other credential.
	ClientID string `json:"client_id,omitempty"`
	// KeyThumbprint is the key an access token is bound to, its `cnf.jkt`
	// (RFC 9449 §6.1); empty for a token, or any other credential, bound to
	// none. The asking server took the request, so it holds the proof sent
	// with it to this key; the platform sees no proof.
	KeyThumbprint string `json:"key_thumbprint,omitempty"`
	// SessionID is the session the credential belongs to, when it has one.
	SessionID string `json:"session_id,omitempty"`
	// Scopes are the scopes the credential was issued with. Ceiling says
	// what they are: CeilingScopes for a token issued for a person, whose
	// scopes are the most it may be used for (never a grant); empty for a
	// session, which has none, and for a secret, whose scopes are its own.
	Scopes  []string `json:"scopes,omitempty"`
	Ceiling string   `json:"ceiling,omitempty"`
	// Teams are the active teams of the platform the principal is an active
	// member of, which a signed-in create may name to hold its project (ADR
	// 054 §7). Answered only for a question that names no project, so a cell
	// refuses the team as the platform would, before it creates anything.
	Teams []Team `json:"teams,omitempty"`
}

// Team is a team of the platform a principal is an active member of, as a
// create that names it weighs it.
type Team struct {
	ID string `json:"id"`
	// Admin says whether the principal admins the team: only an admin may
	// have it hold a project.
	Admin bool `json:"admin"`
}

// CeilingScopes is Principal.Ceiling of a token issued for a person: its
// Scopes are a ceiling on what the person's grants allow.
const CeilingScopes = "scopes"

// ErrRefused is the platform's "no": the credential is not one it accepts,
// or no longer. A PlatformAuthority wraps it; a cell answers it with 401.
// Every other error of Authorize means the platform could not answer, and
// is never a refusal.
var ErrRefused = errors.New("cell: the platform refused the credential")

// AuthorizeRequest asks the platform about one platform credential. ProjectID
// is empty for a question that names no project yet: a signed-in create.
type AuthorizeRequest struct {
	Credential    string   `json:"credential"`
	ProjectID     string   `json:"project_id,omitempty"`
	Endpoint      Endpoint `json:"endpoint"`
	ClientAddress string   `json:"client_address,omitempty"`
}

// Answer is the platform's answer: the principal, its grant set on the
// project (empty for a person with no role, or for a request without a
// project), and how long the cell may keep it.
type Answer struct {
	Principal Principal `json:"principal"`
	Grants    []Grant   `json:"grants"`
	// ExpiresAt bounds the cache: the answer is never kept past it, nor past
	// the credential's own expiry.
	ExpiresAt time.Time `json:"expires_at"`
	// CredentialExpiresAt is when the credential itself stops being
	// accepted, when the platform knows it: a cell never serves the answer
	// past it, not even a stale one while the platform is down (ADR 104 §6).
	CredentialExpiresAt *time.Time `json:"credential_expires_at,omitempty"`
	// Residencies are the cells a project can be created in, the platform's
	// active cells, for a question about a person that names no project: a
	// cell checks a create's residency against them (ADR 104 §11).
	Residencies []string `json:"residencies,omitempty"`
	// Cached says the answer came from a cell's cache, not from the platform
	// just now. The platform never sends it.
	Cached bool `json:"-"`
}

// PlatformAuthority answers who a platform credential is and what it holds
// on a project. An `all` or `platform` server answers from its own database;
// a cell asks the platform over /_cp/v1/authorize.
//
// Errors follow internal/AGENTS.md: a credential that is refused is
// ErrRefused, which means "no" (401); a platform that cannot be reached is
// a server fault (503), never a refusal.
type PlatformAuthority interface {
	Authorize(ctx context.Context, req AuthorizeRequest) (*Answer, error)
}

type readOnlyKey struct{}

// WithReadOnly marks ctx as a request that only reads (a GET): while the
// platform cannot be reached, a cell may serve it with an answer it got at
// most a minute ago (ADR 104 §6). Every other request needs a fresh answer.
func WithReadOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, readOnlyKey{}, true)
}

type askAgainKey struct{}

// WithAskAgain marks ctx as a question a cell asks the platform again,
// whatever it cached: a cached answer led to a refusal that a newer one may
// not (a team the person has just created).
func WithAskAgain(ctx context.Context) context.Context {
	return context.WithValue(ctx, askAgainKey{}, true)
}

// IsAskAgain reports whether ctx is a question [WithAskAgain] marked.
func IsAskAgain(ctx context.Context) bool {
	again, _ := ctx.Value(askAgainKey{}).(bool)
	return again
}

// IsReadOnly reports whether ctx is a request [WithReadOnly] marked.
func IsReadOnly(ctx context.Context) bool {
	readOnly, _ := ctx.Value(readOnlyKey{}).(bool)
	return readOnly
}
