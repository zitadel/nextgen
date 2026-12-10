package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

var allowedGrantRelations = map[string]struct{}{
	domain.ProjectRoleViewer: {},
	domain.ProjectRoleEditor: {},
	domain.ProjectRoleAdmin:  {},
}

// isManagedGrant is the class this HTTP API may Get or Revoke: the system
// catalog, principal type user or team, and either a role on the project
// (object_type project, project scope, relation in {viewer, editor, admin})
// or approver on one of its APIs (object_type api, resource scope naming the
// API's identifier). Create already writes those tuples.
// Other authz_assignments rows (project-secret setup, owning-team / claim,
// app-group catalog bindings, and team/resource-scoped system rows) live in
// the same table and must 404 here so a project secret cannot self-lockout,
// transfer ownership, or revoke an assignment this API would mislabel as project.
func isManagedGrant(a *domain.AuthzAssignment) bool {
	if a.CatalogID != domain.SystemCatalogID {
		return false
	}
	switch a.PrincipalType {
	case domain.AuthzPrincipalTypeUser, domain.AuthzPrincipalTypeTeam:
	default:
		return false
	}
	if isApproverGrant(a) {
		return true
	}
	if a.ScopeKind != domain.AuthzScopeKindProject || a.ObjectType != "project" {
		return false
	}
	_, ok := allowedGrantRelations[a.Relation]
	return ok
}

// isApproverGrant is approver on one of the project's APIs. Its principals
// live in the project itself, not in the platform project: they are the
// people who sign in to the project's own applications.
func isApproverGrant(a *domain.AuthzAssignment) bool {
	return a.ObjectType == domain.AuthzObjectTypeAPI &&
		a.Relation == domain.AuthzRelationAPIApprover &&
		a.ScopeKind == domain.AuthzScopeKindResource &&
		a.ScopeResourceID != nil && *a.ScopeResourceID != ""
}

// GrantAPI is the API identifier an approver grant names, empty for a role
// on the project.
func GrantAPI(a *domain.AuthzAssignment) string {
	if !isApproverGrant(a) {
		return ""
	}
	return *a.ScopeResourceID
}

type GrantService struct {
	v2Pool            *DB
	refs              UserRefResolver
	platformProjectID string
}

func NewGrantService(v2Pool *DB, refs UserRefResolver, platformProjectID string) *GrantService {
	return &GrantService{
		v2Pool:            v2Pool,
		refs:              refs,
		platformProjectID: platformProjectID,
	}
}

type CreateGrantInput struct {
	ProjectID string
	Relation  string
	// API is the identifier of the API an approver grant names. It is set
	// exactly when Relation is approver.
	API          string
	ExpiresAt    *time.Time
	UserID       string
	Identifier   string
	TeamID       string
	TeamName     string
	CallerUserID string
}

func (s *GrantService) Create(ctx context.Context, input CreateGrantInput) (_ *Grant, err error) {
	ctx, end := startSpan(ctx, "GrantService.Create")
	defer end(&err)

	input.UserID = strings.TrimSpace(input.UserID)
	input.Identifier = strings.TrimSpace(input.Identifier)
	input.TeamID = strings.TrimSpace(input.TeamID)
	input.TeamName = strings.TrimSpace(input.TeamName)
	input.API = strings.TrimSpace(input.API)
	input.CallerUserID = strings.TrimSpace(input.CallerUserID)
	if err := validateCreateGrant(input); err != nil {
		return nil, err
	}
	// An unclaimed project has no owner who may share it (ADR 053 §2, ADR 054 §4 amendments).
	// The platform project granting on itself and servers without a platform project are unaffected.
	claimed, err := projectIsClaimedOrExempt(ctx, s.v2Pool.Statements(), s.platformProjectID, input.ProjectID)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, domain.ErrGrantProjectUnclaimed()
	}
	if input.Identifier != "" {
		return s.createByIdentifier(ctx, input)
	}
	return s.createByResolvedLocator(ctx, input)
}

