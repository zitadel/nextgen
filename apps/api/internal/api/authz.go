package api

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

type authzResolverKey struct{}

// WithAuthzResolver attaches one request-scoped [resolver.Resolver] to each
// HTTP request so multiple authorization gates in the same request share
// memoized Check and PlatformAdmin decisions.
func WithAuthzResolver(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), authzResolverKey{}, resolver.New())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// resolverFromContext returns the request's shared resolver, or a fresh one
// when called outside the HTTP middleware chain (e.g. direct unit tests).
func resolverFromContext(ctx context.Context) *resolver.Resolver {
	if r, ok := ctx.Value(authzResolverKey{}).(*resolver.Resolver); ok && r != nil {
		return r
	}
	return resolver.New()
}

// The management API is gated by resolver.Check after credential → ScopeContext.
// Path-id ops resolve RSI then Check; create uses requireProjectAccess.
// Lists use requireProjectListAccess: project-wide Allow stamps a one-shot
// EXISTS skip, Forbidden attaches the predicate, NotFound 404s. Preview secrets
// (project.read only) cannot call management APIs (ADR 037).

// accessOp classifies a management operation for relation mapping and miss shaping.
type accessOp int

const (
	opRead accessOp = iota
	opWrite
	opDelete
	// opAdminRead is a read only the project's admins make: it changes
	// nothing, so a miss answers as a read does, and asks admin.
	opAdminRead
	// opAdminWrite is a write only the project's admins make, as ADR 094
	// §4's credential tier: it asks admin, and misses as a write does.
	opAdminWrite
)

// errResourceGone means path.id has no RSI row in the caller's project scope.
// Idempotent deletes map this to 204 only for credential-plane operators
// (project.write); others get readMiss. Deliberate tradeoff: operators with any
// project secret can still distinguish fabricated ids (204) from real foreign
// resources (404/403 after RSI hit). Full oracle close would require RSI miss
// → readMiss unless the principal has a foothold, at the cost of repeated-delete 204s.
var errResourceGone = errors.New("authz: resource gone")

// projectRelation is the catalog relation checked for an accessOp. Roles are
// monotonic in the seeded catalog: an admin assignment closes to editor and
// viewer, an editor one to viewer, so a stronger grant passes a weaker check.
func projectRelation(op accessOp) string {
	switch op {
	case opRead:
		return domain.ProjectRoleViewer
	case opWrite:
		return domain.ProjectRoleEditor
	case opDelete, opAdminRead, opAdminWrite:
		return domain.ProjectRoleAdmin
	default:
		return domain.ProjectRoleAdmin
	}
}

// resourceAccess is one resource's row in the management access model: the
// resource-flavored errors the gate answers with, plus the RSI kind the route
// expects for path-id ops.
type resourceAccess struct {
	// kind is the expected resource_scope_index.resource_kind for path-id ops.
	// Empty means no kind check (project-scoped create/list only).
	kind domain.ResourceKind
	// readMiss / writeMiss are anti-oracle answers when Check finds no foothold
	// (for a by-id Check, none that covers the target);
	// writeMiss also covers nonexistent projects on create/list.
	readMiss  func() domain.Error
	writeMiss func() domain.Error
	denied    func() domain.Error
	// configuration marks what a project deploys or registers: what a release
	// ships, a deployment serves, an origin admits, and an application whose
	// clients sign in to it. On the reserved platform project only its admins
	// write it (requirePlatformConfigurationAdmin).
	configuration bool
	// signsIn marks configuration that decides who signs in and how: a
	// schema, a flow, a branding, a policy, a variable, a release, an
	// identity provider and an application. On the reserved platform project
	// a person writes it only as a platform admin, since an admin there
	// who is not one could otherwise publish an identity provider and sign in
	// as a platform admin (ADR 094 §5, decided on 2026-12-02). Origins and
	// deployments, which the Console's session writes there, keep admin.
	signsIn bool
	// object, when set, is the catalog type a by-id Check names instead of
	// the resource's project, for a resource whose access differs from its
	// project's roles (ADR 094 §1): the Check asks the resource itself.
	object *objectRelations
	// orObject, when set, is a catalog type a by-id Check asks next when the
	// project's roles refuse: a role on the resource itself also opens it.
	// A team's own roles open the team (ADR 099 §1), beside the roles on the
	// project the team lives in.
	orObject *objectRelations
	// outlivesProject marks what stays readable to a platform admin once its
	// project is deleted.
	outlivesProject bool
}

// objectRelations are the relations a resource with relations of its own is
// asked by each op, on its own catalog type.
type objectRelations struct {
	objectType string
	relations  map[accessOp]string
}

// relation is what op asks of the resource; an op the resource does not name
// is a programming error, refused rather than asked of the project.
func (o *objectRelations) relation(op accessOp) (string, error) {
	relation, ok := o.relations[op]
	if !ok {
		return "", domain.ErrInternal(nil).WithMessage("authz: " + o.objectType + " names no relation for this operation")
	}
	return relation, nil
}

func (res resourceAccess) miss(op accessOp) error {
	if op == opWrite {
		return res.writeMiss()
	}
	if op == opAdminWrite {
		return res.writeMiss()
	}
	return res.readMiss()
}

var schemaAccess = resourceAccess{
	kind:          domain.ResourceKindSchema,
	readMiss:      domain.ErrJSONSchemaNotFound,
	writeMiss:     func() domain.Error { return domain.ErrJSONSchemaInvalid().WithDetails("project does not exist") },
	denied:        domain.ErrJSONSchemaPermissionDenied,
	configuration: true,
	signsIn:       true,
}

var flowDefinitionAccess = resourceAccess{
	kind:          domain.ResourceKindFlowDefinition,
	readMiss:      domain.ErrFlowDefinitionNotFound,
	writeMiss:     func() domain.Error { return domain.ErrFlowDefinitionInvalid("project does not exist", nil) },
	denied:        domain.ErrFlowDefinitionPermissionDenied,
	configuration: true,
	signsIn:       true,
}

