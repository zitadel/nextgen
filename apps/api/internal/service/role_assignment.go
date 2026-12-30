package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

var allowedRoleAssignmentRelations = map[string]struct{}{
	domain.ProjectRoleViewer: {},
	domain.ProjectRoleEditor: {},
	domain.ProjectRoleAdmin:  {},
}

// isManagedGrant is the class this HTTP API may Get or Revoke: the system
// catalog, project scope, principal type user or team, object_type project,
// and relation in {viewer, editor, admin}. Create already writes that tuple.
// Other authz_assignments rows (project-secret setup, owning-team / claim,
// app-group catalog bindings, and team/resource-scoped system rows) live in
// the same table and must 404 here so a project secret cannot self-lockout,
// transfer ownership, or revoke an assignment this API would mislabel as project.
func isManagedGrant(a *domain.AuthzAssignment) bool {
	if a.CatalogID != domain.SystemCatalogID || a.ScopeKind != domain.AuthzScopeKindProject {
		return false
	}
	switch a.PrincipalType {
	case domain.AuthzPrincipalTypeUser, domain.AuthzPrincipalTypeTeam:
		if a.ObjectType != "project" {
			return false
		}
		_, ok := allowedRoleAssignmentRelations[a.Relation]
		return ok
	default:
		return false
	}
}

type RoleAssignmentService struct {
	v2Pool            *DB
	refs              UserRefResolver
	platformProjectID string
}

func NewRoleAssignmentService(v2Pool *DB, refs UserRefResolver, platformProjectID string) *RoleAssignmentService {
	return &RoleAssignmentService{
		v2Pool:            v2Pool,
		refs:              refs,
		platformProjectID: platformProjectID,
	}
}

type CreateRoleAssignmentInput struct {
	ProjectID    string
	Relation     string
	ExpiresAt    *time.Time
	UserID       string
	Identifier   string
	TeamID       string
	TeamName     string
	CallerUserID string
}

func (s *RoleAssignmentService) Create(ctx context.Context, input CreateRoleAssignmentInput) (_ *RoleAssignment, err error) {
	ctx, end := startSpan(ctx, "RoleAssignmentService.Create")
	defer end(&err)

	input.UserID = strings.TrimSpace(input.UserID)
	input.Identifier = strings.TrimSpace(input.Identifier)
	input.TeamID = strings.TrimSpace(input.TeamID)
	input.TeamName = strings.TrimSpace(input.TeamName)
	input.CallerUserID = strings.TrimSpace(input.CallerUserID)
	if err := validateCreateRoleAssignment(input); err != nil {
		return nil, err
	}
	// Refused before the identifier is resolved, so the answer says nothing
	// about whether the address matched.
	if input.ProjectID == domain.PlatformProjectID {
		return nil, errPlatformProjectRoleAssignment()
	}
	// An unclaimed project has no owner who may share it (ADR 053 §2, ADR 054 §4 amendments).
	// The platform project assigning on itself and servers without a platform project are unaffected.
	claimed, err := projectIsClaimedOrExempt(ctx, s.v2Pool.Statements(), s.platformProjectID, input.ProjectID)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, domain.ErrRoleAssignmentProjectUnclaimed()
	}
	if input.Identifier != "" {
		return s.createByIdentifier(ctx, input)
	}
	return s.createByResolvedLocator(ctx, input)
}