// createByIdentifier returns a nil Grant on every successful outcome: the
// handler turns that into a bodiless 202, so a hit, a duplicate, a miss and an
// ambiguous lookup are one response.
func (s *GrantService) createByIdentifier(ctx context.Context, input CreateGrantInput) (*Grant, error) {
	userID, err := s.resolveUserByIdentifier(ctx, s.v2Pool.Statements(), s.principalHome(input), input.Identifier)
	if err != nil {
		// Swallowed rather than returned as grant.principal_not_found: the
		// identifier path answers 202 with no body on every outcome, so neither
		// the status nor the body can tell a caller whether the address matched.
		if errors.Is(err, errIdentifierUnresolved) {
			return nil, nil
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to create grant")
	}
	if input.CallerUserID != "" && input.CallerUserID == userID {
		return nil, domain.ErrGrantInvalid().WithMessage("you cannot grant access to yourself")
	}
	if err := s.commitGrant(ctx, input, domain.AuthzPrincipalTypeUser, userID); err != nil &&
		!errors.Is(err, domain.ErrGrantAlreadyExists()) {
		return nil, err
	}
	return nil, nil
}

func (s *GrantService) createByResolvedLocator(ctx context.Context, input CreateGrantInput) (*Grant, error) {
	var created *domain.AuthzAssignment
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		principalType, principalID, err := s.resolveLocator(ctx, tx.Statements(), input)
		if err != nil {
			return err
		}
		if principalType == domain.AuthzPrincipalTypeUser && input.CallerUserID != "" && principalID == input.CallerUserID {
			return domain.ErrGrantInvalid().WithMessage("you cannot grant access to yourself")
		}
		asgn, err := s.writeGrant(ctx, tx.Statements(), input, principalType, principalID)
		if err != nil {
			return err
		}
		created = asgn
		return nil
	})
	if err != nil {
		return nil, mapGrantWriteError(err)
	}
	return idOnlyGrant(created), nil
}

func (s *GrantService) commitGrant(ctx context.Context, input CreateGrantInput, principalType domain.AuthzPrincipalType, principalID string) error {
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		_, err := s.writeGrant(ctx, tx.Statements(), input, principalType, principalID)
		return err
	})
	if err != nil {
		return mapGrantWriteError(err)
	}
	return nil
}

func (s *GrantService) writeGrant(ctx context.Context, stmts AllStatements, input CreateGrantInput, principalType domain.AuthzPrincipalType, principalID string) (*domain.AuthzAssignment, error) {
	// Waits out an accept's read-then-write in WriteUserGrant, which holds
	// this lock, so the two never race on the unique binding.
	if err := stmts.LockProject(ctx, input.ProjectID); err != nil {
		return nil, err
	}
	asgn := &domain.AuthzAssignment{
		ProjectID:     input.ProjectID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: principalType,
		PrincipalID:   principalID,
		ObjectType:    "project",
		Relation:      input.Relation,
		ExpiresAt:     input.ExpiresAt,
	}
	asgn.ApplyScope(domain.NewProjectAssignmentScope())
	if input.Relation == domain.AuthzRelationAPIApprover {
		asgn.ObjectType = domain.AuthzObjectTypeAPI
		asgn.ApplyScope(domain.NewResourceAssignmentScope(input.API))
	}
	if err := stmts.CreateAuthzAssignment(ctx, asgn); err != nil {
		return nil, err
	}
	if err := emitManagedGrant(ctx, stmts, domain.EventTypeAuthzGranted, asgn, domain.AuthzGrantedPayload{
		PrincipalType: asgn.PrincipalType.String(),
		PrincipalID:   asgn.PrincipalID,
		Relation:      asgn.Relation,
		API:           GrantAPI(asgn),
	}); err != nil {
		return nil, err
	}
	return asgn, nil
}

// WriteUserGrant gives userID relation on the project inside the caller's
// transaction, for invitation acceptance (ADR 086 §4), which has refused a
// user with any access already. A leftover grant of the same relation, which
// for such a user can only be expired, is revoked first: it still holds the
// unique binding, and a unique violation would abort a Postgres transaction.
func (s *GrantService) WriteUserGrant(ctx context.Context, stmts AllStatements, projectID, userID, relation string) (err error) {
	ctx, end := startSpan(ctx, "GrantService.WriteUserGrant")
	defer end(&err)

	if _, ok := allowedGrantRelations[relation]; !ok {
		return domain.ErrGrantInvalid().WithDetails("relation must be viewer, editor, or admin")
	}
	// The same active, platform-homed principal check as Create.
	home, err := s.resolvePrincipalHome(ctx, stmts, s.platformProjectID, domain.AuthzPrincipalTypeUser, userID)
	if err != nil {
		return err
	}
	if err := s.loadPrincipal(ctx, stmts, home, domain.AuthzPrincipalTypeUser, userID); err != nil {
		return err
	}
	// Every assignment the user holds on the project, expired ones included.
	held, err := stmts.ListAuthzAssignments(ctx, projectID, domain.AuthzPrincipalTypeUser, userID, false)
	if err != nil {
		return err
	}
	// Any unrevoked managed, direct grant of the same relation holds the unique
	// binding the write targets, so clear it first, without comparing expiry to
	// this clock: the refusal compared it to the database's. Delegated rows sit
	// outside that binding.
	for _, asgn := range held {
		if !isManagedGrant(asgn) || asgn.DelegationID != nil || asgn.Relation != relation {
			continue
		}
		if err := revokeManagedGrant(ctx, stmts, projectID, asgn); err != nil {
			return err
		}
	}
	// No active grant left: write a permanent one and emit authz.granted.
	_, err = s.writeGrant(ctx, stmts, CreateGrantInput{ProjectID: projectID, Relation: relation}, domain.AuthzPrincipalTypeUser, userID)
	return err
}

