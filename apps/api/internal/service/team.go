package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	teamFieldCreatedAt = "created_at"
	// teamFieldID is not a filter field of queryTeams: search (ADR 087) reads
	// a team by id through the list, so the caller's grants narrow the read.
	teamFieldID     = "id"
	teamFieldName   = "name"
	teamFieldStatus = "status"
)

type TeamService struct {
	v2Pool *DB
}

func NewTeamService(v2Pool *DB) *TeamService {
	return &TeamService{
		v2Pool: v2Pool,
	}
}

type CreateTeamInput struct {
	ProjectID string
	Name      string
	// FirstAdmin, when set, joins the team and becomes its admin in the
	// transaction that creates it: a person who creates a team of the
	// platform project without a role there manages it as its team admin
	// (ADR 101), so a team without one would be nobody's.
	FirstAdmin string
	// TeamLimit, when above zero, refuses the create when FirstAdmin is
	// already an active member of that many teams of the project
	// (domain.AuthzRefusalTeamLimit). The count runs in the create's
	// transaction with FirstAdmin's user row held, so a person's concurrent
	// creates are counted one after the other and cannot pass the limit
	// together.
	TeamLimit int
}

func (s *TeamService) Create(ctx context.Context, input CreateTeamInput) (_ *domain.Team, err error) {
	ctx, end := startSpan(ctx, "TeamService.Create")
	defer end(&err)

	model, err := domain.NewTeam(input.ProjectID, input.Name)
	if err != nil {
		return nil, err
	}

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if input.FirstAdmin != "" && input.TeamLimit > 0 {
			if err := requireUnderTeamLimit(ctx, tx.Statements(), model.ProjectID, input.FirstAdmin, input.TeamLimit); err != nil {
				return err
			}
		}
		if err := tx.Statements().CreateTeam(ctx, model); err != nil {
			return err
		}
		if err := audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeTeamCreated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  model.ProjectID,
			EntityType: "team",
			EntityID:   model.ID,
			Payload:    domain.TeamPayload{Name: model.Name},
		}); err != nil {
			return err
		}
		if input.FirstAdmin == "" {
			return nil
		}
		// CreateTeamMembership maintains the authz membership edge itself.
		if err := tx.Statements().CreateTeamMembership(ctx, &domain.TeamMembership{
			ProjectID: model.ProjectID,
			TeamID:    model.ID,
			UserID:    input.FirstAdmin,
			Status:    domain.MembershipStatusActive,
		}); err != nil {
			return err
		}
		if err := audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeTeamMembershipUpdated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  model.ProjectID,
			EntityType: "team",
			EntityID:   model.ID,
			UserID:     input.FirstAdmin,
			Payload: domain.TeamMembershipUpdatedPayload{
				UserID: input.FirstAdmin,
				TeamID: model.ID,
				Status: domain.MembershipStatusActive.String(),
			},
		}); err != nil {
			return err
		}
		admin := domain.NewTeamAdminAssignment(model.ProjectID, model.ID, input.FirstAdmin)
		if err := tx.Statements().CreateAuthzAssignment(ctx, admin); err != nil {
			return err
		}
		return emitRoleAssignmentCreated(ctx, tx.Statements(), admin, nil, nil)
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			// Also catches a (project_id, id) primary key collision, which is
			// unreachable with generated IDs. Discriminating on the constraint
			// name would need Spanner to report one; today it returns "".
			return nil, domain.ErrTeamAlreadyExists().WithParent(err)
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to create team")
	}
	return model, nil
}

// requireUnderTeamLimit holds userID's user row for the rest of the
// transaction, then refuses when they are an active member of limit teams of
// projectID or more. Holding the row first makes a second create by the same
// person wait for this one's commit, and then count its team.
func requireUnderTeamLimit(ctx context.Context, stmts AllStatements, projectID, userID string, limit int) error {
	if err := stmts.LockUserForTeamCreate(ctx, projectID, userID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			// The person was deleted while signed in.
			return domain.ErrTeamPermissionDenied()
		}
		return domain.ErrInternal(err).WithMessage("failed to hold the person's teams")
	}
	page, err := stmts.ListTeamMemberships(ctx, &database.ListOptions[domain.TeamMembershipField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TeamMembershipFieldProjectID), projectID),
			database.Equal(database.Col(domain.TeamMembershipFieldUserID), userID),
			database.Equal(database.Col(domain.TeamMembershipFieldStatus), domain.MembershipStatusActive.String()),
		),
		Pagination: database.Page[domain.TeamMembershipField]{
			Limit: uint32(limit),
			OrderBy: database.OrderBy[domain.TeamMembershipField]{
				Columns:   []database.Column[domain.TeamMembershipField]{database.Col(domain.TeamMembershipFieldTeamID)},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to count the person's teams")
	}
	if len(page.Items) >= limit {
		return domain.ErrTeamPermissionDenied().
			WithMessage("you are a member of as many teams as a person creates teams up to: leave one first").
			WithDetails(domain.AuthzRefusalDetails{Reason: domain.AuthzRefusalTeamLimit})
	}
	return nil
}