// createByIdentifier returns a nil RoleAssignment on every successful outcome: the
// handler turns that into a bodiless 202, so a hit, a duplicate, a miss and an
// ambiguous lookup are one response.
func (s *RoleAssignmentService) createByIdentifier(ctx context.Context, input CreateRoleAssignmentInput) (*RoleAssignment, error) {
	userID, err := s.resolveUserByIdentifier(ctx, s.v2Pool.Statements(), s.locatorHome(input.ProjectID), input.Identifier)
	if err != nil {
		// Swallowed rather than returned as role_assignment.principal_not_found: the
		// identifier path answers 202 with no body on every outcome, so neither
		// the status nor the body can tell a caller whether the address matched.
		if errors.Is(err, errIdentifierUnresolved) {
			return nil, nil
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to create role assignment")
	}
	if input.CallerUserID != "" && input.CallerUserID == userID {
		return nil, domain.ErrRoleAssignmentInvalid().WithMessage("you cannot assign a role to yourself")
	}
	if err := s.commitRoleAssignment(ctx, input, domain.AuthzPrincipalTypeUser, userID); err != nil &&
		!errors.Is(err, domain.ErrRoleAssignmentAlreadyExists()) {
		return nil, err
	}
	return nil, nil
}

func (s *RoleAssignmentService) createByResolvedLocator(ctx context.Context, input CreateRoleAssignmentInput) (*RoleAssignment, error) {
	var created *domain.AuthzAssignment
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		principalType, principalID, err := s.resolveLocator(ctx, tx.Statements(), input)
		if err != nil {
			return err
		}
		if principalType == domain.AuthzPrincipalTypeUser && input.CallerUserID != "" && principalID == input.CallerUserID {
			return domain.ErrRoleAssignmentInvalid().WithMessage("you cannot assign a role to yourself")
		}
		asgn, err := s.writeRoleAssignment(ctx, tx.Statements(), input, principalType, principalID)
		if err != nil {
			return err
		}
		created = asgn
		return nil
	})
	if err != nil {
		return nil, mapRoleAssignmentWriteError(err)
	}
	return idOnlyRoleAssignment(created), nil
}

func (s *RoleAssignmentService) commitRoleAssignment(ctx context.Context, input CreateRoleAssignmentInput, principalType domain.AuthzPrincipalType, principalID string) error {
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		_, err := s.writeRoleAssignment(ctx, tx.Statements(), input, principalType, principalID)
		return err
	})
	if err != nil {
		return mapRoleAssignmentWriteError(err)
	}
	return nil
}

func (s *RoleAssignmentService) writeRoleAssignment(ctx context.Context, stmts AllStatements, input CreateRoleAssignmentInput, principalType domain.AuthzPrincipalType, principalID string) (*domain.AuthzAssignment, error) {
	if input.ProjectID == domain.PlatformProjectID {
		return nil, errPlatformProjectRoleAssignment()
	}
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
	if err := stmts.CreateAuthzAssignment(ctx, asgn); err != nil {
		return nil, err
	}
	if err := emitManagedGrant(ctx, stmts, domain.EventTypeRoleAssignmentCreated, asgn, domain.NewRoleAssignmentCreatedPayload(asgn)); err != nil {
		return nil, err
	}
	return asgn, nil
}

// WriteUserGrant gives userID relation on the project inside the caller's
// transaction, for invitation acceptance (ADR 086 §4), which has refused a
// user with any access already. A leftover role assignment of the same relation, which
// for such a user can only be expired, is revoked first: it still holds the
// unique binding, and a unique violation would abort a Postgres transaction.
func (s *RoleAssignmentService) WriteUserGrant(ctx context.Context, stmts AllStatements, projectID, userID, relation string) (err error) {
	ctx, end := startSpan(ctx, "RoleAssignmentService.WriteUserGrant")
	defer end(&err)

	if _, ok := allowedRoleAssignmentRelations[relation]; !ok {
		return domain.ErrRoleAssignmentInvalid().WithDetails("role must be viewer, editor, or admin")
	}
	if projectID == domain.PlatformProjectID {
		return errPlatformProjectRoleAssignment()
	}
	// The same active, platform-homed principal check as Create.
	home, err := s.resolvePrincipalHome(ctx, stmts, domain.AuthzPrincipalTypeUser, userID)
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
	// Any unrevoked managed, direct role assignment of the same relation holds the unique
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
	// No active role assignment left: write a permanent one and emit role_assignment.created.
	_, err = s.writeRoleAssignment(ctx, stmts, CreateRoleAssignmentInput{ProjectID: projectID, Relation: relation}, domain.AuthzPrincipalTypeUser, userID)
	return err
}

// errPlatformProjectRoleAssignment refuses a role on the platform project,
// which has none of its own: its admins are the platform admins (ADR 099).
func errPlatformProjectRoleAssignment() error {
	return domain.ErrRoleAssignmentInvalid().WithMessage("the platform project has no roles of its own; give a platform role instead")
}

func mapRoleAssignmentWriteError(err error) error {
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		return domain.ErrRoleAssignmentAlreadyExists().WithParent(err)
	}
	if _, ok := errors.AsType[*database.ForeignKeyError](err); ok {
		return domain.ErrRoleAssignmentInvalid().WithParent(err)
	}
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	return domain.ErrInternal(err).WithMessage("failed to create role assignment")
}

