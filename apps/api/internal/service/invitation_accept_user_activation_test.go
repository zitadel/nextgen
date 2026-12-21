package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestInvitationService_AcceptUserActivation(t *testing.T) {
	t.Parallel()

	const userID = "user_inactive"

	t.Run("accepts a pending user_activation and joins its journey", func(t *testing.T) {
		t.Parallel()
		svc, s, _, events := newMockedInvitationService(t, grantPlatformProjID)
		entity := pendingUserActivation(new("user_admin"))
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, entity.ID).Return(entity, nil)
		expectClaimedProject(s, invitationProjectID)
		expectStatusChange(s, entity, domain.InvitationStatusAccepted, userID)

		ctx := middleware.WithCorrelation(t.Context())
		err := svc.AcceptUserActivation(ctx, s, invitationProjectID, entity.ID, userID)
		require.NoError(t, err)

		require.Len(t, *events, 1)
		accepted := invitationEvent[domain.InvitationAcceptedPayload](t, (*events)[0], domain.EventTypeInvitationAccepted, entity.ID)
		assert.Equal(t, domain.InvitationAcceptedPayload{
			Type:           "user_activation",
			UserActivation: &domain.InvitationUserActivationPayload{UserID: userID},
			JourneyID:      "journey_activation",
			UserID:         userID,
		}, accepted)
		require.NotNil(t, (*events)[0].CorrelationID)
		assert.Equal(t, "journey_activation", *(*events)[0].CorrelationID)
	})

	t.Run("refuses when the inviter is no longer admin", func(t *testing.T) {
		t.Parallel()
		svc, s, _, events := newMockedInvitationServiceChecking(t, grantPlatformProjID, projectRoles(nil))
		entity := pendingUserActivation(new("user_admin"))
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, entity.ID).Return(entity, nil)
		expectClaimedProject(s, invitationProjectID)

		err := svc.AcceptUserActivation(t.Context(), s, invitationProjectID, entity.ID, userID)
		require.ErrorIs(t, err, domain.ErrInvitationInviterNotAdmin())
		assert.Empty(t, *events)
	})

	t.Run("refuses a project_member invitation", func(t *testing.T) {
		t.Parallel()
		svc, s, _, events := newMockedInvitationService(t, grantPlatformProjID)
		entity := pendingInvitation(new("user_admin"))
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, entity.ID).Return(entity, nil)

		err := svc.AcceptUserActivation(t.Context(), s, invitationProjectID, entity.ID, userID)
		require.ErrorIs(t, err, domain.ErrInvitationInvalid())
		assert.Empty(t, *events)
	})

	t.Run("refuses a user mismatch", func(t *testing.T) {
		t.Parallel()
		svc, s, _, events := newMockedInvitationService(t, grantPlatformProjID)
		entity := pendingUserActivation(new("user_admin"))
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, entity.ID).Return(entity, nil)

		err := svc.AcceptUserActivation(t.Context(), s, invitationProjectID, entity.ID, "user_other")
		require.ErrorIs(t, err, domain.ErrInvitationInvalid())
		assert.Empty(t, *events)
	})

	t.Run("refuses an invitation another attempt already accepted", func(t *testing.T) {
		t.Parallel()
		svc, s, _, events := newMockedInvitationService(t, grantPlatformProjID)
		entity := pendingUserActivation(new("user_admin"))
		entity.Status = domain.InvitationStatusAccepted
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, entity.ID).Return(entity, nil)
		expectClaimedProject(s, invitationProjectID)
		s.EXPECT().ChangeInvitationStatus(gomock.Any(), invitationProjectID, entity.ID, domain.InvitationStatusAccepted, userID, gomock.Any()).
			Return(nil, database.NewNoRowFoundError(nil))

		err := svc.AcceptUserActivation(t.Context(), s, invitationProjectID, entity.ID, userID)
		require.ErrorIs(t, err, domain.ErrInvitationNotPending())
		assert.Empty(t, *events)
	})

	t.Run("maps a missing invitation to not pending", func(t *testing.T) {
		t.Parallel()
		svc, s, _, _ := newMockedInvitationService(t, grantPlatformProjID)
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_missing").
			Return(nil, database.NewNoRowFoundError(nil))

		err := svc.AcceptUserActivation(t.Context(), s, invitationProjectID, "inv_missing", userID)
		require.ErrorIs(t, err, domain.ErrInvitationNotPending())
	})
}