func mapGrantWriteError(err error) error {
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		return domain.ErrGrantAlreadyExists().WithParent(err)
	}
	if _, ok := errors.AsType[*database.ForeignKeyError](err); ok {
		return domain.ErrGrantInvalid().WithParent(err)
	}
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	return domain.ErrInternal(err).WithMessage("failed to create grant")
}

// Get returns one managed grant. includePrincipal is expand=principal, which
// principalRead must allow for the principal's home project.
func (s *GrantService) Get(ctx context.Context, projectID, id string, includePrincipal bool, principalRead PrincipalReadCheck) (_ *Grant, err error) {
	ctx, end := startSpan(ctx, "GrantService.Get")
	defer end(&err)

	asgn, err := s.v2Pool.Statements().GetAuthzAssignment(ctx, projectID, id)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrGrantNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get grant")
	}
	if asgn.RevokedAt != nil || !isManagedGrant(asgn) {
		return nil, domain.ErrGrantNotFound()
	}
	grants, err := s.hydrate(ctx, includePrincipal, principalRead, asgn)
	if err != nil {
		return nil, err
	}
	return grants[0], nil
}

func (s *GrantService) Revoke(ctx context.Context, projectID, id string) (err error) {
	ctx, end := startSpan(ctx, "GrantService.Revoke")
	defer end(&err)

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		asgn, err := tx.Statements().GetAuthzAssignment(ctx, projectID, id)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrGrantNotFound()
			}
			return err
		}
		if asgn.RevokedAt != nil || !isManagedGrant(asgn) {
			return domain.ErrGrantNotFound()
		}
		if err := tx.Statements().RevokeAuthzAssignment(ctx, projectID, id); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrGrantNotFound()
			}
			return err
		}
		return emitManagedGrant(ctx, tx.Statements(), domain.EventTypeAuthzRevoked, asgn, domain.AuthzRevokedPayload{
			PrincipalType: asgn.PrincipalType.String(),
			PrincipalID:   asgn.PrincipalID,
			Relation:      asgn.Relation,
			API:           GrantAPI(asgn),
		})
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to revoke grant")
	}
	return nil
}

func validateCreateGrant(input CreateGrantInput) error {
	n := 0
	if input.UserID != "" {
		n++
	}
	if input.Identifier != "" {
		n++
	}
	if input.TeamID != "" {
		n++
	}
	if input.TeamName != "" {
		n++
	}
	if n != 1 {
		return domain.ErrGrantInvalid().WithDetails("exactly one of user.user_id, user.identifier, team.team_id, or team.name is required")
	}
	if input.UserID != "" && !domain.PrefixUser.Matches(input.UserID) {
		return domain.ErrGrantInvalid().WithDetails("user_id must use the user_ prefix")
	}
	if input.TeamID != "" && !domain.PrefixTeam.Matches(input.TeamID) {
		return domain.ErrGrantInvalid().WithDetails("team_id must use the team_ prefix")
	}
	if input.Relation == domain.AuthzRelationAPIApprover {
		if err := validateGrantAPI(input.API); err != nil {
			return err
		}
	} else {
		if _, ok := allowedGrantRelations[input.Relation]; !ok {
			return domain.ErrGrantInvalid().WithDetails("relation must be viewer, editor, admin, or approver")
		}
		if input.API != "" {
			return domain.ErrGrantInvalid().WithDetails("api is only allowed with relation approver")
		}
	}
	if input.ExpiresAt != nil && !input.ExpiresAt.After(time.Now()) {
		return domain.ErrGrantInvalid().WithDetails("expires_at must be in the future")
	}
	return nil
}

// maxGrantAPILength bounds an approver grant's API identifier, the same bound
// as an OAuth resource indicator Zitadel keeps.
const maxGrantAPILength = 2048

