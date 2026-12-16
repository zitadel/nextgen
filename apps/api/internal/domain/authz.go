package domain

import (
	"slices"
	"time"
)

// System catalog identity (must match Goose seed).
const (
	SystemCatalogID      = "cat_sys_1"
	SystemCatalogOwnerID = "system"
)

// PrefixAuthzAssignment is the dialect-minted ID prefix for authz_assignments (asgn_<opaque>).
const PrefixAuthzAssignment ResourcePrefix = "asgn"

// The platform object (ADR 075): one per deployment, above every team and
// project. Its roles (ADR 099 §1) close to the same role on every team and
// project through the implied team.platform and project.platform tuplesets,
// which hold no rows. AuthzRelationPlatformAdmin is its admin role,
// the platform admin (ADR 099 §4).
const (
	AuthzObjectTypePlatform    = "platform"
	AuthzRelationPlatformAdmin = "admin"
	// AuthzTuplesetPlatform names the relation that hangs an object off the
	// deployment's platform object. The resolver reads it as implied.
	AuthzTuplesetPlatform = "platform"
)

// The session object (ADR 094 §2), the catalog's first type below a project.
// Its project and its user are read from the session's own row; reader and
// revoker close from its user and from admin on its project.
const (
	AuthzObjectTypeSession = "session"
	// AuthzTuplesetProject hangs a session off the project it lives in.
	AuthzTuplesetProject = "project"
	// AuthzRelationSessionUser is the session's own user.
	AuthzRelationSessionUser = "user"
	// AuthzRelationSessionReader reads a session.
	AuthzRelationSessionReader = "reader"
	// AuthzRelationSessionRevoker ends a session.
	AuthzRelationSessionRevoker = "revoker"
)

// The team object (ADR 099 §1). Its roles are held by users, scoped to the
// team in the team's own project, and close to the same role on every project
// the team holds (project.team). Membership (team.member) gives nothing by
// itself (ADR 099 §2).
const (
	AuthzObjectTypeTeam = "team"
	// AuthzTuplesetTeam hangs a project off the team it belongs to.
	AuthzTuplesetTeam = "team"
)

// AuthzTypedRelation names one relation of one object type.
type AuthzTypedRelation struct {
	ObjectType string
	Relation   string
}

// AuthzImpliedTuplesets are the relations no assignment holds (ADR 094 §2).
// Each is a fact about its object, read from where the object is stored:
// every project hangs off the deployment's one platform, and a session off
// its project and its user. The resolver answers each; the compiler refuses
// an implied tupleset outside this set, so a new one is a decision, and
// ValidateAssignment refuses an assignment that would name one.
var AuthzImpliedTuplesets = []AuthzTypedRelation{
	{ObjectType: "project", Relation: AuthzTuplesetPlatform},
	{ObjectType: AuthzObjectTypeTeam, Relation: AuthzTuplesetPlatform},
	{ObjectType: AuthzObjectTypeSession, Relation: AuthzTuplesetProject},
	{ObjectType: AuthzObjectTypeSession, Relation: AuthzRelationSessionUser},
}

// AuthzImpliedTupleset reports whether objectType.relation is one of
// [AuthzImpliedTuplesets].
func AuthzImpliedTupleset(objectType, relation string) bool {
	return slices.Contains(AuthzImpliedTuplesets, AuthzTypedRelation{ObjectType: objectType, Relation: relation})
}

// AuthzRefusalDetails says why a write to a user or a team was refused after
// its gate allowed (ADR 094 §4, §7), so an agent can say why. It never names
// the project or the role the caller lacks. The wire nests it under
// details.details.
type AuthzRefusalDetails struct {
	Reason string `json:"reason"`
}

