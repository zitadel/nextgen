package service

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/zitadel/nextgen/internal/authz/compiler"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

type StatementPool interface {
	Statementer[AllStatements]
	Transactioner[AllStatements]
}

type Statements interface {
	IsStatements()
}

// ManagedIDGenerator mints prefixed managed resource IDs.
type ManagedIDGenerator interface {
	NewManagedID(prefix string) (string, error)
}

type AllStatements interface {
	ManagedIDGenerator
	SignupProtectionStatements
	ProjectStatements
	OriginStatements
	FlowDefinitionStatements
	CryptoKeyStatements
	JSONSchemaStatements
	ReleaseStatements
	IDPConnectionStatements
	ApplicationStatements
	PolicyStatements
	IDPIdentityLinkStatements
	DeploymentStatements
	PreviewStatements
	TeamStatements
	TeamMembershipStatements
	TeamConnectionStatements
	TrustedIssuerStatements
	TokenStatements
	SessionStatements
	DestinationStatements
	EmailStatements
	AuthorizationStatements
	AuthAttemptStatements
	AuthRequestStatements
	RefreshGrantStatements
	ConsentStatements
	DecisionStatements
	DelegationStatements
	UserStatements
	UserPasswordStatements
	UserTOTPStatements
	UserPasskeyStatements
	UserRecoveryCodesStatements
	BrandingStatements
	OAuthSettingsStatements
	VariableStatements
	VariableSetStatements
	ClaimStatements
	InvitationStatements
	ResourceScopeStatements
	SearchEntryStatements
	AuthzAssignmentStatements
	AuthzMembershipEdgeStatements
	AuthzCatalogStatements
	AuthzResolverStatements
	EventStatements
	JobStatements
	Statements
}