var userAccess = resourceAccess{
	kind:      domain.ResourceKindUser,
	readMiss:  domain.ErrUserNotFound,
	writeMiss: func() domain.Error { return domain.ErrUserInvalid().WithDetails("project does not exist") },
	denied:    domain.ErrUserPermissionDenied,
}

var teamAccess = resourceAccess{
	kind:     domain.ResourceKindTeam,
	readMiss: domain.ErrTeamNotFound,
	// team.project_not_found matches the service's nonexistent-project answer.
	writeMiss: domain.ErrTeamProjectNotFound,
	denied:    domain.ErrTeamPermissionDenied,
	// A team's admin manages it, its editor changes it, its viewer reads it
	// (ADR 099 §1), as the same roles on the team's project do.
	orObject: &objectRelations{
		objectType: domain.AuthzObjectTypeTeam,
		relations: map[accessOp]string{
			opRead:       domain.ProjectRoleViewer,
			opWrite:      domain.ProjectRoleEditor,
			opDelete:     domain.ProjectRoleAdmin,
			opAdminRead:  domain.ProjectRoleAdmin,
			opAdminWrite: domain.ProjectRoleAdmin,
		},
	},
}

// sessionAccess gates session get and revoke (ADR 094 §3). A session is read
// and ended by its own user, by an admin of its project and by operators: the
// by-id Check asks session#reader or session#revoker, which the resolver
// answers from the session's row. The list asks admin on the project
// (requireSessionListAccess). Create and exchange stay on the runtime plane.
var sessionAccess = resourceAccess{
	kind:      domain.ResourceKindSession,
	readMiss:  domain.ErrSessionNotFound,
	writeMiss: domain.ErrSessionNotFound,
	denied:    domain.ErrSessionPermissionDenied,
	object: &objectRelations{
		objectType: domain.AuthzObjectTypeSession,
		relations: map[accessOp]string{
			opRead:   domain.AuthzRelationSessionReader,
			opDelete: domain.AuthzRelationSessionRevoker,
		},
	},
}

var brandingAccess = resourceAccess{
	kind:          domain.ResourceKindBranding,
	readMiss:      domain.ErrBrandingNotFound,
	writeMiss:     func() domain.Error { return domain.ErrBrandingInvalid("project does not exist", nil) },
	denied:        domain.ErrBrandingPermissionDenied,
	configuration: true,
	signsIn:       true,
}

// oauthSettingsAccess gates the OAuth settings revision read. A revision's
// own id resolves through RSI, like branding's; a release is the only writer,
// so no write path reaches writeMiss.
var oauthSettingsAccess = resourceAccess{
	kind:          domain.ResourceKindOAuthSettings,
	readMiss:      domain.ErrOAuthSettingsNotFound,
	writeMiss:     domain.ErrOAuthSettingsNotFound,
	denied:        domain.ErrOAuthSettingsPermissionDenied,
	configuration: true,
}

// policyAccess gates operation policies (ADR 066). Publish and the revision
// read are project-scoped like releases: a revision has no index row. A
// policy's own id resolves through RSI in the named project, like an IdP
// connection's, so a grant on one policy reaches it and its revisions list.
var policyAccess = resourceAccess{
	kind:     domain.ResourceKindPolicy,
	readMiss: domain.ErrPolicyNotFound,
	writeMiss: func() domain.Error {
		return domain.ErrPolicyInvalid(nil, nil).WithMessage("policy: invalid: project does not exist")
	},
	denied:        domain.ErrPolicyPermissionDenied,
	configuration: true,
	signsIn:       true,
}

// variableAccess gates the project's variables and secrets (ADR 062). Like
// grants and events, a variable has no minted id and no resource_scope_index
// row — it is addressed by name under the project_id the request carries — so
// every op is project-scoped and there is no kind to check.
var variableAccess = resourceAccess{
	readMiss:      domain.ErrVariableNotFound,
	writeMiss:     domain.ErrVariableNotFound,
	denied:        domain.ErrVariablePermissionDenied,
	configuration: true,
	signsIn:       true,
}

// releaseAccess gates the project's release snapshots (ADR 035, #531).
// Create and get are project-scoped: both carry a project_id and the get
// filters its lookup by it, so no route resolves a path id through RSI and the
// kind is only used to narrow a partial-access list.
var releaseAccess = resourceAccess{
	kind:          domain.ResourceKindRelease,
	readMiss:      domain.ErrReleaseNotFound,
	writeMiss:     domain.ErrReleaseProjectNotFound,
	denied:        domain.ErrReleasePermissionDenied,
	configuration: true,
	signsIn:       true,
}

// idpAccess guards the project's identity provider connections (#1003). Every
// route carries a project_id. The two connection-id reads (get and the
// revision list) resolve the path id through RSI in that project, so a grant
// on one connection reaches it. Create, query and the single revision read
// stay project-scoped: revisions have no RSI row. On the query the kind
// narrows a partial-access list.
var idpAccess = resourceAccess{
	kind:          domain.ResourceKindIDPConnection,
	readMiss:      domain.ErrIDPConnectionNotFound,
	writeMiss:     domain.ErrIDPConnectionNotFound,
	denied:        domain.ErrIDPConnectionPermissionDenied,
	configuration: true,
	signsIn:       true,
}

// applicationAccess guards the project's registered applications. Create is
// project-scoped; the get resolves the path id through RSI in the project.
var applicationAccess = resourceAccess{
	kind:          domain.ResourceKindApplication,
	readMiss:      domain.ErrApplicationNotFound,
	writeMiss:     domain.ErrApplicationNotFound,
	denied:        domain.ErrApplicationPermissionDenied,
	configuration: true,
	signsIn:       true,
}

// deploymentAccess gates the record of what runs where (ADR 035, #532).
// Same shape as releaseAccess: create and get are project-scoped — both carry
// a project_id and the get filters its lookup by it — so no route resolves a
// path id through RSI and the kind is only used to narrow a partial-access
// list.
var deploymentAccess = resourceAccess{
	kind:          domain.ResourceKindDeployment,
	readMiss:      domain.ErrDeploymentNotFound,
	writeMiss:     domain.ErrEnvironmentProjectNotFound,
	denied:        domain.ErrDeploymentPermissionDenied,
	configuration: true,
}

