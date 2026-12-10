package flowengine

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
)

// SSOIdentityService reads and settles the external identity an SSO
// callback parked on the flow's auth attempt. The domain cannot parse a
// connection revision (internal/idp imports domain), so the implementation
// does the parsing and hands back a [SSOParkedIdentity].
type SSOIdentityService interface {
	// LoadParked returns nil, nil when the attempt has no parked result, unless
	// an earlier bind left it waiting for its handoff (see BoundUserID). It
	// returns ErrFlowRestartRequired when the attempt is expired or handed
	// off, and ErrFlowSSOUserSchemaMismatch when the provider's subject is
	// linked to a user under another schema than the flow's.
	LoadParked(ctx context.Context, in SSOLoadInput) (*SSOParkedIdentity, error)
	// LoadCollected reads the parked row LoadParked skips: the one with
	// in.ResolvedCheckID, left parked for a collection step. It returns
	// CheckID, ConnectionID, Subject, Claims and Verified, and no link. It
	// returns nil, nil when that row is gone, was replaced, holds no result or
	// holds a collision marker, and ErrFlowRestartRequired when it holds an
	// error result, or its connection revision no longer exists or disables
	// creation.
	LoadCollected(ctx context.Context, in SSOLoadInput) (*SSOParkedIdentity, error)
	// BindLinked records the linked user and an sso factor on the attempt and
	// deletes the parked row with in.CheckID, in one transaction. It returns
	// ErrFlowRestartRequired when the attempt already carries another user or
	// is expired or handed off, and ErrSSOStateInvalid, before writing
	// anything, when that row is gone.
	BindLinked(ctx context.Context, in SSOBindInput) error
	// BindCollision binds the user FindUniqueOwner found, by id, in one
	// transaction: a user factor only, no link and no sso factor. The parked
	// row keeps only a marker of that user, so a retry after a lost cookie
	// raises the outcome again. It returns ErrSSOStateInvalid when the row is
	// gone and ErrFlowRestartRequired when the attempt carries another user or
	// is expired or handed off.
	BindCollision(ctx context.Context, in SSOBindInput) error
	// FindUniqueOwner returns the user whose value at the attribute path
	// would collide with the user connectionID would create, or "" with a
	// nil error when nobody's does. connectionID "" (no SSO) or a declared
	// connection creates a user with no team; a team's own connection one
	// of the team, which also collides with the team's team-unique values.
	// It only reads: unlike an identifier submission it records nothing on
	// the attempt. It returns ErrSSOOwnerOtherSchema when the owner is a
	// user of another schema than the flow's.
	FindUniqueOwner(ctx context.Context, projectID, userSchemaURL, connectionID, attribute string, value any) (userID string, err error)
	// CreateLinked creates the user, its identity link and the attempt
	// factors in one transaction, and returns the new user's id.
	CreateLinked(ctx context.Context, in SSOCreateInput) (userID string, err error)
	// UserHasPasskey reports whether the user has a passkey registered, so
	// the step shown after a collision offers a passkey only to an account
	// that can use one.
	UserHasPasskey(ctx context.Context, projectID, userID string) (bool, error)
}

type SSOLoadInput struct {
	ProjectID, AttemptID, UserSchemaURL string
	// ResolvedCheckID is [State.SSOResolvedCheckID]. A parked row with
	// this id was already resolved, so LoadParked returns nil, nil for it,
	// unless the row holds a collision marker.
	ResolvedCheckID string
}

// SSOParkedIdentity is a parked callback result, resolved against its
// pinned connection revision and the identity links.
type SSOParkedIdentity struct {
	// CheckID is the parked row's id, the replay key for
	// [State.SSOResolvedCheckID].
	CheckID string
	// ErrorKey is set when the ceremony failed ([domain.SSOCallbackResult.ErrorKey]):
	// the step renders it as its error. Only CheckID and AttemptUserID are set
	// besides it; the row carries no identity to resolve.
	ErrorKey string
	// ConnectionID is the connection's stable id, never the revision id.
	ConnectionID string
	Subject      string
	// Claims are keyed by user-schema property.
	Claims map[string]any
	// Verified is keyed by user-schema property.
	Verified         map[string]bool
	CreationDisabled bool
	// Link is nil when the subject has no identity link on the connection.
	Link *SSOLinkedUser
	// BoundUserID is set when a previous request already bound the attempt
	// through SSO; the engine re-raises the success outcome so a lost handoff
	// can be retried. Every other field is then empty.
	BoundUserID string
	// CollisionUserID is set when the parked row holds the collision marker
	// ([domain.SSOCallbackResult.CollisionUserID]) a collision bind wrote with the user
	// factor, whatever the cookie recorded. The cookie that recorded the bind
	// may have been lost, so the engine catches the state up. Only CheckID
	// and AttemptUserID are set besides it.
	CollisionUserID string
	// AttemptUserID is the user of the user factor the attempt carries when it
	// is read, whatever wrote it: a signed-in session copies its user in, a
	// typed identifier or an earlier bind binds one. Empty when none.
	AttemptUserID string
}

type SSOLinkedUser struct{ LinkID, UserID string }

// SSOBindInput settles the parked row CheckID, the one LoadParked or
// LoadCollected read.
type SSOBindInput struct{ ProjectID, AttemptID, CheckID, UserID, ConnectionID, LinkID string }

// SSOCreateInput creates a user for the parked row CheckID, the one
// LoadParked or LoadCollected read.
type SSOCreateInput struct {
	ProjectID, AttemptID, CheckID, UserSchemaURL, ConnectionID, Subject string
	Attributes                                                          map[string]any
	// Password is empty unless the definition collects one on the way.
	Password string
}

// SSOProviderResolver turns the connection slugs a step offers into the
// providers rendered to the client, in the step's order.
type SSOProviderResolver interface {
	Resolve(ctx context.Context, projectID string, slugs []string) ([]domain.FlowSSOProvider, error)
}

// TeamConnectionResolver finds the team connection a step with
// team_connections offers: the enabled connection of the team the flow was
// started for (teamID), else of the team whose connection answers for the
// domain of email. It returns nil, nil when there is none, or when its team
// is not active.
type TeamConnectionResolver interface {
	Resolve(ctx context.Context, projectID, teamID, email string) (*domain.FlowSSOProvider, error)
}

// SSORedirectIssuer issues the redirect that begins an external sign-in
// on an auth attempt: it pins the connection the slug names (the release's
// revision when the request's release pins a flow, otherwise the newest),
// issues the single-use state record and builds the authorize URL the
// browser is sent to.
//
// errors: [domain.ErrIDPConnectionNotFound] when no connection in the project has
// the slug; [domain.ErrFlowSSOUnavailable] when the connection cannot be served,
// with the engine's error as the log-only cause; the attempt errors of
// [AuthAttemptService] and [domain.ErrInternal] pass through.
type SSORedirectIssuer interface {
	Issue(ctx context.Context, in IssueSSORedirectInput) (SSORedirectOutput, error)
}

// IssueSSORedirectInput names the provider the user picked and what the
// API derived from the request, the callback route and the return page.
type IssueSSORedirectInput struct {
	ProjectID    string
	AttemptID    string
	ProviderSlug string
	domain.FlowSSOReturn
}

// SSORedirectOutput is the authorize URL and the nonce the handler sets
// as the browser-binding cookie; the state record keeps the nonce's hash.
type SSORedirectOutput struct {
	RedirectURL  string
	BindingNonce string
}