// Get returns one managed role assignment. includePrincipal is expand=principal, which
// principalRead must allow for the principal's home project.
func (s *RoleAssignmentService) Get(ctx context.Context, projectID, id string, includePrincipal bool, principalRead PrincipalReadCheck) (_ *RoleAssignment, err error) {
	ctx, end := startSpan(ctx, "RoleAssignmentService.Get")
	defer end(&err)

	asgn, err := s.v2Pool.Statements().GetAuthzAssignment(ctx, projectID, id)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrRoleAssignmentNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get role assignment")
	}
	if asgn.RevokedAt != nil || !isManagedGrant(asgn) {
		return nil, domain.ErrRoleAssignmentNotFound()
	}
	roleAssignments, err := s.hydrate(ctx, includePrincipal, principalRead, asgn)
	if err != nil {
		return nil, err
	}
	return roleAssignments[0], nil
}

func (s *RoleAssignmentService) Revoke(ctx context.Context, projectID, id string) (err error) {
	ctx, end := startSpan(ctx, "RoleAssignmentService.Revoke")
	defer end(&err)

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		asgn, err := tx.Statements().GetAuthzAssignment(ctx, projectID, id)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrRoleAssignmentNotFound()
			}
			return err
		}
		if asgn.RevokedAt != nil || !isManagedGrant(asgn) {
			return domain.ErrRoleAssignmentNotFound()
		}
		if err := tx.Statements().RevokeAuthzAssignment(ctx, projectID, id); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrRoleAssignmentNotFound()
			}
			return err
		}
		return emitManagedGrant(ctx, tx.Statements(), domain.EventTypeRoleAssignmentDeleted, asgn, domain.NewRoleAssignmentDeletedPayload(asgn))
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to revoke role assignment")
	}
	return nil
}

func validateCreateRoleAssignment(input CreateRoleAssignmentInput) error {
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
		return domain.ErrRoleAssignmentInvalid().WithDetails("exactly one of user.user_id, user.identifier, team.team_id, or team.name is required")
	}
	if input.UserID != "" && !domain.PrefixUser.Matches(input.UserID) {
		return domain.ErrRoleAssignmentInvalid().WithDetails("user_id must use the user_ prefix")
	}
	if input.TeamID != "" && !domain.PrefixTeam.Matches(input.TeamID) {
		return domain.ErrRoleAssignmentInvalid().WithDetails("team_id must use the team_ prefix")
	}
	if _, ok := allowedRoleAssignmentRelations[input.Relation]; !ok {
		return domain.ErrRoleAssignmentInvalid().WithDetails("role must be viewer, editor, or admin")
	}
	if input.ExpiresAt != nil && !input.ExpiresAt.After(time.Now()) {
		return domain.ErrRoleAssignmentInvalid().WithDetails("expires_at must be in the future")
	}
	return nil
}

func (s *RoleAssignmentService) locatorHome(roleAssignmentProjectID string) string {
	if s.platformProjectID != "" {
		return s.platformProjectID
	}
	return roleAssignmentProjectID
}

func (s *RoleAssignmentService) resolveLocator(ctx context.Context, stmts AllStatements, input CreateRoleAssignmentInput) (domain.AuthzPrincipalType, string, error) {
	switch {
	case input.UserID != "":
		return s.resolveByID(ctx, stmts, input.ProjectID, domain.AuthzPrincipalTypeUser, input.UserID)
	case input.Identifier != "":
		id, err := s.resolveUserByIdentifier(ctx, stmts, s.locatorHome(input.ProjectID), input.Identifier)
		if err != nil {
			return "", "", err
		}
		return domain.AuthzPrincipalTypeUser, id, nil
	case input.TeamID != "":
		return s.resolveByID(ctx, stmts, input.ProjectID, domain.AuthzPrincipalTypeTeam, input.TeamID)
	case input.TeamName != "":
		id, err := s.resolveTeamByName(ctx, stmts, s.locatorHome(input.ProjectID), input.TeamName)
		if err != nil {
			return "", "", err
		}
		return domain.AuthzPrincipalTypeTeam, id, nil
	default:
		return "", "", domain.ErrRoleAssignmentInvalid().WithDetails("exactly one of user.user_id, user.identifier, team.team_id, or team.name is required")
	}
}