// SignupProtectionStatements are infrastructure state for the signup gate.
// Get methods return nil, nil when absent. Rate writes and issuance run while
// holding LockSignupLimits' row lock in a transaction; consumption is an atomic compare/delete.
type SignupProtectionStatements interface {
	GetSignupChallenge(context.Context, string, string) (*domain.SignupChallengeRecord, error)
	CreateSignupChallenge(context.Context, *domain.SignupChallengeRecord) error
	ConsumeSignupChallenge(context.Context, string, string, string, int64) (bool, error)
	// DeleteExpiredSignupProtection deletes at most limit expired rows of each table.
	DeleteExpiredSignupProtection(ctx context.Context, projectID string, now int64, limit int) error
	LockSignupLimits(context.Context, string, string) (*domain.SignupLimits, error)
	InsertSignupLimits(context.Context, *domain.SignupLimits) error
	UpdateSignupLimits(context.Context, *domain.SignupLimits) error
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type ProjectPool interface {
// 	Statementer[ProjectStatements]
// 	Transactioner[ProjectStatements]
// }

type ProjectStatements interface {
	Statements
	CreateProject(ctx context.Context, entity *domain.Project) error
	GetProjectByID(ctx context.Context, id string) (*domain.Project, error)
	// GetProject is GetProjectByID reading what opts asks for besides the
	// project's own row, in the same round trip.
	GetProject(ctx context.Context, id string, opts ProjectQueryOptions) (*domain.Project, error)
	UpdateProject(ctx context.Context, entity *domain.Project) error
	// SetProjectPasswordHashPolicy writes the hashing method the project's
	// passwords are written with. A nil policy clears the choice, which returns
	// the project to the deployment default. Returns a [database.NoRowFoundError]
	// when no project carries the id.
	SetProjectPasswordHashPolicy(ctx context.Context, projectID string, policy *domain.PasswordHashPolicy) error
	ListProjects(ctx context.Context, filter *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error)
	// DeleteProjectByID removes the project. changed is false when no row matched.
	DeleteProjectByID(ctx context.Context, id string) (changed bool, err error)
	// LockProject locks the project row until the transaction ends. Callers
	// that lock several projects do it in project id order, one row at a time.
	// Postgres takes FOR NO KEY UPDATE and Spanner FOR UPDATE; SQLite already
	// holds the write lock from BEGIN IMMEDIATE, so its statement is a plain
	// read. Returns
	// [database.NoRowFoundError] when no project carries the id.
	LockProject(ctx context.Context, id string) error
	// SetProjectClaimWindowEnd sets or, with nil, clears the end of the
	// project's claim window (domain.Project.ClaimWindowEndsAt). Returns
	// [database.NoRowFoundError] when no project carries the id.
	SetProjectClaimWindowEnd(ctx context.Context, id string, end *time.Time) error
	// GetProjectClaimWindowEnd reads only the end of the project's claim
	// window: the stop check every project-secret request makes. Returns
	// [database.NoRowFoundError] when no project carries the id.
	GetProjectClaimWindowEnd(ctx context.Context, id string) (*time.Time, error)
	// ListLapsedProjectIDs lists up to limit projects whose claim window
	// ended before endedBefore, oldest first.
	ListLapsedProjectIDs(ctx context.Context, endedBefore time.Time, limit int) ([]string, error)
}

// OriginStatements persists project origin patterns under the natural key
// (project_id, pattern). There is no minted origin id.
type OriginStatements interface {
	Statements
	// GetOrigin returns one origin matching filter, or a
	// [database.NoRowFoundError] when none matches.
	GetOrigin(ctx context.Context, filter database.Filter[domain.OriginField]) (*domain.Origin, error)
	// ListOrigins returns origins matching filter. Default order is
	// created_at, then pattern, then project_id when OrderBy is empty.
	ListOrigins(ctx context.Context, filter *database.ListOptions[domain.OriginField]) (*database.ListResult[*domain.Origin], error)
	// InsertOrigin stores one origin. inserted is false when the same
	// (project_id, pattern) already exists (caller decides kind conflict vs
	// idempotent add).
	InsertOrigin(ctx context.Context, projectID string, origin domain.Origin) (inserted bool, err error)
	// DeleteOriginByPattern removes one pattern. deleted is false when none
	// matched. When deleted, removed carries the row that was deleted.
	DeleteOriginByPattern(ctx context.Context, projectID, pattern string) (deleted bool, removed *domain.Origin, err error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type FlowDefinitionPool interface {
// 	Statementer[FlowDefinitionStatements]
// 	Transactioner[FlowDefinitionStatements]
// }

// FlowDefinitionQueryOptions carries query modes for ListFlowDefinitions that
// are not column predicates. Column predicates stay in Filter / ListOptions.
type FlowDefinitionQueryOptions struct {
	// LatestRevisionPerName keeps only the newest revision of each name.
	LatestRevisionPerName bool
}

type FlowDefinitionStatements interface {
	Statements
	CreateFlowDefinition(ctx context.Context, entity *domain.FlowDefinition) error
	GetFlowDefinitionByID(ctx context.Context, projectID, id string) (*domain.FlowDefinition, error)
	ListFlowDefinitions(ctx context.Context, filter *database.ListOptions[domain.FlowDefinitionField], opts FlowDefinitionQueryOptions) (*database.ListResult[*domain.FlowDefinition], error)
	DeleteFlowDefinitionByID(ctx context.Context, projectID, id string) error
}

type CryptoKeyStatements interface {
	Statements
	GetEncryptionKey(ctx context.Context, filter database.Filter[domain.EncryptionKeyField]) (*domain.EncryptionKey, error)
	ListEncryptionKeys(ctx context.Context, opts *database.ListOptions[domain.EncryptionKeyField]) (*database.ListResult[*domain.EncryptionKey], error)
	CreateEncryptionKey(ctx context.Context, key *domain.EncryptionKey) error
	UpdateKey(ctx context.Context, id string, key string) error
	GetSigningKey(ctx context.Context, filter database.Filter[domain.SigningKeyField]) (*domain.SigningKey, error)
	// ListSigningKeys returns every signing key filter matches, in no
	// particular order. A project holds only the few keys of its rotation,
	// so the list is not paged.
	ListSigningKeys(ctx context.Context, filter database.Filter[domain.SigningKeyField]) ([]*domain.SigningKey, error)
	CreateSigningKey(ctx context.Context, key *domain.SigningKey) error
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type JSONSchemaPool interface {
// 	Statementer[JSONSchemaStatements]
// 	Transactioner[JSONSchemaStatements]
// }

// ProjectQueryOptions selects what a project read loads besides the project's
// own row.
type ProjectQueryOptions struct {
	// OwningTeam reads the team that owns the project (ADR 054 §2) into
	// Project.OwningTeamID.
	OwningTeam bool
}

// JSONSchemaQueryOptions carries query modes for ListJSONSchemas that are not
// column predicates. Column predicates stay in Filter / ListOptions.
type JSONSchemaQueryOptions struct {
	// LatestRevisionPerObjectType keeps only the newest revision of each
	// object_type. Rows without an object_type are revisions of nothing and
	// pass through untouched.
	LatestRevisionPerObjectType bool
	IncludeInUse                bool
}

type JSONSchemaStatements interface {
	Statements
	CreateJSONSchema(ctx context.Context, entity *domain.JSONSchema) error
	GetJSONSchemaByID(ctx context.Context, projectID, schemaID string) (*domain.JSONSchema, error)
	ListJSONSchemas(ctx context.Context, filter *database.ListOptions[domain.JSONSchemaField], opts JSONSchemaQueryOptions) (*database.ListResult[*domain.JSONSchema], error)
	DeleteJSONSchemaByID(ctx context.Context, projectID, schemaID string) error
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type ReleasePool interface {
// 	Statementer[ReleaseStatements]
// 	Transactioner[ReleaseStatements]
// }

type ReleaseStatements interface {
	Statements
	CreateRelease(ctx context.Context, entity *domain.Release) error
	GetReleaseByID(ctx context.Context, projectID, id string) (*domain.Release, error)
	// GetReleaseByContentHash is the read half of the idempotency contract:
	// assembling a release resolves an identical pinned set to the release that
	// already holds it rather than writing a second one.
	GetReleaseByContentHash(ctx context.Context, projectID, contentHash string) (*domain.Release, error)
	// GetReleasesByIDs reads the named releases in one round trip, for
	// hydrating an expanded deployment list (ADR 059). Unknown ids are simply
	// absent from the result, not an error.
	GetReleasesByIDs(ctx context.Context, projectID string, ids []string) ([]*domain.Release, error)
	ListReleases(ctx context.Context, filter *database.ListOptions[domain.ReleaseField]) (*database.ListResult[*domain.Release], error)
	// RevokeRelease stamps revoked_at once; revoking again returns the first
	// stamp.
	RevokeRelease(ctx context.Context, projectID, id string) (*domain.Release, error)
}

// PolicyStatements persists operation policies and their revisions (ADR 066,
// ADR 063): a policy per name per project, and an immutable revision per
// publish.
type PolicyStatements interface {
	Statements
	// CreatePolicy writes the policy, its first revision and the
	// resource-scope row in one transaction, and sets the ids and timestamps
	// on entity. A name that already has a policy in the project
	// returns *database.UniqueError.
	CreatePolicy(ctx context.Context, entity *domain.Policy) error
	// RevisePolicy appends a revision holding entity.Config and sets
	// RevisionID and UpdatedAt on entity. An unknown policy returns
	// *database.NoRowFoundError; a second revision of one policy in the same
	// instant returns *database.UniqueError.
	RevisePolicy(ctx context.Context, entity *domain.Policy) error
	// LockPolicy takes the policy row's write lock for the rest of the
	// transaction, so concurrent revisions of one policy serialize. It must be
	// called inside a transaction. An unknown id returns
	// *database.NoRowFoundError.
	LockPolicy(ctx context.Context, projectID, id string) error
	// GetPolicy returns the one policy filter selects at its newest revision
	// (policystore.ByName, policystore.ByID), or
	// *database.NoRowFoundError.
	GetPolicy(ctx context.Context, filter database.Filter[domain.PolicyField]) (*domain.Policy, error)
	// GetPolicyRevision returns the policy at the given revision, newest or
	// not, or *database.NoRowFoundError. It stays apart from GetPolicy, which
	// only ever reads newest revisions: a pinned revision must reach a
	// superseded one.
	GetPolicyRevision(ctx context.Context, projectID, revisionID string) (*domain.Policy, error)
	// ListPolicies returns each policy the options select at its newest
	// revision, first published first unless the options order otherwise.
	ListPolicies(ctx context.Context, opts *database.ListOptions[domain.PolicyField]) (*database.ListResult[*domain.Policy], error)
	// ListPolicyRevisions pages one policy's revisions, superseded ones
	// included, newest first unless the page orders otherwise. An unknown
	// policy lists nothing.
	ListPolicyRevisions(ctx context.Context, projectID, policyID string, page database.Page[domain.PolicyField]) (*database.ListResult[*domain.Policy], error)
}

// IDPConnectionStatements persists identity provider connections and their
// revisions. An edit appends a revision instead of rewriting one, so a caller
// can pin a revision and keep reading it.
//
// No column records which revision is newest (ADR 063 §7): it is the one with
// the greatest created_at.
type IDPConnectionStatements interface {
	Statements
	// CreateIDPConnection writes the connection, its first revision and the
	// resource-scope row in one transaction, and sets the ids and timestamps on
	// entity. A slug already used in the project returns *database.UniqueError.
	CreateIDPConnection(ctx context.Context, entity *domain.IDPConnection) error
	// ReviseIDPConnection appends a revision holding entity.Document and sets
	// RevisionID and UpdatedAt on entity; CreatedAt stays as the caller had it.
	//
	// An unknown connection returns *database.NoRowFoundError. Two revisions of
	// one connection created in the same instant have no newest, so the second
	// returns *database.UniqueError.
	ReviseIDPConnection(ctx context.Context, entity *domain.IDPConnection) error
	// LockIDPConnection takes the connection row's write lock for the rest of
	// the transaction, so concurrent revisions of one connection serialize. It
	// must be called inside a transaction. An unknown id returns
	// *database.NoRowFoundError.
	LockIDPConnection(ctx context.Context, projectID, id string) error
	// GetIDPConnection returns the connection matching filter at its newest
	// revision. No match returns *database.NoRowFoundError.
	GetIDPConnection(ctx context.Context, filter database.Filter[domain.IDPConnectionField]) (*domain.IDPConnection, error)
	// GetIDPConnectionRevision returns the connection at the given revision,
	// even when a newer one exists. Revision ids are unique per project. An
	// unknown revision returns *database.NoRowFoundError. It serves both the
	// auth attempt reading its pinned revision and the public
	// `GET /idps/revisions/{revision_id}` read (#1252).
	GetIDPConnectionRevision(ctx context.Context, projectID, revisionID string) (*domain.IDPConnection, error)
	ListIDPConnections(ctx context.Context, filter *database.ListOptions[domain.IDPConnectionField]) (*database.ListResult[*domain.IDPConnection], error)
	// ListIDPConnectionRevisions pages one connection's revisions newest first.
	// The endpoint offers no filter or sort, so page carries only the limit and
	// the cursor. An unknown connection returns an empty page, so a handler
	// needs GetIDPConnection to tell that from a connection with no revisions.
	ListIDPConnectionRevisions(ctx context.Context, projectID, connectionID string, page database.Page[domain.IDPConnectionField]) (*database.ListResult[*domain.IDPConnection], error)
}

// ApplicationStatements persists applications, declared and registered, their
// revisions, their clients and the clients' secrets. Like an IdP connection,
// the newest revision is the one with the greatest created_at (ADR 063 §7).
// Declared is fixed when the application is created.
//
// Clients are rows of their own, never removed by a revision. Each gets a
// minted client_* id; an empty ClientID takes a copy of it (ADR 047 §5).
type ApplicationStatements interface {
	Statements
	// CreateApplication writes the application, its first revision, the
	// clients and the resource-scope row in one transaction, and sets the ids
	// and timestamps on application and each client. The stored document, and
	// application.Document, hold each client's client_id. A slug or client_id
	// already used in the project returns *database.UniqueError.
	CreateApplication(ctx context.Context, application *domain.Application, clients []*domain.ApplicationClient) error
	// ReviseApplication appends a revision holding application.Document and
	// inserts clients, the ones the revision adds, in one transaction. The
	// revision holds the client_id of every client, stored or added, even one
	// the document leaves out. It sets RevisionID, UpdatedAt and the filled
	// Document on application; CreatedAt stays as the caller had it.
	//
	// An unknown application returns *database.NoRowFoundError. A revision
	// created in the same instant as another, or a client_id already used in
	// the project, returns *database.UniqueError.
	ReviseApplication(ctx context.Context, application *domain.Application, clients []*domain.ApplicationClient) error
	// LockApplication takes the application row's write lock for the rest of
	// the transaction, so concurrent revisions serialize. It must be called
	// inside a transaction. An unknown id returns *database.NoRowFoundError.
	LockApplication(ctx context.Context, projectID, id string) error
	// GetApplication returns the application matching filter at its newest
	// revision. No match returns *database.NoRowFoundError.
	GetApplication(ctx context.Context, filter database.Filter[domain.ApplicationField]) (*domain.Application, error)
	// GetApplicationRevision returns the application at revisionID, newest or
	// not, as a release pins it. No match returns *database.NoRowFoundError.
	GetApplicationRevision(ctx context.Context, projectID, revisionID string) (*domain.Application, error)
	// ListApplications returns a list of applications, with each application
	// at its newest revision. The caller should set the sort order.
	ListApplications(ctx context.Context, opts *database.ListOptions[domain.ApplicationField]) (*database.ListResult[*domain.Application], error)
	// ListApplicationRevisions returns at most limit of the application's
	// revisions, newest first. An unknown application returns none.
	ListApplicationRevisions(ctx context.Context, projectID, applicationID string, limit uint32) ([]*domain.Application, error)
	// ListApplicationClients returns the application's clients ordered by
	// slug. An unknown application returns none.
	ListApplicationClients(ctx context.Context, projectID, applicationID string) ([]*domain.ApplicationClient, error)
	// GetApplicationClientByClientID returns the client holding clientID in
	// the project. No match returns *database.NoRowFoundError.
	GetApplicationClientByClientID(ctx context.Context, projectID, clientID string) (*domain.ApplicationClient, error)
	// CreateApplicationClientSecret stores secret for a stored client and sets
	// its id, when empty, and CreatedAt. Call it in the transaction that
	// creates the client, so a client is never stored without its secret. An
	// unknown client returns *database.ForeignKeyError.
	CreateApplicationClientSecret(ctx context.Context, secret *domain.ApplicationClientSecret) error
	// GetApplicationSecretVariable returns the claim on the variable name. No
	// claim returns *database.NoRowFoundError.
	GetApplicationSecretVariable(ctx context.Context, projectID, name string) (*domain.ApplicationSecretVariable, error)
	// CreateApplicationSecretVariable stores the claim and sets CreatedAt. A
	// name already claimed in the project returns *database.UniqueError, and
	// an unknown client *database.ForeignKeyError.
	CreateApplicationSecretVariable(ctx context.Context, variable *domain.ApplicationSecretVariable) error
	// ListApplicationClientSecrets returns the client's secrets, oldest first.
	// applicationClientID is the client's row id. An unknown client returns
	// none.
	ListApplicationClientSecrets(ctx context.Context, projectID, applicationClientID string) ([]*domain.ApplicationClientSecret, error)
	// DeleteApplicationClientSecrets removes every secret of the client whose
	// row id is applicationClientID. A client without secrets is no error.
	DeleteApplicationClientSecrets(ctx context.Context, projectID, applicationClientID string) error
	// GetApplicationIdempotencyKey returns the record of keyHash in the
	// project when it expires after now. No such record returns
	// *database.NoRowFoundError.
	GetApplicationIdempotencyKey(ctx context.Context, projectID, keyHash string, now time.Time) (*domain.ApplicationIdempotencyKey, error)
	// CreateApplicationIdempotencyKey stores key, replacing a record of the
	// same key that expired by key.CreatedAt. A record that has not expired
	// returns *database.UniqueError.
	CreateApplicationIdempotencyKey(ctx context.Context, key *domain.ApplicationIdempotencyKey) error
}

// IDPIdentityLinkStatements stores which user a provider subject resolves to.
// TeamConnectionStatements store what changes in place on a team's own
// connection: whether it is on, its email domains and its encrypted client
// secret. The connection's document is an [IDPConnectionStatements] row.
type TeamConnectionStatements interface {
	Statements
	// GetTeamConnection returns the connection of teamID with its domains, or
	// *database.NoRowFoundError.
	GetTeamConnection(ctx context.Context, projectID, teamID string) (*domain.TeamConnection, error)
	// GetTeamConnectionByConnectionID returns the team connection whose
	// document is connection connectionID, or *database.NoRowFoundError.
	GetTeamConnectionByConnectionID(ctx context.Context, projectID, connectionID string) (*domain.TeamConnection, error)
	// GetTeamConnectionByDomain returns the team connection that answers for
	// the email domain, or *database.NoRowFoundError.
	GetTeamConnectionByDomain(ctx context.Context, projectID, emailDomain string) (*domain.TeamConnection, error)
	// ListTeamConnectionsByIssuer lists the project's team connections whose
	// document has issuer, ordered by team; none is an empty list.
	ListTeamConnectionsByIssuer(ctx context.Context, projectID, issuer string) ([]*domain.TeamConnection, error)
	// PutTeamConnection inserts the connection of its team, or updates its
	// enabled, client secret and updated_at, keeping created_at, and replaces
	// its domains, in one transaction. It sets CreatedAt and UpdatedAt. A
	// domain another team's connection holds returns *database.UniqueError.
	PutTeamConnection(ctx context.Context, connection *domain.TeamConnection) error
}

// TrustedIssuerStatements store the teams' trusted issuers and the identity
// assertions the token endpoint accepted (agent-authority contracts §2, §10).
type TrustedIssuerStatements interface {
	Statements
	// GetTeamTrustedIssuer returns the trusted issuer of teamID, or
	// *database.NoRowFoundError.
	GetTeamTrustedIssuer(ctx context.Context, projectID, teamID string) (*domain.TeamTrustedIssuer, error)
	// GetTeamTrustedIssuerByIssuer returns the team's trusted issuer whose
	// issuer is issuer, or *database.NoRowFoundError.
	GetTeamTrustedIssuerByIssuer(ctx context.Context, projectID, issuer string) (*domain.TeamTrustedIssuer, error)
	// PutTeamTrustedIssuer inserts the team's trusted issuer, or updates its
	// issuer, enabled and updated_at, keeping created_at. It sets CreatedAt
	// and UpdatedAt. An issuer another team trusts returns
	// *database.UniqueError.
	PutTeamTrustedIssuer(ctx context.Context, trusted *domain.TeamTrustedIssuer) error
	// UseAssertionJTI records that an assertion of issuer with the jti whose
	// hex SHA-256 is jtiHash was accepted, to be remembered until expiresAt,
	// and reports whether it was new: false means the jti was used before.
	// It deletes the issuer's records that expired before now.
	UseAssertionJTI(ctx context.Context, projectID, issuer, jtiHash string, expiresAt, now time.Time) (bool, error)
}

type IDPIdentityLinkStatements interface {
	Statements
	// CreateIDPIdentityLink inserts one link and sets its id and CreatedAt. It
	// runs on the caller's executor, so inside pool.Transaction the user and its
	// first link commit together. A second link for the same (project_id,
	// connection_id, subject) returns *database.UniqueError. An unknown user or
	// connection returns *database.ForeignKeyError.
	CreateIDPIdentityLink(ctx context.Context, link *domain.IDPIdentityLink) error
	// GetIDPIdentityLink returns the link matching filter. No match returns
	// *database.NoRowFoundError.
	GetIDPIdentityLink(ctx context.Context, filter database.Filter[domain.IDPIdentityLinkField]) (*domain.IDPIdentityLink, error)
	// ListIDPIdentityLinks pages the links matching filter. No match returns an
	// empty page, so a caller needs UserExists to tell an unknown user from a
	// user with no links.
	ListIDPIdentityLinks(ctx context.Context, filter *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type DeploymentPool interface {
// 	Statementer[DeploymentStatements]
// 	Transactioner[DeploymentStatements]
// }

type DeploymentStatements interface {
	Statements
	// GetNewestPerOrigin returns, for each of origins that has one, the newest
	// deployment to it.
	GetNewestPerOrigin(ctx context.Context, projectID string, origins []string) ([]domain.OriginDeployment, error)
	// CreateDeployment writes the deployment with every origin, under an
	// optimistic lock: read is what GetNewestPerOrigin returned for its origins,
	// and when another deploy wrote to one of them since, nothing is written
	// and it fails with a UniqueError. The caller re-reads and retries.
	CreateDeployment(ctx context.Context, entity *domain.Deployment, read []domain.OriginDeployment) error
	GetDeploymentByID(ctx context.Context, projectID, id string) (*domain.Deployment, error)
	// GetDeploymentsByIDs skips unknown ids.
	GetDeploymentsByIDs(ctx context.Context, projectID string, ids []string) ([]*domain.Deployment, error)
	// ListDeployments lists deployments with every origin they named.
	ListDeployments(ctx context.Context, filter *database.ListOptions[domain.DeploymentField]) (*database.ListResult[*domain.Deployment], error)
	// ListLiveDeployments lists, with deployment.ListOptions, the
	// deployments some origin serves at now, each narrowed to those origins.
	ListLiveDeployments(ctx context.Context, now time.Time, filter *database.ListOptions[domain.DeploymentField]) (*database.ListResult[*domain.Deployment], error)
	// GetLiveDeployment is the deployment origin serves at now, narrowed to the
	// origins it still serves; a NoRowFoundError when it serves nothing,
	// including after its preview expired.
	GetLiveDeployment(ctx context.Context, projectID, origin string, now time.Time) (*domain.Deployment, error)
}

type PreviewStatements interface {
	Statements
	// UpsertPreviews creates the previews of origins or renews their expiry,
	// keeping created_at.
	UpsertPreviews(ctx context.Context, projectID string, origins []string, expiresAt, createdAt time.Time) error
	GetPreview(ctx context.Context, projectID, origin string) (*domain.Preview, error)
	// ListPreviews takes preview.LiveListOptions or preview.ExpiredListOptions.
	ListPreviews(ctx context.Context, filter *database.ListOptions[domain.PreviewField]) (*database.ListResult[*domain.Preview], error)
	// DeleteLivePreview deletes only if the preview is still live at now, so
	// an expired one is left for the sweep. Idempotent.
	DeleteLivePreview(ctx context.Context, projectID, origin string, now time.Time) (deleted bool, err error)
	// DeleteExpiredPreview deletes only if the preview expired by now, so a
	// racing renewal survives the sweep.
	DeleteExpiredPreview(ctx context.Context, projectID, origin string, now time.Time) (deleted bool, err error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type TeamPool interface {
// 	Statementer[TeamStatements]
// 	Transactioner[TeamStatements]
// }

type TeamStatements interface {
	Statements
	CreateTeam(ctx context.Context, entity *domain.Team) error
	GetTeamByID(ctx context.Context, projectID, id string) (*domain.Team, error)
	GetTeam(ctx context.Context, filter database.Filter[domain.TeamField]) (*domain.Team, error)
	// LockActiveTeam holds the team active until the transaction ends: a
	// deactivation waits for the commit, and one already under way is waited
	// for and then seen. Postgres takes FOR SHARE, so two callers do not wait
	// for each other. It first takes FOR KEY SHARE on the project row, the
	// order a project delete locks them in, so a delete that overlaps waits
	// instead of deadlocking with the caller's next insert. SQLite already
	// holds the write lock from BEGIN IMMEDIATE, so its statement is a plain
	// read. Returns [database.NoRowFoundError] when the project has no active
	// team of the id, or the project does not exist.
	LockActiveTeam(ctx context.Context, projectID, id string) error
	UpdateTeam(ctx context.Context, entity *domain.Team) error
	ListTeams(ctx context.Context, filter *database.ListOptions[domain.TeamField]) (*database.ListResult[*domain.Team], error)
	// DeactivateTeam tombs the team and cascades membership/user lifecycle
	// updates. It wraps the multi-write steps in withTransaction (opens a tx
	// via Statements(), joins an outer pool.Transaction when already nested).
	//
	// Only an active team is deactivated: the team UPDATE is guarded on the status,
	// and a zero-row result skips the cascade and reports success with changed=false.
	// An unknown or already-deactivated team is therefore a no-op;
	// updated_at records when the team was first deactivated.
	DeactivateTeam(ctx context.Context, projectID, id string) (changed bool, err error)
	// DeactivateTeamCascade is DeactivateTeam that reports the rows its
	// cascade changed, read from the writes themselves, so the events of a
	// deactivation name exactly what it removed. Nil when the team was not
	// active.
	DeactivateTeamCascade(ctx context.Context, projectID, id string) (*domain.TeamDeactivation, error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type TeamMembershipPool interface {
// 	Statementer[TeamMembershipStatements]
// 	Transactioner[TeamMembershipStatements]
// }

type TeamMembershipStatements interface {
	Statements
	CreateTeamMembership(ctx context.Context, membership *domain.TeamMembership) error
	GetTeamMembership(ctx context.Context, projectID, teamID, userID string) (*domain.TeamMembership, error)
	ListTeamMemberships(ctx context.Context, filter *database.ListOptions[domain.TeamMembershipField]) (*database.ListResult[*domain.TeamMembership], error)
	ListUserTeams(ctx context.Context, filter *database.ListOptions[domain.UserTeamField]) (*database.ListResult[*domain.UserTeam], error)
	// UpdateTeamMembershipStatus sets the membership's status. changed is false
	// when no row changed: the membership already has that status, or there is
	// no such membership. Neither is an error, so callers skip the event.
	UpdateTeamMembershipStatus(ctx context.Context, projectID, teamID, userID string, status domain.MembershipStatus) (changed bool, err error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type TokenPool interface {
// 	Statementer[TokenStatements]
// 	Transactioner[TokenStatements]
// }

type TokenStatements interface {
	Statements
	CreateToken(ctx context.Context, entity *domain.Token) error
	GetTokenByID(ctx context.Context, projectID, tokenID string) (*domain.Token, error)
	ListTokens(ctx context.Context, filter *database.ListOptions[domain.TokenField]) (*database.ListResult[*domain.Token], error)
	// DeleteTokenByID deletes the token. deleted is false when no row matched;
	// that is no error, so callers that emit auth.token.revoked skip the event.
	DeleteTokenByID(ctx context.Context, projectID, tokenID string) (deleted bool, err error)
	DeleteTokensBySessionID(ctx context.Context, projectID, sessionID string) error
	// DeletePersonalAccessTokensByUserID ends the personal access tokens of
	// userID in projectID that have not expired at now, and answers how
	// many. Expired records stay for the purge (ADR 095 §3), so the number
	// counts only tokens that worked until this call.
	DeletePersonalAccessTokensByUserID(ctx context.Context, projectID, userID string, now time.Time) (int64, error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type SessionPool interface {
// 	Statementer[SessionStatements]
// 	Transactioner[SessionStatements]
// }

type SessionStatements interface {
	Statements
	// CreateSession inserts user_agent (optional), session, and session token.
	// It wraps the multi-write steps in withTransaction.
	CreateSession(ctx context.Context, entity *domain.Session) error
	// InsertSession inserts user_agent (optional) and session with no token.
	// Used for a login-flow shell whose id only links the attempt;
	// ExchangeSession mints the first token a client can hold. It wraps the
	// multi-write steps in withTransaction.
	InsertSession(ctx context.Context, entity *domain.Session) error
	// ExchangeSession promotes verified auth-attempt checks onto a session
	// (create or upgrade), rotates the session token, and deletes the attempt.
	// It wraps the multi-write steps in withTransaction.
	// idempotencyKey is accepted for API compatibility and currently ignored.
	// revokedTokenID is the previous session token this exchange deleted, empty
	// when there was none or the named row was already gone.
	ExchangeSession(ctx context.Context, projectID, handoffToken string, idempotencyKey *string, ttl time.Duration) (session *domain.Session, revokedTokenID string, err error)
	GetSessionByID(ctx context.Context, projectID, sessionID string) (*domain.Session, error)
	ListSessions(ctx context.Context, filter *database.ListOptions[domain.SessionField]) (*database.ListResult[*domain.Session], error)
	DeleteSessionByID(ctx context.Context, projectID, sessionID string) error
	// DeleteSessions deletes sessions matching opts.Filter (required). Limit and
	// order follow opts.Pagination like ListSessions. Returns the deleted rows
	// (project_id, id, user_id, expires_at) for Path B emitters. Also deletes
	// tokens and resource_scope for those sessions; checks cascade from sessions.
	DeleteSessions(ctx context.Context, opts *database.ListOptions[domain.SessionField]) ([]*domain.Session, error)
	// DeleteSessionsByLoginConfigVersion deletes the project's sessions
	// signed in under the login config version, with their tokens and
	// resource_scope rows, and returns them (project_id, id, user_id).
	DeleteSessionsByLoginConfigVersion(ctx context.Context, projectID, version string) ([]*domain.Session, error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type AuthAttemptPool interface {
// 	Statementer[AuthAttemptStatements]
// 	Transactioner[AuthAttemptStatements]
// }

type AuthAttemptStatements interface {
	Statements
	CreateAuthAttempt(ctx context.Context, entity *domain.AuthAttempt) error
	GetAuthAttemptByID(ctx context.Context, projectID, authAttemptID string) (*domain.AuthAttempt, error)
	GetAuthAttemptByHandoffToken(ctx context.Context, projectID string, handoffToken []byte) (*domain.AuthAttempt, error)
	DeleteAuthAttemptByID(ctx context.Context, projectID, authAttemptID string) error
	// DeleteAuthAttemptsByRelease deletes the project's attempts sealed to
	// the release, so none of them can still end in a session.
	DeleteAuthAttemptsByRelease(ctx context.Context, projectID, releaseID string) error
	// HandoffAuthAttempt stores the handoff token only on an attempt that was not
	// handed off yet, so two concurrent handoffs cannot both return a token. The
	// loser gets ErrAuthAttemptAlreadyHandedOff; a missing attempt still gets a
	// NoRowFoundError.
	HandoffAuthAttempt(ctx context.Context, attempt *domain.AuthAttempt) error
	SetAuthAttemptChallenge(ctx context.Context, projectID, authAttemptID string, challenge domain.AuthChallenge) error
	// SetAuthAttemptFactor upserts a verified factor directly, without a
	// challenge/proof cycle: the caller has already established the fact by
	// other means (e.g. the user row was just created in the same transaction).
	// An existing check row of the same type is overwritten and its challenge
	// state cleared. Returns the check row's id for audit emits.
	SetAuthAttemptFactor(ctx context.Context, projectID, authAttemptID string, factor domain.AuthFactor) (checkID string, err error)
	// AddAuthAttemptFactor writes a verified factor like SetAuthAttemptFactor, but
	// returns a [*database.UniqueError] when a verified factor of that type is
	// already stored, and gives the row a new check id. It exists so the SSO bind
	// cannot overwrite a competing user factor, and so a challenge issued before
	// the bind can no longer succeed. After a refusal the caller must not use the
	// transaction again: on Spanner the refused insert has already ended it.
	AddAuthAttemptFactor(ctx context.Context, projectID, authAttemptID string, factor domain.AuthFactor) (checkID string, err error)
	AuthAttemptChallengeSucceeded(ctx context.Context, projectID, authAttemptID string, factor domain.AuthFactor, challengeID string) error
	AuthAttemptChallengeFailed(ctx context.Context, projectID, authAttemptID string, challenge domain.AuthChallenge) error
	// IssueSSOState upserts the attempt's single sso_callback row. It mints the check
	// id when check.ID is empty and re-mints it on a re-issue, so a stale id cannot
	// match, and writes lookup_hash = check.StateHash, last_challenged_at = now and
	// challenge_payload = check.Pending. It clears factor_payload, last_verified_at and
	// the failure state, so a re-issue never exposes an earlier result. The minted id
	// is written back onto check.
	IssueSSOState(ctx context.Context, projectID, authAttemptID string, check *domain.SSOCallbackCheck) error
	// ConsumeSSOState atomically consumes the pending row whose lookup_hash is stateHash
	// and returns its check id, AuthAttemptID and Pending. The presented cookie value must
	// match the record's binding nonce; on a mismatch or an empty value the record is left
	// pending and ErrSSOStateInvalid is returned, so a caller who knows the state but not
	// the cookie cannot burn it. Unknown, consumed and expired states return the same
	// sentinel. An expired attempt is burned and rejected; no expiry check is left to the
	// caller.
	ConsumeSSOState(ctx context.Context, projectID, stateHash, bindingNonce string) (*domain.SSOCallbackCheck, error)
	// SetSSOCallbackResult stores the callback result on the consumed row whose
	// lookup_hash is stateHash. Returns ErrSSOStateInvalid when no such consumed row
	// exists, including when a new state was issued since the consume (the hash no
	// longer matches). The write is once only: a second write on the same consumed
	// row returns ErrSSOStateInvalid. Never sets last_verified_at.
	SetSSOCallbackResult(ctx context.Context, projectID, stateHash string, result *domain.SSOCallbackResult) error
	// DeleteSSOCallback removes the attempt's sso_callback row with the given
	// check id, pending or consumed. Identity resolution calls it to settle the
	// parked result it read. It returns ErrSSOStateInvalid when no row matched:
	// a concurrent request settled it, or a new ceremony replaced it.
	DeleteSSOCallback(ctx context.Context, projectID, authAttemptID, checkID string) error
	// MarkSSOCallbackCollision replaces the parked result on the attempt's
	// sso_callback row with the given check id by the collision marker alone
	// (collision_user_id = userID): the provider's subject and claims are gone.
	// The write holds the row until the transaction ends.
	// A collision bind takes it in place of the delete, so the row stays for a
	// retry and a later render can tell the collision from an unrelated user
	// factor. It returns ErrSSOStateInvalid when no row matched.
	MarkSSOCallbackCollision(ctx context.Context, projectID, authAttemptID, checkID, userID string) error
}

// UniqueAttributeClaim is a value of a unique attribute as
// user_attributes stores it for the unique index: under a team scope ("" for
// project-wide), by key and value hash.
type UniqueAttributeClaim struct {
	TeamID    string
	Key       domain.AttributeKey
	ValueHash [sha256.Size]byte
}

// UserQueryOptions carries EAV match/hydrate options for GetUser / ListUsers.
// Column predicates stay in Filter / ListOptions.
type UserQueryOptions struct {
	// AttributeKeys limits hydrated EAV keys; empty means all attributes.
	AttributeKeys []string
	// Attributes, when non-empty, restricts to users matching all key/value pairs.
	Attributes []domain.Attribute
	// UniqueAttributesOnly restricts Attributes matching to values stored
	// as unique claims. Identifier lookups set it so an
	// equal value in a non-unique property of another user (for example a
	// notification address) cannot make the lookup ambiguous.
	UniqueAttributesOnly bool
	// UniqueTeamID, with UniqueAttributesOnly, restricts the unique match
	// to claims of one team scope; "" means project-scoped rows only. Nil
	// matches rows of every scope.
	UniqueTeamID *string
	// MembershipTeamID, when set, requires an active team membership.
	MembershipTeamID *string
	// Search, when set, turns the read into a prefix search over the search
	// index (see [UserSearch]). The read then returns users in
	// [github.com/zitadel/nextgen/internal/storage/user.SearchOrder] and pages
	// in it, whatever order the list options name, and each user carries the
	// text it matched on. Not combinable with UniqueAttributesOnly.
	Search *UserSearch
	// IncludeTeams hydrates each user's team memberships (ADR 059). The list is loaded
	// by a batched second query keyed on the page's ids, never by joining it
	// into the user query: a join multiplies rows, which would make LIMIT
	// count memberships instead of users and corrupt the keyset cursor.
	IncludeTeams bool
	// TeamsLimit caps how many membership entries each user carries when
	// IncludeTeams is set. Zero means [DefaultUserTeamsLimit].
	TeamsLimit int
	// IncludeLifecycleOwnerTeam hydrates the team that owns each user's
	// lifecycle (ADR 059). Like IncludeTeams it is a batched second query,
	// keyed on the distinct owner ids the page returned; self-owned users
	// contribute no id and stay nil.
	IncludeLifecycleOwnerTeam bool
}

// UserSearch finds users by the start, or with Exact the whole, of an
// attribute's search text ([domain.SearchText]), which only the attributes a user's schema designates
// as identifier or display part carry. Every arm is one range of the search
// index, read in index order, so the cost of a page does not grow with the
// number of users that match.
type UserSearch struct {
	ProjectID string
	// Prefix is the term as [domain.SearchText] returns it. Never empty.
	Prefix string
	// Exact matches only the search texts equal to Prefix, not every text
	// that starts with it.
	Exact bool
	// Arms are the attribute keys searched, each read on its own and merged.
	// A search with no arm finds nobody. A user matching in two arms is
	// returned once per arm, so a caller that pages gives the arms disjoint
	// users.
	Arms []UserSearchArm
}

// UserSearchArm is one attribute key of a [UserSearch].
type UserSearchArm struct {
	Key domain.AttributeKey
	// Users narrows the arm to the users a match on Key counts for; nil
	// counts it for everyone.
	Users database.Filter[domain.UserField]
}

// DefaultUserTeamsLimit caps an embedded membership list. Embedded collections are not
// paginated, so without a cap one user on thousands of teams would dominate a
// page whose limit promised twenty users. Past the cap the user is flagged
// truncated and the full list is read from ListUserTeams.
const DefaultUserTeamsLimit = 10

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type UserPool interface {
// 	Statementer[UserStatements]
// 	Transactioner[UserStatements]
// }

type UserStatements interface {
	Statements
	// SearchUserIndex reads, in one statement, one range of the user search
	// index per range of ranges: the users of that project whose value of that
	// property starts with prefix, by text then user, each to limit rows, from
	// the index alone. The result is ranges with Hits and Full set. It is for
	// projects whose list gate allows the caller every user, decided before
	// the read: it needs a one-shot skip or an unrestricted context, and
	// refuses one that carries a list filter.
	SearchUserIndex(ctx context.Context, ranges []domain.UserSearchRange, prefix string, limit int) ([]domain.UserSearchRange, error)
	CreateUser(ctx context.Context, user *domain.CreateUser) error
	// PatchUser reconciles the stored user to the given post-merge state:
	// header (schema_url, updated_at), and attribute rows with their unique
	// claims are all rewritten. It writes nothing and returns a
	// NoRowFoundError when the row's updated_at no longer matches
	// [domain.PatchUser.ExpectedUpdatedAt] (concurrent write) or the user is
	// gone.
	PatchUser(ctx context.Context, user *domain.PatchUser) error
	// GetUserUniqueAttributeScopes reads the stored unique team scope per
	// attribute key, so a patch keeps the scope an existing claim was created
	// under. An unknown user reads as an empty map, not an error.
	GetUserUniqueAttributeScopes(ctx context.Context, projectID, userID string) (map[domain.AttributeKey]string, error)
	// GetTakenUniqueAttributeKeys returns the keys of the claims whose value a
	// user other than userID holds as a unique claim, in no
	// particular order.
	GetTakenUniqueAttributeKeys(ctx context.Context, projectID, userID string, claims []UniqueAttributeClaim) ([]domain.AttributeKey, error)
	GetUser(ctx context.Context, filter database.Filter[domain.UserField], opts UserQueryOptions) (*domain.User, error)
	ListUsers(ctx context.Context, filter *database.ListOptions[domain.UserField], opts UserQueryOptions) (*database.ListResult[*domain.User], error)
	DeactivateUser(ctx context.Context, projectID, userID string) error
	DeleteUserByID(ctx context.Context, projectID, userID string) error
	// LockUser holds the user row until the transaction ends: a deactivation
	// or a deletion of the user waits for the commit, and one already under
	// way is waited for and then seen. Postgres takes FOR SHARE, so two
	// callers do not wait for each other; SQLite already holds the write lock
	// from BEGIN IMMEDIATE, so its statement is a plain read. Returns
	// [database.NoRowFoundError] when the project has no user of the id.
	LockUser(ctx context.Context, projectID, userID string) error
	// LockUserForDelete holds the user row for a deletion until the
	// transaction ends: no session or membership naming the user is written,
	// and [UserStatements.LockUser] waits, until the delete commits. Postgres
	// takes FOR UPDATE; SQLite's statement is a plain read, as for LockUser.
	// Returns [database.NoRowFoundError] when the project has no user of the
	// id.
	LockUserForDelete(ctx context.Context, projectID, userID string) error
	// LockUserAccess reads what deleting the user removes with them, their
	// sessions and active memberships, and holds the rows until the
	// transaction ends where the dialect locks rows. The caller holds the
	// user row through LockUserForDelete, so no session or membership of the
	// user is written, and none of these is removed, before the delete
	// commits. The events of the delete then name exactly what it removed.
	LockUserAccess(ctx context.Context, projectID, userID string) (*domain.UserAccess, error)
	UserExists(ctx context.Context, projectID, userID string) (bool, error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type UserPasswordPool interface {
// 	Statementer[UserPasswordStatements]
// 	Transactioner[UserPasswordStatements]
// }

type UserPasswordStatements interface {
	Statements
	// SetUserPassword adds pw as the user's current password and sets pw.ID
	// when it is empty; the password it replaces becomes history. Concurrent
	// sets of one user all succeed and take effect one after the other, so
	// the one that lands last is current. An unknown user returns
	// *database.ForeignKeyError.
	SetUserPassword(ctx context.Context, pw *domain.SetUserPassword) error
	// UpdateUserPasswordHash replaces pw's hash with updated in place, so the
	// password keeps its row, its created_at and its place in the history. It
	// changes nothing when pw.EncodedHash is no longer stored: a concurrent
	// rehash got there first.
	UpdateUserPasswordHash(ctx context.Context, pw *domain.UserPassword, updated string) error
	GetUserPassword(ctx context.Context, filter database.Filter[domain.UserPasswordField]) (*domain.UserPassword, error)
	ListUserPasswords(ctx context.Context, filter *database.ListOptions[domain.UserPasswordField]) (*database.ListResult[*domain.UserPassword], error)
	GetUserPasswordHistory(ctx context.Context, projectID, userID string) ([]*domain.UserPassword, error)
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type UserTOTPPool interface {
// 	Statementer[UserTOTPStatements]
// 	Transactioner[UserTOTPStatements]
// }

type UserTOTPStatements interface {
	Statements
	CreateUserTOTP(ctx context.Context, totp *domain.CreateUserTOTP) error
	GetUserTOTP(ctx context.Context, filter database.Filter[domain.UserTOTPField]) (*domain.UserTOTP, error)
	ListUserTOTPs(ctx context.Context, filter *database.ListOptions[domain.UserTOTPField]) (*database.ListResult[*domain.UserTOTP], error)
	UpdateUserTOTP(ctx context.Context, filter database.Filter[domain.UserTOTPField], updates ...domain.UserTOTPUpdate) error
	DeleteUserTOTP(ctx context.Context, filter database.Filter[domain.UserTOTPField]) error
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type UserPasskeyPool interface {
// 	Statementer[UserPasskeyStatements]
// 	Transactioner[UserPasskeyStatements]
// }

type UserPasskeyStatements interface {
	Statements
	CreateUserPasskey(ctx context.Context, passkey *domain.CreateUserPasskey) error
	GetUserPasskey(ctx context.Context, filter database.Filter[domain.UserPasskeyField]) (*domain.UserPasskey, error)
	ListUserPasskeys(ctx context.Context, filter *database.ListOptions[domain.UserPasskeyField]) (*database.ListResult[*domain.UserPasskey], error)
	UpdateUserPasskey(ctx context.Context, filter database.Filter[domain.UserPasskeyField], updates ...domain.UserPasskeyUpdate) error
	DeleteUserPasskey(ctx context.Context, filter database.Filter[domain.UserPasskeyField]) error
}

// TODO(adlerhurst): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type UserRecoveryCodesPool interface {
// 	Statementer[UserRecoveryCodesStatements]
// 	Transactioner[UserRecoveryCodesStatements]
// }

type UserRecoveryCodesStatements interface {
	Statements
	CreateUserRecoveryCodes(ctx context.Context, codes *domain.CreateRecoveryCodes) error
	GetUserRecoveryCodes(ctx context.Context, filter database.Filter[domain.UserRecoveryCodesField]) (*domain.UserRecoveryCodes, error)
	ListUserRecoveryCodes(ctx context.Context, filter *database.ListOptions[domain.UserRecoveryCodesField]) (*database.ListResult[*domain.UserRecoveryCodes], error)
	UpdateUserRecoveryCodes(ctx context.Context, filter database.Filter[domain.UserRecoveryCodesField], updates ...domain.UserRecoveryCodesUpdate) error
	DeleteUserRecoveryCodes(ctx context.Context, filter database.Filter[domain.UserRecoveryCodesField]) error
}

type BrandingStatements interface {
	Statements
	CreateBranding(ctx context.Context, entity *domain.Branding) error
	GetBrandingByID(ctx context.Context, projectID, id string) (*domain.Branding, error)
	ListBrandings(ctx context.Context, filter *database.ListOptions[domain.BrandingField]) (*database.ListResult[*domain.Branding], error)
}

// OAuthSettingsStatements persist the immutable OAuth settings revisions a
// release pins. Revisions are create-only, like branding.
type OAuthSettingsStatements interface {
	Statements
	CreateOAuthSettings(ctx context.Context, entity *domain.OAuthSettings) error
	GetOAuthSettingsByID(ctx context.Context, projectID, id string) (*domain.OAuthSettings, error)
	ListOAuthSettings(ctx context.Context, filter *database.ListOptions[domain.OAuthSettingsField]) (*database.ListResult[*domain.OAuthSettings], error)
}

// TODO(IAM-marco): until go 1.27 only [StatementPool] and [Statements] are used, the rest is prepared for generic methods
// type ClaimPool interface {
// 	Statementer[ClaimStatements]
// 	Transactioner[ClaimStatements]
// }

type VariableStatements interface {
	Statements
	// GetVariables returns the variables owner entered for kind, for the given
	// names (all names when none are given), ordered by name. The owner column
	// and the kind are matched exactly, so a name owner has not entered for
	// that kind is absent even when another owner of the same project holds
	// it, or the same owner holds it for the other kind -- nothing is
	// inherited and nothing falls back from primary to preview. This is the
	// only place the owner predicate is enforced, so a caller never sees a
	// variable entered elsewhere.
	//
	// The primary key is the name plus the owner and kind, so at most one
	// variable comes back per name and the caller has nothing to choose
	// between.
	GetVariables(ctx context.Context, owner domain.VariableOwner, kind domain.DeploymentOriginKind, names ...string) ([]*domain.Variable, error)
	// SetVariable writes variable under its own name, owner and kind,
	// replacing the value and IsSecret flag of an existing variable with the
	// same name, owner and kind. A value that applies to both kinds is two
	// calls. A project that is missing or names no existing project is
	// rejected by the table.
	SetVariable(ctx context.Context, variable *domain.Variable) error
	// DeleteVariable removes the variable owner entered under name for kind.
	// Removing one that is not there returns NoRowFoundError; it never
	// deletes a variable with a different owner or kind, since both must
	// match exactly, so one owner cannot remove what another entered and
	// removing the primary value leaves the preview one.
	DeleteVariable(ctx context.Context, owner domain.VariableOwner, kind domain.DeploymentOriginKind, name string) error
}

// VariableSetStatements stores the variable set a deployment was created
// with and reads it back (ADR 069). A set is content-addressed: identical
// values in one project are stored once, however many deployments use them.
// The caller resolves the set. These statements do not read the live rows.
type VariableSetStatements interface {
	Statements
	// EnsureVariableSet inserts set when its hash is new to the project. A
	// hash that already exists is success: that row holds the same entries.
	// It does not link a deployment and it does not read the live variables.
	// The caller passes the set it already resolved.
	EnsureVariableSet(ctx context.Context, set *domain.VariableSet) error
	// LinkDeploymentVariableSet points deploymentID at the set setHash already
	// names. The set row must already exist: this inserts the link only. A
	// second link of the same deployment is a UniqueError. A deployment or a
	// set the project does not hold is a ForeignKeyError.
	LinkDeploymentVariableSet(ctx context.Context, projectID, deploymentID, setHash string) error
	// GetDeploymentVariables returns the set deploymentID was linked to, as it
	// was then, whatever the project's variables have become since. A
	// deployment that was never linked -- or does not exist, or belongs to
	// another project -- returns NoRowFoundError.
	GetDeploymentVariables(ctx context.Context, projectID, deploymentID string) (*domain.VariableSet, error)
}

// AuthRequestStatements persists the authorization requests the endpoint
// hands to the login (ADR 081 §8). A row is updated once, when the login
// issues its code, and deleted when the code is redeemed.
type AuthRequestStatements interface {
	Statements
	// CreateAuthRequest inserts request, generates its id when empty, and sets
	// created_at.
	CreateAuthRequest(ctx context.Context, request *domain.AuthRequest) error
	// GetAuthRequest returns the request, expired or not, or a
	// [database.NoRowFoundError].
	GetAuthRequest(ctx context.Context, projectID, id string) (*domain.AuthRequest, error)
	// SetAuthRequestCode stores request's CodeHash, UserID, SessionID,
	// CodeExpiresAt and Scopes, the scopes the code is issued for, on the row
	// of its ProjectID and ID. A row that is unknown,
	// expired at now, or already has a code is left as it is, and returns a
	// [database.NoRowFoundError].
	SetAuthRequestCode(ctx context.Context, request *domain.AuthRequest, now time.Time) error
	// ExpireAuthRequest makes the request of projectID and id expire at now,
	// so no code is issued for it any more. A row that is unknown, expired
	// at now, or already has a code is left as it is, and returns a
	// [database.NoRowFoundError].
	ExpireAuthRequest(ctx context.Context, projectID, id string, now time.Time) error
	// DeleteAuthRequestsByRelease deletes the project's authorization
	// requests sealed to the release, so no code of theirs can still be
	// issued or redeemed.
	DeleteAuthRequestsByRelease(ctx context.Context, projectID, releaseID string) error
	// RedeemAuthRequestCode deletes the request whose code has codeHash and
	// returns it, expired or not, or a [database.NoRowFoundError].
	RedeemAuthRequestCode(ctx context.Context, projectID, codeHash string) (*domain.AuthRequest, error)
}

// RefreshGrantStatements persists the grants clients renew with refresh tokens
// (ADR 037). A row is written when a code is redeemed for a refresh token,
// updated on every rotation and deleted when the grant ends.
type RefreshGrantStatements interface {
	Statements
	// CreateRefreshGrant inserts grant, generates its id when empty, and sets
	// created_at.
	CreateRefreshGrant(ctx context.Context, grant *domain.RefreshGrant) error
	// GetRefreshGrant returns the grant, expired or not, or a
	// [database.NoRowFoundError].
	GetRefreshGrant(ctx context.Context, projectID, id string) (*domain.RefreshGrant, error)
	// RotateRefreshGrant makes nextTokenID the grant's current token and
	// tokenID the one it replaced at now, and moves the expiry to expiresAt.
	// A grant whose current token is no longer tokenID, or an unknown one, is
	// left as it is and returns a [database.NoRowFoundError].
	RotateRefreshGrant(ctx context.Context, projectID, id, tokenID, nextTokenID string, now, expiresAt time.Time) error
	// DeleteRefreshGrant deletes the grant. deleted is false when no row
	// matched; that is no error, so callers that emit auth.token.revoked skip
	// the event under concurrent revoke.
	DeleteRefreshGrant(ctx context.Context, projectID, id string) (deleted bool, err error)
	// DeleteRefreshGrantsBySessionID deletes the grants given in the session.
	DeleteRefreshGrantsBySessionID(ctx context.Context, projectID, sessionID string) error
	// ListRefreshGrantsByLoginConfigVersion returns the project's grants
	// given under the login config version, ordered by id.
	ListRefreshGrantsByLoginConfigVersion(ctx context.Context, projectID, version string) ([]*domain.RefreshGrant, error)
}

// DelegationStatements persists delegations: who acts for whom, under which
// consent or token exchange (agent-authority contracts §2).
type DelegationStatements interface {
	Statements
	// CreateDelegation inserts delegation, generates its id when empty, and
	// sets created_at.
	CreateDelegation(ctx context.Context, delegation *domain.Delegation) error
	// GetDelegation returns the delegation, revoked, expired or not, or a
	// [database.NoRowFoundError].
	GetDelegation(ctx context.Context, projectID, id string) (*domain.Delegation, error)
	// ListDelegations returns at most limit delegations of the project that
	// match filter, in id order, starting after the id afterID ("" for the
	// first page).
	ListDelegations(ctx context.Context, filter domain.DelegationFilter, afterID string, limit int) ([]*domain.Delegation, error)
	// UpdateDelegation replaces the scopes, session and expiry of a
	// delegation that is not revoked, as a re-answered consent does. One
	// that is unknown or revoked returns a [database.NoRowFoundError].
	UpdateDelegation(ctx context.Context, delegation *domain.Delegation) error
	// RevokeDelegations revokes the delegation id and every delegation whose
	// parent chain leads to it, at now: id with reason, the others with
	// [domain.DelegationRevokedReasonParent]. A delegation already revoked
	// keeps its revocation. It returns the delegations it revoked.
	RevokeDelegations(ctx context.Context, projectID, id string, now time.Time, reason string) ([]*domain.Delegation, error)
	// RevokeUserDelegations revokes every delegation of the user that is
	// not revoked, at now with reason, and returns them. A chain holds the
	// delegations of one user, so it ends whole.
	RevokeUserDelegations(ctx context.Context, projectID, userID string, now time.Time, reason string) ([]*domain.Delegation, error)
	// RevokeIssuerDelegations revokes every id_jag delegation from issuer
	// that is not revoked yet, with reason, and returns them.
	RevokeIssuerDelegations(ctx context.Context, projectID, issuer string, now time.Time, reason string) ([]*domain.Delegation, error)
	// ListDelegationsByLoginConfigVersion returns the project's delegations
	// given under the login config version that are not revoked, in id
	// order: what an undo of that version ends.
	ListDelegationsByLoginConfigVersion(ctx context.Context, projectID, version string) ([]*domain.Delegation, error)
}

// ConsentStatements persists what people consented to clients doing (ADR 082
// §8, amendment of 2026-12-02): one row per person, client and API.
type ConsentStatements interface {
	Statements
	// GetConsent returns the consent of userID for clientID and resource,
	// expired or not, or a [database.NoRowFoundError].
	GetConsent(ctx context.Context, projectID, userID, clientID, resource string) (*domain.Consent, error)
	// PutConsent stores consent as the one of its person, client and API:
	// it inserts it with a new id and created_at when there is none, and
	// otherwise replaces the scopes, declined scopes, client digest,
	// session, updated_at and expiry of the one there is, keeping its id and
	// created_at. Either way it sets consent's ID, CreatedAt and UpdatedAt.
	PutConsent(ctx context.Context, consent *domain.Consent) error
	// ListUserConsents returns every consent of userID, expired or not, the
	// last answered first.
	ListUserConsents(ctx context.Context, projectID, userID string) ([]*domain.Consent, error)
	// RevokeConsent deletes the consent id of userID, every refresh grant its
	// client holds for userID, and every authorization request of the client
	// for userID whose code is not redeemed yet, and returns the consent. One that is
	// unknown or another person's is left as it is and returns a
	// [database.NoRowFoundError].
	RevokeConsent(ctx context.Context, projectID, userID, id string) (*domain.Consent, error)
	// EndUserGrants deletes every consent and refresh grant of userID, and
	// every authorization request for userID whose code is not redeemed
	// yet, whichever client holds it: a client that never asked for consent
	// loses its grant too (ADR 082, amendment of 2026-12-03), and returns how
	// many refresh grants ended. A person with none is no error.
	EndUserGrants(ctx context.Context, projectID, userID string) (grants int64, err error)
}

// DecisionStatements persists the decisions an API asked for and their
// approvals (docs/design/api/agent-authority.md §3, §4). A decision id and
// an approval id are unique across projects: the runtime calls name only
// them.
type DecisionStatements interface {
	Statements
	// CreateDecision inserts decision, mints its id and, when it has an
	// approval, the approval's id, and sets CreatedAt and UpdatedAt.
	CreateDecision(ctx context.Context, decision *domain.Decision) error
	// GetDecision returns the decision, or a [database.NoRowFoundError].
	GetDecision(ctx context.Context, id string) (*domain.Decision, error)
	// GetDecisionByApproval returns the decision whose approval id is
	// approvalID, or a [database.NoRowFoundError].
	GetDecisionByApproval(ctx context.Context, approvalID string) (*domain.Decision, error)
	// FindOwnDecision returns the newest allowed or pending decision of the
	// project about one of Zitadel's own operations, for userID through
	// clientID, whose request hash is requestSHA256, or a
	// [database.NoRowFoundError].
	FindOwnDecision(ctx context.Context, projectID, operation, userID, clientID, requestSHA256 string) (*domain.Decision, error)
	// UpdateDecision writes decision's status, approval status, approvals
	// given, outcome detail and expiry, and sets UpdatedAt, only while the
	// stored status and approval status are still from and fromApproval. A
	// row that moved on is left as it is and returns a
	// [database.NoRowFoundError].
	UpdateDecision(ctx context.Context, decision *domain.Decision, from domain.DecisionStatus, fromApproval domain.ApprovalStatus) error
	// CreateApprovalAnswer inserts answer and sets CreatedAt. A second
	// answer of the same person is a [database.UniqueError].
	CreateApprovalAnswer(ctx context.Context, answer *domain.ApprovalAnswer) error
	// ListApprovalAnswers returns the answers to the approval, first first.
	ListApprovalAnswers(ctx context.Context, projectID, approvalID string) ([]*domain.ApprovalAnswer, error)
	// ListLapsedDecisions returns at most limit decisions, of any project,
	// whose status is status and whose expiry is at or before now, the
	// oldest expiry first.
	ListLapsedDecisions(ctx context.Context, status domain.DecisionStatus, now time.Time, limit int) ([]*domain.Decision, error)
}

// InvitationStatements persists invitations (ADR 086). A pending invitation
// past its expires_at reads as expired, so the guarded writes take now.
type InvitationStatements interface {
	Statements
	// CreateInvitation inserts entity as pending and stamps its id and
	// created_at. A token hash already stored returns a [database.UniqueError].
	CreateInvitation(ctx context.Context, entity *domain.Invitation) error
	GetInvitationByID(ctx context.Context, projectID, id string) (*domain.Invitation, error)
	// GetInvitationByTokenHash finds an invitation in any project by the hash
	// of its link's token.
	GetInvitationByTokenHash(ctx context.Context, tokenHash string) (*domain.Invitation, error)
	// ListInvitations lists invitations; invitation.ListOptions builds the
	// project, status and type filters.
	ListInvitations(ctx context.Context, filter *database.ListOptions[domain.InvitationField]) (*database.ListResult[*domain.Invitation], error)
	// ChangeInvitationStatus moves a pending, unexpired invitation to
	// accepted, nulling its metadata, or to rejected, recording respondedBy
	// and now either way. Any other invitation returns a
	// [database.NoRowFoundError].
	ChangeInvitationStatus(ctx context.Context, projectID, id string, status domain.InvitationStatus, respondedBy string, now time.Time) (*domain.Invitation, error)
	// DeleteUnacceptedInvitation removes an invitation that was not accepted,
	// as cancel and replace do. An accepted or absent one returns a
	// [database.NoRowFoundError].
	DeleteUnacceptedInvitation(ctx context.Context, projectID, id string) error
	// CountPendingInvitations counts the project's pending, unexpired
	// invitations. The cap holds only when the count and the create run in
	// one transaction under LockProject.
	CountPendingInvitations(ctx context.Context, projectID string, now time.Time) (int64, error)
}

type ClaimStatements interface {
	Statements
	// CreateChallenge inserts a pending claim challenge; entity.ID is the
	// SHA-256 hash of the challenge token, minted by the caller.
	CreateChallenge(ctx context.Context, entity *domain.ClaimChallenge) error
	GetChallengeByID(ctx context.Context, projectID, id string) (*domain.ClaimChallenge, error)
	// GetOpenChallenge returns the project's pending challenge, of which there
	// is at most one, or NoRowFoundError.
	GetOpenChallenge(ctx context.Context, projectID string) (*domain.ClaimChallenge, error)
	// MarkChallengeCompleted flips pending -> completed; a challenge that is
	// absent, in another project, or already completed returns NoRowFoundError.
	MarkChallengeCompleted(ctx context.Context, projectID, id string) error
	// GetPersonalTeamForUser resolves the user's earliest membership as the
	// personal team and returns NoRowFoundError when that membership or its team
	// is not active. It never falls back to a later membership: a deactivated
	// personal team is not silently replaced by another team the user belongs to.
	GetPersonalTeamForUser(ctx context.Context, projectID, userID string) (*domain.Team, error)
	// GetEarliestTeamMembership returns the same earliest membership
	// GetPersonalTeamForUser resolves from, but regardless of its status and
	// without joining the team. It exists to tell apart the two states
	// GetPersonalTeamForUser deliberately collapses into NoRowFoundError:
	// a user who holds no membership at all (NoRowFoundError here too) from one
	// whose personal team is deactivated (a row with a non-active status).
	// Provisioning must create a team for the first and leave the second alone.
	GetEarliestTeamMembership(ctx context.Context, projectID, userID string) (*domain.TeamMembership, error)
}

// ResourceScopeStatements persists resource_scope_index rows (path.id → project/team).
//
// Use cases:
//   - UpsertResourceScope: dual-write on project/team/user/schema/branding/
//     flow_definition/session create (build via domain.New*ResourceScope).
//   - GetResourceScope: tests/oracle only when resource_id is known globally unique;
//     must not be used by the HTTP management gate (schema $id URLs are not).
//   - GetResourceScopeInProject: gate lookup by kind + credential project + path.id.
//   - GetResourceScopeByIDInProject: gate wrong-kind fallback (same project, any kind).
//   - ExistsResourceScopeElsewhere: gate delete path — foreign presence without
//     requiring a unique global resource_id.
//   - DeleteResourceScope: explicit cleanup where FK cascade does not apply (user /
//     schema / flow_definition / session delete today; branding relies on project
//     cascade; project delete cascades RSI via project_id FK).
//
// SearchEntryStatements reads what search finds teams, user schemas, flow
// definitions and identity provider connections by (ADR 087 §5): their
// [domain.SearchEntry] rows. The statements that write those resources write
// their entries in the same transaction, so nothing else writes them.
type SearchEntryStatements interface {
	Statements
	// SearchEntries returns the entries of kind in projectID with a text that
	// starts with prefix, a text as [domain.SearchText] folds it, by matched
	// text, then by key. An entry found by several of its texts appears once
	// per text. It reads exactly one range of the index to at most limit rows,
	// whatever the caller may see: the authz list filter on ctx (which it
	// refuses a context without, like a list) drops rows from those it read,
	// never reads further. full says the range held limit rows, so more may
	// match than were read.
	SearchEntries(ctx context.Context, kind domain.ResourceKind, projectID, prefix string, limit int) (matches []domain.SearchEntryMatch, full bool, err error)
	// SearchEntriesInProjects reads, in one statement, the range SearchEntries
	// reads for every pair of projectIDs and kinds, each to limit rows; the
	// results follow projectIDs, then kinds. It is for projects whose list gate
	// allows the caller every row, decided before the read: it needs a
	// one-shot skip or an unrestricted context, and refuses one that carries a
	// list filter, which it could not apply to one project alone.
	SearchEntriesInProjects(ctx context.Context, projectIDs []string, kinds []domain.ResourceKind, prefix string, limit int) ([]domain.SearchEntryRange, error)
}

type ResourceScopeStatements interface {
	Statements
	UpsertResourceScope(ctx context.Context, scope *domain.ResourceScope) error
	GetResourceScope(ctx context.Context, resourceID string) (*domain.ResourceScope, error)
	GetResourceScopeInProject(ctx context.Context, kind domain.ResourceKind, projectID, resourceID string) (*domain.ResourceScope, error)
	GetResourceScopeByIDInProject(ctx context.Context, projectID, resourceID string) (*domain.ResourceScope, error)
	ExistsResourceScopeElsewhere(ctx context.Context, kind domain.ResourceKind, resourceID, excludeProjectID string) (bool, error)
	DeleteResourceScope(ctx context.Context, kind domain.ResourceKind, projectID, resourceID string) error
}

// AuthzAssignmentStatements persists grants (principal → catalog relation at a scope).
//
// Use cases: grant/revoke product APIs and resolver reads — not dual-write from CreateUser.
// Create/Revoke are the write path; Get/List support admin and check-time lookup.
type AuthzAssignmentStatements interface {
	Statements
	CreateAuthzAssignment(ctx context.Context, assignment *domain.AuthzAssignment) error
	GetAuthzAssignment(ctx context.Context, projectID, id string) (*domain.AuthzAssignment, error)
	ListAuthzAssignments(ctx context.Context, projectID string, principalType domain.AuthzPrincipalType, principalID string, includeRevoked bool) ([]*domain.AuthzAssignment, error)
	// ListActiveAuthzAssignmentsByRelation lists the unrevoked assignments on
	// objectType.relation in the project, whoever holds them, ordered by
	// creation. Expiry is not consulted. The platform.operators reconcile
	// reads the operators it granted with it (ADR 075 §4).
	ListActiveAuthzAssignmentsByRelation(ctx context.Context, projectID, objectType, relation string) ([]*domain.AuthzAssignment, error)
	// ListActiveAuthzAssignmentsByPrincipal lists the unrevoked assignments
	// the principal holds on every project, ordered by project and creation.
	// Expiry is not consulted. Keyed on the principal alone, as a team's
	// grants sit on the projects it was granted on: it answers what adding a
	// member to a team would confer (ADR 094 §7).
	ListActiveAuthzAssignmentsByPrincipal(ctx context.Context, principalType domain.AuthzPrincipalType, principalID string) ([]*domain.AuthzAssignment, error)
	// ListManagedGrants lists unrevoked collaboration grants (user/team
	// viewer|editor|admin) with cursor pagination. Setup and owning-team
	// rows are excluded in SQL. projectID is required and always ANDed
	// into the SELECT so a caller cannot list across projects.
	ListManagedGrants(ctx context.Context, projectID string, opts *database.ListOptions[domain.AuthzAssignmentField]) (*database.ListResult[*domain.AuthzAssignment], error)
	RevokeAuthzAssignment(ctx context.Context, projectID, id string) error
	// RevokeAuthzAssignmentsByPrincipal revokes every unrevoked assignment the
	// principal holds and returns the revoked rows, in no particular order.
	// Keyed on the principal alone: a platform user's grants sit on the
	// projects they were granted on, not on the user's own (ADR 053).
	RevokeAuthzAssignmentsByPrincipal(ctx context.Context, principalType domain.AuthzPrincipalType, principalID string) ([]*domain.AuthzAssignment, error)
	// ListProjectMembers returns a page of the people, by user id, who hold a
	// role at least as strong as minRelation ("" for any) on the project: as
	// active members of the owning team, which holds admin, as active members
	// of a team with an unexpired grant, or as existing users with an
	// unexpired grant. Each carries their strongest role and every way they
	// hold it.
	ListProjectMembers(ctx context.Context, projectID, minRelation string, page database.Page[domain.ProjectMemberField]) (*database.ListResult[*domain.ProjectMemberRecord], error)
	// ListProjectsOwnedThroughMember returns the projects, ordered by project
	// id, whose active owning team has userID as an active member (a
	// membership edge), limited to the projects teamID owns ("" for any
	// team). Admin grants, platform operators and the project secret are not
	// owners.
	ListProjectsOwnedThroughMember(ctx context.Context, userID, teamID string) ([]string, error)
	// ListProjectsLosingLastOwner returns the projects from
	// ListProjectsOwnedThroughMember, with the same teamID, where userID is
	// the owning team's only active member.
	ListProjectsLosingLastOwner(ctx context.Context, userID, teamID string) ([]string, error)
	// GetActiveOwningTeamGrant returns the project's active owning-team grant
	// (object project, relation team) or NoRowFoundError when the project is
	// unclaimed. The unique active grant is the claim source of truth
	// (ADR 046 / ADR 054 §2); at most one active row exists per project,
	// enforced by authz_assignments_one_owning_team.
	GetActiveOwningTeamGrant(ctx context.Context, projectID string) (*domain.AuthzAssignment, error)
	// HasActiveOwningTeamGrant reports whether the team still owns a project.
	// Keyed on the team alone: the owning row sits on the owned project, which
	// for a claim is not the team's own project. Expiry is not consulted, the
	// authz_assignments CHECK forbids expires_at on (project, team) rows (ADR 054 §2).
	HasActiveOwningTeamGrant(ctx context.Context, teamID string) (bool, error)
	// ListAuthorizedProjects pages the projects the user can act on, by the
	// three routes ADR 053 §6 puts in the authorized set:
	//
	//  1. the user holds an active project-level grant directly;
	//  2. a team the user has a membership edge in inside homeProjectID holds
	//     one;
	//  3. the active catalog's bounded tuple-to-userset path: the user holds a
	//     grant, directly or through such a team, whose relation closes to the
	//     source of a project tuple-to-userset edge and whose scope points at
	//     the tupleset team, so nothing names the user on the project at all.
	//
	// Every route is evaluated on the active system catalog, mirroring
	// CheckAuthz. opts.Filter narrows the set (a name search) and is ANDed
	// with that predicate in the same statement, so paging walks only the
	// matches (ADR 053 §6). opts.Pagination.OrderBy carries the sort columns;
	// a cursor issued for a different OrderBy is rejected.
	ListAuthorizedProjects(ctx context.Context, homeProjectID, userID string, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error)
}

// AuthzMembershipEdgeStatements persists the authz projection of set membership.
// The resolver reads these edges, not team_memberships (membership/lifecycle stays separate).
//
// Use cases:
//   - Upsert: low-level row ops. Prefer [SyncUserTeamMembershipEdge] for membership status changes.
//   - DeleteAuthzMembershipEdges: column-shaped deletes via Filter (single edge, by member, by set).
//   - DeleteAuthzMembershipEdgesForTeamDeactivate: team deactivate (team set + lifecycle-owned users).
//   - Get/ListByMember: resolver / dual-write test reads.
type AuthzMembershipEdgeStatements interface {
	Statements
	UpsertAuthzMembershipEdge(ctx context.Context, edge *domain.AuthzMembershipEdge) error
	GetAuthzMembershipEdge(ctx context.Context, key domain.AuthzMembershipEdgeKey) (*domain.AuthzMembershipEdge, error)
	ListAuthzMembershipEdgesByMember(ctx context.Context, projectID string, memberType domain.AuthzMemberType, memberID string) ([]*domain.AuthzMembershipEdge, error)
	// HasActiveTeamMember reports whether the team of projectID has a
	// membership edge whose user is active in projectID: an owning team
	// without one is ownerless (ADR 054 §8).
	HasActiveTeamMember(ctx context.Context, projectID, teamID string) (bool, error)
	DeleteAuthzMembershipEdges(ctx context.Context, filter database.Filter[domain.AuthzMembershipEdgeField]) error
	DeleteAuthzMembershipEdgesForTeamDeactivate(ctx context.Context, projectID, teamID string) error
}

// SyncUserTeamMembershipEdge projects a team_memberships status change onto authz_membership_edges:
// authz-active statuses upsert the user→team edge; otherwise the edge is deleted.
func SyncUserTeamMembershipEdge(ctx context.Context, edges AuthzMembershipEdgeStatements, projectID, teamID, userID string, status domain.MembershipStatus) error {
	if status.IsAuthzActive() {
		return edges.UpsertAuthzMembershipEdge(ctx, domain.NewUserTeamMembershipEdge(projectID, teamID, userID))
	}
	return edges.DeleteAuthzMembershipEdges(ctx, database.And(
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldProjectID), projectID),
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldSetType), domain.AuthzSetTypeTeam),
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldSetID), teamID),
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldMemberType), domain.AuthzMemberTypeUser),
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldMemberID), userID),
	))
}

// AuthzCatalogStatements persists a compiled catalog version (#720 → Wave 1 tables).
//
// PersistCatalogVersion inserts authz_catalogs plus relations, relation
// references, expression edges, and closure. It does not write RSI,
// assignments, membership edges, or bundles. Retires any previously active
// catalog for the same (catalog_kind, owner_id).
//
// GetAuthzCatalog loads one catalog version and its projected child rows by id.
//
// LoadCatalogMutations reads the child rows PersistCatalogVersion wrote as
// compiler.PersistedCatalog (stmttest round-trip and L4 oracle catalog load).
type AuthzCatalogStatements interface {
	Statements
	PersistCatalogVersion(ctx context.Context, meta domain.AuthzCatalogVersion, mutations compiler.CatalogMutations) error
	GetAuthzCatalog(ctx context.Context, catalogID string) (*domain.AuthzCatalog, error)
	LoadCatalogMutations(ctx context.Context, catalogID string) (compiler.PersistedCatalog, error)
}

// AuthzResolverStatements is the storage surface for permission Check / list (#423).
//
// Use cases:
//   - ActiveSystemCatalogID: active system catalog (kind=system, owner=system).
//   - HasAuthzProjectFoothold: any active assignment in project (team expand via
//     homeProjectID) or a local membership edge in project. Empty homeProjectID
//     falls back to projectID.
//   - CheckAuthz: allowed + foothold in one round-trip (assignments, closure, membership, TTU).
//     It answers from the protected project's grants only; params.PlatformProjectID is ignored.
//     With a ResourceID the foothold covers that target only (an assignment scoped
//     project-wide, to ResourceTeamID or to ResourceID, a membership in the target
//     team or the target's team, or the user's own record; #2112); without one it
//     is HasAuthzProjectFoothold.
//   - CheckPlatformOperator: the deployment-wide operator path (ADR 075 §3), which the
//     resolver asks when CheckAuthz did not allow.
//   - ListAuthzObjectIDs: L4/oracle helper materializing authorized RSI ids for one kind.
//     List *endpoints* compose an injectable SQL predicate (ADR 033); that lands with HTTP wiring.
//     Both include the operator path when params.PlatformOperatorEligible().
type AuthzResolverStatements interface {
	Statements
	ActiveSystemCatalogID(ctx context.Context) (string, error)
	HasAuthzProjectFoothold(ctx context.Context, projectID, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) (bool, error)
	CheckAuthz(ctx context.Context, params domain.AuthzCheckParams) (allowed bool, foothold bool, err error)
	// CheckAuthzProjects is CheckAuthz for each of projectIDs in one round
	// trip, params.ProjectID ignored; the results follow projectIDs' order.
	CheckAuthzProjects(ctx context.Context, params domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error)
	CheckPlatformOperator(ctx context.Context, params domain.AuthzPlatformCheckParams) (bool, error)
	// CheckSessionUser reports whether a user, active in a session's project,
	// is that session's own user (ADR 094 §2's implied session.user).
	CheckSessionUser(ctx context.Context, params domain.AuthzSessionUserParams) (bool, error)
	ListAuthzObjectIDs(ctx context.Context, params domain.AuthzListObjectsParams) ([]string, error)
}

// JobStatements persists queued jobs and periodic schedules (ADR 065).
// Statements are tx-passive: callers open txs for Enqueue and SetPeriodic;
// the Engine opens txs for Take / Heartbeat / Complete / Fail / DeleteCompleted.
type JobStatements interface {
	Statements
	// Enqueue inserts a queued job on the caller's executor. When a live row
	// (pending or leased) already holds unique_key, that row is kept and
	// returned; the caller's transaction is never failed for that collision.
	Enqueue(ctx context.Context, job *domain.Job) (*domain.Job, error)
	// SetPeriodic inserts or updates period for name. It does not overwrite
	// lease_until, lease_by, lease_token, or run_at while a live lease holds
	// the schedule.
	SetPeriodic(ctx context.Context, name string, period time.Duration, opts domain.PeriodicOpts) (*domain.JobSchedule, error)
	// Take leases up to limit due work whose name is in names, or marks
	// past-not_after queued rows dead without Perform. Empty names leases
	// nothing for Perform; past-not_after expiry is name-agnostic and may
	// still return DeadOnTake results. now is the database clock from the
	// same Take transaction (Engine uses now + host RTT for dispatch not_after).
	Take(ctx context.Context, limit int, leaseBy string, leaseFor time.Duration, names []string) (results []domain.TakeResult, now time.Time, err error)
	// Heartbeat extends lease_until when id and lease_token match a live lease.
	// A mismatch or expired lease is a no-op and returns applied=false.
	Heartbeat(ctx context.Context, id, leaseToken string, leaseFor time.Duration) (applied bool, err error)
	// Complete applies success for the matching lease_token. Queued → done;
	// periodic → run_at = now + period, lease cleared. A mismatch is a no-op
	// and returns applied=false.
	Complete(ctx context.Context, id, leaseToken string) (applied bool, err error)
	// Fail applies failure for the matching lease_token. Queued → pending with
	// backoff, or dead at max_attempts / not_after. Periodic → run_at =
	// now + period, never dead. A mismatch is a no-op and returns applied=false.
	Fail(ctx context.Context, id, leaseToken string, cause error, backoff time.Duration) (applied bool, err error)
	// DeleteCompleted deletes done/dead queued rows with completed_at older
	// than completedBefore. It never deletes pending or leased rows.
	DeleteCompleted(ctx context.Context, completedBefore time.Time) (int64, error)
}

// EventStatements persists append-only wide events (ADR 048).
type EventStatements interface {
	Statements
	InsertEvent(ctx context.Context, event *domain.Event) error
	GetEventByID(ctx context.Context, projectID, id string) (*domain.Event, error)
	ListEvents(ctx context.Context, filter *database.ListOptions[domain.EventField]) (*database.ListResult[*domain.Event], error)
	// ScanEvents reads the rows of one index range, within, in its order and
	// no further than its limit, and says of each whether it satisfies match
	// (events.ScanEach): how a filter no index holds is tried over a bounded
	// number of rows.
	ScanEvents(ctx context.Context, within *database.ListOptions[domain.EventField], match database.Filter[domain.EventField]) ([]events.Scanned, error)
	// DeleteEventsOlderThan removes events with created_at before cutoff across
	// all projects (retention job; includes orphaned project_id rows).
	DeleteEventsOlderThan(ctx context.Context, createdBefore time.Time) (int64, error)
	EnsureEventSink(ctx context.Context, sink *domain.EventSink) error
	// GetEventSinkCursor returns (nil, nil) when no cursor row exists.
	GetEventSinkCursor(ctx context.Context, sinkID, projectID string) (*domain.EventSinkCursor, error)
	UpsertEventSinkCursor(ctx context.Context, cursor *domain.EventSinkCursor) error
	// ListEventsAfterCursor lists the project's settled events after the
	// cursor, oldest first (see EventsSettledBefore): once it has returned an
	// event, no event that commits later sorts at or before it.
	ListEventsAfterCursor(ctx context.Context, projectID string, afterCreatedAt time.Time, afterID string, limit uint32) ([]*domain.Event, error)
	// EventsSettledBefore returns the instant before which the project's
	// events are settled: every event with an earlier created_at has committed,
	// so a reader that pages forward on (created_at, id) only up to it skips
	// none that commits later. The zero time means every committed event is
	// settled, because the dialect stamps events in commit order. Call it
	// outside a transaction, or at READ COMMITTED, before the list it bounds.
	EventsSettledBefore(ctx context.Context, projectID string) (time.Time, error)
}

// EmailStatements store a project's email settings revisions and its dev
// inbox (on-ramp.md §4).
type EmailStatements interface {
	// CreateEmailSettings stores a revision, minting its ID when empty.
	CreateEmailSettings(ctx context.Context, s *domain.EmailSettings) error
	// GetEmailSettings returns a revision, or a not-found error.
	GetEmailSettings(ctx context.Context, projectID, id string) (*domain.EmailSettings, error)
	// ListEmailSettings returns up to limit of the project's revisions,
	// newest first.
	ListEmailSettings(ctx context.Context, projectID string, limit int) ([]*domain.EmailSettings, error)
	// CreateDevMessage stores m in the project's dev inbox, minting its ID,
	// and deletes the project's messages created before expiredBefore.
	CreateDevMessage(ctx context.Context, m *domain.DevMessage, expiredBefore time.Time) error
	// ListDevMessages returns up to limit of the project's messages created
	// at or after since, newest first.
	ListDevMessages(ctx context.Context, projectID string, since time.Time, limit int) ([]*domain.DevMessage, error)
	// SetUserVerifiedEmail records email as the address the user proved, in
	// place of any earlier one.
	SetUserVerifiedEmail(ctx context.Context, projectID, userID, email string) error
	// GetUserVerifiedEmail returns the address the user proved, empty when
	// none.
	GetUserVerifiedEmail(ctx context.Context, projectID, userID string) (string, error)
}

// AuthorizationStatements store a project's authorization model revisions
// and the relations it writes about its own objects
// (docs/design/api/on-ramp.md §5).
type AuthorizationStatements interface {
	// CreateAuthorizationModel stores a revision, minting its ID when empty,
	// and sets CreatedAt.
	CreateAuthorizationModel(ctx context.Context, m *domain.AuthorizationModel) error
	// GetAuthorizationModel returns a revision, or a not-found error.
	GetAuthorizationModel(ctx context.Context, projectID, id string) (*domain.AuthorizationModel, error)
	// FindAuthorizationModel returns the newest revision whose model is
	// exactly model, or a not-found error.
	FindAuthorizationModel(ctx context.Context, projectID, model string) (*domain.AuthorizationModel, error)
	// WriteRelation stores t and reports whether it was new; writing a
	// stored relation changes nothing.
	WriteRelation(ctx context.Context, t *domain.RelationTuple) (bool, error)
	// DeleteRelation deletes t and reports whether it was stored.
	DeleteRelation(ctx context.Context, t domain.RelationTuple) (bool, error)
	// QueryRelations returns the project's relations that match f, in key
	// order, at most f.Limit.
	QueryRelations(ctx context.Context, projectID string, f domain.RelationFilter) ([]*domain.RelationTuple, error)
	// CountRelationsUsingType counts the relations whose object or subject
	// has the type.
	CountRelationsUsingType(ctx context.Context, projectID, objectType string) (int, error)
	// CountRelationsUsingRelation counts the relations of objectType#relation.
	CountRelationsUsingRelation(ctx context.Context, projectID, objectType, relation string) (int, error)
	// HasRelation reports whether exactly t is stored.
	HasRelation(ctx context.Context, t domain.RelationTuple) (bool, error)
	// HasTeamRelation reports whether object#relation@team:T#member is
	// stored for a team T the user is an active member of.
	HasTeamRelation(ctx context.Context, projectID, objectType, objectID, relation, userID string) (bool, error)
	// RelatedObjects lists the ids of the objects of targetType that
	// object#relation names, at most limit, in id order.
	RelatedObjects(ctx context.Context, projectID, objectType, objectID, relation, targetType string, limit int) ([]string, error)
	// IsActiveTeamMember reports whether the user is an active member of
	// the team.
	IsActiveTeamMember(ctx context.Context, projectID, teamID, userID string) (bool, error)
}

// DestinationStatements store a project's event destinations
// (agent-authority.md §6) and their delivery cursor.
type DestinationStatements interface {
	// CreateDestination stores d, minting its ID when empty, and sets
	// CreatedAt and the delivery cursor to the time of creation: a new
	// destination receives the events that happen after it exists.
	CreateDestination(ctx context.Context, d *domain.Destination) error
	// GetDestination returns the destination, or a not-found error.
	GetDestination(ctx context.Context, projectID, id string) (*domain.Destination, error)
	// ListDestinations returns the project's destinations, oldest first.
	ListDestinations(ctx context.Context, projectID string) ([]*domain.Destination, error)
	// ListDueDestinations returns up to limit destinations of any project
	// that are not paused and whose next attempt is due at now.
	ListDueDestinations(ctx context.Context, now time.Time, limit int) ([]*domain.Destination, error)
	// DeleteDestination deletes it and reports whether it existed.
	DeleteDestination(ctx context.Context, projectID, id string) (bool, error)
	// UpdateDestinationDelivery stores the delivery state and reports
	// whether the destination still exists.
	UpdateDestinationDelivery(ctx context.Context, projectID, id string, d domain.DestinationDelivery) (bool, error)
}
