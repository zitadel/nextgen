package resolver

import (
	"context"
	"fmt"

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
	// adds the platform operator path, which applies only to a user homed
	// there; empty leaves it out.
	PlatformProjectID string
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
}

// outcome is one memoized Check: the decision and the path that allowed it.
type outcome struct {
	decision Decision
	path     Path
}

// Resolver evaluates checks with optional request-scoped memoization.
// Create one per request; it is not safe for concurrent use.
type Resolver struct {
	catalogID string
	memo      map[memoKey]outcome
}

// New returns a request-scoped resolver.
func New() *Resolver {
	return &Resolver{memo: make(map[memoKey]outcome)}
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
	}
	if o, ok := r.memo[key]; ok {
		return o.decision, o.path, nil
	}

	if req.ObjectType == domain.AuthzObjectTypeSession {
		o, err := r.checkSession(ctx, stmts, req)
		if err != nil {
			return DecisionUnspecified, PathNone, err
		}
		r.memo[key] = o
		return o.decision, o.path, nil
	}

	catalogID, err := r.ActiveCatalogID(ctx, stmts)
	if err != nil {
		return DecisionUnspecified, PathNone, err
	}

	params := checkParams(catalogID, req)
	// A deny of the grant check may come from a stale replica: it is asked
	// again current only when the platform operator path denies too.
	staleDeny := false
	allowed, foothold, err := stmts.CheckAuthz(domain.WithStaleDeny(ctx, &staleDeny), params)
	if err != nil {
		return DecisionUnspecified, PathNone, err
	}
	o := outcome{decision: DecisionNotFound}
	if allowed {
		o = outcome{decision: DecisionAllow, path: PathGrant}
	} else if params.PlatformOperatorEligible() {
		operator, err := stmts.CheckPlatformOperator(ctx, params.PlatformCheckParams())
		if err != nil {
			return DecisionUnspecified, PathNone, err
		}
		if operator {
			o = outcome{decision: DecisionAllow, path: PathPlatformOperator}
		}
	}
	if o.decision == DecisionNotFound && staleDeny {
		allowed, foothold, err = stmts.CheckAuthz(ctx, params)
		if err != nil {
			return DecisionUnspecified, PathNone, err
		}
		if allowed {
			o = outcome{decision: DecisionAllow, path: PathGrant}
		}
	}
	if o.decision == DecisionNotFound && foothold {
		o = outcome{decision: DecisionForbidden}
	}
	r.memo[key] = o
	return o.decision, o.path, nil
}

// CheckProjects is CheckPath for each of projectIDs, req.ProjectID ignored,
// in one statement for the grants and at most one for the platform operator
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
	if req.ResourceID != "" || req.PrincipalType == domain.AuthzPrincipalTypeSKTeam {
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
	catalogID, err := r.ActiveCatalogID(ctx, stmts)
	if err != nil {
		return nil, nil, err
	}
	params := checkParams(catalogID, req)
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
		case params.PlatformOperatorEligible():
			if !operatorAsked {
				operatorAsked = true
				operator, err = stmts.CheckPlatformOperator(ctx, params.PlatformCheckParams())
				if err != nil {
					return nil, nil, err
				}
			}
			if operator {
				decisions[i], paths[i] = DecisionAllow, PathPlatformOperator
				continue
			}
		}
		if result.Foothold {
			decisions[i] = DecisionForbidden
		}
	}
	return decisions, paths, nil
}

// PlatformOperator reports whether req's principal holds ObjectType.Relation on
// every object through the platform operator relation (ADR 075 §3), without a
// target project: listMyProjects asks it for project.viewer to decide whether
// the session user's projects are every project. ProjectID is not consulted;
// a principal that cannot hold the relation is answered without a query.
func (r *Resolver) PlatformOperator(ctx context.Context, stmts service.AuthzResolverStatements, req Request) (bool, error) {
	if err := validateQuestion(req); err != nil {
		return false, err
	}
	if !req.PlatformOperatorEligible() {
		return false, nil
	}
	catalogID, err := r.ActiveCatalogID(ctx, stmts)
	if err != nil {
		return false, err
	}
	return stmts.CheckPlatformOperator(ctx, checkParams(catalogID, req).PlatformCheckParams())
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

// PlatformOperatorEligible reports whether req's principal can hold the platform
// operator relation at all (domain.AuthzCheckParams.PlatformOperatorEligible),
// so a caller can skip the question before it has statements to ask with.
func (req Request) PlatformOperatorEligible() bool {
	return checkParams("", req).PlatformOperatorEligible()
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
	catalogID, err := r.ActiveCatalogID(ctx, stmts)
	if err != nil {
		return nil, err
	}
	return stmts.ListAuthzObjectIDs(ctx, domain.AuthzListObjectsParams{
		AuthzCheckParams: checkParams(catalogID, req.Request),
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
func (r *Resolver) CheckParams(ctx context.Context, stmts service.AuthzResolverStatements, req Request) (domain.AuthzCheckParams, error) {
	catalogID, err := r.ActiveCatalogID(ctx, stmts)
	if err != nil {
		return domain.AuthzCheckParams{}, err
	}
	return checkParams(catalogID, req), nil
}

func checkParams(catalogID string, req Request) domain.AuthzCheckParams {
	// Home vs target: HomeProjectID is the credential project; ProjectID is
	// the protected resource's project. Do not default home to target here
	// (#333 / ADR 052).
	p := domain.AuthzCheckParams{
		CatalogID:              catalogID,
		ProjectID:              req.ProjectID,
		PrincipalHomeProjectID: req.HomeProjectID,
		PrincipalType:          req.PrincipalType,
		PrincipalID:            req.PrincipalID,
		ObjectType:             req.ObjectType,
		Relation:               req.Relation,
		ResourceID:             req.ResourceID,
		ResourceTeamID:         req.ResourceTeamID,
		PlatformProjectID:      req.PlatformProjectID,
	}
	if req.PrincipalType == domain.AuthzPrincipalTypeSKTeam {
		p.ConstraintTeamID = req.TeamID
	}
	return p
}

func (r *Resolver) ActiveCatalogID(ctx context.Context, stmts service.AuthzResolverStatements) (string, error) {
	if r.catalogID != "" {
		return r.catalogID, nil
	}
	id, err := stmts.ActiveSystemCatalogID(ctx)
	if err != nil {
		return "", err
	}
	r.catalogID = id
	return id, nil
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
