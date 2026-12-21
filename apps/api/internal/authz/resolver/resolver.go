package resolver

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// Request is the public Check input. The active system catalog is resolved
// internally; callers must not supply a catalog id.
type Request struct {
	PrincipalType domain.AuthzPrincipalType
	PrincipalID   string
	ProjectID     string
	ObjectType    string
	Relation      string
	// TeamID is required for sk_team_ principals (token team). Copied to
	// AuthzCheckParams.ConstraintTeamID so SQL can constrain the object.
	TeamID string
	// ResourceID is the object being checked (user id, team id, path id).
	// Optional for permission-level Check of non-team-bound types; required for
	// sk_team checks of team-bound object types so the compensating team
	// constraint cannot be skipped. Also used for resource-scoped grant arms.
	// Empty ResourceID does not skip the grant Check — it only skips the extra
	// "object is in the token team" AND — so omission would look like a
	// create-style Check. Missing id is an error, not Allow.
	ResourceID string
	// ResourceTeamID is RSI.team_id after a by-id lookup (team-scoped grant arm).
	ResourceTeamID string
	// HomeProjectID is the credential's home project for membership-edge
	// lookup (#333 / ADR 052). Empty stays empty — CheckParams does not
	// default it to ProjectID (the target). SQL still falls back via
	// AuthzCheckParams.HomeProjectID() when unset.
	HomeProjectID string
	// PlatformProjectID is the deployment's platform project (ADR 075). It
	// adds the platform admin path, which applies only to a user homed
	// there; empty leaves it out.
	PlatformProjectID string
	// Grants is what a platform principal holds on a project, as the
	// platform answered (ADR 103 §3). A check of that project answers from
	// it and the project's own rows, and reads none of the platform's: the
	// principal's status, team memberships and team roles, the holding team,
	// the platform admin path. A check of any other project ignores it.
	Grants *domain.AuthzGrantSet
}

// ListRequest is the public ListObjects input (L4 / oracle helper).
type ListRequest struct {
	Request
	ResourceKind domain.ResourceKind
}

// memoKey is the request-scoped Check cache key. A struct key avoids
// delimiter aliasing that string joins can introduce.
type memoKey struct {
	PrincipalType     domain.AuthzPrincipalType
	PrincipalID       string
	ProjectID         string
	ObjectType        string
	Relation          string
	TeamID            string
	ResourceID        string
	ResourceTeamID    string
	HomeProjectID     string
	PlatformProjectID string
	Grants            *domain.AuthzGrantSet
}

// platformAdminKey is the request-scoped cache key for platform operator
// decisions, which do not depend on the target project.
type platformAdminKey struct {
	PlatformProjectID string
	UserID            string
	ObjectType        string
	Relation          string
}

// outcome is one memoized Check: the decision and the path that allowed it.
type outcome struct {
	decision Decision
	path     Path
}

// Resolver evaluates checks with request-scoped memoization.
// Create one per request; it is safe for concurrent use within a request.
type Resolver struct {
	mu         sync.Mutex
	memo       map[memoKey]outcome
	platformOp map[platformAdminKey]bool
}

// New returns a request-scoped resolver.
func New() *Resolver {
	return &Resolver{
		memo:       make(map[memoKey]outcome),
		platformOp: make(map[platformAdminKey]bool),
	}
}

func (r *Resolver) getMemo(key memoKey) (outcome, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.memo[key]
	return o, ok
}

func (r *Resolver) setMemo(key memoKey, o outcome) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.memo[key] = o
}

func (r *Resolver) getPlatformAdmin(key platformAdminKey) (bool, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ok, found := r.platformOp[key]
	return ok, found
}

func (r *Resolver) setPlatformAdmin(key platformAdminKey, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.platformOp[key] = ok
}

// Check returns Allow / NotFound / Forbidden for one permission check.
//
// For sk_team_ principals, permissions outside the flat allowlist short-circuit
// to DecisionNotFound without a foothold lookup (intentional masking; HTTP will
// map like other NotFound). Allowed permissions still use storage Allow /
// Forbidden / NotFound as usual.
func (r *Resolver) Check(ctx context.Context, stmts service.AuthzResolverStatements, req Request) (Decision, error) {
	d, _, err := r.CheckPath(ctx, stmts, req)
	return d, err
}

