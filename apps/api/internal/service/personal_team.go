package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// PersonalTeamEnsurer guarantees a platform-project user a team — the team
// `claim/complete` attaches claimed projects to (ADR 046 §2, #527).
//
// The requirement is only that a registered user *has* a team. Its owner may
// rename it; for now nobody but a platform admin adds other members to it.
// What makes it personal is that this ensure made it for the user and says so
// on the team ([domain.Team.PersonalOwnerUserID]),
// read by `personalTeamForUserStmt`, shared with the claim service. Roles do
// not decide it: any team admin can add a user who has no team yet, even as
// admin, and that team must not become the one the user's projects go to.
//
// An idempotent *ensure* rather than a create: it runs on session exchange —
// the one credential-agnostic point every registration and every sign-in
// passes through before any authenticated call — best-effort, so users created
// before the effect existed converge on their next sign-in too.
type PersonalTeamEnsurer interface {
	// EnsurePersonalTeam is a no-op outside the platform project and for users
	// it already made a team for. Otherwise it creates the team,
	// its membership and the user's owner grant on it in one transaction.
	EnsurePersonalTeam(ctx context.Context, projectID, userID string) error
}

type personalTeamService struct {
	v2Pool StatementPool
	// platformProjectID is PlatformConfig.ProvisioningProjectID: the built-in
	// platform id when the deployment opted in via platform.bootstrap_project,
	// empty otherwise. Empty makes every call a no-op: a deployment that did
	// not opt in must never mint teams for its end users (#605, #736).
	platformProjectID string
}

// NewPersonalTeamService wires the ensurer.
func NewPersonalTeamService(
	v2Pool StatementPool,
	platformProjectID string,
) PersonalTeamEnsurer {
	return &personalTeamService{
		v2Pool:            v2Pool,
		platformProjectID: platformProjectID,
	}
}

