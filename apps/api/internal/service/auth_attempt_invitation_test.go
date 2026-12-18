package service_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestAuthAttemptService_VerifyProof_Invitation(t *testing.T) {
	const (
		projectID = "proj"
		attemptID = "att-1"
		userID    = "user_invite"
		token     = "invite-token-plain"
		schemaV1  = "sch_v1"
		schemaV2  = "sch_v2"
		otherSch  = "sch_other"
	)

	newInvitationChallengeAttempt := func() *domain.AuthAttempt {
		challenge := domain.SetAuthChallengeInvitation("ch-1", time.Now(), time.Time{}, 0)
		return &domain.AuthAttempt{
			ProjectID: projectID,
			ID:        attemptID,
			Checks:    []domain.AuthCheck{challenge},
		}
	}

	pendingInvite := func() *domain.Invitation {
		return &domain.Invitation{
			ProjectID:      projectID,
			ID:             "inv_1",
			Type:           domain.InvitationTypeUserActivation,
			UserActivation: &domain.InvitationUserActivation{UserID: userID},
			Status:         domain.InvitationStatusPending,
			ExpiresAt:      time.Now().Add(time.Hour),
			TokenHash:      domain.HashSecret(token),
		}
	}

	activeUser := func(schemaURL string) *domain.User {
		return &domain.User{
			ProjectID: projectID,
			ID:        userID,
			SchemaURL: schemaURL,
			Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
		}
	}

	expectSameSchema := func(stmts *mocks.MockAllStatements, userSchema, flowSchema string) {
		if userSchema == flowSchema {
			return
		}
		stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, userSchema).
			Return(&domain.JSONSchema{URL: userSchema, ObjectType: new("human-user")}, nil)
		stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, flowSchema).
			Return(&domain.JSONSchema{URL: flowSchema, ObjectType: new("human-user")}, nil)
	}

	expectInactiveSignIn := func(stmts *mocks.MockAllStatements) {
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{}, nil)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.IDPIdentityLink]{}, nil)
	}

	proof := service.InvitationProof{Token: token, UserSchemaURL: schemaV2}

	t.Run("active user of the same schema family pins the user", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), projectID, attemptID).Return(newInvitationChallengeAttempt(), nil)
		stmts.EXPECT().GetInvitationByTokenHash(gomock.Any(), domain.HashSecret(token)).Return(pendingInvite(), nil)
		stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(activeUser(schemaV1), nil)
		expectSameSchema(stmts, schemaV1, schemaV2)
		expectInactiveSignIn(stmts)
		stmts.EXPECT().SetAuthAttemptFactor(gomock.Any(), projectID, attemptID, gomock.Any(), gomock.Any()).Return("ch-user", nil)
		stmts.EXPECT().AuthAttemptChallengeSucceeded(gomock.Any(), projectID, attemptID, gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: projectID, AttemptID: attemptID, ChallengeID: "ch-1", Proof: proof,
		})
		require.NoError(t, err)
		factor, ok := domain.CheckAs[*domain.AuthFactorUser](got, domain.AuthCheckTypeUser)
		require.True(t, ok)
		assert.Equal(t, userID, factor.UserID)
	})

	t.Run("deactivated user is rejected at redeem", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), projectID, attemptID).Return(newInvitationChallengeAttempt(), nil)
		stmts.EXPECT().GetInvitationByTokenHash(gomock.Any(), domain.HashSecret(token)).Return(pendingInvite(), nil)
		stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
			ProjectID: projectID,
			ID:        userID,
			SchemaURL: schemaV2,
			Metadata:  domain.UserMetadata{Status: domain.UserStatusDeactivated},
		}, nil)
		stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), projectID, attemptID, gomock.Any()).Return(nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: projectID, AttemptID: attemptID, ChallengeID: "ch-1", Proof: proof,
		})
		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
		assert.ErrorIs(t, err, domain.ErrInvitationUserNotActive())
	})

	t.Run("schema outside the flow revision family is rejected", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), projectID, attemptID).Return(newInvitationChallengeAttempt(), nil)
		stmts.EXPECT().GetInvitationByTokenHash(gomock.Any(), domain.HashSecret(token)).Return(pendingInvite(), nil)
		stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(activeUser(otherSch), nil)
		stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, otherSch).
			Return(&domain.JSONSchema{URL: otherSch, ObjectType: new("machine-user")}, nil)
		stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, schemaV2).
			Return(&domain.JSONSchema{URL: schemaV2, ObjectType: new("human-user")}, nil)
		stmts.EXPECT().AuthAttemptChallengeFailed(gomock.Any(), projectID, attemptID, gomock.Any()).Return(nil)

		svc := newAuthAttemptSvc(ctrl, stmts, nil, nil)
		got, err := svc.VerifyProof(t.Context(), service.VerifyProofInput{
			ProjectID: projectID, AttemptID: attemptID, ChallengeID: "ch-1", Proof: proof,
		})
		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptProofRejected(nil))
		assert.ErrorIs(t, err, domain.ErrInvitationNotFound())
	})
}
