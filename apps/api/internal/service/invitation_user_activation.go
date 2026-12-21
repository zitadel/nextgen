package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// AcceptUserActivation marks a pending user_activation invitation accepted
// inside the caller's write transaction. Password reset_credential and
// passkey enrollment both use this completer so accept authority, journey
// correlation, and the accepted event stay in one place.
func (s *InvitationService) AcceptUserActivation(
	ctx context.Context,
	stmts AllStatements,
	projectID, invitationID, userID string,
) (err error) {
	ctx, end := startSpan(ctx, "InvitationService.AcceptUserActivation")
	defer end(&err)

	entity, err := stmts.GetInvitationByID(ctx, projectID, invitationID)
	if err != nil {
		return fmt.Errorf("accept user activation: load: %w", notPendingOnMiss(err))
	}
	audit.JoinCorrelation(ctx, entity.JourneyID)
	if entity.Type != domain.InvitationTypeUserActivation {
		return domain.ErrInvitationInvalid().WithDetails("invitation is not a user_activation invite")
	}
	if entity.UserActivation == nil || entity.UserActivation.UserID != userID {
		return domain.ErrInvitationInvalid().WithDetails("invitation is not bound to this user")
	}
	// Strict: a second attempt that redeemed the same pending token must not
	// succeed after the first accepted it. The same attempt's passkey upsell
	// skips this call once that attempt has already set a password.
	if err := ensureInvitationAcceptAuthority(ctx, stmts, s.platformProjectID, s.projectRole, entity); err != nil {
		return err
	}
	now := time.Now().UTC()
	accepted, err := stmts.ChangeInvitationStatus(ctx, projectID, invitationID, domain.InvitationStatusAccepted, userID, now)
	if err != nil {
		return fmt.Errorf("accept user activation: %w", notPendingOnMiss(err))
	}
	return emitInvitationAccepted(ctx, stmts, accepted, userID)
}

// acceptUserActivationAction runs [InvitationService.AcceptUserActivation]
// as a [UserAction]. It holds the service (not a bare func) so
// gen_openapi_errors can follow the call into accept authority.
type acceptUserActivationAction struct {
	svc          *InvitationService
	projectID    string
	invitationID string
	userID       string
}

// NewAcceptUserActivationAction builds the UserAction reset_credential runs
// after setting the invitee's password.
func NewAcceptUserActivationAction(svc *InvitationService, projectID, invitationID, userID string) UserAction {
	return &acceptUserActivationAction{
		svc:          svc,
		projectID:    projectID,
		invitationID: invitationID,
		userID:       userID,
	}
}

func (a *acceptUserActivationAction) Prepare(context.Context) error { return nil }

func (a *acceptUserActivationAction) Apply(ctx context.Context, stmts AllStatements) error {
	if a.svc == nil {
		return domain.ErrInternal(fmt.Errorf("accept user activation: not configured"))
	}
	return a.svc.AcceptUserActivation(ctx, stmts, a.projectID, a.invitationID, a.userID)
}

var _ UserAction = (*acceptUserActivationAction)(nil)

// activationLoginURL loads the project and returns its validated
// invitation_login_url. Fail-fast before the create transaction; eligibility
// checks run under the project lock.
func (s *InvitationService) activationLoginURL(ctx context.Context, projectID string) (string, error) {
	project, err := s.db.Statements().GetProjectByID(ctx, projectID)
	if err != nil {
		return "", mapInvitationError(err, "failed to load project for invitation")
	}
	if project.InvitationLoginURL == "" {
		return "", domain.ErrInvitationLoginURLRequired()
	}
	return validateInvitationLoginURL(project.InvitationLoginURL, project.Origins)
}

func validateInvitationLoginURL(raw string, origins []domain.Origin) (string, error) {
	parsed, err := httputil.ParseRedirectTarget(raw)
	if err != nil {
		return "", domain.ErrInvitationLoginURLInvalid().WithParent(err)
	}
	origin := parsed.Scheme + "://" + parsed.Host
	if domain.IsLoopbackOrigin(origin) {
		return parsed.String(), nil
	}
	if _, ok := domain.MatchOrigin(origins, origin); !ok {
		return "", domain.ErrInvitationLoginURLInvalid()
	}
	return parsed.String(), nil
}

// prepareUserActivationUnderLock refuses when the user is missing, not
// active, already has a durable sign-in method, or already holds a pending
// activation link. Call it after any replace has deleted the original.
func (s *InvitationService) prepareUserActivationUnderLock(
	ctx context.Context,
	stmts AllStatements,
	entity *domain.Invitation,
	now time.Time,
) error {
	if entity.UserActivation == nil {
		return domain.ErrInternal(fmt.Errorf("user_activation invitation has no payload"))
	}
	userID := entity.UserActivation.UserID
	user, err := stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), entity.ProjectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), UserQueryOptions{})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrUserNotFound()
		}
		return domain.ErrInternal(err).WithMessage("failed to load user for invitation")
	}
	if user.Metadata.Status != domain.UserStatusActive {
		return domain.ErrInvitationUserNotActive()
	}
	active, err := UserHasDurableSignInMethod(ctx, stmts, entity.ProjectID, userID)
	if err != nil {
		return err
	}
	if active {
		return domain.ErrInvitationUserAlreadyActive()
	}
	return refuseDuplicatePendingActivation(ctx, stmts, entity.ProjectID, userID, now)
}

// refuseDuplicatePendingActivation refuses a second live activation link for
// the same user. Call it after any replace has deleted the original so a
// renew of that user's link still succeeds.
func refuseDuplicatePendingActivation(
	ctx context.Context,
	stmts InvitationStatements,
	projectID, userID string,
	now time.Time,
) error {
	exists, err := stmts.HasPendingUserActivation(ctx, projectID, userID, now)
	if err != nil {
		return err
	}
	if exists {
		return domain.ErrInvitationPendingExists()
	}
	return nil
}

// matchInvitationReplacement refuses a replace that changes the invitation's
// type, or a user_activation replace that changes the bound user. A nil
// activation payload is a stored fault, not a client mistake.
func matchInvitationReplacement(original, replacement *domain.Invitation) error {
	if original.Type != replacement.Type {
		return domain.ErrInvitationInvalid().WithDetails("replacement must keep the original invitation type")
	}
	if original.Type != domain.InvitationTypeUserActivation {
		return nil
	}
	if original.UserActivation == nil || replacement.UserActivation == nil {
		return domain.ErrInternal(fmt.Errorf("user_activation invitation missing payload"))
	}
	if original.UserActivation.UserID != replacement.UserActivation.UserID {
		return domain.ErrInvitationInvalid().WithDetails("replacement must keep the original user_activation user")
	}
	return nil
}

func refuseAPIRedeem(entity *domain.Invitation) error {
	if entity.Type == domain.InvitationTypeUserActivation {
		return domain.ErrInvitationRedeemViaFlow()
	}
	return nil
}

func invitationLink(consoleBaseURL, activationLoginURL string, typ domain.InvitationType, token string) (string, error) {
	switch typ {
	case domain.InvitationTypeProjectMember:
		return consoleBaseURL + "/invitations/accept#token=" + token, nil
	case domain.InvitationTypeUserActivation:
		u, err := url.Parse(activationLoginURL)
		if err != nil {
			return "", domain.ErrInvitationLoginURLInvalid().WithParent(err)
		}
		q := u.Query()
		q.Set("purpose", "invite")
		u.RawQuery = q.Encode()
		u.Fragment = "token=" + token
		return u.String(), nil
	default:
		return "", domain.ErrNotImplemented()
	}
}