func (s *TeamService) Get(ctx context.Context, projectID string, teamID string) (_ *domain.Team, err error) {
	ctx, end := startSpan(ctx, "TeamService.Get")
	defer end(&err)

	team, err := s.v2Pool.Statements().GetTeam(ctx, database.And(
		database.Equal(database.Col(domain.TeamFieldProjectID), projectID),
		database.Equal(database.Col(domain.TeamFieldID), teamID),
		visibleTeamStatusFilter(),
	))
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrTeamNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get team")
	}
	return team, nil
}

// visibleTeamStatusFilter is the read-side allowlist for HTTP get and list.
// A pending_purge team is awaiting deletion by the cleanup job (#622 dropped
// that status from the team lifecycle), so reads treat it as already gone.
func visibleTeamStatusFilter() database.Filter[domain.TeamField] {
	return database.Or(
		database.Equal(database.Col(domain.TeamFieldStatus), domain.TeamStatusActive.String()),
		database.Equal(database.Col(domain.TeamFieldStatus), domain.TeamStatusDeactivated.String()),
	)
}

// activeTeamFilter matches the team teamID of projectID while it is active:
// what a write that puts something into a team reads first, since a
// deactivated team takes on no member, grant or user.
func activeTeamFilter(projectID, teamID string) database.Filter[domain.TeamField] {
	return database.And(
		database.Equal(database.Col(domain.TeamFieldProjectID), projectID),
		database.Equal(database.Col(domain.TeamFieldID), teamID),
		database.Equal(database.Col(domain.TeamFieldStatus), domain.TeamStatusActive.String()),
	)
}

// ListTeamsRequest is the input for listing the teams of a project.
type ListTeamsRequest struct {
	// ProjectID restricts results to that project. Required: a team only has
	// meaning inside its project, so an unscoped team list is never valid.
	ProjectID string
	Limit     int
	PageToken string
	Sorting   *Sorting // optional; defaults to createdAt asc
	Filters   []Filter
}

// ListTeamsResponse is the output for listing teams.
type ListTeamsResponse struct {
	Teams         []*domain.Team
	NextPageToken string
}

// List returns the teams of a project, ordered and paginated with an opaque
// cursor token. The returned NextPageToken is empty when the last page has been
// reached.
func (s *TeamService) List(ctx context.Context, req ListTeamsRequest) (_ *ListTeamsResponse, err error) {
	ctx, end := startSpan(ctx, "TeamService.List")
	defer end(&err)

	if req.ProjectID == "" {
		return nil, domain.ErrTeamProjectNotFound()
	}

	filters := make([]database.Filter[domain.TeamField], 0, len(req.Filters)+2)
	filters = append(filters, database.Equal(database.Col(domain.TeamFieldProjectID), req.ProjectID))
	filters = append(filters, visibleTeamStatusFilter())
	for _, f := range req.Filters {
		filter, err := teamFilter(f)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	orderBy, err := listOrderBy(req.Sorting, domain.TeamFieldCreatedAt, database.OrderAsc, teamField, domain.TeamFieldID)
	if err != nil {
		return nil, err
	}

	var cursor []byte
	if req.PageToken != "" {
		cursor = []byte(req.PageToken)
	}

	result, err := s.v2Pool.Statements().ListTeams(ctx, &database.ListOptions[domain.TeamField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.TeamField]{
			Limit:   uint32(normalizeLimit(req.Limit)),
			OrderBy: orderBy,
			Cursor:  cursor,
		},
	})
	if err != nil {
		return nil, mapListError(err, "failed to list teams")
	}

	return &ListTeamsResponse{
		Teams:         result.Items,
		NextPageToken: string(result.NextCursor),
	}, nil
}