func (s *RoleAssignmentService) resolveByID(ctx context.Context, stmts AllStatements, roleAssignmentProjectID string, principalType domain.AuthzPrincipalType, id string) (domain.AuthzPrincipalType, string, error) {
	home, err := s.resolvePrincipalHome(ctx, stmts, principalType, id)
	if err != nil {
		return "", "", err
	}
	// A deleted project keeps its users and teams until its purge, and its
	// delete revokes only the roles it finds. The lock refuses a principal of a
	// deleted project, and makes a delete wait until the role is written. The
	// platform project is never deleted, so its principals need no lock.
	if s.platformProjectID == "" && home != roleAssignmentProjectID {
		projectIDs := []string{home, roleAssignmentProjectID}
		slices.Sort(projectIDs)
		for _, projectID := range projectIDs {
			if err := stmts.LockProject(ctx, projectID); err != nil {
				if projectID == home && isNoRowFound(err) {
					return "", "", domain.ErrRoleAssignmentPrincipalNotFound()
				}
				return "", "", err
			}
		}
	}
	if err := s.loadPrincipal(ctx, stmts, home, principalType, id); err != nil {
		return "", "", err
	}
	return principalType, id, nil
}

// resolveUserByIdentifier resolves a role assignment's identifier locator. Only active
// users can be granted by identifier.
func (s *RoleAssignmentService) resolveUserByIdentifier(ctx context.Context, stmts AllStatements, home, identifier string) (string, error) {
	user, err := resolveDesignatedUser(ctx, stmts, home, identifier, true, "role_assignment")
	if err != nil {
		return "", err
	}
	return user.ID, nil
}

func (s *RoleAssignmentService) resolveTeamByName(ctx context.Context, stmts AllStatements, home, name string) (string, error) {
	team, err := stmts.GetTeam(ctx, database.And(
		database.Equal(database.Col(domain.TeamFieldProjectID), home),
		database.StringEqualFold(database.Col(domain.TeamFieldName), name),
		database.Equal(database.Col(domain.TeamFieldStatus), domain.TeamStatusActive.String()),
	))
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return "", domain.ErrRoleAssignmentPrincipalNotFound()
		}
		if _, ok := errors.AsType[*database.MultipleRowsFoundError](err); ok {
			getLoggingContext(ctx, "role_assignment").Info("role assignment team name lookup is ambiguous",
				slog.String("home_project_id", home),
			)
			return "", domain.ErrRoleAssignmentPrincipalNotFound()
		}
		return "", err
	}
	return team.ID, nil
}

func (s *RoleAssignmentService) resolvePrincipalHome(ctx context.Context, stmts AllStatements, principalType domain.AuthzPrincipalType, principalID string) (string, error) {
	scope, err := stmts.GetResourceScope(ctx, principalKind(principalType), principalID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return "", domain.ErrRoleAssignmentPrincipalNotFound()
		}
		return "", err
	}
	// When no platform project is pinned (bootstrap / single-project), any
	// homed principal may be bound; this matches claim. When pinned, home
	// must be that project.
	if s.platformProjectID != "" && scope.ProjectID != s.platformProjectID {
		return "", domain.ErrRoleAssignmentPrincipalNotFound()
	}
	return scope.ProjectID, nil
}

// principalKind is the resource kind of a role assignment's principal.
func principalKind(principalType domain.AuthzPrincipalType) domain.ResourceKind {
	if principalType == domain.AuthzPrincipalTypeTeam {
		return domain.ResourceKindTeam
	}
	return domain.ResourceKindUser
}

func (s *RoleAssignmentService) loadPrincipal(ctx context.Context, stmts AllStatements, homeProjectID string, principalType domain.AuthzPrincipalType, principalID string) error {
	switch principalType {
	case domain.AuthzPrincipalTypeUser:
		_, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), homeProjectID),
			database.Equal(database.Col(domain.UserFieldID), principalID),
			database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
		), UserQueryOptions{})
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrRoleAssignmentPrincipalNotFound()
			}
			return err
		}
		return nil
	case domain.AuthzPrincipalTypeTeam:
		_, err := stmts.GetTeam(ctx, activeTeamFilter(homeProjectID, principalID))
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrRoleAssignmentPrincipalNotFound()
			}
			return err
		}
		return nil
	default:
		return domain.ErrRoleAssignmentInvalid()
	}
}