// CheckPath is Check that also reports the path that allowed (ADR 053 §8).
//
// The protected project's grants answer first. Only when they do not allow,
// and req names a user homed in the platform project, does the platform
// operator path get a say (ADR 075 §3). It allows outright: an operator
// administers every project, so it never turns a denial into a foothold.
func (r *Resolver) CheckPath(ctx context.Context, stmts service.AuthzResolverStatements, req Request) (Decision, Path, error) {
	if err := validateCheckRequest(req); err != nil {
		return DecisionUnspecified, PathNone, err
	}
	if err := requireSKTeamTeamBoundResourceID(req); err != nil {
		return DecisionUnspecified, PathNone, err
	}
	if req.PrincipalType == domain.AuthzPrincipalTypeSKTeam &&
		!skTeamPermissionAllowed(PermissionName(req.ObjectType, req.Relation)) {
		return DecisionNotFound, PathNone, nil
	}

	key := memoKey{
		PrincipalType:     req.PrincipalType,
		PrincipalID:       req.PrincipalID,
		ProjectID:         req.ProjectID,
		ObjectType:        req.ObjectType,
		Relation:          req.Relation,
		TeamID:            req.TeamID,
		ResourceID:        req.ResourceID,
		ResourceTeamID:    req.ResourceTeamID,
		HomeProjectID:     req.HomeProjectID,
		PlatformProjectID: req.PlatformProjectID,
		Grants:            req.Grants,
	}
	if o, ok := r.getMemo(key); ok {
		return o.decision, o.path, nil
	}

	if req.ObjectType == domain.AuthzObjectTypeSession {
		o, err := r.checkSession(ctx, stmts, req)
		if err != nil {
			return DecisionUnspecified, PathNone, err
		}
		r.setMemo(key, o)
		return o.decision, o.path, nil
	}

	params := checkParams(req)
	if params.GrantSet() != nil {
		o, err := checkGrants(ctx, stmts, params)
		if err != nil {
			return DecisionUnspecified, PathNone, err
		}
		r.setMemo(key, o)
		return o.decision, o.path, nil
	}
	eligible := params.PlatformAdminEligible()
	var (
		pk            platformAdminKey
		operatorVal   bool
		operatorKnown bool
	)
	if eligible {
		pk = platformAdminKey{
			PlatformProjectID: params.PlatformProjectID,
			UserID:            params.PrincipalID,
			ObjectType:        params.ObjectType,
			Relation:          params.Relation,
		}
		operatorVal, operatorKnown = r.getPlatformAdmin(pk)
		if operatorKnown {
			// Already decided for this request; omit the platform operator CTE
			// arm from CheckAuthz so SQL checks only the target project's grants.
			params.PlatformProjectID = ""
		}
	}

	allowed, foothold, platformOp, err := stmts.CheckAuthz(ctx, params)
	if err != nil {
		return DecisionUnspecified, PathNone, err
	}
	o := outcome{decision: DecisionNotFound}
	if allowed {
		o = outcome{decision: DecisionAllow, path: PathGrant}
	} else if eligible {
		if !operatorKnown {
			operatorVal = platformOp
			r.setPlatformAdmin(pk, platformOp)
		}
		if operatorVal {
			o = outcome{decision: DecisionAllow, path: PathPlatformAdmin}
		}
	}
	if o.decision == DecisionNotFound && foothold {
		o = outcome{decision: DecisionForbidden}
	}
	r.setMemo(key, o)
	return o.decision, o.path, nil
}

// CheckProjects is CheckPath for each of projectIDs, req.ProjectID ignored,
// in one statement for the grants and at most one for the platform admin
// path, which does not depend on the project. Decisions and paths follow
// projectIDs' order. It answers the questions CheckPath answers without a
// target resource; a check naming one (ResourceID) goes through CheckPath.
func (r *Resolver) CheckProjects(ctx context.Context, stmts service.AuthzResolverStatements, req Request, projectIDs []string) ([]Decision, []Path, error) {
	decisions := make([]Decision, len(projectIDs))
	paths := make([]Path, len(projectIDs))
	if len(projectIDs) == 0 {
		return decisions, paths, nil
	}
	if req.ObjectType == domain.AuthzObjectTypeSession && req.ResourceID == "" {
		return nil, nil, fmt.Errorf("resolver: session id is required")
	}
	if req.ResourceID != "" || req.PrincipalType == domain.AuthzPrincipalTypeSKTeam || req.Grants != nil {
		// A grant set's project is checked alone, for the path that allows
		// it; it is one project of the request's (its path's), so the others
		// still share a statement.
		if req.Grants != nil && req.ResourceID == "" && req.PrincipalType != domain.AuthzPrincipalTypeSKTeam {
			return r.checkProjectsWithGrants(ctx, stmts, req, projectIDs)
		}
		for i, projectID := range projectIDs {
			one := req
			one.ProjectID = projectID
			d, p, err := r.CheckPath(ctx, stmts, one)
			if err != nil {
				return nil, nil, err
			}
			decisions[i], paths[i] = d, p
		}
		return decisions, paths, nil
	}
	req.ProjectID = projectIDs[0]
	if err := validateCheckRequest(req); err != nil {
		return nil, nil, err
	}
	params := checkParams(req)
	results, err := stmts.CheckAuthzProjects(ctx, params, projectIDs)
	if err != nil {
		return nil, nil, err
	}
	operatorAsked, operator := false, false
	for i, result := range results {
		decisions[i] = DecisionNotFound
		switch {
		case result.Allowed:
			decisions[i], paths[i] = DecisionAllow, PathGrant
			continue
		case params.PlatformAdminEligible():
			if !operatorAsked {
				operatorAsked = true
				operator, err = r.PlatformAdmin(ctx, stmts, req)
				if err != nil {
					return nil, nil, err
				}
			}
			if operator {
				decisions[i], paths[i] = DecisionAllow, PathPlatformAdmin
				continue
			}
		}
		if result.Foothold {
			decisions[i] = DecisionForbidden
		}
	}
	return decisions, paths, nil
}