// teamFilter maps an API filter predicate to a storage filter. Operations the
// v2 filter layer cannot express return [domain.ErrNotImplemented];
// invalid field/operation/value combinations return [domain.ErrRequestInvalid].
func teamFilter(f Filter) (database.Filter[domain.TeamField], error) {
	switch f.Field {
	case teamFieldCreatedAt:
		return createdAtFilter(f.Operation, database.Col(domain.TeamFieldCreatedAt), f.Value)
	case teamFieldID:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		if f.Operation != filterOpEquals {
			return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for %s", f.Operation, teamFieldID))
		}
		return database.StringEqual(database.Col(domain.TeamFieldID), value), nil
	case teamFieldName:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		// Names are unique per project case-insensitively.
		// The unique index is on the folded name, so this matches on the index.
		if f.Operation == filterOpEquals {
			return database.StringEqualFold(database.Col(domain.TeamFieldName), value), nil
		}
		return stringFilter(f.Operation, database.Col(domain.TeamFieldName), value)
	case teamFieldStatus:
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return teamStatusFilter(f.Operation, value)
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", f.Field))
	}
}

// teamStatusFilter filters on the team's two status values.
func teamStatusFilter(op, status string) (database.Filter[domain.TeamField], error) {
	switch op {
	case filterOpEquals:
	case filterOpNotEquals:
		// todo (grvijayan): update when the operation is supported
		return nil, domain.ErrNotImplemented().WithDetails(fmt.Sprintf("operation %q is not supported", op))
	case filterOpContains, filterOpNotContains, filterOpLessThan, filterOpGreaterThan, filterOpLessThanOrEqual, filterOpGreaterThanOrEqual:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("operation %q is not valid for this field", op))
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown operation %q", op))
	}

	switch status {
	case domain.TeamStatusActive.String(), domain.TeamStatusDeactivated.String():
		return database.Equal(database.Col(domain.TeamFieldStatus), status), nil
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown status %q", status))
	}
}

// teamField maps an API field name to its [domain.TeamField].
func teamField(field string) (domain.TeamField, error) {
	switch field {
	case teamFieldCreatedAt:
		return domain.TeamFieldCreatedAt, nil
	case teamFieldName:
		return domain.TeamFieldName, nil
	case teamFieldStatus:
		return domain.TeamFieldStatus, nil
	default:
		return domain.TeamFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}

type UpdateTeamInput struct {
	ProjectID string
	TeamID    string
	Name      *string
	// DefaultResidency, when set, is the team's new default residency, ""
	// to clear it (ADR 102 §11). The caller has checked it names an active
	// cell, and that the team is one of the platform's.
	DefaultResidency *string
}

func (s *TeamService) Update(ctx context.Context, input UpdateTeamInput) (_ *domain.Team, err error) {
	ctx, end := startSpan(ctx, "TeamService.Update")
	defer end(&err)

	// A nil field means no change; an update that changes nothing is
	// refused as a missing name always was.
	if input.Name == nil && input.DefaultResidency == nil {
		return nil, domain.ErrTeamNameInvalid()
	}
	team := &domain.Team{ProjectID: input.ProjectID, ID: input.TeamID}
	payload := domain.TeamPayload{}
	if input.Name != nil {
		name, err := domain.ValidateTeamName(*input.Name)
		if err != nil {
			return nil, err
		}
		team.Name = name
		payload.Name = name
	}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if input.Name != nil {
			if err := tx.Statements().UpdateTeam(ctx, team); err != nil {
				return err
			}
		}
		if input.DefaultResidency != nil {
			team.DefaultResidency = *input.DefaultResidency
			if err := tx.Statements().SetTeamDefaultResidency(ctx, team); err != nil {
				return err
			}
			residency := team.DefaultResidency
			payload.DefaultResidency = &residency
		}
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeTeamUpdated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  team.ProjectID,
			EntityType: "team",
			EntityID:   team.ID,
			Payload:    payload,
		})
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil, domain.ErrTeamAlreadyExists().WithParent(err)
		}
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrTeamNotFound()
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to update team")
	}
	return team, nil
}

type AddTeamMemberInput struct {
	ProjectID string
	TeamID    string
	UserID    string
}