// validateGrantAPI checks the shape of an approver grant's API identifier: an
// absolute URI (RFC 8707 resource indicator) without a fragment. Whether an
// application of the project declares it is not checked: a grant may name an
// API before the application that serves it exists, and holds nothing until
// a decision names that API.
func validateGrantAPI(identifier string) error {
	if identifier == "" {
		return domain.ErrGrantInvalid().WithDetails("api is required with relation approver")
	}
	if len(identifier) > maxGrantAPILength {
		return domain.ErrGrantInvalid().WithDetails("api is too long")
	}
	u, err := url.Parse(identifier)
	if err != nil || !u.IsAbs() || u.Fragment != "" || strings.ContainsAny(identifier, " \t\r\n") {
		return domain.ErrGrantInvalid().WithDetails("api must be an absolute URI without a fragment")
	}
	return nil
}

// principalHome is where a grant's principal lives: the project itself for
// an approver grant, else the platform project when one is pinned.
func (s *GrantService) principalHome(input CreateGrantInput) string {
	if input.Relation == domain.AuthzRelationAPIApprover {
		return input.ProjectID
	}
	return s.locatorHome(input.ProjectID)
}

func (s *GrantService) locatorHome(grantProjectID string) string {
	if s.platformProjectID != "" {
		return s.platformProjectID
	}
	return grantProjectID
}

func (s *GrantService) resolveLocator(ctx context.Context, stmts AllStatements, input CreateGrantInput) (domain.AuthzPrincipalType, string, error) {
	home := s.principalHome(input)
	// An id may name a principal of any project when no platform project is
	// pinned; an approver must still live in the project itself.
	idHome := s.platformProjectID
	if input.Relation == domain.AuthzRelationAPIApprover {
		idHome = input.ProjectID
	}
	switch {
	case input.UserID != "":
		return s.resolveByID(ctx, stmts, idHome, domain.AuthzPrincipalTypeUser, input.UserID)
	case input.Identifier != "":
		id, err := s.resolveUserByIdentifier(ctx, stmts, home, input.Identifier)
		if err != nil {
			return "", "", err
		}
		return domain.AuthzPrincipalTypeUser, id, nil
	case input.TeamID != "":
		return s.resolveByID(ctx, stmts, idHome, domain.AuthzPrincipalTypeTeam, input.TeamID)
	case input.TeamName != "":
		id, err := s.resolveTeamByName(ctx, stmts, home, input.TeamName)
		if err != nil {
			return "", "", err
		}
		return domain.AuthzPrincipalTypeTeam, id, nil
	default:
		return "", "", domain.ErrGrantInvalid().WithDetails("exactly one of user.user_id, user.identifier, team.team_id, or team.name is required")
	}
}

func (s *GrantService) resolveByID(ctx context.Context, stmts AllStatements, wantHome string, principalType domain.AuthzPrincipalType, id string) (domain.AuthzPrincipalType, string, error) {
	home, err := s.resolvePrincipalHome(ctx, stmts, wantHome, principalType, id)
	if err != nil {
		return "", "", err
	}
	if err := s.loadPrincipal(ctx, stmts, home, principalType, id); err != nil {
		return "", "", err
	}
	return principalType, id, nil
}

// resolveUserByIdentifier resolves a grant's identifier locator. Only active
// users can be granted by identifier.
func (s *GrantService) resolveUserByIdentifier(ctx context.Context, stmts AllStatements, home, identifier string) (string, error) {
	user, err := resolveDesignatedUser(ctx, stmts, home, identifier, true, "grant")
	if err != nil {
		return "", err
	}
	return user.ID, nil
}

func (s *GrantService) resolveTeamByName(ctx context.Context, stmts AllStatements, home, name string) (string, error) {
	team, err := stmts.GetTeam(ctx, database.And(
		database.Equal(database.Col(domain.TeamFieldProjectID), home),
		database.StringEqualFold(database.Col(domain.TeamFieldName), name),
		database.Equal(database.Col(domain.TeamFieldStatus), domain.TeamStatusActive.String()),
	))
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return "", domain.ErrGrantPrincipalNotFound()
		}
		if _, ok := errors.AsType[*database.MultipleRowsFoundError](err); ok {
			getLoggingContext(ctx, "grant").Info("grant team name lookup is ambiguous",
				slog.String("home_project_id", home),
			)
			return "", domain.ErrGrantPrincipalNotFound()
		}
		return "", err
	}
	return team.ID, nil
}