func (s *personalTeamService) EnsurePersonalTeam(ctx context.Context, projectID, userID string) (err error) {
	ctx, end := startSpan(ctx, "PersonalTeamService.EnsurePersonalTeam")
	defer end(&err)

	// Teams-on-registration is a platform-plane concept: every registration in
	// every customer project passes through the same funnel, and none of those
	// may mint teams. A silent no-op, not an error — off-platform callers are
	// the normal case.
	if s.platformProjectID == "" || projectID != s.platformProjectID {
		return nil
	}

	// The team sign-in made for the user decides, whatever roles they hold
	// anywhere. Asking for their membership of it rather than the resolved
	// team is what tells "has none" apart from "has one that is not active",
	// which GetPersonalTeamForUser collapses.
	membership, err := s.v2Pool.Statements().GetPersonalTeamMembership(ctx, projectID, userID)
	if isNoRowFound(err) {
		// A personal team made before teams recorded their owner still
		// carries the name reserved for this user: adopt it rather than
		// collide with it on the name below.
		switch aerr := s.v2Pool.Statements().AdoptPersonalTeam(ctx, projectID, userID, personalTeamName(userID)); {
		case aerr == nil:
			membership, err = s.v2Pool.Statements().GetPersonalTeamMembership(ctx, projectID, userID)
		case isNoRowFound(aerr):
		default:
			return domain.ErrInternal(aerr).WithMessage(fmt.Sprintf("failed adopting the personal team of user %s", userID))
		}
	}
	switch {
	case err == nil:
		if membership.Status == domain.MembershipStatusActive {
			return nil
		}
		// Not active, so the ensure must not provision: claim keeps resolving
		// this team, so a second team would not restore the claim and would
		// leave a stray team behind. Report the state instead of succeeding
		// silently, so a caller can say something more useful than "you have
		// no team".
		//
		// A deactivated team reaches us as a removed membership: DeactivateTeam
		// cascades the status to every membership it owns.
		return domain.ErrPersonalTeamNotActive(membership.Status.String())
	case isNoRowFound(err):
		// The only provisionable state: no team was made for this user yet.
		// Teams they were added to, as admin or not, stay as they are.
	default:
		return domain.ErrInternal(err).WithMessage(fmt.Sprintf("failed fetching the personal team membership of user %s", userID))
	}

	team, err := domain.NewTeam(projectID, personalTeamName(userID))
	if err != nil {
		return err
	}
	team.PersonalOwnerUserID = userID

	actorHuman := domain.EventActorTypeHuman
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		// CreateTeam mints the team id; CreateTeamMembership maintains the
		// authz membership edge itself, so the pair is complete provisioning.
		if err := tx.Statements().CreateTeam(ctx, team); err != nil {
			return err
		}
		if err := audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeTeamCreated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  team.ProjectID,
			EntityType: "team",
			EntityID:   team.ID,
			ActorID:    &userID,
			ActorType:  &actorHuman,
			Payload:    domain.TeamPayload{Name: team.Name},
		}); err != nil {
			return err
		}
		if err := tx.Statements().CreateTeamMembership(ctx, &domain.TeamMembership{
			ProjectID: projectID,
			TeamID:    team.ID,
			UserID:    userID,
			Status:    domain.MembershipStatusActive,
		}); err != nil {
			return err
		}
		if err := audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeTeamMembershipUpdated,
			Category:   domain.EventCategoryAdmin,
			ProjectID:  projectID,
			EntityType: "team",
			EntityID:   team.ID,
			UserID:     userID,
			ActorID:    &userID,
			ActorType:  &actorHuman,
			Payload: domain.TeamMembershipUpdatedPayload{
				UserID: userID,
				TeamID: team.ID,
				Status: domain.MembershipStatusActive.String(),
			},
		}); err != nil {
			return err
		}
		// Membership grants nothing (ADR 054 §1); this is what lets the user
		// rename the team they were given.
		owner := domain.NewPersonalTeamOwnerAssignment(projectID, team.ID, userID)
		if err := tx.Statements().CreateAuthzAssignment(ctx, owner); err != nil {
			return err
		}
		// The exchange's caller is the app, so name the user as actor the
		// way team.created and team.membership.updated do in this TX.
		return emitRoleAssignmentCreated(ctx, tx.Statements(), owner, &userID, &actorHuman)
	})

	if err != nil {
		// The name is deterministic per user, and a user has at most one team
		// made for them, so a unique violation means a concurrent ensure for
		// THIS user won the insert between our membership check and our create. If it has committed, it committed team AND
		// membership together and we are already provisioned: converge.
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			if m, rerr := s.v2Pool.Statements().GetPersonalTeamMembership(ctx, projectID, userID); rerr == nil {
				if m.Status != domain.MembershipStatusActive {
					return domain.ErrPersonalTeamNotActive(m.Status.String())
				}
				return nil
			}
		}
		// The winner had not committed yet. Report rather than retry under
		// another name: retrying is what would produce the second team. Both
		// call sites are best-effort and only log, and the next sign-in ensures
		// again, by which point the winner has committed.
		return domain.ErrInternal(err).WithMessage(fmt.Sprintf("failed creating team for user %s", userID))
	}

	return nil
}

func isNoRowFound(err error) bool {
	_, ok := errors.AsType[*database.NoRowFoundError](err)
	return ok
}

// personalTeamName derives the team's name from the user id alone. This is what
// limits a user to one team: team names are unique per project, so a name that
// is a pure function of the user id is the closest thing the schema has to a
// one-team-per-user constraint, and the database enforces it. Two ensures
// racing therefore compute the same name and one loses the insert, instead of
// both succeeding under different names and minting two teams.
//
// It hashes the id rather than embedding it, because the raw id is not safe to
// build a team name out of. User ids are caller-supplied for bootstrap imports
// and carry no length limit and a case-sensitive collation, while team names
// are capped at TeamNameMaxLength and unique case-insensitively. Embedding the
// id therefore
// breaks in two ways that never recover, since the same name is recomputed on
// every later attempt: a long id yields a name NewTeam rejects outright, and
// two ids differing only in case collide, permanently blocking whichever user
// arrives second. The digest is fixed-length and single-case, so neither
// applies, and it stays deterministic, distinct per user, and unguessable —
// the three properties ADR 046 §4 asks of it.
//
// The name is a placeholder, not an identifier. It is renameable via
// PATCH /teams/{id}, and renaming is safe because later ensures short-circuit
// on the membership and never recompute it.
func personalTeamName(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	return domain.PersonalTeamNamePrefix + hex.EncodeToString(sum[:])
}