// AddMember makes an active user of the team's project an active member of
// the active team. A membership that is already active, or that a concurrent
// request makes active first, is returned as it is, with no event. A
// membership that is not active is made active again and keeps its created_at.
func (s *TeamService) AddMember(ctx context.Context, input AddTeamMemberInput) (_ *domain.TeamMembership, err error) {
	ctx, end := startSpan(ctx, "TeamService.AddMember")
	defer end(&err)

	var membership *domain.TeamMembership
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// The team and then the user stay as read until the membership
		// commits: a deactivation of either, or a deletion of the user, that
		// overlaps waits and then removes the membership, or is waited for and
		// refuses the add. Team first, as a team's deactivation locks the
		// users it owns.
		if err := stmts.LockActiveTeam(ctx, input.ProjectID, input.TeamID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrTeamNotFound()
			}
			return err
		}
		if err := stmts.LockUser(ctx, input.ProjectID, input.UserID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrUserNotFound()
			}
			return err
		}
		user, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), input.ProjectID),
			database.Equal(database.Col(domain.UserFieldID), input.UserID),
		), UserQueryOptions{})
		if err != nil {
			return err
		}
		if user.Metadata.Status != domain.UserStatusActive {
			return domain.ErrTeamUserNotActive()
		}

		membership, err = stmts.GetTeamMembership(ctx, input.ProjectID, input.TeamID, input.UserID)
		switch {
		case err == nil && membership.Status == domain.MembershipStatusActive:
			return nil
		case err == nil:
			changed, err := stmts.UpdateTeamMembershipStatus(ctx, input.ProjectID, input.TeamID, input.UserID, domain.MembershipStatusActive)
			if err != nil {
				return err
			}
			if membership, err = stmts.GetTeamMembership(ctx, input.ProjectID, input.TeamID, input.UserID); err != nil {
				// The user was deleted since the read, with their memberships.
				if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
					return domain.ErrUserNotFound()
				}
				return err
			}
			if !changed {
				// A concurrent request made it active first and wrote the event.
				return nil
			}
		default:
			if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
				return err
			}
			membership = &domain.TeamMembership{
				ProjectID: input.ProjectID,
				TeamID:    input.TeamID,
				UserID:    input.UserID,
				Status:    domain.MembershipStatusActive,
			}
			if err := stmts.CreateTeamMembership(ctx, membership); err != nil {
				return err
			}
		}
		return emitMembershipUpdated(ctx, stmts, input.ProjectID, input.TeamID, input.UserID, membership.Status)
	})
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		// A second request inserted the same membership first: it wrote the
		// event, this one changed nothing.
		membership, err = s.v2Pool.Statements().GetTeamMembership(ctx, input.ProjectID, input.TeamID, input.UserID)
	}
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to add team member")
	}
	return membership, nil
}

// RemoveMember sets the user's membership of the team to removed and revokes
// the user's assignments limited to that team. A missing or already removed
// membership is success with no event, also when a concurrent request removes
// it first. The last active member of a team that owns a project is refused
// with proj.last_owner, and the team's last active admin, while other members
// stay, with team.last_admin.
func (s *TeamService) RemoveMember(ctx context.Context, projectID, teamID, userID string) (err error) {
	ctx, end := startSpan(ctx, "TeamService.RemoveMember")
	defer end(&err)

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		exists, err := stmts.UserExists(ctx, projectID, userID)
		if err != nil {
			return err
		}
		if !exists {
			return domain.ErrUserNotFound()
		}
		// The team first, held active, as SetRole and deleting the team take
		// it: the admins locked below are then never taken in the opposite
		// order by a deletion's update of every membership. A team that is
		// gone already ended the membership.
		if err := stmts.LockActiveTeam(ctx, projectID, teamID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return nil
			}
			return err
		}
		membership, err := stmts.GetTeamMembership(ctx, projectID, teamID, userID)
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return nil
			}
			return err
		}
		if membership.Status == domain.MembershipStatusRemoved {
			return nil
		}
		// After the read and before any write. After the read, so the check
		// counts the membership this removal is about: run earlier, it could
		// miss a member added in between and let another removal take the
		// team's last other owner. Before any write, because the check locks
		// the projects the team owns: a concurrent removal from the same team
		// waits there, and a write before that lock could deadlock against a
		// user deletion.
		if err := ensureProjectOwnerRemains(ctx, stmts, userID, teamID); err != nil {
			return err
		}
		admins, members, err := stmts.LockActiveTeamAdmins(ctx, projectID, teamID)
		if err != nil {
			return err
		}
		if isLastTeamAdmin(admins, userID) && members > 1 {
			return domain.ErrTeamLastAdmin()
		}
		changed, err := stmts.UpdateTeamMembershipStatus(ctx, projectID, teamID, userID, domain.MembershipStatusRemoved)
		if err != nil {
			return err
		}
		if !changed {
			// A concurrent request ended the membership first.
			return nil
		}
		held, err := stmts.ListAuthzAssignments(ctx, projectID, domain.AuthzPrincipalTypeUser, userID, false)
		if err != nil {
			return err
		}
		for _, asgn := range held {
			if asgn.ScopeKind != domain.AuthzScopeKindTeam || asgn.ScopeTeamID == nil || *asgn.ScopeTeamID != teamID {
				continue
			}
			if err := revokeOwnAssignment(ctx, stmts, projectID, asgn); err != nil {
				return err
			}
		}
		return emitMembershipUpdated(ctx, stmts, projectID, teamID, userID, domain.MembershipStatusRemoved)
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to remove team member")
	}
	return nil
}