// checkProjectsWithGrants is CheckProjects for a request carrying a grant
// set: the grant set's project through CheckPath, every other one in one
// statement as without it.
func (r *Resolver) checkProjectsWithGrants(ctx context.Context, stmts service.AuthzResolverStatements, req Request, projectIDs []string) ([]Decision, []Path, error) {
	decisions := make([]Decision, len(projectIDs))
	paths := make([]Path, len(projectIDs))
	var rest []string
	var restAt []int
	for i, projectID := range projectIDs {
		if projectID != req.Grants.ProjectID {
			rest = append(rest, projectID)
			restAt = append(restAt, i)
			continue
		}
		one := req
		one.ProjectID = projectID
		d, p, err := r.CheckPath(ctx, stmts, one)
		if err != nil {
			return nil, nil, err
		}
		decisions[i], paths[i] = d, p
	}
	if len(rest) == 0 {
		return decisions, paths, nil
	}
	others := req
	others.Grants = nil
	d, p, err := r.CheckProjects(ctx, stmts, others, rest)
	if err != nil {
		return nil, nil, err
	}
	for j, i := range restAt {
		decisions[i], paths[i] = d[j], p[j]
	}
	return decisions, paths, nil
}

// checkGrants answers a check from its grant set (ADR 103 §3): the
// project-scoped closure over the live grants, the path the strongest one
// that allows takes (a path on the project before the platform admin path,
// ADR 075 §3), and the foothold the grants give. An inactive principal
// holds nothing, as without a grant set.
func checkGrants(ctx context.Context, stmts service.AuthzResolverStatements, params domain.AuthzCheckParams) (outcome, error) {
	set := params.GrantSet()
	if !set.Active {
		return outcome{decision: DecisionNotFound}, nil
	}
	grantPath, err := stmts.CheckAuthzGrants(ctx, params)
	if err != nil {
		return outcome{}, err
	}
	if grantPath != "" {
		return outcome{decision: DecisionAllow, path: PathOfGrant(grantPath)}, nil
	}
	if params.GrantFoothold(set.Live(time.Now())) {
		return outcome{decision: DecisionForbidden}, nil
	}
	return outcome{decision: DecisionNotFound}, nil
}

// PlatformAdmin reports whether req's principal holds ObjectType.Relation on
// every object through the platform admin role (ADR 075 §3), without a
// target project: listMyProjects asks it for project.viewer to decide whether
// the session user's projects are every project. ProjectID is not consulted;
// a principal that cannot hold the relation is answered without a query.
func (r *Resolver) PlatformAdmin(ctx context.Context, stmts service.AuthzResolverStatements, req Request) (bool, error) {
	if err := validateQuestion(req); err != nil {
		return false, err
	}
	if !req.PlatformAdminEligible() {
		return false, nil
	}
	p := checkParams(req).PlatformCheckParams()
	pk := platformAdminKey{
		PlatformProjectID: p.PlatformProjectID,
		UserID:            p.UserID,
		ObjectType:        p.ObjectType,
		Relation:          p.Relation,
	}
	if ok, found := r.getPlatformAdmin(pk); found {
		return ok, nil
	}
	ok, err := stmts.CheckPlatformAdmin(ctx, p)
	if err != nil {
		return false, err
	}
	r.setPlatformAdmin(pk, ok)
	return ok, nil
}

// StrongestProjectRole returns the strongest of domain.ProjectRoles req's
// principal holds on req.ProjectID by any path, or "" for none; it sets
// ObjectType and Relation itself. Roles are additive, so it asks weakest first
// and stops at the first miss: a principal without access costs one check.
func (r *Resolver) StrongestProjectRole(ctx context.Context, stmts service.AuthzResolverStatements, req Request) (string, error) {
	req.ObjectType = "project"
	held := ""
	for _, role := range domain.ProjectRoles {
		req.Relation = role
		d, err := r.Check(ctx, stmts, req)
		if err != nil {
			return "", err
		}
		if d != DecisionAllow {
			break
		}
		held = role
	}
	return held, nil
}

