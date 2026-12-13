package api

import (
	"context"
	"errors"
	"strings"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A person signed in to the platform may create a team of the platform
// project without a role there (ADR 101, decided after review). They become
// its first member and its admin (team.admin, ADR 099 §1). Team admins and
// platform admins rename the team, change its members and deactivate it
// through the team gates, which ask the team's own roles beside the
// project's; a member who is no team admin reads it and nothing more.
//
// On the platform project nobody but a platform admin takes a user out of
// the personal team sign-in made for them (which owns what they create and
// claim), adds anyone else to it or deactivates it. Customers' own team
// names stay clear of the names personal teams get.

// platformPerson returns the user a person's credential signed in to
// projectID as, when projectID is the platform project.
func (h *Handler) platformPerson(ctx context.Context, projectID string) (string, bool) {
	if !h.platformHomed(projectID) {
		return "", false
	}
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.PrincipalID == "" || scope.ProjectID != projectID {
		return "", false
	}
	return scope.PrincipalID, true
}

// orPlatformTeamMember answers a read of a team the project's roles refused
// (gateErr): an active member of the team, signed in to the platform, reads a
// team of the platform project, and the platform project is the team's. Anyone else gets gateErr unchanged, so the refusal (and whether the
// team exists) reads as it did. A server fault, and a team already gone,
// pass through untouched.
func (h *Handler) orPlatformTeamMember(ctx context.Context, teamID string, gateErr error) (string, error) {
	if errors.Is(gateErr, errResourceGone) || domain.IsServerFault(gateErr) || h.pool == nil {
		return "", gateErr
	}
	if _, ok := errors.AsType[domain.Error](gateErr); !ok {
		return "", gateErr
	}
	platform := h.platformProjectID
	if _, ok := h.platformPerson(ctx, platform); !ok {
		return "", gateErr
	}
	if pathProject, onPath := PathProject(ctx); onPath && pathProject != platform {
		return "", gateErr
	}
	scope, _ := GetScopeContext(ctx)
	member, err := teamMember(ctx, h.pool.Statements(), scope, platform, teamID)
	if err != nil {
		return "", err
	}
	if !member {
		return "", gateErr
	}
	return platform, nil
}

// personalTeamGuarded reports whether the personal-team rules hold for the
// caller on projectID: on the platform project, for anyone but a platform
// admin.
func (h *Handler) personalTeamGuarded(ctx context.Context, projectID string) (bool, error) {
	if !h.platformHomed(projectID) || h.pool == nil {
		return false, nil
	}
	scope, ok := GetScopeContext(ctx)
	if !ok {
		return true, nil
	}
	platformAdmin, err := h.platformAdminWith(ctx, resolver.New(), scope)
	if err != nil {
		return false, err
	}
	return !platformAdmin, nil
}

// refuseLeavingPersonalTeam refuses taking userID out of the team that is
// their personal team.
func (h *Handler) refuseLeavingPersonalTeam(ctx context.Context, projectID, teamID, userID string) error {
	guarded, err := h.personalTeamGuarded(ctx, projectID)
	if err != nil || !guarded {
		return err
	}
	return h.refusePersonalTeamOf(ctx, projectID, teamID, userID)
}

// refusePersonalTeamStepDown refuses taking team admin from userID on the
// team that is their personal team: its owner keeps admin on it, since it
// holds what they create and claim.
func (h *Handler) refusePersonalTeamStepDown(ctx context.Context, projectID, teamID, userID string) error {
	guarded, err := h.personalTeamGuarded(ctx, projectID)
	if err != nil || !guarded {
		return err
	}
	personal, err := personalTeamOf(ctx, h.pool.Statements(), projectID, teamID, userID)
	if err != nil {
		return err
	}
	if personal {
		return coverRefused(teamAccess, domain.AuthzRefusalPersonalTeam,
			"the team is the personal team of this member, who keeps admin on it: only a platform admin takes it")
	}
	return nil
}

// refuseJoiningPersonalTeam refuses adding anyone but its owner to a team
// sign-in made as someone's personal team: for now a personal team holds its
// owner alone. Other teams take members as before.
func (h *Handler) refuseJoiningPersonalTeam(ctx context.Context, projectID, teamID, userID string) error {
	guarded, err := h.personalTeamGuarded(ctx, projectID)
	if err != nil || !guarded {
		return err
	}
	team, err := h.teamService.Get(ctx, projectID, teamID)
	if err != nil {
		return err
	}
	if team.PersonalOwnerUserID != "" && team.PersonalOwnerUserID != userID {
		return coverRefused(teamAccess, domain.AuthzRefusalPersonalTeam,
			"the team is the personal team of its owner and holds them alone: only a platform admin adds anyone to it")
	}
	return nil
}

// refusePersonalTeamDeactivation refuses deactivating a team that is the
// personal team of one of its active members.
func (h *Handler) refusePersonalTeamDeactivation(ctx context.Context, projectID, teamID string) error {
	guarded, err := h.personalTeamGuarded(ctx, projectID)
	if err != nil || !guarded {
		return err
	}
	members, err := activeTeamMembers(ctx, h, projectID, teamID)
	if err != nil {
		return err
	}
	for _, m := range members {
		if err := h.refusePersonalTeamOf(ctx, projectID, teamID, m.UserID); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) refusePersonalTeamOf(ctx context.Context, projectID, teamID, userID string) error {
	personal, err := personalTeamOf(ctx, h.pool.Statements(), projectID, teamID, userID)
	if err != nil {
		return err
	}
	if personal {
		return coverRefused(teamAccess, domain.AuthzRefusalPersonalTeam,
			"the team is the personal team of one of its members, which owns what they create and claim: only a platform admin takes them out of it or deactivates it")
	}
	return nil
}

// personalTeamOf reports whether teamID is the personal team sign-in made
// for userID ([domain.Team.PersonalOwnerUserID]). Roles do not decide it, so
// the guards that keep a user in their personal team hold whatever anyone
// grants or takes on it.
func personalTeamOf(ctx context.Context, stmts service.AllStatements, projectID, teamID, userID string) (bool, error) {
	personal, err := stmts.GetPersonalTeamMembership(ctx, projectID, userID)
	if errors.Is(err, new(database.NoRowFoundError)) {
		return false, nil
	}
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to read the user's personal team")
	}
	return personal.TeamID == teamID, nil
}

// activeTeamMembers lists the team's active memberships.
func activeTeamMembers(ctx context.Context, h *Handler, projectID, teamID string) ([]*domain.TeamMembership, error) {
	var members []*domain.TeamMembership
	var cursor []byte
	for {
		page, err := h.pool.Statements().ListTeamMemberships(ctx, &database.ListOptions[domain.TeamMembershipField]{
			Filter: database.And(
				database.Equal(database.Col(domain.TeamMembershipFieldProjectID), projectID),
				database.Equal(database.Col(domain.TeamMembershipFieldTeamID), teamID),
				database.Equal(database.Col(domain.TeamMembershipFieldStatus), domain.MembershipStatusActive.String()),
			),
			Pagination: database.Page[domain.TeamMembershipField]{
				Limit: 100,
				OrderBy: database.OrderBy[domain.TeamMembershipField]{
					Columns:   []database.Column[domain.TeamMembershipField]{database.Col(domain.TeamMembershipFieldUserID)},
					Direction: database.OrderAsc,
				},
				Cursor: cursor,
			},
		})
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to list the team's members")
		}
		members = append(members, page.Items...)
		if len(page.NextCursor) == 0 {
			return members, nil
		}
		cursor = page.NextCursor
	}
}