// originAccess gates add/remove of project origin patterns. Origins have no
// minted id and no RSI row — they are addressed by pattern under the
// project_id the request carries — so every op is project-scoped.
var originAccess = resourceAccess{
	readMiss:      domain.ErrOriginNotFound,
	writeMiss:     domain.ErrOriginNotFound,
	denied:        domain.ErrOriginPermissionDenied,
	configuration: true,
}

// domainAccess gates a project's custom domains, which name the project they
// are read under and have no RSI row, as origins.
var domainAccess = resourceAccess{
	readMiss:      domain.ErrProjectDomainNotFound,
	writeMiss:     domain.ErrProjectDomainNotFound,
	denied:        domain.ErrProjectDomainPermissionDenied,
	configuration: true,
}

// eventsAccess gates the operator audit stream (ADR 049). List/get are
// project-scoped (no RSI kind); credential ceiling is project.write like other
// management resources until #420 mints a fine-grained events relation.
var eventsAccess = resourceAccess{
	readMiss:        domain.ErrEventNotFound,
	writeMiss:       domain.ErrEventNotFound,
	denied:          domain.ErrEventPermissionDenied,
	outlivesProject: true,
}

// roleAssignmentAccess gates create/get/query/revoke. Role assignments are not in resource_scope_index;
// every op takes project_id from the query (same as events).
var roleAssignmentAccess = resourceAccess{
	readMiss:  domain.ErrRoleAssignmentNotFound,
	writeMiss: domain.ErrRoleAssignmentNotFound,
	denied:    domain.ErrRoleAssignmentPermissionDenied,
}

// delegationAccess gates the delegation operations, all of them for the
// project's admins. Delegations are not in resource_scope_index; every op
// takes project_id from the query, as grants do.
var delegationAccess = resourceAccess{
	readMiss:  domain.ErrDelegationNotFound,
	writeMiss: domain.ErrDelegationNotFound,
	denied:    domain.ErrDelegationPermissionDenied,
}

// invitationAccess gates invitation admin ops. Invitations are not in
// resource_scope_index; every op takes project_id from the query (same as grants).
var invitationAccess = resourceAccess{
	readMiss:  domain.ErrInvitationNotFound,
	writeMiss: domain.ErrInvitationNotFound,
	denied:    domain.ErrInvitationPermissionDenied,
}

var projectAccess = resourceAccess{
	kind:      domain.ResourceKindProject,
	readMiss:  domain.ErrProjectNotFound,
	writeMiss: domain.ErrProjectNotFound,
	denied:    domain.ErrProjectPermissionDenied,
}

// resourceAccessStmts is the statement surface requireResourceAccess needs.
type resourceAccessStmts interface {
	service.AuthzResolverStatements
	service.ResourceScopeStatements
}

// requireResourceAccess resolves path.id via resource_scope_index (project-scoped
// when the credential carries project_id), then runs the project-scoped Check.
// RSI miss on read/write → resource 404; on delete → errResourceGone for
// operators (handlers map to 204), else readMiss. Returns project_id for DAL calls.
func (h *Handler) requireResourceAccess(ctx context.Context, resourceID string, res resourceAccess, op accessOp) (projectID string, err error) {
	return h.requireResourceAccessInProject(ctx, "", resourceID, res, op)
}

// requireResourceAccessInProject is requireResourceAccess for ids that are unique only
// within a project (schemas): projectHint, when set, names the project to
// resolve the id in instead of the credential's own. A schema id under one of
// the built-in bases is looked up under every base the namespace knows,
// because the index holds the row's own spelling only.
func (h *Handler) requireResourceAccessInProject(ctx context.Context, projectHint, resourceID string, res resourceAccess, op accessOp) (projectID string, err error) {
	if h == nil || h.pool == nil {
		return "", domain.ErrInternal(errors.New("authz statements not configured"))
	}
	ids := []string{resourceID}
	if res.kind == domain.ResourceKindSchema {
		ids = h.builtinBases.Equivalents(resourceID)
	}
	return requireResourceAccessAmong(ctx, h.pool.Statements(), projectHint, ids, res, op)
}

// lookupResourceScope finds the project a path id lives in. A project-bound
// credential (secret) searches its own project; a user principal (a Console
// session) is looked up across projects, because it manages projects other
// than the one it signed in to (#1300 §3) — the Check that follows runs
// against the resource's own project, so being found is not being allowed.
// projectHint, when set, names the project a session searches instead; a
// project secret ignores it and stays in its own project, so its containment
// never rests on the Check alone. An id that is unique only per project (a
// schema's `$id`) and matches in several projects resolves in the session's
// own project, or not at all.
//
// A path that names a project (/projects/{project_id}/...) holds every
// lookup to it: an id of any other project is not found there.
func lookupResourceScope(ctx context.Context, stmts resourceAccessStmts, projectHint, resourceID string, res resourceAccess) (*domain.ResourceScope, error) {
	if pathProject, ok := PathProject(ctx); ok {
		if secretOffPath(ctx, pathProject) {
			return nil, new(database.NoRowFoundError)
		}
		scope, err := lookupResourceScopeIn(ctx, stmts, pathProject, resourceID, res)
		if err != nil {
			return nil, err
		}
		if scope.ProjectID != pathProject {
			return nil, new(database.NoRowFoundError)
		}
		return scope, nil
	}
	return lookupResourceScopeIn(ctx, stmts, projectHint, resourceID, res)
}

// secretOffPath reports a credential that is no person's (a project secret)
// on a path naming another project than its own. The security handler refuses
// it first (auth.project_mismatch); a lookup never reads past it either.
func secretOffPath(ctx context.Context, pathProject string) bool {
	cred, _ := GetScopeContext(ctx)
	return cred.PrincipalType != domain.AuthzPrincipalTypeUser && cred.ProjectID != pathProject
}