func emitMembershipUpdated(ctx context.Context, stmts AllStatements, projectID, teamID, userID string, status domain.MembershipStatus) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeTeamMembershipUpdated,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  projectID,
		EntityType: "team",
		EntityID:   teamID,
		UserID:     userID,
		Payload: domain.TeamMembershipUpdatedPayload{
			UserID: userID,
			TeamID: teamID,
			Status: status.String(),
		},
	})
}

// Delete deactivates the team and cascades to its memberships and the users
// whose lifecycle it owns (ADR 024). The team is tombstoned, not erased, so it
// stays readable through [TeamService.Get] with status deactivated.
//
// Delete is idempotent: DeactivateTeam only touches an active team, so an
// unknown or already-deactivated team reports success without persisting any changes.
func (s *TeamService) Delete(ctx context.Context, projectID, teamID string) (err error) {
	ctx, end := startSpan(ctx, "TeamService.Delete")
	defer end(&err)

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		affected, err := teamsOfLifecycleUsers(ctx, tx.Statements(), projectID, teamID)
		if err != nil {
			return err
		}
		owningTeams, err := owningTeamsOf(ctx, tx.Statements(), affected)
		if err != nil {
			return err
		}
		administered, err := teamsWithAnAdmin(ctx, tx.Statements(), projectID, affected)
		if err != nil {
			return err
		}
		deactivation, err := tx.Statements().DeactivateTeamCascade(ctx, projectID, teamID)
		if err != nil {
			return err
		}
		if deactivation == nil {
			return nil
		}
		ownsAProject, err := NewPlatformAccess(projectID).TeamHoldsAProject(ctx, tx.Statements(), teamID)
		if err != nil {
			return err
		}
		if ownsAProject {
			return domain.ErrTeamOwnsProject()
		}
		if err := ensureOwningTeamsKeepAMember(ctx, tx.Statements(), projectID, owningTeams); err != nil {
			return err
		}
		if err := ensureCascadeLeavesAnAdmin(ctx, tx.Statements(), projectID, administered); err != nil {
			return err
		}
		if err := audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeTeamDeactivated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  projectID,
			EntityType: "team",
			EntityID:   teamID,
		}); err != nil {
			return err
		}
		return emitTeamDeactivation(ctx, tx.Statements(), projectID, deactivation)
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to delete team")
	}
	return nil
}

// lifecycleUsersPage is how many of the users a team's deactivation cascades
// to one statement reads.
const lifecycleUsersPage = 100

// teamsOfLifecycleUsers lists, before a team's deactivation cascades to the
// users whose lifecycle it owns (ADR 024), the other teams of projectID that
// have one of those users as an active member, in id order: the teams the
// cascade takes members from.
func teamsOfLifecycleUsers(ctx context.Context, stmts AllStatements, projectID, teamID string) ([]string, error) {
	teams := map[string]bool{}
	var cursor []byte
	// A check of the server's own, not a list the caller reads.
	listCtx := WithAuthzListUnrestricted(ctx)
	for {
		page, err := stmts.ListUsers(listCtx, &database.ListOptions[domain.UserField]{
			Filter: database.And(
				database.Equal(database.Col(domain.UserFieldProjectID), projectID),
				database.Equal(database.Col(domain.UserFieldLifecycleOwnerTeamID), teamID),
				database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
			),
			Pagination: database.Page[domain.UserField]{
				Limit: lifecycleUsersPage,
				OrderBy: database.OrderBy[domain.UserField]{
					Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldID)},
					Direction: database.OrderAsc,
				},
				Cursor: cursor,
			},
		}, UserQueryOptions{})
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the team's users")
		}
		for _, user := range page.Items {
			edges, err := stmts.ListAuthzMembershipEdgesByMember(ctx, projectID, domain.AuthzMemberTypeUser, user.ID)
			if err != nil {
				return nil, domain.ErrInternal(err).WithMessage("failed to list the user's teams")
			}
			for _, edge := range edges {
				if edge.SetType == domain.AuthzSetTypeTeam && edge.SetID != teamID {
					teams[edge.SetID] = true
				}
			}
		}
		if len(page.NextCursor) == 0 {
			break
		}
		cursor = page.NextCursor
	}
	ids := slices.Collect(maps.Keys(teams))
	slices.Sort(ids)
	return ids, nil
}