// resolvePrincipalHome returns the project a principal lives in, refusing
// one outside wantHome. An empty wantHome accepts any project.
func (s *GrantService) resolvePrincipalHome(ctx context.Context, stmts AllStatements, wantHome string, principalType domain.AuthzPrincipalType, principalID string) (string, error) {
	scope, err := stmts.GetResourceScope(ctx, principalID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return "", domain.ErrGrantPrincipalNotFound()
		}
		return "", err
	}
	wantKind := domain.ResourceKindUser
	if principalType == domain.AuthzPrincipalTypeTeam {
		wantKind = domain.ResourceKindTeam
	}
	if scope.ResourceKind != wantKind {
		return "", domain.ErrGrantPrincipalNotFound()
	}
	// When no platform project is pinned (bootstrap / single-project), any
	// homed principal may hold a role; this matches claim. When pinned, home
	// must be that project. An approver lives in the grant's own project.
	if wantHome != "" && scope.ProjectID != wantHome {
		return "", domain.ErrGrantPrincipalNotFound()
	}
	return scope.ProjectID, nil
}

func (s *GrantService) loadPrincipal(ctx context.Context, stmts AllStatements, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) error {
	switch principalType {
	case domain.AuthzPrincipalTypeUser:
		_, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), homeProjectID),
			database.Equal(database.Col(domain.UserFieldID), principalID),
			database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
		), UserQueryOptions{})
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrGrantPrincipalNotFound()
			}
			return err
		}
		return nil
	case domain.AuthzPrincipalTypeTeam:
		_, err := stmts.GetTeam(ctx, activeTeamFilter(homeProjectID, principalID))
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrGrantPrincipalNotFound()
			}
			return err
		}
		return nil
	default:
		return domain.ErrGrantInvalid()
	}
}

// revokeManagedGrant revokes one assignment and writes authz.revoked. An
// assignment revoked since it was read is already cleared.
func revokeManagedGrant(ctx context.Context, stmts AllStatements, projectID string, asgn *domain.AuthzAssignment) error {
	if err := stmts.RevokeAuthzAssignment(ctx, projectID, asgn.ID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil
		}
		return err
	}
	return emitManagedGrant(ctx, stmts, domain.EventTypeAuthzRevoked, asgn, domain.AuthzRevokedPayload{
		PrincipalType: asgn.PrincipalType.String(),
		PrincipalID:   asgn.PrincipalID,
		Relation:      asgn.Relation,
		API:           GrantAPI(asgn),
	})
}

// emitManagedGrant writes a grant event on the assignment's project, for the
// grant API and for the revokes of a user delete and a team member removal.
// The event's team_id stays empty, also for an assignment limited to a team;
// actor home is not copied onto the row.
func emitManagedGrant(ctx context.Context, stmts EventStatements, typ domain.EventType, a *domain.AuthzAssignment, payload any) error {
	ev := audit.WithEntity(audit.FromContext(ctx, typ, domain.EventCategoryAdmin), "authz_assignment", a.ID)
	ev.ProjectID = a.ProjectID
	ev.TeamID = nil
	if userID := a.PrincipalUserID(); userID != "" {
		ev.UserID = &userID
	}
	ev, err := audit.WithPayload(ev, payload)
	if err != nil {
		return err
	}
	return audit.Insert(ctx, stmts, ev)
}

const (
	grantFieldCreatedAt = "created_at"
	grantFieldUserID    = "user_id"
	grantFieldTeamID    = "team_id"
	grantFieldRelation  = "relation"
	grantFieldExpiresAt = "expires_at"
	grantFieldID        = "id"
)

// GrantPrincipal is the GET-user or GET-team body for expand: ["principal"].
// Both pointers nil means the principal was requested but could not be loaded.
type GrantPrincipal struct {
	User *domain.User
	Team *domain.Team
}

// Grant is an assignment plus the resolved principal label for the HTTP API.
// Principal is nil unless expand was requested. A non-nil Principal with both
// User and Team nil is the missing-principal case: HTTP still emits the
// degraded ref (`user_id` / `team_id` only).
type Grant struct {
	Assignment *domain.AuthzAssignment
	User       *domain.UserRef
	Team       *TeamRef
	Principal  *GrantPrincipal
}

func (g *Grant) attachUser(user *domain.User, ref domain.UserRef, found bool) {
	if found {
		g.User = &ref
		if user != nil {
			user.Ref = &ref
		}
	} else {
		g.User = &domain.UserRef{UserID: g.Assignment.PrincipalID}
	}
	if g.Principal != nil {
		g.Principal.User = user
	}
}

func (g *Grant) attachTeam(team *domain.Team) {
	if team != nil {
		g.Team = teamRefFrom(team)
		if g.Principal != nil {
			g.Principal.Team = team
		}
		return
	}
	g.Team = &TeamRef{TeamID: g.Assignment.PrincipalID}
}