// requirePersonMayCreateTeam holds a person creating a team of the platform
// project without a role there to PlatformTeamsPerPerson memberships.
func (h *Handler) requirePersonMayCreateTeam(ctx context.Context, projectID, userID string) error {
	page, err := h.pool.Statements().ListTeamMemberships(ctx, &database.ListOptions[domain.TeamMembershipField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TeamMembershipFieldProjectID), projectID),
			database.Equal(database.Col(domain.TeamMembershipFieldUserID), userID),
			database.Equal(database.Col(domain.TeamMembershipFieldStatus), domain.MembershipStatusActive.String()),
		),
		Pagination: database.Page[domain.TeamMembershipField]{
			Limit: domain.PlatformTeamsPerPerson,
			OrderBy: database.OrderBy[domain.TeamMembershipField]{
				Columns:   []database.Column[domain.TeamMembershipField]{database.Col(domain.TeamMembershipFieldTeamID)},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to count the person's teams")
	}
	if len(page.Items) >= domain.PlatformTeamsPerPerson {
		return coverRefused(teamAccess, domain.AuthzRefusalTeamLimit,
			"you are a member of as many teams as a person creates teams up to: leave one first")
	}
	return nil
}

// refuseReservedTeamName keeps the personal teams' names (the prefix and a
// SHA-256 in hex) to the server: a team that took a user's personal team name
// would keep that user from ever getting one. Names are unique regardless of
// case, so the check is too.
func refuseReservedTeamName(name string) error {
	trimmed := strings.ToLower(strings.TrimSpace(name))
	prefix := strings.ToLower(domain.PersonalTeamNamePrefix)
	rest, ok := strings.CutPrefix(trimmed, prefix)
	if !ok || len(rest) != 64 || strings.Trim(rest, "0123456789abcdef") != "" {
		return nil
	}
	return domain.ErrTeamNameInvalid().WithMessage("this name is the one the server gives a personal team: choose another")
}