// owningTeamsOf returns those of teams that own a project, in their order.
func owningTeamsOf(ctx context.Context, stmts AllStatements, teams []string) ([]string, error) {
	var owning []string
	for _, team := range teams {
		owns, err := NewPlatformAccess("").TeamHoldsAProject(ctx, stmts, team)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to check project owners")
		}
		if owns {
			owning = append(owning, team)
		}
	}
	return owning, nil
}

// teamsWithAnAdmin returns those of teams of projectID that have an active
// admin, in their order.
func teamsWithAnAdmin(ctx context.Context, stmts AllStatements, projectID string, teams []string) ([]string, error) {
	var administered []string
	for _, team := range teams {
		has, err := stmts.HasActiveTeamAdmin(ctx, projectID, team)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to check team admins")
		}
		if has {
			administered = append(administered, team)
		}
	}
	return administered, nil
}

// ensureCascadeLeavesAnAdmin refuses, with team.last_admin, a team's
// deactivation whose cascade took the last active admin of another team that
// active members stay on: every team keeps an admin, as when the admin is
// removed or deleted. administered are the teams the cascade takes members
// from that had an admin before it; a team that had none is not the
// cascade's doing. The reads run after the cascade's writes, which hold the
// rows of the memberships they removed: a change that takes another admin
// of the same team at the same moment holds its admins' rows first
// (LockActiveTeamAdmins), so one of the two waits and the second sees the
// first. The transaction then changes nothing.
func ensureCascadeLeavesAnAdmin(ctx context.Context, stmts AllStatements, projectID string, administered []string) error {
	for _, team := range administered {
		has, err := stmts.HasActiveTeamAdmin(ctx, projectID, team)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to check team admins")
		}
		if has {
			continue
		}
		members, err := stmts.ListTeamMemberships(ctx, &database.ListOptions[domain.TeamMembershipField]{
			Filter: database.And(
				database.Equal(database.Col(domain.TeamMembershipFieldProjectID), projectID),
				database.Equal(database.Col(domain.TeamMembershipFieldTeamID), team),
				database.Equal(database.Col(domain.TeamMembershipFieldStatus), domain.MembershipStatusActive.String()),
			),
			Pagination: database.Page[domain.TeamMembershipField]{Limit: 1},
		})
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to check team members")
		}
		if len(members.Items) > 0 {
			return domain.ErrTeamLastAdmin().WithMessage("Deactivating this team deactivates the last active admin of team " + team + ". Make another member of that team its admin, then try again.")
		}
	}
	return nil
}

// ensureOwningTeamsKeepAMember refuses, after a team's deactivation cascaded,
// leaving any of owningTeams without an active admin (ADR 099 §2): deactivating a team is
// administration, not an identity-level security action, so it may no more
// end a project's last owner than removing them may (ADR 054 §8 and its
// amendment, #1231). The transaction then changes nothing.
func ensureOwningTeamsKeepAMember(ctx context.Context, stmts AllStatements, projectID string, owningTeams []string) error {
	var losing []string
	for _, team := range owningTeams {
		active, err := stmts.HasActiveTeamAdmin(ctx, projectID, team)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to check project owners")
		}
		if active {
			continue
		}
		held, err := NewPlatformAccess(projectID).ProjectsHeldBy(ctx, stmts, team)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to check project owners")
		}
		losing = append(losing, held...)
	}
	if len(losing) == 0 {
		return nil
	}
	slices.Sort(losing)
	losing = slices.Compact(losing)
	return domain.ErrProjectLastOwner(losing).WithMessage(projectLastOwnerMessage(losing))
}