// TeamRef is the label for a team principal. Name is empty when the team
// cannot be loaded.
type TeamRef struct {
	TeamID string
	Name   string
}

// PrincipalReadCheck decides whether the caller may read the profile of the
// principals homed in homeProjectID (expand=principal). A non-nil error
// refuses the whole request and is returned as is.
type PrincipalReadCheck func(ctx context.Context, homeProjectID string) error

// ListGrantsRequest is the input for listing the grants of a project.
type ListGrantsRequest struct {
	ProjectID        string
	Limit            int
	PageToken        string
	Sorting          *Sorting
	Filters          []Filter
	IncludePrincipal bool
}

// ListGrantsResponse is the output for listing grants.
type ListGrantsResponse struct {
	Grants        []*Grant
	NextPageToken string
}

// List returns unrevoked managed grants of a project, ordered and paginated
// with an opaque cursor. Principal refs are hydrated in one batch per page.
// req.IncludePrincipal is expand=principal, which principalRead must allow for
// every principal home on the page.
func (s *GrantService) List(ctx context.Context, req ListGrantsRequest, principalRead PrincipalReadCheck) (_ *ListGrantsResponse, err error) {
	ctx, end := startSpan(ctx, "GrantService.List")
	defer end(&err)

	if req.ProjectID == "" {
		return nil, domain.ErrGrantInvalid().WithDetails("project_id is required")
	}

	filters := make([]database.Filter[domain.AuthzAssignmentField], 0, len(req.Filters))
	for _, f := range req.Filters {
		filter, err := grantFilter(f)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	orderBy, err := listOrderBy(req.Sorting, domain.AuthzAssignmentFieldCreatedAt, database.OrderAsc, grantField, domain.AuthzAssignmentFieldID)
	if err != nil {
		return nil, err
	}

	var cursor []byte
	if req.PageToken != "" {
		cursor = []byte(req.PageToken)
	}

	var filter database.Filter[domain.AuthzAssignmentField]
	if len(filters) > 0 {
		filter = database.And(filters...)
	}
	result, err := s.v2Pool.Statements().ListManagedGrants(ctx, req.ProjectID, &database.ListOptions[domain.AuthzAssignmentField]{
		Filter: filter,
		Pagination: database.Page[domain.AuthzAssignmentField]{
			Limit:   uint32(normalizeLimit(req.Limit)),
			OrderBy: orderBy,
			Cursor:  cursor,
		},
	})
	if err != nil {
		return nil, mapListError(err, "failed to list grants")
	}

	grants, err := s.hydrate(ctx, req.IncludePrincipal, principalRead, result.Items...)
	if err != nil {
		return nil, err
	}
	return &ListGrantsResponse{
		Grants:        grants,
		NextPageToken: string(result.NextCursor),
	}, nil
}

func idOnlyGrant(asgn *domain.AuthzAssignment) *Grant {
	g := &Grant{Assignment: asgn}
	switch asgn.PrincipalType {
	case domain.AuthzPrincipalTypeUser:
		g.User = &domain.UserRef{UserID: asgn.PrincipalID}
	case domain.AuthzPrincipalTypeTeam:
		g.Team = &TeamRef{TeamID: asgn.PrincipalID}
	}
	return g
}

// hydrate attaches each grant's label (user ref, team name) and, with
// includePrincipal, the principal's profile. The profile is loaded only after
// principalRead allowed every home on the page, one call per home.
func (s *GrantService) hydrate(ctx context.Context, includePrincipal bool, principalRead PrincipalReadCheck, asgns ...*domain.AuthzAssignment) ([]*Grant, error) {
	out := make([]*Grant, 0, len(asgns))
	for _, a := range asgns {
		g := &Grant{Assignment: a}
		if includePrincipal {
			g.Principal = &GrantPrincipal{}
		}
		out = append(out, g)
	}

	// No early return for an empty page: with a pinned platform project the
	// home is known without rows, so a caller who may not expand is refused
	// on an empty page as well.
	homes, err := s.grantsByPrincipalHome(ctx, out)
	if err != nil {
		return nil, err
	}
	if includePrincipal {
		if principalRead == nil {
			return nil, domain.ErrInternal(errors.New("grant principal expand without a read check"))
		}
		for home := range homes {
			if err := principalRead(ctx, home); err != nil {
				return nil, err
			}
		}
	}

	users := map[string]*domain.User{}
	userRefs := map[string]domain.UserRef{}
	teams := map[string]*domain.Team{}
	loadCtx := WithAuthzListUnrestricted(ctx)
	for home, grouped := range homes {
		homeAsgns := make([]*domain.AuthzAssignment, 0, len(grouped))
		for _, g := range grouped {
			homeAsgns = append(homeAsgns, g.Assignment)
		}
		userIDs, teamIDs := principalIDs(homeAsgns)
		var homeUsers map[string]*domain.User
		if includePrincipal {
			homeUsers, err = s.loadUsers(loadCtx, home, userIDs, nil)
			if err != nil {
				return nil, domain.ErrInternal(err).WithMessage("failed to resolve grant user refs")
			}
			maps.Copy(users, homeUsers)
		}
		refs, err := s.resolveGrantUserRefs(ctx, home, userIDs, homeUsers)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to resolve grant user refs")
		}
		maps.Copy(userRefs, refs)
		homeTeams, err := s.loadTeams(loadCtx, home, teamIDs)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to resolve grant team refs")
		}
		maps.Copy(teams, homeTeams)
	}

	for _, g := range out {
		switch g.Assignment.PrincipalType {
		case domain.AuthzPrincipalTypeUser:
			ref, ok := userRefs[g.Assignment.PrincipalID]
			g.attachUser(users[g.Assignment.PrincipalID], ref, ok)
		case domain.AuthzPrincipalTypeTeam:
			g.attachTeam(teams[g.Assignment.PrincipalID])
		}
	}
	return out, nil
}