func lookupResourceScopeIn(ctx context.Context, stmts resourceAccessStmts, projectHint, resourceID string, res resourceAccess) (*domain.ResourceScope, error) {
	cred, _ := GetScopeContext(ctx)
	if _, onPath := PathProject(ctx); cred.PrincipalType != domain.AuthzPrincipalTypeUser && !onPath {
		projectHint = ""
	}
	if res.kind != "" && projectHint == "" && cred.PrincipalType == domain.AuthzPrincipalTypeUser {
		scope, err := stmts.GetResourceScope(ctx, res.kind, resourceID)
		if !errors.Is(err, new(database.MultipleRowsFoundError)) {
			return scope, err
		}
		projectHint = cred.ProjectID
	}
	if res.kind != "" {
		home := projectHint
		if home == "" {
			home = cred.ProjectID
		}
		if home != "" {
			return stmts.LookupResourceScopeInProject(ctx, res.kind, home, resourceID)
		}
	}
	return stmts.GetResourceScope(ctx, res.kind, resourceID)
}

func requireResourceAccess(ctx context.Context, stmts resourceAccessStmts, projectHint, resourceID string, res resourceAccess, op accessOp) (string, error) {
	return requireResourceAccessAmong(ctx, stmts, projectHint, []string{resourceID}, res, op)
}

// requireResourceAccessAmong is requireResourceAccess for a resource that may
// be indexed under any of several ids (a built-in schema's `$id` under each
// of its bases): the first id with an index row is the resource; the first
// id names it in a miss.
func requireResourceAccessAmong(ctx context.Context, stmts resourceAccessStmts, projectHint string, ids []string, res resourceAccess, op accessOp) (string, error) {
	resourceID := ids[0]
	var scope *domain.ResourceScope
	var err error
	for _, id := range ids {
		scope, err = lookupResourceScope(ctx, stmts, projectHint, id, res)
		if err == nil || !errors.Is(err, new(database.NoRowFoundError)) {
			break
		}
	}
	if err != nil {
		if errors.Is(err, new(database.NoRowFoundError)) {
			if op == opDelete {
				cred, ok := GetScopeContext(ctx)
				if ok && hasOperatorProjectWrite(cred.Scope) {
					// Idempotent 204 only when the id is gone everywhere. Foreign
					// presence (any other project) must not 204 — readMiss matches
					// Check NotFound for a foreign sk_proj.
					searched := cred.ProjectID
					if pathProject, onPath := PathProject(ctx); onPath {
						if secretOffPath(ctx, pathProject) {
							return "", res.readMiss()
						}
						searched = pathProject
					}
					elsewhere, xerr := stmts.ExistsResourceScopeElsewhere(ctx, res.kind, resourceID, searched)
					if xerr != nil {
						return "", domain.ErrInternal(xerr).WithMessage("resource scope lookup failed")
					}
					if elsewhere {
						return "", res.readMiss()
					}
					return "", errResourceGone
				}
				return "", res.readMiss()
			}
			// Flat-by-id: unknown path id is always the resource 404 shape.
			return "", res.readMiss()
		}
		return "", domain.ErrInternal(err).WithMessage("resource scope lookup failed")
	}
	if res.kind != "" && scope.ResourceKind != res.kind {
		// Wrong kind for this route: same anti-oracle shape as unknown id.
		return "", res.readMiss()
	}
	if projectHint != "" && scope.ProjectID != projectHint {
		// A project secret looks its own project up whatever the hint says
		// (lookupResourceScope); a route scoped to the project the caller
		// named must still not answer from another one.
		return "", res.readMiss()
	}
	if err := requireProjectAccessAfterRSI(ctx, stmts, scope, res, op); err != nil {
		return "", err
	}
	return scope.ProjectID, nil
}

// requireProjectAccess gates a management operation via resolver.Check when
// project_id is already known (create, project by-id, or after RSI).
// Management lists use requireProjectListAccess, unless their statement has
// no resource-scope predicate (previews): those use this gate project-wide.
// DecisionNotFound → resource not-found / invalid-project shapes (404).
// DecisionForbidden → permission_denied (403).
func (h *Handler) requireProjectAccess(ctx context.Context, projectID string, res resourceAccess, op accessOp) error {
	if h == nil || h.pool == nil {
		return domain.ErrInternal(errors.New("authz statements not configured"))
	}
	if err := requireProjectAccess(ctx, h.pool.Statements(), projectID, res, op); err != nil {
		return err
	}
	return h.requirePlatformConfigurationAdmin(ctx, projectID, res, op)
}

// requirePlatformConfigurationAdmin holds a write to the configuration of the
// reserved platform project to that project's admins (Console ADR 0004 §1).
// The project holds who may use the platform, never an application's end
// users: each of its users can be granted any project and can claim, so what
// signs someone in to it (an origin, a deployment, a schema, an application) is
// for the people who own the platform to change. A platform admin is one
// of them (root ADR 075); an editor of the platform project is not.
//
// It asks the admin relation only after the operation's own check allowed
// the caller, so the answers to anyone else are unchanged, and an editor's
// refusal reads as a missing permission. A deployment's platform project is
// always the reserved one (PlatformConfig.Validate); only tests give it a
// minted id, and the gate then asks nothing more. The server's own start-up
// deploy (bootstrap/platform) calls the services, not this gate.
func (h *Handler) requirePlatformConfigurationAdmin(ctx context.Context, projectID string, res resourceAccess, op accessOp) error {
	// A read asks nothing more, and a removal already asked for admin.
	if !res.configuration || op != opWrite {
		return nil
	}
	if reserved := domain.ReservedPlatformProjectID(h.platformProjectID); reserved == "" || projectID != reserved {
		return nil
	}
	err := requireProjectAccess(ctx, h.pool.Statements(), projectID, res, opDelete)
	if denied := res.denied(); errors.Is(err, denied) {
		return denied.WithMessage(denied.Message + ": the platform project's configuration is written with its admin role")
	}
	if err != nil || !res.signsIn {
		return err
	}
	return h.requirePlatformAdminForSignIn(ctx, res)
}