// revokeManagedGrant revokes one assignment and writes role_assignment.deleted. An
// assignment revoked since it was read is already cleared.
func revokeManagedGrant(ctx context.Context, stmts AllStatements, projectID string, asgn *domain.AuthzAssignment) error {
	if err := stmts.RevokeAuthzAssignment(ctx, projectID, asgn.ID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil
		}
		return err
	}
	return emitManagedGrant(ctx, stmts, domain.EventTypeRoleAssignmentDeleted, asgn, domain.NewRoleAssignmentDeletedPayload(asgn))
}

// emitManagedGrant writes a role assignment event on the assignment's project, for the
// role assignment API and for the revokes of a user delete and a team member removal.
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
	roleAssignmentFieldCreatedAt = "created_at"
	roleAssignmentFieldUserID    = "user_id"
	roleAssignmentFieldTeamID    = "team_id"
	roleAssignmentFieldRelation  = "role"
	roleAssignmentFieldExpiresAt = "expires_at"
	roleAssignmentFieldID        = "id"
)

// RoleAssignmentPrincipal is the GET-user or GET-team body for expand: ["principal"].
// Both pointers nil means the principal was requested but could not be loaded.
type RoleAssignmentPrincipal struct {
	User *domain.User
	Team *domain.Team
}

// RoleAssignment is an assignment plus the resolved principal label for the HTTP API.
// Principal is nil unless expand was requested. A non-nil Principal with both
// User and Team nil is the missing-principal case: HTTP still emits the
// degraded ref (`user_id` / `team_id` only).
type RoleAssignment struct {
	Assignment *domain.AuthzAssignment
	User       *domain.UserRef
	Team       *TeamRef
	Principal  *RoleAssignmentPrincipal
}