// The reasons of [AuthzRefusalDetails].
const (
	// AuthzRefusalTargetHoldsMore: the target holds a role, or
	// platform#admin (a platform admin), the caller does not.
	AuthzRefusalTargetHoldsMore = "target_holds_more"
	// AuthzRefusalPlatformAdminsOnly: another user of the platform project is a
	// customer account, whose credentials, identifiers and deletion are
	// platform admins' only.
	AuthzRefusalPlatformAdminsOnly = "platform_admins_only"
	// AuthzRefusalTeamAdminsOnly: the team of the platform project holds a
	// project, so only its admins or a platform admin change its members
	// (ADR 099 §2).
	AuthzRefusalTeamAdminsOnly = "team_admins_only"
	// AuthzRefusalPersonalTeam: on the platform project nobody but a
	// platform admin takes a user out of the personal team sign-in made for
	// them, takes admin from them on it, adds anyone else to it or
	// deactivates it.
	AuthzRefusalPersonalTeam = "personal_team"
	// AuthzRefusalTeamLimit: a person who holds no role in the platform
	// project creates no team there once they are a member of
	// PlatformTeamsPerPerson teams.
	AuthzRefusalTeamLimit = "team_limit"
)

// PlatformTeamsPerPerson is how many active team memberships of the platform
// project a person may hold and still create a team there without a role.
const PlatformTeamsPerPerson = 50

// PersonalTeamNamePrefix starts the name the server gives a personal team;
// a person creating or renaming a team without a role does not choose it.
const PersonalTeamNamePrefix = "Personal "

// AuthzGrantorTypeConfig marks an assignment the server's configuration
// grants and revokes (platform.operators, ADR 075 §4).
const AuthzGrantorTypeConfig = "config"

// ResourceKind is the resource_scope_index.resource_kind discriminator.
type ResourceKind string

const (
	ResourceKindProject        ResourceKind = "project"
	ResourceKindTeam           ResourceKind = "team"
	ResourceKindUser           ResourceKind = "user"
	ResourceKindSchema         ResourceKind = "schema"
	ResourceKindBranding       ResourceKind = "branding"
	ResourceKindFlowDefinition ResourceKind = "flow_definition"
	ResourceKindSession        ResourceKind = "session"
	ResourceKindRelease        ResourceKind = "release"
	ResourceKindIDPConnection  ResourceKind = "idp_connection"
	ResourceKindDeployment     ResourceKind = "deployment"
	ResourceKindPolicy         ResourceKind = "policy"
	ResourceKindApplication    ResourceKind = "application"
	ResourceKindOAuthSettings  ResourceKind = "oauth_settings"
)

func (k ResourceKind) String() string { return string(k) }

// TeamBoundObjectType reports whether objectType is always team-scoped for
// sk_team_ principals (user, team, team_membership, event). Mint-time
// validation and the sk_team allowlist share this set so a new allowlist
// entry cannot silently allow project-scoped minting.
func TeamBoundObjectType(objectType string) bool {
	switch objectType {
	case "user", "team", "team_membership", "event":
		return true
	default:
		return false
	}
}

// AuthzMemberType is authz_membership_edges.member_type.
type AuthzMemberType string

const (
	AuthzMemberTypeUser AuthzMemberType = "user"
)

func (t AuthzMemberType) String() string { return string(t) }

// AuthzSetType is authz_membership_edges.set_type.
type AuthzSetType string

const (
	AuthzSetTypeTeam AuthzSetType = "team"
)

func (t AuthzSetType) String() string { return string(t) }

// AuthzCatalogKind is authz_catalogs.catalog_kind.
type AuthzCatalogKind string

const (
	AuthzCatalogKindSystem   AuthzCatalogKind = "system"
	AuthzCatalogKindAppGroup AuthzCatalogKind = "app_group"
)

func (k AuthzCatalogKind) String() string { return string(k) }

// AuthzCatalogStatus is authz_catalogs.status.
type AuthzCatalogStatus string

const (
	AuthzCatalogStatusDraft   AuthzCatalogStatus = "draft"
	AuthzCatalogStatusActive  AuthzCatalogStatus = "active"
	AuthzCatalogStatusRetired AuthzCatalogStatus = "retired"
)