func (s *GrantService) grantsByPrincipalHome(ctx context.Context, grants []*Grant) (map[string][]*Grant, error) {
	if s.platformProjectID != "" {
		// Roles are held by platform principals, approvers by the project's
		// own users and teams.
		grouped := map[string][]*Grant{s.platformProjectID: nil}
		for _, g := range grants {
			home := s.platformProjectID
			if isApproverGrant(g.Assignment) {
				home = g.Assignment.ProjectID
			}
			grouped[home] = append(grouped[home], g)
		}
		return grouped, nil
	}
	stmts := s.v2Pool.Statements()
	homeByPrincipal := make(map[string]string, len(grants))
	grouped := map[string][]*Grant{}
	for _, g := range grants {
		pid := g.Assignment.PrincipalID
		home, ok := homeByPrincipal[pid]
		if !ok {
			scope, err := stmts.GetResourceScope(ctx, pid)
			if err != nil {
				if _, miss := errors.AsType[*database.NoRowFoundError](err); miss {
					homeByPrincipal[pid] = ""
					continue
				}
				return nil, domain.ErrInternal(err).WithMessage("failed to resolve grant principal homes")
			}
			home = scope.ProjectID
			homeByPrincipal[pid] = home
		}
		if home == "" {
			continue
		}
		grouped[home] = append(grouped[home], g)
	}
	return grouped, nil
}

func (s *GrantService) resolveGrantUserRefs(ctx context.Context, projectID string, userIDs []string, users map[string]*domain.User) (map[string]domain.UserRef, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	if users != nil {
		loaded := make([]*domain.User, 0, len(users))
		for _, user := range users {
			loaded = append(loaded, user)
		}
		return s.refs.ResolveRefsForUsers(ctx, projectID, loaded)
	}
	return s.refs.ResolveUserRefs(ctx, projectID, userIDs)
}

func principalIDs(asgns []*domain.AuthzAssignment) (userIDs, teamIDs []string) {
	seenUsers := map[string]struct{}{}
	seenTeams := map[string]struct{}{}
	for _, a := range asgns {
		switch a.PrincipalType {
		case domain.AuthzPrincipalTypeUser:
			if _, ok := seenUsers[a.PrincipalID]; ok {
				continue
			}
			seenUsers[a.PrincipalID] = struct{}{}
			userIDs = append(userIDs, a.PrincipalID)
		case domain.AuthzPrincipalTypeTeam:
			if _, ok := seenTeams[a.PrincipalID]; ok {
				continue
			}
			seenTeams[a.PrincipalID] = struct{}{}
			teamIDs = append(teamIDs, a.PrincipalID)
		}
	}
	return userIDs, teamIDs
}

func (s *GrantService) loadUsers(ctx context.Context, projectID string, userIDs []string, attributeKeys []string) (map[string]*domain.User, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	listed, err := s.v2Pool.Statements().ListUsers(ctx, &database.ListOptions[domain.UserField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Or(equalIDFilters(domain.UserFieldID, userIDs)...),
		),
		Pagination: database.Page[domain.UserField]{
			Limit: uint32(len(userIDs)),
			OrderBy: database.OrderBy[domain.UserField]{
				Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
				Direction: database.OrderAsc,
			},
		},
	}, UserQueryOptions{AttributeKeys: attributeKeys})
	if err != nil {
		return nil, err
	}
	return indexByID(listed.Items, func(u *domain.User) string { return u.ID }), nil
}