// requirePlatformAdminForSignIn holds a person's write to the platform
// project's sign-in configuration (resourceAccess.signsIn) to platform
// admins. The platform project's admins are exactly the platform admins
// (ADR 099 §3), so this only says so in the refusal. A credential that is no
// person keeps the admin check above; the platform project mints no secret
// (ADR 053 §9).
func (h *Handler) requirePlatformAdminForSignIn(ctx context.Context, res resourceAccess) error {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType != domain.AuthzPrincipalTypeUser {
		return nil
	}
	operator, err := h.platformAdmin(ctx, scope)
	if err != nil {
		return err
	}
	if !operator {
		denied := res.denied()
		return denied.WithMessage(denied.Message + ": the platform project's sign-in configuration is written by platform admins" + platformAdminsHint)
	}
	// ADR 098 §3 puts this write in the own-session class; it stays open to
	// a platform admin's token until the Console writes the sign-in
	// configuration, as decided for step 3b.
	return nil
}

func requireProjectAccess(ctx context.Context, stmts service.AuthzResolverStatements, projectID string, res resourceAccess, op accessOp) error {
	return requireProjectAccessMapped(ctx, stmts, projectID, res, op, nil)
}

// requireProjectAccessAfterRSI is requireProjectAccess for by-id ops after an
// RSI hit: DecisionNotFound always uses readMiss (not writeMiss) so PATCH routes
// do not leak existence via mismatched codes. Team-/resource-scoped grants may
// Allow when RSI.team_id / path id match the grant (authz.md scoped Allow).
// requireTargetAccess is requireProjectAccessAfterRSI for an id that has no
// RSI row (a miss on a by-id read): the Check names it as the target, so the
// foothold that turns a denial into 403 must cover it, as for a real row.
func (h *Handler) requireTargetAccess(ctx context.Context, projectID, resourceID string, res resourceAccess, op accessOp) error {
	if h == nil || h.pool == nil {
		return domain.ErrInternal(errors.New("authz statements not configured"))
	}
	return requireProjectAccessAfterRSI(ctx, h.pool.Statements(), domain.NewResourceScope(res.kind, projectID, resourceID), res, op)
}

func requireProjectAccessAfterRSI(ctx context.Context, stmts service.AuthzResolverStatements, rsi *domain.ResourceScope, res resourceAccess, op accessOp) error {
	return requireProjectAccessMapped(ctx, stmts, rsi.ProjectID, res, op, rsi)
}

func requireProjectAccessMapped(ctx context.Context, stmts service.AuthzResolverStatements, projectID string, res resourceAccess, op accessOp, rsi *domain.ResourceScope) error {
	dec, err := checkAccess(ctx, resolverFromContext(ctx), stmts, projectID, res, op, rsi)
	if err != nil {
		return mapCeilingError(err, res, op, rsi)
	}
	if rsi != nil {
		return mapAuthzDecisionAfterRSI(dec, res)
	}
	return mapAuthzDecision(dec, res, op)
}

var (
	errAuthzNoScope       = errors.New("authz: missing credential scope")
	errAuthzPreviewDenied = errors.New("authz: preview credential denied")
)

func mapCeilingError(err error, res resourceAccess, op accessOp, rsi *domain.ResourceScope) error {
	switch {
	case errors.Is(err, errAuthzNoScope):
		if rsi != nil {
			return res.readMiss()
		}
		return res.miss(op)
	case errors.Is(err, errAuthzPreviewDenied):
		return res.denied()
	default:
		return err
	}
}

// ProjectRoleCheck is the invitation service's check of a user's strongest
// role on a project (ADR 086): the inviter must still hold admin, and a
// redeemer who holds any role is already a member. It asks the resolver, so
// every path to the project counts, platform admins included. It reads
// through the caller's transaction, so it resolves the user's home itself.
func ProjectRoleCheck(platformProjectID string) service.ProjectRoleCheck {
	return func(ctx context.Context, stmts service.AllStatements, projectID, userID string) (string, error) {
		home, err := stmts.GetResourceScope(ctx, domain.ResourceKindUser, userID)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return "", nil
			}
			return "", err
		}
		role, err := resolver.New().StrongestProjectRole(ctx, stmts, resolver.Request{
			PrincipalType:     domain.AuthzPrincipalTypeUser,
			PrincipalID:       userID,
			ProjectID:         projectID,
			HomeProjectID:     home.ProjectID,
			PlatformProjectID: platformProjectID,
		})
		if err != nil {
			return "", domain.ErrInternal(err).WithMessage("authz permission check failed")
		}
		return role, nil
	}
}

func projectCheckRequest(scope ScopeContext, projectID string, op accessOp, rsi *domain.ResourceScope) resolver.Request {
	req := resolver.Request{
		PrincipalType: scope.PrincipalType,
		PrincipalID:   scope.PrincipalID,
		ProjectID:     projectID,
		HomeProjectID: scope.ProjectID,
		ObjectType:    "project",
		Relation:      projectRelation(op),
		TeamID:        scope.TeamID,
		// Set only for a session homed in the platform project (ADR 075).
		PlatformProjectID: scope.PlatformProjectID,
	}
	if rsi != nil {
		req.ResourceID = rsi.ResourceID
		if rsi.TeamID != nil {
			req.ResourceTeamID = *rsi.TeamID
		}
	}
	return req
}

// checkProjectAccess runs the credential ceiling then resolver.Check.
// Ceiling failures are errAuthzNoScope / errAuthzPreviewDenied; Check
// failures are already domain.ErrInternal.
func checkProjectAccess(ctx context.Context, r *resolver.Resolver, stmts service.AuthzResolverStatements, projectID string, op accessOp, rsi *domain.ResourceScope) (resolver.Decision, error) {
	var projectRoles resourceAccess // no relations of its own: the project role op implies
	return checkAccess(ctx, r, stmts, projectID, projectRoles, op, rsi)
}