func (s AuthzCatalogStatus) String() string { return string(s) }

// AuthzRelationKind is authz_relations.kind.
type AuthzRelationKind string

const (
	AuthzRelationKindRelation   AuthzRelationKind = "relation"
	AuthzRelationKindPermission AuthzRelationKind = "permission"
)

func (k AuthzRelationKind) String() string { return string(k) }

// PrincipalUserID is the user the assignment grants to; empty when its
// principal is not a user.
func (a *AuthzAssignment) PrincipalUserID() string {
	if a.PrincipalType != AuthzPrincipalTypeUser {
		return ""
	}
	return a.PrincipalID
}

// AuthzPrincipalType is authz_assignments.principal_type (no project principals; see D13).
type AuthzPrincipalType string

const (
	AuthzPrincipalTypeUser   AuthzPrincipalType = "user"
	AuthzPrincipalTypeTeam   AuthzPrincipalType = "team"
	AuthzPrincipalTypeAgent  AuthzPrincipalType = "agent"
	AuthzPrincipalTypeSKProj AuthzPrincipalType = "sk_proj"
	AuthzPrincipalTypeSKTeam AuthzPrincipalType = "sk_team"
)

func (t AuthzPrincipalType) String() string { return string(t) }

// AuthzScopeKind is authz_assignments.scope_kind.
type AuthzScopeKind string

const (
	AuthzScopeKindProject  AuthzScopeKind = "project"
	AuthzScopeKindTeam     AuthzScopeKind = "team"
	AuthzScopeKindResource AuthzScopeKind = "resource"
)

func (k AuthzScopeKind) String() string { return string(k) }

// AuthzCatalogVersion is the catalog row metadata written with a compiled
// CatalogMutations payload (see PersistCatalogVersion).
type AuthzCatalogVersion struct {
	ID          string
	CatalogKind AuthzCatalogKind
	OwnerID     string
	Version     int
	SourceHash  *string
}

// AuthzCatalog is one persisted catalog version plus its projected relation
// rows (authz_relations / references / expression_edges / relation_closure).
type AuthzCatalog struct {
	ID          string
	CatalogKind AuthzCatalogKind
	OwnerID     string
	Version     int
	Status      AuthzCatalogStatus
	SourceHash  *string
	Relations   []AuthzRelation
	References  []AuthzRelationReference
	Edges       []AuthzExpressionEdge
	Closure     []AuthzRelationClosure
}

// AuthzRelation is one authz_relations row.
type AuthzRelation struct {
	ObjectType string
	Relation   string
	Kind       AuthzRelationKind
}

// AuthzRelationReference is one authz_relation_references row.
type AuthzRelationReference struct {
	ObjectType  string
	Relation    string
	RefType     string
	RefRelation string
	Wildcard    bool
	Condition   string
	Position    int
}

// AuthzExpressionEdge is one authz_expression_edges row.
// Kind is the CHECK value: direct | computed_userset | tuple_to_userset.
type AuthzExpressionEdge struct {
	ObjectType         string
	Relation           string
	Kind               string
	SourceObjectType   *string
	SourceRelation     *string
	TuplesetObjectType *string
	TuplesetRelation   *string
	Position           int
}

// AuthzRelationClosure is one authz_relation_closure row.
type AuthzRelationClosure struct {
	FromObjectType string
	FromRelation   string
	ToObjectType   string
	ToRelation     string
	Depth          int
}