// emitTeamDeactivation records a deactivation's cascade from the rows it
// changed: a team.membership.updated with status removed for each membership
// it removed, and a user.deactivated with reason team_deactivated for each
// user it deactivated.
func emitTeamDeactivation(ctx context.Context, stmts AllStatements, projectID string, deactivation *domain.TeamDeactivation) error {
	for _, membership := range deactivation.RemovedMemberships {
		if err := emitMembershipUpdated(ctx, stmts, projectID, membership.TeamID, membership.UserID, domain.MembershipStatusRemoved); err != nil {
			return err
		}
	}
	for _, role := range deactivation.RevokedRoles {
		if err := emitManagedGrant(ctx, stmts, domain.EventTypeRoleAssignmentDeleted, role, domain.NewRoleAssignmentDeletedPayload(role)); err != nil {
			return err
		}
	}
	for _, userID := range deactivation.DeactivatedUserIDs {
		if err := audit.Emit(ctx, stmts, audit.EmitSpec{
			Type:       domain.EventTypeUserDeactivated,
			Category:   domain.EventCategoryEntity,
			ProjectID:  projectID,
			EntityType: "user",
			EntityID:   userID,
			UserID:     userID,
			Payload:    domain.UserDeactivatedPayload{Reason: domain.UserDeactivatedReasonTeamDeactivated},
		}); err != nil {
			return err
		}
	}
	return nil
}

// teamRoleOf returns the role userID holds on the team teamID of projectID
// (ADR 099 §1), or nil. A member holds at most one: SetRole replaces it.
func teamRoleOf(ctx context.Context, stmts AllStatements, projectID, teamID, userID string) ([]*domain.AuthzAssignment, error) {
	held, err := stmts.ListAuthzAssignments(ctx, projectID, domain.AuthzPrincipalTypeUser, userID, false)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var roles []*domain.AuthzAssignment
	for _, a := range held {
		for _, role := range domain.ProjectRoles {
			if a.HoldsTeamRole(teamID, role, now) {
				roles = append(roles, a)
				break
			}
		}
	}
	return roles, nil
}

// GetRole returns the role userID holds on the team: team.role_not_found
// for an active member who holds none, team.member_not_found for a user who
// is no active member, so a mistyped user is not read as one without a role.
func (s *TeamService) GetRole(ctx context.Context, projectID, teamID, userID string) (_ *domain.AuthzAssignment, err error) {
	ctx, end := startSpan(ctx, "TeamService.GetRole")
	defer end(&err)

	roles, err := teamRoleOf(ctx, s.v2Pool.Statements(), projectID, teamID, userID)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the team role")
	}
	if len(roles) == 0 {
		membership, err := s.v2Pool.Statements().GetTeamMembership(ctx, projectID, teamID, userID)
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok || (err == nil && membership.Status != domain.MembershipStatusActive) {
			return nil, domain.ErrTeamMemberNotFound()
		}
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the team membership")
		}
		return nil, domain.ErrTeamRoleNotFound()
	}
	return strongestTeamRole(roles), nil
}

// strongestTeamRole is the admin role among roles, else editor, else viewer.
func strongestTeamRole(roles []*domain.AuthzAssignment) *domain.AuthzAssignment {
	for _, role := range []string{domain.ProjectRoleAdmin, domain.ProjectRoleEditor, domain.ProjectRoleViewer} {
		for _, a := range roles {
			if a.Relation == role {
				return a
			}
		}
	}
	return roles[0]
}