// PlatformAdminEligible reports whether req's principal can hold the platform
// operator relation at all (domain.AuthzCheckParams.PlatformAdminEligible),
// so a caller can skip the question before it has statements to ask with.
func (req Request) PlatformAdminEligible() bool {
	return checkParams(req).PlatformAdminEligible()
}

// ListObjects returns resource_scope_index ids of ResourceKind the principal may see.
func (r *Resolver) ListObjects(ctx context.Context, stmts service.AuthzResolverStatements, req ListRequest) ([]string, error) {
	if err := validateCheckRequest(req.Request); err != nil {
		return nil, err
	}
	if req.ResourceKind == "" {
		return nil, fmt.Errorf("resolver: resource kind is required")
	}
	if req.ObjectType == domain.AuthzObjectTypeSession {
		// ADR 094 §2: a session's relations have no list predicate. A list of
		// a project's sessions asks admin on the project instead.
		return nil, fmt.Errorf("resolver: session relations cannot be listed")
	}
	if req.PrincipalType == domain.AuthzPrincipalTypeSKTeam &&
		!skTeamPermissionAllowed(PermissionName(req.ObjectType, req.Relation)) {
		return []string{}, nil
	}
	return stmts.ListAuthzObjectIDs(ctx, domain.AuthzListObjectsParams{
		AuthzCheckParams: checkParams(req.Request),
		ResourceKind:     req.ResourceKind,
	})
}

// CheckParams is the storage Check/List payload for req, including
// ConstraintTeamID for sk_team principals. HTTP list filters must use this
// so EXISTS SQL matches Check.
//
// CheckParams does not apply the sk_team allowlist short-circuit that Check
// uses. sk_team Checks of project.viewer are DecisionNotFound, so HTTP lists
// never take the Forbidden / filter branch for those principals. ConstraintTeamID
// plumbing stays so a future allowlisted project relation still constrains SQL.
func (r *Resolver) CheckParams(req Request) domain.AuthzCheckParams {
	return checkParams(req)
}

// checkParams leaves CatalogID empty: the storage SQL then reads the active
// system catalog in the same statement as the check, so a request costs no
// separate catalog round trip.
func checkParams(req Request) domain.AuthzCheckParams {
	// Home vs target: HomeProjectID is the credential project; ProjectID is
	// the protected resource's project. Do not default home to target here
	// (#333 / ADR 052).
	p := domain.AuthzCheckParams{
		ProjectID:              req.ProjectID,
		PrincipalHomeProjectID: req.HomeProjectID,
		PrincipalType:          req.PrincipalType,
		PrincipalID:            req.PrincipalID,
		ObjectType:             req.ObjectType,
		Relation:               req.Relation,
		ResourceID:             req.ResourceID,
		ResourceTeamID:         req.ResourceTeamID,
		PlatformProjectID:      req.PlatformProjectID,
		Grants:                 req.Grants,
	}
	if req.PrincipalType == domain.AuthzPrincipalTypeSKTeam {
		p.ConstraintTeamID = req.TeamID
	}
	return p
}

func validateCheckRequest(req Request) error {
	if err := validateQuestion(req); err != nil {
		return err
	}
	switch {
	case req.ProjectID == "":
		return fmt.Errorf("resolver: project id is required")
	case req.PrincipalType == domain.AuthzPrincipalTypeSKTeam && req.TeamID == "":
		return fmt.Errorf("resolver: team id is required for sk_team")
	default:
		return nil
	}
}

// validateQuestion checks what every question needs, with or without a target
// project: who asks, and for which relation.
func validateQuestion(req Request) error {
	switch {
	case req.PrincipalType == "":
		return fmt.Errorf("resolver: principal type is required")
	case req.PrincipalID == "":
		return fmt.Errorf("resolver: principal id is required")
	case req.ObjectType == "":
		return fmt.Errorf("resolver: object type is required")
	case req.Relation == "":
		return fmt.Errorf("resolver: relation is required")
	default:
		return nil
	}
}

func requireSKTeamTeamBoundResourceID(req Request) error {
	if req.PrincipalType == domain.AuthzPrincipalTypeSKTeam &&
		domain.TeamBoundObjectType(req.ObjectType) &&
		req.ResourceID == "" {
		return fmt.Errorf("resolver: resource id is required for sk_team team-bound checks")
	}
	return nil
}