// checkAccess is checkProjectAccess for res: a by-id Check of a resource with
// relations of its own (resourceAccess.object) asks that relation of the
// resource, anything else the project role op implies.
func checkAccess(ctx context.Context, r *resolver.Resolver, stmts service.AuthzResolverStatements, projectID string, res resourceAccess, op accessOp, rsi *domain.ResourceScope) (resolver.Decision, error) {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType == "" || scope.PrincipalID == "" {
		return resolver.DecisionUnspecified, errAuthzNoScope
	}
	if err := credentialCeiling(scope, projectID); err != nil {
		return resolver.DecisionUnspecified, err
	}
	req := projectCheckRequest(scope, projectID, op, rsi)
	if res.object != nil && rsi != nil {
		relation, err := res.object.relation(op)
		if err != nil {
			return resolver.DecisionUnspecified, err
		}
		req.ObjectType, req.Relation = res.object.objectType, relation
	}
	dec, path, err := r.CheckPath(ctx, stmts, req)
	if err != nil {
		return resolver.DecisionUnspecified, domain.ErrInternal(err).WithMessage("authz permission check failed")
	}
	// Only users hold a team's roles (ADR 099 §1).
	if dec != resolver.DecisionAllow && res.orObject != nil && rsi != nil && scope.PrincipalType == domain.AuthzPrincipalTypeUser {
		relation, err := res.orObject.relation(op)
		if err != nil {
			return resolver.DecisionUnspecified, err
		}
		req.ObjectType, req.Relation = res.orObject.objectType, relation
		objectDec, objectPath, err := r.CheckPath(ctx, stmts, req)
		if err != nil {
			return resolver.DecisionUnspecified, domain.ErrInternal(err).WithMessage("authz permission check failed")
		}
		if objectDec == resolver.DecisionAllow {
			dec, path = objectDec, objectPath
		}
	}
	if path == resolver.PathPlatformAdmin {
		// Every other path is a role on the project, which its deletion ended.
		if !res.outlivesProject {
			deleted, err := stmts.IsProjectDeleted(ctx, projectID)
			if err != nil {
				return resolver.DecisionUnspecified, domain.ErrInternal(err).WithMessage("authz permission check failed")
			}
			if deleted {
				return resolver.DecisionNotFound, nil
			}
		}
		markPlatformAdmin(ctx, scope)
	}
	// A caller answered NotFound is not told that the project exists, so the
	// event does not say so either. Forbidden is named too: a list goes on
	// from it to what the caller does reach.
	if dec != resolver.DecisionNotFound && projectID != scope.ProjectID {
		if pathProject, ok := PathProject(ctx); ok && pathProject == projectID {
			audit.MarkTargetProject(ctx, projectID)
		}
	}
	return dec, nil
}

// markPlatformAdmin records on the request's events that the platform
// operator relation, not a grant on the project, authorized it (ADR 075 §5).
func markPlatformAdmin(ctx context.Context, scope ScopeContext) {
	audit.MarkAuthorization(ctx, domain.EventAuthorizationMetadata{
		Path:               resolver.PathPlatformAdmin.String(),
		ActorHomeProjectID: scope.ProjectID,
	})
}

// platformAdmin reports whether the credential is a platform admin (ADR
// 099 §1; the operator of ADR 075 §3), who administers every project. The
// writes ADR 099 §1 keeps admin-only ask this, so a platform editor or viewer
// is no operator.
func (h *Handler) platformAdmin(ctx context.Context, scope ScopeContext) (bool, error) {
	return h.platformAdminWith(ctx, resolverFromContext(ctx), scope)
}

// platformAdminWith is platformAdmin asking through r, so a caller that
// checks projects next reads the active catalog once.
func (h *Handler) platformAdminWith(ctx context.Context, r *resolver.Resolver, scope ScopeContext) (bool, error) {
	return h.platformRole(ctx, r, scope, domain.ProjectRoleAdmin)
}

// platformReader reports whether the credential reads every project through
// a platform role (platform viewer or more, ADR 099 §1): the question
// listMyProjects, search and the events read ask without a target project.
func (h *Handler) platformReader(ctx context.Context, r *resolver.Resolver, scope ScopeContext) (bool, error) {
	return h.platformRole(ctx, r, scope, domain.ProjectRoleViewer)
}

// platformRole reports whether the credential holds relation on every project
// through the platform.
func (h *Handler) platformRole(ctx context.Context, r *resolver.Resolver, scope ScopeContext, relation string) (bool, error) {
	req := resolver.Request{
		PrincipalType:     scope.PrincipalType,
		PrincipalID:       scope.PrincipalID,
		HomeProjectID:     scope.ProjectID,
		PlatformProjectID: scope.PlatformProjectID,
		ObjectType:        "project",
		Relation:          relation,
	}
	// Before the statements are needed: most sessions cannot be operators.
	if !req.PlatformAdminEligible() {
		return false, nil
	}
	if h == nil || h.pool == nil {
		return false, domain.ErrInternal(errors.New("authz statements not configured"))
	}
	ok, err := r.PlatformAdmin(ctx, h.pool.Statements(), req)
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("authz permission check failed")
	}
	return ok, nil
}

// credentialCeiling is the pre-resolver gate on the credential plane.
// Empty home fails closed. Users skip the secret write ceiling; secrets
// still need project.write (ADR 053 §5).
func credentialCeiling(scope ScopeContext, targetProjectID string) error {
	if scope.ProjectID == "" {
		return errAuthzNoScope
	}
	if scope.PrincipalType == domain.AuthzPrincipalTypeUser {
		return nil
	}
	if hasOperatorProjectWrite(scope.Scope) {
		return nil
	}
	if scope.ProjectID != targetProjectID {
		return errAuthzNoScope
	}
	return errAuthzPreviewDenied
}

// hasOperatorProjectWrite is the credential-plane ceiling: only the full
// project secret (project.write) may call management APIs. Preview
// (project.read only) is browser-plane (ADR 037).
func hasOperatorProjectWrite(granted []string) bool {
	return slices.Contains(granted, "project.write")
}

func hasGranularOrOperator(ctx context.Context, scope string) bool {
	sc, ok := GetScopeContext(ctx)
	return ok && scopeGranted(sc.Scope, scope)
}