// ResourceScope maps a globally addressable resource id to project/team scope
// (resource_scope_index). Answers "where does this path.id live?" for middleware
// and the future resolver — not a permission grant.
type ResourceScope struct {
	ResourceID   string
	ResourceKind ResourceKind
	ProjectID    string
	TeamID       *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func NewProjectResourceScope(projectID string) *ResourceScope {
	return &ResourceScope{
		ResourceID:   projectID,
		ResourceKind: ResourceKindProject,
		ProjectID:    projectID,
	}
}

func NewTeamResourceScope(projectID, teamID string) *ResourceScope {
	id := teamID
	return &ResourceScope{
		ResourceID:   teamID,
		ResourceKind: ResourceKindTeam,
		ProjectID:    projectID,
		TeamID:       &id,
	}
}

// NewResourceScope builds a project-scoped RSI row (no team).
func NewResourceScope(kind ResourceKind, projectID, resourceID string) *ResourceScope {
	return &ResourceScope{
		ResourceID:   resourceID,
		ResourceKind: kind,
		ProjectID:    projectID,
	}
}

func NewUserResourceScope(projectID, userID string) *ResourceScope {
	return NewResourceScope(ResourceKindUser, projectID, userID)
}

// AuthzAssignmentScope encodes the CHECK-constrained scope columns.
type AuthzAssignmentScope struct {
	Kind       AuthzScopeKind
	TeamID     *string
	ResourceID *string
}

func NewProjectAssignmentScope() AuthzAssignmentScope {
	return AuthzAssignmentScope{Kind: AuthzScopeKindProject}
}

func NewTeamAssignmentScope(teamID string) AuthzAssignmentScope {
	id := teamID
	return AuthzAssignmentScope{Kind: AuthzScopeKindTeam, TeamID: &id}
}

func NewResourceAssignmentScope(resourceID string) AuthzAssignmentScope {
	id := resourceID
	return AuthzAssignmentScope{Kind: AuthzScopeKindResource, ResourceID: &id}
}

// AuthzAssignment binds a principal to a catalog relation at an explicit scope.
// This is a grant row for the grants API / resolver — not dual-written from
// ordinary CreateUser/CreateTeam.
//
// Relation identity is (ObjectType, Relation), matching authz_relations.
type AuthzAssignment struct {
	ID              string
	ProjectID       string
	CatalogID       string
	PrincipalType   AuthzPrincipalType
	PrincipalID     string
	ObjectType      string
	Relation        string
	ScopeKind       AuthzScopeKind
	ScopeTeamID     *string
	ScopeResourceID *string
	GrantorType     *string
	GrantorID       *string
	DelegationID    *string
	ExpiresAt       *time.Time
	RevokedAt       *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// ApplyScope sets the scope columns from a constructor-built scope value.
func (a *AuthzAssignment) ApplyScope(scope AuthzAssignmentScope) {
	a.ScopeKind = scope.Kind
	a.ScopeTeamID = scope.TeamID
	a.ScopeResourceID = scope.ResourceID
}

// AuthzAssignmentField enumerates assignment columns that can be used for
// filtering and ordering the managed-grants list.
type AuthzAssignmentField uint8

const (
	AuthzAssignmentFieldUnspecified AuthzAssignmentField = iota
	AuthzAssignmentFieldProjectID
	AuthzAssignmentFieldID
	AuthzAssignmentFieldPrincipalType
	AuthzAssignmentFieldPrincipalID
	AuthzAssignmentFieldRelation
	AuthzAssignmentFieldCreatedAt
	AuthzAssignmentFieldExpiresAt
)

// NewSKProjProjectSetupAssignment is the grant seeded at CreateProject so the
// returned full project secret can set up the project via resolver.Check.
//
// Relation is project.admin: the full secret administers its own project, and
// the seeded system catalog closes admin to editor and viewer (ADR 054 §5), so
// one row answers every check. PrincipalID equals the project id so the grant
// survives secret rotate/claim.
func NewSKProjProjectSetupAssignment(projectID string) *AuthzAssignment {
	a := &AuthzAssignment{
		ProjectID:     projectID,
		CatalogID:     SystemCatalogID,
		PrincipalType: AuthzPrincipalTypeSKProj,
		PrincipalID:   projectID,
		ObjectType:    "project",
		Relation:      ProjectRoleAdmin,
	}
	a.ApplyScope(NewProjectAssignmentScope())
	return a
}

// NewClaimTeamAssignment is the grant claim/complete writes (ADR 046 §1): the
// team principal on the seeded project.team relation at project scope, making
// the project owned by the claiming user's personal team. Grantor columns stay
// unset — the schema CHECK ties grantor_id to delegation_id, so claimed-by
// provenance is carried by the role_assignment.created audit event's actor instead.
func NewClaimTeamAssignment(projectID, teamID string) *AuthzAssignment {
	a := &AuthzAssignment{
		ProjectID:     projectID,
		CatalogID:     SystemCatalogID,
		PrincipalType: AuthzPrincipalTypeTeam,
		PrincipalID:   teamID,
		ObjectType:    "project",
		Relation:      "team",
	}
	a.ApplyScope(NewProjectAssignmentScope())
	return a
}

// HoldsTeamRole reports whether a is an unrevoked, unexpired system-catalog
// role on the team teamID (ADR 099 §1), at now.
func (a *AuthzAssignment) HoldsTeamRole(teamID, role string, now time.Time) bool {
	return a.CatalogID == SystemCatalogID && a.ObjectType == AuthzObjectTypeTeam && a.Relation == role &&
		a.ScopeKind == AuthzScopeKindTeam && a.ScopeTeamID != nil && *a.ScopeTeamID == teamID &&
		a.RevokedAt == nil && (a.ExpiresAt == nil || a.ExpiresAt.After(now))
}

// NewTeamRoleAssignment gives userID role (one of ProjectRoles) on the team
// teamID of projectID (ADR 099 §1): admin manages the team and holds admin on
// every project the team holds, editor and viewer the same one step down.
func NewTeamRoleAssignment(projectID, teamID, userID, role string) *AuthzAssignment {
	a := &AuthzAssignment{
		ProjectID:     projectID,
		CatalogID:     SystemCatalogID,
		PrincipalType: AuthzPrincipalTypeUser,
		PrincipalID:   userID,
		ObjectType:    AuthzObjectTypeTeam,
		Relation:      role,
	}
	a.ApplyScope(NewTeamAssignmentScope(teamID))
	return a
}

// NewPersonalTeamOwnerAssignment makes the user a personal team was created
// for its admin (ADR 099 §2, sign-up), so a solo developer keeps admin on
// every project the team holds.
func NewPersonalTeamOwnerAssignment(projectID, teamID, userID string) *AuthzAssignment {
	return NewTeamRoleAssignment(projectID, teamID, userID, ProjectRoleAdmin)
}

// NewTeamAdminAssignment makes userID the admin of the team teamID of
// projectID. A person who creates a team of the platform project gets it
// (ADR 101).
func NewTeamAdminAssignment(projectID, teamID, userID string) *AuthzAssignment {
	return NewTeamRoleAssignment(projectID, teamID, userID, ProjectRoleAdmin)
}

// NewPlatformAdminAssignment is the row the platform.operators configuration
// reconciles (ADR 075 §4): the user on platform.operator in the deployment's
// platform project. GrantorType config marks it as configuration's to revoke;
// grantor_id stays unset, as the schema CHECK ties it to delegation_id.
func NewPlatformAdminAssignment(platformProjectID, userID string) *AuthzAssignment {
	grantor := AuthzGrantorTypeConfig
	a := &AuthzAssignment{
		ProjectID:     platformProjectID,
		CatalogID:     SystemCatalogID,
		PrincipalType: AuthzPrincipalTypeUser,
		PrincipalID:   userID,
		ObjectType:    AuthzObjectTypePlatform,
		Relation:      AuthzRelationPlatformAdmin,
		GrantorType:   &grantor,
	}
	a.ApplyScope(NewProjectAssignmentScope())
	return a
}

// AuthzMembershipEdge is the authz projection of set membership (not lifecycle).
// The resolver expands team grants through these edges; team_memberships remains
// the roster table and is not read at check time.
type AuthzMembershipEdge struct {
	ProjectID  string
	MemberType AuthzMemberType
	MemberID   string
	SetType    AuthzSetType
	SetID      string
	CreatedAt  time.Time
}

// The roles a grant gives on a project.
const (
	ProjectRoleViewer = "viewer"
	ProjectRoleEditor = "editor"
	ProjectRoleAdmin  = "admin"
)

// ProjectRoles are the roles a grant gives on a project, weakest first. A
// stronger role includes the weaker ones.
var ProjectRoles = []string{ProjectRoleViewer, ProjectRoleEditor, ProjectRoleAdmin}

// ProjectRolesAtLeast returns the roles at least as strong as minRole, all of
// them for "", and none for a role that is not a project role.
func ProjectRolesAtLeast(minRole string) []string {
	if minRole == "" {
		return ProjectRoles
	}
	i := slices.Index(ProjectRoles, minRole)
	if i < 0 {
		return nil
	}
	return ProjectRoles[i:]
}

// ProjectMemberRecord is one person with a role on a project: their strongest
// role, and every way they hold it.
type ProjectMemberRecord struct {
	UserID string
	// HomeProjectID is the project the user lives in.
	HomeProjectID string
	// Relation is the person's strongest role on the project.
	Relation string
	// Sources are the ways the person holds Relation: owning team first, then
	// team grants, then grants to the user, each by grant id.
	Sources []ProjectMemberSourceRecord
}

// ProjectMemberField enumerates the fields a project members list orders and
// pages by.
type ProjectMemberField uint8

const (
	ProjectMemberFieldUnspecified ProjectMemberField = iota
	ProjectMemberFieldUserID
)

// ProjectMemberSourceRecord is one way a person holds a role on a project:
// through the owning team, which gives admin, a grant to a team they are an
// active member of, or a grant to them.
type ProjectMemberSourceRecord struct {
	OwningTeam bool
	// RoleAssignmentID is the role assignment; for the owning team, the role
	// held on that team (ADR 099 §1).
	RoleAssignmentID string
	// TeamID names the team, empty for a grant to the user.
	TeamID string
	// TeamName is the team's name, empty for a grant to the user.
	TeamName string
}

// AuthzMembershipEdgeKey identifies one authz_membership_edges row.
type AuthzMembershipEdgeKey struct {
	ProjectID  string
	SetType    AuthzSetType
	SetID      string
	MemberType AuthzMemberType
	MemberID   string
}

func NewUserTeamMembershipEdge(projectID, teamID, userID string) *AuthzMembershipEdge {
	return &AuthzMembershipEdge{
		ProjectID:  projectID,
		MemberType: AuthzMemberTypeUser,
		MemberID:   userID,
		SetType:    AuthzSetTypeTeam,
		SetID:      teamID,
	}
}

func NewUserTeamMembershipEdgeKey(projectID, teamID, userID string) AuthzMembershipEdgeKey {
	return AuthzMembershipEdgeKey{
		ProjectID:  projectID,
		SetType:    AuthzSetTypeTeam,
		SetID:      teamID,
		MemberType: AuthzMemberTypeUser,
		MemberID:   userID,
	}
}

// AuthzMembershipEdgeField enumerates AuthzMembershipEdge columns for filter deletes.
type AuthzMembershipEdgeField uint8

const (
	AuthzMembershipEdgeFieldUnspecified AuthzMembershipEdgeField = iota
	AuthzMembershipEdgeFieldProjectID
	AuthzMembershipEdgeFieldMemberType
	AuthzMembershipEdgeFieldMemberID
	AuthzMembershipEdgeFieldSetType
	AuthzMembershipEdgeFieldSetID
	AuthzMembershipEdgeFieldCreatedAt
)

// AuthzCheckParams is the storage-level input for a single-resource permission check.
// PrincipalHomeProjectID is the project used for membership-edge lookup (defaults to ProjectID).
//
// ConstraintTeamID, when set (sk_team_ tokens), requires the checked or listed
// object to belong to that team: users via authz_membership_edges, teams by id,
// other kinds via resource_scope_index.team_id (Check binds ResourceTeamID).
// AuthzCheckResult is one project's answer to a check asked of several
// projects at once: whether the principal holds the relation there, and
// whether a denial is a foothold (403) rather than a miss (404).
type AuthzCheckResult struct {
	Allowed  bool
	Foothold bool
}

// ResourceID is the object being checked (empty for permission-level Check /
// list materialization). ResourceTeamID is RSI.team_id for by-id Check.
type AuthzCheckParams struct {
	CatalogID              string
	ProjectID              string
	PrincipalHomeProjectID string
	PrincipalType          AuthzPrincipalType
	PrincipalID            string
	ObjectType             string
	Relation               string
	ConstraintTeamID       string
	ResourceID             string
	// ResourceTeamID is RSI.team_id for by-id Check (team-scoped grant arm).
	ResourceTeamID string
	// PlatformProjectID is the deployment's platform project (ADR 075). Set,
	// it adds the platform admin path to lists for a user homed there;
	// CheckAuthz ignores it, the resolver asks CheckPlatformAdmin instead.
	PlatformProjectID string
	// Grants, for a platform principal, is what it holds on ProjectID, as the
	// platform answered (ADR 103 §3). A check of ProjectID then reads only
	// the grants and the project's own rows, never the platform's
	// ([AuthzCheckParams.GrantSet]); nil reads the platform's rows.
	Grants *AuthzGrantSet
}

// PlatformAdminEligible reports whether the platform admin path
// (ADR 075 §3) applies at all: a platform project is configured and the
// principal is a user homed in it. Project secrets, teams and users of any
// other project never reach it.
func (p AuthzCheckParams) PlatformAdminEligible() bool {
	return p.PlatformProjectID != "" &&
		p.PrincipalType == AuthzPrincipalTypeUser &&
		p.PrincipalHomeProjectID == p.PlatformProjectID
}

// PlatformCheckParams is the platform admin question p asks.
func (p AuthzCheckParams) PlatformCheckParams() AuthzPlatformCheckParams {
	return AuthzPlatformCheckParams{
		CatalogID:         p.CatalogID,
		PlatformProjectID: p.PlatformProjectID,
		UserID:            p.PrincipalID,
		ObjectType:        p.ObjectType,
		Relation:          p.Relation,
	}
}

// AuthzPlatformCheckParams is the storage input for the platform admin path
// (ADR 075 §3): does UserID, homed and active in PlatformProjectID, hold a
// platform relation the catalog maps onto ObjectType.Relation of every object?
type AuthzPlatformCheckParams struct {
	CatalogID         string
	PlatformProjectID string
	UserID            string
	ObjectType        string
	Relation          string
}

// AuthzSessionUserParams is the storage input for a session's implied user
// tuple (ADR 094 §2): is UserID, active in ProjectID, the user of session
// SessionID there? A session's user is always homed in the session's project,
// so the question names one project.
type AuthzSessionUserParams struct {
	ProjectID string
	SessionID string
	UserID    string
}

// SessionAdminParams is the admin half of a session Check (ADR 094 §2): the
// same principal and target, asking admin on the session's project.
func (p AuthzCheckParams) SessionAdminParams() AuthzCheckParams {
	p.ObjectType = "project"
	p.Relation = ProjectRoleAdmin
	return p
}

// AuthzHomeProjectID returns home when set, otherwise projectID.
func AuthzHomeProjectID(home, projectID string) string {
	if home != "" {
		return home
	}
	return projectID
}

// HomeProjectID returns PrincipalHomeProjectID, or ProjectID when unset.
func (p AuthzCheckParams) HomeProjectID() string {
	return AuthzHomeProjectID(p.PrincipalHomeProjectID, p.ProjectID)
}

// AuthzListObjectsParams lists resource_scope_index ids the principal may see
// for one resource kind under a required catalog relation (L4 / oracle helper).
// Endpoint wiring injects an authz predicate into the resource query (ADR 033).
type AuthzListObjectsParams struct {
	AuthzCheckParams
	ResourceKind ResourceKind
}
