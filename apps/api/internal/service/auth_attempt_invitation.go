package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// verifyInvitationProof redeems a user_activation invitation token onto the
// attempt: pin invitation + user factors, leave the invitation pending until
// a credential mutation accepts it via [InvitationService.AcceptUserActivation].
func (s *authAttemptService) verifyInvitationProof(
	ctx context.Context,
	attempt *domain.AuthAttempt,
	p InvitationProof,
	challengeID string,
) (domain.AuthChallenge, domain.AuthFactor, func(context.Context, AllStatements) error, error) {
	invitationChallenge, pinnedUser, err := attempt.PrepareInvitationVerification(challengeID)
	if err != nil {
		return nil, nil, nil, err
	}
	now := time.Now().UTC()
	invite, err := pendingInvitationByToken(ctx, s.stmts.Statements(), p.Token, now)
	if err != nil {
		// Only not-found / not-pending are rejected proofs. Other failures
		// (DB outage) must stay server errors and must not record a failed check.
		if errors.Is(err, domain.ErrInvitationNotFound()) || errors.Is(err, domain.ErrInvitationNotPending()) {
			return invitationChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(err)
		}
		return nil, nil, nil, err
	}
	if invite.ProjectID != attempt.ProjectID {
		return invitationChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(domain.ErrInvitationNotFound())
	}
	if invite.Type != domain.InvitationTypeUserActivation || invite.UserActivation == nil || invite.UserActivation.UserID == "" {
		// Only user_activation redeems in the invite flow; other types keep
		// the console accept path and look like an unknown token here.
		return invitationChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(domain.ErrInvitationNotFound())
	}
	userID := invite.UserActivation.UserID
	if pinnedUser != nil && pinnedUser.UserID != userID {
		return invitationChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(
			domain.ErrAuthAttemptInvalidRequest().WithMessage("The invitation does not match the identified user."),
		)
	}
	stmts := s.stmts.Statements()
	if s.invitations != nil {
		if err := ensureInvitationAcceptAuthority(ctx, stmts, s.invitations.platformProjectID, s.invitations.projectRole, invite); err != nil {
			if errors.Is(err, domain.ErrInvitationInviterNotAdmin()) ||
				errors.Is(err, domain.ErrInvitationProjectUnclaimed()) {
				return invitationChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(err)
			}
			return nil, nil, nil, err
		}
	}
	// Re-check at redeem: credentials set after create must refuse the link.
	active, err := UserHasDurableSignInMethod(ctx, stmts, invite.ProjectID, userID)
	if err != nil {
		return nil, nil, nil, err
	}
	if active {
		return invitationChallenge, nil, nil, domain.ErrAuthAttemptProofRejected(domain.ErrInvitationUserAlreadyActive())
	}
	// Invitation stays pending until a credential mutation accepts it.
	// Pin the user factor in the same success transaction as the
	// invitation factor (discoverable passkey does the same for user).
	invitationFactor := attempt.SetInvitationFactor(invite.ID)
	userFactor := attempt.SetUserFactor(&domain.User{ID: userID})
	txExtra := func(ctx context.Context, stmts AllStatements) error {
		if pinnedUser != nil {
			return nil
		}
		_, err := recordDirectAuthFactor(ctx, stmts, attempt, userFactor)
		return err
	}
	return invitationChallenge, invitationFactor, txExtra, nil
}

// acceptInvitationOnEnrollment accepts a verified user_activation invitation
// when invite passkey enrollment completes (same moment as reset_credential).
func (s *authAttemptService) acceptInvitationOnEnrollment(
	ctx context.Context,
	stmts AllStatements,
	attempt *domain.AuthAttempt,
	registrationChallenge *domain.AuthChallengePasskeyRegistration,
) error {
	invitation, hasInvitation := domain.CheckAs[*domain.AuthFactorInvitation](attempt, domain.AuthCheckTypeInvitation)
	if !hasInvitation || registrationChallenge.Provisional {
		return nil
	}
	if s.invitations == nil {
		return domain.ErrInternal(fmt.Errorf("accept user activation: not configured"))
	}
	// This attempt's password step already accepted the invite. A revoked or
	// expired link, or one another attempt accepted, still fails the write.
	if attemptEstablishedInvitePassword(attempt) {
		return nil
	}
	return s.invitations.AcceptUserActivation(ctx, stmts, attempt.ProjectID, invitation.InvitationID, registrationChallenge.UserID)
}

// guardInviteCredential refuses an invite enrollment when the user gained a
// sign-in method after redeem and before this credential is stored. A
// password this same attempt already set is the activation itself.
func (s *authAttemptService) guardInviteCredential(
	ctx context.Context,
	stmts AllStatements,
	attempt *domain.AuthAttempt,
	userID string,
) error {
	_, hasInvitation := domain.CheckAs[*domain.AuthFactorInvitation](attempt, domain.AuthCheckTypeInvitation)
	if !hasInvitation || attemptEstablishedInvitePassword(attempt) {
		return nil
	}
	return refuseDurableSignIn(ctx, stmts, attempt.ProjectID, userID)
}

// attemptEstablishedInvitePassword reports that reset_credential on this
// attempt already set the password and accepted the invitation together.
func attemptEstablishedInvitePassword(attempt *domain.AuthAttempt) bool {
	_, ok := domain.CheckAs[*domain.AuthFactorPassword](attempt, domain.AuthCheckTypePassword)
	return ok
}

// refuseDurableSignIn rejects an activation whose user can already sign in.
func refuseDurableSignIn(ctx context.Context, stmts AllStatements, projectID, userID string) error {
	active, err := UserHasDurableSignInMethod(ctx, stmts, projectID, userID)
	if err != nil {
		return err
	}
	if active {
		return domain.ErrInvitationUserAlreadyActive()
	}
	return nil
}