// scopeGranted reports whether a credential's granted scopes carry scope:
// it is among them, or the credential is the full project secret.
func scopeGranted(granted []string, scope string) bool {
	return slices.Contains(granted, scope) || hasOperatorProjectWrite(granted)
}

// requireExpandScope gates an ADR 059 expand that reads a related resource.
// The operator project.write fallback is interim until #420 mints granular
// scopes. WithMessage keeps the sentinel code so errors.Is still matches.
func requireExpandScope(ctx context.Context, scope string, denied func() domain.Error, msg string) error {
	if hasGranularOrOperator(ctx, scope) {
		return nil
	}
	return denied().WithMessage(msg)
}

// expandScopes names, for each expand the API declares, the scope of the
// resource it reads beside the operation's own, keyed by the expand's schema
// and value. A person's grants may waive that scope for their Console
// session; a token issued for them still needs it, since its scopes are a
// ceiling their grants do not lift (ADR 092 §8). A test holds the keys to the
// spec's expands, so a new expand names its scope here.
var expandScopes = map[string]string{
	"deployment-expand/release":          "release.read",
	"flow-definition-expand/user_schema": "schema.read",
	"role-assignment-expand/principal":   "user.read",
	"invitation-expand/inviter":          "user.read",
	"schema-expand/in_use":               "user.read",
	"user-expand/lifecycle_owner_team":   "team.read",
	"user-expand/teams":                  "team_membership.read",
}

// requireExpandCeiling refuses an expand to a token issued for a person
// without the scope of what the expand reads ([expandScopes]). It is no
// check of what the person may read: the expand's own check still runs.
func requireExpandCeiling(ctx context.Context, schema, value string) error {
	scope, known := expandScopes[schema+"/"+value]
	if !known {
		if withinCeiling(ctx, "") {
			return nil
		}
		return domain.ErrAuthScopeInsufficient().WithMessage("The token cannot use expand=" + value + ": no scope covers it yet.")
	}
	if withinCeiling(ctx, scope) {
		return nil
	}
	return domain.ErrAuthScopeInsufficient().WithMessage("The token was not issued with the scope " + scope + ", which expand=" + value + " needs.")
}

// withinCeiling reports whether the credential may use scope at all. Only a
// token issued for a person has a ceiling ([ScopeContext.Ceiling]): it may
// use the scopes it was issued with and no other. Every other credential is
// not limited here.
func withinCeiling(ctx context.Context, scope string) bool {
	sc, ok := GetScopeContext(ctx)
	return !ok || !sc.Limited || slices.Contains(sc.Ceiling, scope)
}

// userReadsProject reports whether the credential is a user principal (the
// Console session) with read on the whole of projectID, which stands in for the
// team_membership.read / team.read scopes such a principal never mints. The
// system catalog has no finer read permission than the project viewer role
// (ADR 054 §5). Operations with no list check whose decision they can use ask
// the resolver through requireMembershipReadIn.
func (h *Handler) userReadsProject(ctx context.Context, projectID string) (bool, error) {
	sc, ok := GetScopeContext(ctx)
	if !ok || sc.PrincipalType != domain.AuthzPrincipalTypeUser {
		return false, nil
	}
	if h == nil || h.pool == nil {
		return false, domain.ErrInternal(errors.New("authz statements not configured"))
	}
	dec, err := checkProjectAccess(ctx, resolverFromContext(ctx), h.pool.Statements(), projectID, opRead, nil)
	if err != nil {
		return false, err
	}
	return dec == resolver.DecisionAllow, nil
}

// requireMembershipReadIn gates a membership read of a user in projectID that
// has no list check to lean on (GET /users/{id}?team_id=, GET /users/{id}/teams):
// by scope for a project secret, by project-wide read for a session.
func (h *Handler) requireMembershipReadIn(ctx context.Context, projectID string) error {
	reads, err := h.userReadsProject(ctx, projectID)
	if err != nil {
		return err
	}
	return requireMembershipReadUnless(ctx, reads)
}

// requireMembershipReadUnless is requireMembershipRead, waived when the caller
// is a session with read on the whole project (the list check's project-wide
// decision on POST /users/query, or requireMembershipReadIn).
func requireMembershipReadUnless(ctx context.Context, sessionReadsProject bool) error {
	// The waiver is for what the person may read. A token of theirs still
	// needs the scope: its ceiling is not lifted by their grants.
	if sessionReadsProject && withinCeiling(ctx, "team_membership.read") {
		return nil
	}
	return requireMembershipRead(ctx)
}

func requireMembershipRead(ctx context.Context) error {
	return requireExpandScope(ctx, "team_membership.read", domain.ErrUserPermissionDenied,
		"reading a user's team memberships requires team_membership.read")
}

func requireTeamRead(ctx context.Context) error {
	return requireExpandScope(ctx, "team.read", domain.ErrUserPermissionDenied,
		"expanding a user's lifecycle owner team requires team.read")
}

func requireReleaseRead(ctx context.Context) error {
	return requireExpandScope(ctx, "release.read", domain.ErrDeploymentPermissionDenied,
		"expanding a deployment's release requires release.read")
}

func mapAuthzDecision(dec resolver.Decision, res resourceAccess, op accessOp) error {
	switch dec {
	case resolver.DecisionAllow:
		return nil
	case resolver.DecisionForbidden:
		return res.denied()
	case resolver.DecisionNotFound, resolver.DecisionUnspecified:
		return res.miss(op)
	default:
		return res.miss(op)
	}
}

// requireProjectListAccess gates a management list and attaches the list
// context: Allow stamps a one-shot EXISTS skip (consumed by the next
// compileList / ListUsers); Forbidden attaches the EXISTS predicate via
// the same Resolver used for Check; NotFound 404s. The bool reports whether
// the access is project-wide (Allow) rather than partial (a foothold narrowed
// by the filter).
func (h *Handler) requireProjectListAccess(ctx context.Context, projectID string, res resourceAccess, kind domain.ResourceKind) (context.Context, bool, error) {
	if h == nil || h.pool == nil {
		return ctx, false, domain.ErrInternal(errors.New("authz statements not configured"))
	}
	return requireProjectListAccess(ctx, h.pool.Statements(), projectID, res, kind)
}