func (s *GrantService) loadTeams(ctx context.Context, projectID string, teamIDs []string) (map[string]*domain.Team, error) {
	if len(teamIDs) == 0 {
		return nil, nil
	}
	listed, err := s.v2Pool.Statements().ListTeams(ctx, &database.ListOptions[domain.TeamField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TeamFieldProjectID), projectID),
			database.Or(equalIDFilters(domain.TeamFieldID, teamIDs)...),
			visibleTeamStatusFilter(),
		),
		Pagination: database.Page[domain.TeamField]{
			Limit: uint32(len(teamIDs)),
			OrderBy: database.OrderBy[domain.TeamField]{
				Columns:   []database.Column[domain.TeamField]{database.Col(domain.TeamFieldID)},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return indexByID(listed.Items, func(t *domain.Team) string { return t.ID }), nil
}

func equalIDFilters[F ~uint8](field F, ids []string) []database.Filter[F] {
	filters := make([]database.Filter[F], 0, len(ids))
	for _, id := range ids {
		filters = append(filters, database.Equal(database.Col(field), id))
	}
	return filters
}

func indexByID[T any](items []*T, id func(*T) string) map[string]*T {
	out := make(map[string]*T, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		if key := id(item); key != "" {
			out[key] = item
		}
	}
	return out
}

func teamRefFrom(team *domain.Team) *TeamRef {
	return &TeamRef{TeamID: team.ID, Name: team.Name}
}

func grantFilter(f Filter) (database.Filter[domain.AuthzAssignmentField], error) {
	switch f.Field {
	case grantFieldCreatedAt:
		return createdAtFilter(f.Operation, database.Col(domain.AuthzAssignmentFieldCreatedAt), f.Value)
	case grantFieldExpiresAt:
		return expiresAtFilter(f)
	case grantFieldUserID:
		return principalIDFilter(f, domain.AuthzPrincipalTypeUser)
	case grantFieldTeamID:
		return principalIDFilter(f, domain.AuthzPrincipalTypeTeam)
	case grantFieldRelation:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		if _, ok := allowedGrantRelations[value]; !ok && value != domain.AuthzRelationAPIApprover {
			return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown relation %q", value))
		}
		return stringEqualsFilter(f.Operation, database.Col(domain.AuthzAssignmentFieldRelation), value)
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", f.Field))
	}
}

func principalIDFilter(f Filter, principalType domain.AuthzPrincipalType) (database.Filter[domain.AuthzAssignmentField], error) {
	value, err := stringFilterValue(f)
	if err != nil {
		return nil, err
	}
	typeFilter, err := stringEqualsFilter(filterOpEquals, database.Col(domain.AuthzAssignmentFieldPrincipalType), principalType.String())
	if err != nil {
		return nil, err
	}
	idFilter, err := stringFilter(f.Operation, database.Col(domain.AuthzAssignmentFieldPrincipalID), value)
	if err != nil {
		return nil, err
	}
	return database.And(typeFilter, idFilter), nil
}

func expiresAtFilter(f Filter) (database.Filter[domain.AuthzAssignmentField], error) {
	if f.Value == nil {
		switch f.Operation {
		case filterOpEquals:
			return database.Equal(database.Col(domain.AuthzAssignmentFieldExpiresAt), nil), nil
		default:
			return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for a null expires_at", f.Operation))
		}
	}
	return timestampFilter("expires_at", f.Operation, database.Col(domain.AuthzAssignmentFieldExpiresAt), f.Value)
}

func stringEqualsFilter[F ~uint8](op string, col database.Column[F], value string) (database.Filter[F], error) {
	switch op {
	case filterOpEquals:
		return database.StringEqual(col, value), nil
	case filterOpNotEquals, filterOpContains, filterOpNotContains:
		return nil, domain.ErrNotImplemented().WithDetails(fmt.Sprintf("operation %q is not supported", op))
	case filterOpLessThan, filterOpGreaterThan, filterOpLessThanOrEqual, filterOpGreaterThanOrEqual:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for this field", op))
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown operation %q", op))
	}
}

func grantField(field string) (domain.AuthzAssignmentField, error) {
	switch field {
	case grantFieldCreatedAt:
		return domain.AuthzAssignmentFieldCreatedAt, nil
	case grantFieldExpiresAt:
		return domain.AuthzAssignmentFieldExpiresAt, nil
	case grantFieldID:
		return domain.AuthzAssignmentFieldID, nil
	default:
		return domain.AuthzAssignmentFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}