func (g *RoleAssignment) attachUser(user *domain.User, ref domain.UserRef, found bool) {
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

func (g *RoleAssignment) attachTeam(team *domain.Team) {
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

// ListRoleAssignmentsRequest is the input for listing the role assignments of a project.
type ListRoleAssignmentsRequest struct {
	ProjectID        string
	Limit            int
	PageToken        string
	Sorting          *Sorting
	Filters          []Filter
	IncludePrincipal bool
}

// ListRoleAssignmentsResponse is the output for listing role assignments.
type ListRoleAssignmentsResponse struct {
	RoleAssignments []*RoleAssignment
	NextPageToken   string
}

// List returns unrevoked managed role assignments of a project, ordered and paginated
// with an opaque cursor. Principal refs are hydrated in one batch per page.
// req.IncludePrincipal is expand=principal, which principalRead must allow for
// every principal home on the page.
func (s *RoleAssignmentService) List(ctx context.Context, req ListRoleAssignmentsRequest, principalRead PrincipalReadCheck) (_ *ListRoleAssignmentsResponse, err error) {
	ctx, end := startSpan(ctx, "RoleAssignmentService.List")
	defer end(&err)

	if req.ProjectID == "" {
		return nil, domain.ErrRoleAssignmentInvalid().WithDetails("project_id is required")
	}

	filters := make([]database.Filter[domain.AuthzAssignmentField], 0, len(req.Filters))
	for _, f := range req.Filters {
		filter, err := roleAssignmentFilter(f)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	orderBy, err := listOrderBy(req.Sorting, domain.AuthzAssignmentFieldCreatedAt, database.OrderAsc, roleAssignmentField, domain.AuthzAssignmentFieldID)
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
		return nil, mapListError(err, "failed to list role assignments")
	}

	roleAssignments, err := s.hydrate(ctx, req.IncludePrincipal, principalRead, result.Items...)
	if err != nil {
		return nil, err
	}
	return &ListRoleAssignmentsResponse{
		RoleAssignments: roleAssignments,
		NextPageToken:   string(result.NextCursor),
	}, nil
}

func idOnlyRoleAssignment(asgn *domain.AuthzAssignment) *RoleAssignment {
	g := &RoleAssignment{Assignment: asgn}
	switch asgn.PrincipalType {
	case domain.AuthzPrincipalTypeUser:
		g.User = &domain.UserRef{UserID: asgn.PrincipalID}
	case domain.AuthzPrincipalTypeTeam:
		g.Team = &TeamRef{TeamID: asgn.PrincipalID}
	}
	return g
}

// hydrate attaches each role assignment's label (user ref, team name) and, with
// includePrincipal, the principal's profile. The profile is loaded only after
// principalRead allowed every home on the page, one call per home.
func (s *RoleAssignmentService) hydrate(ctx context.Context, includePrincipal bool, principalRead PrincipalReadCheck, asgns ...*domain.AuthzAssignment) ([]*RoleAssignment, error) {
	out := make([]*RoleAssignment, 0, len(asgns))
	for _, a := range asgns {
		g := &RoleAssignment{Assignment: a}
		if includePrincipal {
			g.Principal = &RoleAssignmentPrincipal{}
		}
		out = append(out, g)
	}

	// No early return for an empty page: with a pinned platform project the
	// home is known without rows, so a caller who may not expand is refused
	// on an empty page as well.
	homes, err := s.roleAssignmentsByPrincipalHome(ctx, out)
	if err != nil {
		return nil, err
	}
	if includePrincipal {
		if principalRead == nil {
			return nil, domain.ErrInternal(errors.New("role assignment principal expand without a read check"))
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
				return nil, domain.ErrInternal(err).WithMessage("failed to resolve role assignment user refs")
			}
			maps.Copy(users, homeUsers)
		}
		refs, err := s.resolveRoleAssignmentUserRefs(ctx, home, userIDs, homeUsers)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to resolve role assignment user refs")
		}
		maps.Copy(userRefs, refs)
		homeTeams, err := s.loadTeams(loadCtx, home, teamIDs)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to resolve role assignment team refs")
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

func (s *RoleAssignmentService) roleAssignmentsByPrincipalHome(ctx context.Context, roleAssignments []*RoleAssignment) (map[string][]*RoleAssignment, error) {
	if s.platformProjectID != "" {
		return map[string][]*RoleAssignment{s.platformProjectID: roleAssignments}, nil
	}
	stmts := s.v2Pool.Statements()
	homeByPrincipal := make(map[string]string, len(roleAssignments))
	grouped := map[string][]*RoleAssignment{}
	for _, g := range roleAssignments {
		pid := g.Assignment.PrincipalID
		home, ok := homeByPrincipal[pid]
		if !ok {
			scope, err := stmts.GetResourceScope(ctx, principalKind(g.Assignment.PrincipalType), pid)
			if err != nil {
				if _, miss := errors.AsType[*database.NoRowFoundError](err); miss {
					homeByPrincipal[pid] = ""
					continue
				}
				return nil, domain.ErrInternal(err).WithMessage("failed to resolve role assignment principal homes")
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

func (s *RoleAssignmentService) resolveRoleAssignmentUserRefs(ctx context.Context, projectID string, userIDs []string, users map[string]*domain.User) (map[string]domain.UserRef, error) {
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

func (s *RoleAssignmentService) loadUsers(ctx context.Context, projectID string, userIDs []string, attributeKeys []string) (map[string]*domain.User, error) {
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

func (s *RoleAssignmentService) loadTeams(ctx context.Context, projectID string, teamIDs []string) (map[string]*domain.Team, error) {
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

func roleAssignmentFilter(f Filter) (database.Filter[domain.AuthzAssignmentField], error) {
	switch f.Field {
	case roleAssignmentFieldCreatedAt:
		return createdAtFilter(f.Operation, database.Col(domain.AuthzAssignmentFieldCreatedAt), f.Value)
	case roleAssignmentFieldExpiresAt:
		return expiresAtFilter(f)
	case roleAssignmentFieldUserID:
		return principalIDFilter(f, domain.AuthzPrincipalTypeUser)
	case roleAssignmentFieldTeamID:
		return principalIDFilter(f, domain.AuthzPrincipalTypeTeam)
	case roleAssignmentFieldRelation:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		if _, ok := allowedRoleAssignmentRelations[value]; !ok {
			return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown role %q", value))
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

func roleAssignmentField(field string) (domain.AuthzAssignmentField, error) {
	switch field {
	case roleAssignmentFieldCreatedAt:
		return domain.AuthzAssignmentFieldCreatedAt, nil
	case roleAssignmentFieldExpiresAt:
		return domain.AuthzAssignmentFieldExpiresAt, nil
	case roleAssignmentFieldID:
		return domain.AuthzAssignmentFieldID, nil
	default:
		return domain.AuthzAssignmentFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}