// SetRole gives an active member of the active team role on it, in place of
// the role they held there (ADR 099 §1). Setting the role a member already
// holds alone changes nothing and writes no event. Taking admin from the last
// active admin of a team that holds a project is proj.last_owner; from the
// last active admin of any other team, team.last_admin.
func (s *TeamService) SetRole(ctx context.Context, projectID, teamID, userID, role string) (_ *domain.AuthzAssignment, err error) {
	ctx, end := startSpan(ctx, "TeamService.SetRole")
	defer end(&err)

	if !slices.Contains(domain.ProjectRoles, role) {
		return nil, domain.ErrRequestInvalid().WithMessage("role must be one of admin, editor or viewer")
	}
	var given *domain.AuthzAssignment
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// Locks in the order adding and removing a member take them: the
		// team (held active, so a deactivation that overlaps waits and then
		// revokes the role), the user (held, so a deletion waits), the
		// projects the team owns (as a removal's last-owner check), then the
		// membership (FOR UPDATE, so a removal of it, or another role change
		// for the same member, waits for this one and then sees it).
		if err := stmts.LockActiveTeam(ctx, projectID, teamID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrTeamNotFound()
			}
			return err
		}
		if err := stmts.LockUser(ctx, projectID, userID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrUserNotFound()
			}
			return err
		}
		user, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserFieldID), userID),
		), UserQueryOptions{})
		if err != nil {
			return err
		}
		if user.Metadata.Status != domain.UserStatusActive {
			return domain.ErrTeamUserNotActive().WithMessage("The user is not active, so they cannot be given a role on the team.")
		}
		if _, err := lockProjectsOwnedThroughMember(ctx, stmts, userID, teamID); err != nil {
			return err
		}
		// The team's admins before the member: a change that could take the
		// last other admin waits here for one that is taking it.
		var admins []string
		if role != domain.ProjectRoleAdmin {
			if admins, _, err = stmts.LockActiveTeamAdmins(ctx, projectID, teamID); err != nil {
				return err
			}
		}
		if err := stmts.LockActiveTeamMembership(ctx, projectID, teamID, userID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrTeamMemberNotFound()
			}
			return err
		}
		held, err := teamRoleOf(ctx, stmts, projectID, teamID, userID)
		if err != nil {
			return err
		}
		if len(held) == 1 && held[0].Relation == role {
			given = held[0]
			return nil
		}
		if role != domain.ProjectRoleAdmin && slices.ContainsFunc(held, func(a *domain.AuthzAssignment) bool {
			return a.Relation == domain.ProjectRoleAdmin
		}) {
			if err := ensureProjectOwnerRemains(ctx, stmts, userID, teamID); err != nil {
				return err
			}
			if isLastTeamAdmin(admins, userID) {
				return domain.ErrTeamLastAdmin()
			}
		}
		for _, a := range held {
			if err := revokeOwnAssignment(ctx, stmts, projectID, a); err != nil {
				return err
			}
		}
		given = domain.NewTeamRoleAssignment(projectID, teamID, userID, role)
		if err := stmts.CreateAuthzAssignment(ctx, given); err != nil {
			return err
		}
		return emitManagedGrant(ctx, stmts, domain.EventTypeRoleAssignmentCreated, given, domain.NewRoleAssignmentCreatedPayload(given))
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to set the team role")
	}
	return given, nil
}

// RemoveRole takes userID's role on the team away; they stay a member. A
// user who holds none is success with no event. Taking admin from the last
// active admin of a team that holds a project is proj.last_owner; from the
// last active admin of any other team, team.last_admin, also when they are its
// only member: they stay one.
func (s *TeamService) RemoveRole(ctx context.Context, projectID, teamID, userID string) (err error) {
	ctx, end := startSpan(ctx, "TeamService.RemoveRole")
	defer end(&err)

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		exists, err := stmts.UserExists(ctx, projectID, userID)
		if err != nil {
			return err
		}
		if !exists {
			return domain.ErrUserNotFound()
		}
		// The order SetRole and removing a member lock in: the team, the
		// projects the team owns, the team's admins, then the membership, so a role change for the same
		// member waits for this one. A user who is no active member of the
		// team holds no role on it: removing the membership revoked them.
		if err := stmts.LockActiveTeam(ctx, projectID, teamID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return nil
			}
			return err
		}
		if _, err := lockProjectsOwnedThroughMember(ctx, stmts, userID, teamID); err != nil {
			return err
		}
		admins, _, err := stmts.LockActiveTeamAdmins(ctx, projectID, teamID)
		if err != nil {
			return err
		}
		if err := stmts.LockActiveTeamMembership(ctx, projectID, teamID, userID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return nil
			}
			return err
		}
		held, err := teamRoleOf(ctx, stmts, projectID, teamID, userID)
		if err != nil || len(held) == 0 {
			return err
		}
		if slices.ContainsFunc(held, func(a *domain.AuthzAssignment) bool {
			return a.Relation == domain.ProjectRoleAdmin
		}) {
			if err := ensureProjectOwnerRemains(ctx, stmts, userID, teamID); err != nil {
				return err
			}
			if isLastTeamAdmin(admins, userID) {
				return domain.ErrTeamLastAdmin()
			}
		}
		for _, a := range held {
			if err := revokeOwnAssignment(ctx, stmts, projectID, a); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to remove the team role")
	}
	return nil
}

// isLastTeamAdmin reports whether userID is the only one of the team's active
// admins, as [TeamMembershipStatements.LockActiveTeamAdmins] lists them. A
// team that has none already is left alone, as a project whose team has none
// is by [ensureProjectOwnerRemains].
func isLastTeamAdmin(admins []string, userID string) bool {
	return len(admins) == 1 && admins[0] == userID
}