func requireProjectListAccess(ctx context.Context, stmts service.AuthzResolverStatements, projectID string, res resourceAccess, kind domain.ResourceKind) (context.Context, bool, error) {
	gate, err := decideProjectListGate(ctx, stmts, projectID, res)
	if err != nil {
		return ctx, false, err
	}
	return gate.listContext(ctx, kind), gate.allow, nil
}

// projectListGate is what the caller may read of one project's lists, decided
// once: every list, or the rows the caller's narrower grants reach. A search
// across several types reads each type's list behind the one decision.
type projectListGate struct {
	projectID string
	allow     bool
	// params narrow each list to the caller's grants when allow is false.
	params domain.AuthzCheckParams
}

// decideProjectListGate asks whether the caller may read projectID's lists,
// answering a project they cannot reach with res's miss.
func decideProjectListGate(ctx context.Context, stmts service.AuthzResolverStatements, projectID string, res resourceAccess) (projectListGate, error) {
	gate := projectListGate{projectID: projectID}
	r := resolverFromContext(ctx)
	dec, err := checkProjectAccess(ctx, r, stmts, projectID, opRead, nil)
	if err != nil {
		return gate, mapCeilingError(err, res, opRead, nil)
	}
	switch dec {
	case resolver.DecisionAllow:
		gate.allow = true
		return gate, nil
	case resolver.DecisionForbidden:
		gate.params, err = authzListFilterParams(ctx, r, projectID, opRead)
		return gate, err
	default:
		return gate, res.miss(opRead)
	}
}

// listContext marks ctx for one list read of kind behind the gate.
func (g projectListGate) listContext(ctx context.Context, kind domain.ResourceKind) context.Context {
	if g.allow {
		return service.WithAuthzListSkipOnce(ctx)
	}
	return service.WithAuthzListFilter(ctx, service.AuthzListFilter{
		AuthzCheckParams: g.params,
		ResourceKind:     kind,
	})
}

// mapAuthzDecisionAfterRSI maps Check results after RSI already located the
// resource. NotFound/Unspecified always use readMiss so write ops do not
// advertise a different code than reads.
func mapAuthzDecisionAfterRSI(dec resolver.Decision, res resourceAccess) error {
	switch dec {
	case resolver.DecisionAllow:
		return nil
	case resolver.DecisionForbidden:
		return res.denied()
	case resolver.DecisionNotFound, resolver.DecisionUnspecified:
		return res.readMiss()
	default:
		return res.readMiss()
	}
}

// withAuthzListFilter attaches the EXISTS list predicate using the same
// CheckParams builder as resolver.Check (including ConstraintTeamID).
func withAuthzListFilter(ctx context.Context, r *resolver.Resolver, stmts service.AuthzResolverStatements, projectID string, kind domain.ResourceKind, op accessOp) (context.Context, error) {
	params, err := authzListFilterParams(ctx, r, projectID, op)
	if err != nil {
		return ctx, err
	}
	return service.WithAuthzListFilter(ctx, service.AuthzListFilter{
		AuthzCheckParams: params,
		ResourceKind:     kind,
	}), nil
}

// authzListFilterParams are the check parameters a list filter narrows a
// project's rows to the caller's grants with.
func authzListFilterParams(ctx context.Context, r *resolver.Resolver, projectID string, op accessOp) (domain.AuthzCheckParams, error) {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType == "" || scope.PrincipalID == "" {
		return domain.AuthzCheckParams{}, domain.ErrInternal(nil).WithMessage("authz list filter requires credential scope")
	}
	return r.CheckParams(projectCheckRequest(scope, projectID, op, nil)), nil
}

// requireTeamDelete gates deactivateTeam via the team's RSI. Unknown teams are
// gone (204) for operators. Check denials (including foreign foothold misses)
// stay permission_denied for the historical deactivateTeam contract. Internal
// errors pass through unwrapped so operators see 500, not a false 403.
func (h *Handler) requireTeamDelete(ctx context.Context, teamID string) (projectID string, err error) {
	projectID, err = h.requireResourceAccess(ctx, teamID, teamAccess, opDelete)
	if err != nil {
		if errors.Is(err, errResourceGone) {
			return "", err
		}
		if errors.Is(err, domain.ErrInternal(nil)) {
			return "", err
		}
		return "", domain.ErrTeamPermissionDenied().WithParent(err)
	}
	return projectID, nil
}

// requireTeamMembershipChange gates adding a member to a team, or removing
// one, which ends what the membership conferred (ADR 094 §7, #3470): the
// team's admin, an admin of the team's project, or a platform admin
// (requireTeamAdmin, ADR 099 §2). On a team of the platform project that
// holds a project only its admins and platform admins do, and the membership
// must not confer more than the caller holds (requireTeamHeld).
func (h *Handler) requireTeamMembershipChange(ctx context.Context, teamID string) (projectID string, err error) {
	projectID, err = h.requireTeamAdmin(ctx, teamID)
	if err != nil {
		return "", err
	}
	if !h.platformHomed(projectID) {
		// A team of any other project is its home project's (cover.go).
		return projectID, nil
	}
	held, owned, err := teamHoldings(ctx, h.pool.Statements(), teamID)
	if err != nil {
		return "", err
	}
	if err := h.requireTeamHeld(ctx, teamAccess, projectID, teamID, held, owned); err != nil {
		return "", err
	}
	return projectID, nil
}

// requireTeamAdmin asks admin (opDelete) on the team's project or on the team
// itself for adding or removing a team member: a membership in a team with an
// admin grant carries admin, so an editor could raise its own role.
// An unknown team is a 404 here, not the idempotent 204 of deactivateTeam.
func (h *Handler) requireTeamAdmin(ctx context.Context, teamID string) (projectID string, err error) {
	projectID, err = h.requireResourceAccess(ctx, teamID, teamAccess, opDelete)
	if errors.Is(err, errResourceGone) {
		return "", domain.ErrTeamNotFound()
	}
	return projectID, err
}
