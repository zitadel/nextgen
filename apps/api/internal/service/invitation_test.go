package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	invitationProjectID = "proj_customer"
	invitationKeyID     = "enc_invitation_key"
	invitationConsole   = "https://console.example.com/ui/console"
)

func newMockedInvitationService(t *testing.T, platformProjectID string) (*service.InvitationService, *servicemocks.MockAllStatements, *servicemocks.MockKeyService, *[]*domain.Event) {
	t.Helper()
	return newMockedInvitationServiceChecking(t, platformProjectID, projectRoles(map[string]string{"user_admin": "admin"}))
}

// newMockedInvitationServiceChecking builds the service with projectRole as
// its check of the inviter's and the redeemer's roles.
func newMockedInvitationServiceChecking(t *testing.T, platformProjectID string, projectRole service.ProjectRoleCheck) (*service.InvitationService, *servicemocks.MockAllStatements, *servicemocks.MockKeyService, *[]*domain.Event) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		},
	).AnyTimes()
	events := new([]*domain.Event)
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, event *domain.Event) error {
			*events = append(*events, event)
			return nil
		},
	).AnyTimes()
	keys := servicemocks.NewMockKeyService(ctrl)
	db := service.NewPool(pool)
	grants := service.NewRoleAssignmentService(db, nil, platformProjectID)
	refs := &roleAssignmentRefStub{byID: map[string]domain.UserRef{
		"user_admin": {UserID: "user_admin", Identifier: "ada@example.com", IdentifierProperty: "email", Display: "Ada Lovelace"},
	}}
	return service.NewInvitationService(db, keys, grants, refs, projectRole, invitationConsole, platformProjectID), statements, keys, events
}

// newMockedInvitationServiceWithRefs also returns the ref resolver, which
// finds a platform admin in the platform project and a local user only in
// the invitation's project.
func newMockedInvitationServiceWithRefs(t *testing.T) (*service.InvitationService, *servicemocks.MockAllStatements, *homedRefStub) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	refs := &homedRefStub{byProject: map[string]map[string]domain.UserRef{
		grantPlatformProjID: {"user_admin": {UserID: "user_admin", Display: "Ada Lovelace"}},
		invitationProjectID: {"user_local": {UserID: "user_local", Display: "Grace Hopper"}},
	}}
	db := service.NewPool(pool)
	return service.NewInvitationService(db, nil, service.NewRoleAssignmentService(db, nil, grantPlatformProjID), refs, projectRoles(map[string]string{"user_admin": "admin"}), invitationConsole, grantPlatformProjID), statements, refs
}

// homedRefStub resolves a user only in the project that homes them, and
// records each batch it was asked for.
type homedRefStub struct {
	byProject map[string]map[string]domain.UserRef
	calls     [][2]any
}

func (s *homedRefStub) ResolveUserRefs(_ context.Context, projectID string, userIDs []string) (map[string]domain.UserRef, error) {
	s.calls = append(s.calls, [2]any{projectID, append([]string(nil), userIDs...)})
	out := map[string]domain.UserRef{}
	for _, id := range userIDs {
		if ref, ok := s.byProject[projectID][id]; ok {
			out[id] = ref
		}
	}
	return out, nil
}

func (s *homedRefStub) ResolveRefsForUsers(context.Context, string, []*domain.User) (map[string]domain.UserRef, error) {
	return nil, nil
}

// invitationEvent decodes one recorded event's payload into T.
func invitationEvent[T any](t *testing.T, event *domain.Event, typ domain.EventType, entityID string) T {
	t.Helper()
	assert.Equal(t, typ, event.EventType)
	assert.Equal(t, domain.EventCategoryAdmin, event.Category)
	require.NotNil(t, event.EntityType)
	assert.Equal(t, "invitation", *event.EntityType)
	require.NotNil(t, event.EntityID)
	assert.Equal(t, entityID, *event.EntityID)
	var payload T
	require.NoError(t, json.Unmarshal(event.Payload, &payload))
	return payload
}

func encryptedInvitationMetadata(t *testing.T, name string) *string {
	t.Helper()
	plain, err := json.Marshal(domain.InvitationMetadata{Name: name})
	require.NoError(t, err)
	encrypted, err := testCrypter(invitationKeyID).Encrypt(string(plain))
	require.NoError(t, err)
	return &encrypted
}

func projectMemberInput(relation string) service.CreateInvitationInput {
	return service.CreateInvitationInput{
		ProjectID:     invitationProjectID,
		Type:          domain.InvitationTypeProjectMember,
		ProjectMember: &domain.InvitationProjectMember{Relation: relation},
	}
}

func userActivationInput(userID string) service.CreateInvitationInput {
	return service.CreateInvitationInput{
		ProjectID:      invitationProjectID,
		Type:           domain.InvitationTypeUserActivation,
		UserActivation: &domain.InvitationUserActivation{UserID: userID},
	}
}

const activationLoginURL = "https://app.example.com/login"

func activationProject() *domain.Project {
	return &domain.Project{
		ID:                 invitationProjectID,
		InvitationLoginURL: activationLoginURL,
		Origins: []domain.Origin{{
			Pattern: "https://app.example.com",
			Kind:    domain.OriginKindPrimary,
		}},
	}
}

// expectInactiveSignIn answers UserHasDurableSignInMethod with no password,
// passkey or identity link.
func expectInactiveSignIn(s *servicemocks.MockAllStatements) {
	s.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
	s.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{}, nil)
	s.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.IDPIdentityLink]{}, nil)
}

// expectActivationUser is the under-lock eligibility load: GetUser then the
// durable-sign-in probes.
func expectActivationUser(s *servicemocks.MockAllStatements, userID string) {
	s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
		ProjectID: invitationProjectID,
		ID:        userID,
		Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
	}, nil)
	expectInactiveSignIn(s)
}

// expectInvitationInsert expects the locked count and the insert, and hands
// back the row the service wrote.
func expectInvitationInsert(s *servicemocks.MockAllStatements, pending int64) *domain.Invitation {
	written := new(domain.Invitation)
	s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
	s.EXPECT().CountPendingInvitations(gomock.Any(), invitationProjectID, gomock.Any()).Return(pending, nil)
	s.EXPECT().CreateInvitation(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, entity *domain.Invitation) error {
			entity.ID = "inv_new"
			entity.Status = domain.InvitationStatusPending
			entity.CreatedAt = time.Now()
			*written = *entity
			return nil
		})
	return written
}

// expectActivationInsert locks, runs under-lock eligibility for userID, then
// the pending EXISTS and insert.
func expectActivationInsert(s *servicemocks.MockAllStatements, userID string, pending int64) *domain.Invitation {
	written := new(domain.Invitation)
	s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
	expectActivationUser(s, userID)
	s.EXPECT().HasPendingUserActivation(gomock.Any(), invitationProjectID, userID, gomock.Any()).Return(false, nil)
	s.EXPECT().CountPendingInvitations(gomock.Any(), invitationProjectID, gomock.Any()).Return(pending, nil)
	s.EXPECT().CreateInvitation(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, entity *domain.Invitation) error {
			entity.ID = "inv_new"
			entity.Status = domain.InvitationStatusPending
			entity.CreatedAt = time.Now()
			*written = *entity
			return nil
		})
	return written
}

func TestInvitationService_Create(t *testing.T) {
	t.Parallel()

	t.Run("mints a link, encrypts the metadata and records the creator", func(t *testing.T) {
		t.Parallel()
		svc, s, keys, events := newMockedInvitationService(t, grantPlatformProjID)
		expectClaimedProject(s, invitationProjectID)
		keys.EXPECT().GetProjectCrypter(gomock.Any(), invitationProjectID, domain.EncryptionKeyPurposeSecret).Return(testCrypter(invitationKeyID), nil)
		written := expectInvitationInsert(s, 0)

		userID := "user_admin"
		ctx := audit.WithActorContext(t.Context(), audit.ActorContext{ActorID: &userID, ActorType: new(domain.EventActorTypeHuman)})
		input := projectMemberInput("editor")
		input.Metadata = &domain.InvitationMetadata{Name: "  John Doe "}
		got, err := svc.Create(ctx, input)
		require.NoError(t, err)

		token, ok := strings.CutPrefix(got.Link, invitationConsole+"/invitations/accept#token=")
		require.True(t, ok, got.Link)
		assert.Equal(t, domain.HashOf(token), written.TokenHash)
		assert.Equal(t, "editor", written.ProjectMember.Relation)
		assert.NotEmpty(t, written.JourneyID)
		assert.WithinDuration(t, time.Now().Add(domain.InvitationExpiration), written.ExpiresAt, time.Minute)
		assert.Equal(t, &userID, written.CreatedBy)
		assert.Equal(t, new(domain.EventActorTypeHuman), written.CreatedByType)

		require.NotNil(t, written.EncryptedMetadata)
		assert.NotContains(t, *written.EncryptedMetadata, "John")
		plain, err := testCrypter(invitationKeyID).Decrypt(*written.EncryptedMetadata)
		require.NoError(t, err)
		assert.JSONEq(t, `{"name":"John Doe"}`, plain)
		assert.Equal(t, &domain.InvitationMetadata{Name: "John Doe"}, got.Metadata)

		require.Len(t, *events, 1)
		assert.NotContains(t, string((*events)[0].Payload), "John")
		assert.NotContains(t, string((*events)[0].Payload), token)
		created := invitationEvent[domain.InvitationCreatedPayload](t, (*events)[0], domain.EventTypeInvitationCreated, "inv_new")
		assert.Equal(t, "project_member", created.Type)
		require.NotNil(t, created.ProjectMember)
		assert.Equal(t, "editor", created.ProjectMember.Role)
		assert.Equal(t, written.JourneyID, created.JourneyID)
		assert.Empty(t, created.ReplacesInvitationID)
	})

	t.Run("the platform project needs no claim", func(t *testing.T) {
		t.Parallel()
		// user_activation is the invitation the platform project still accepts.
		// A missing login URL is the next refusal, after the claim check.
		svc, s, _, _ := newMockedInvitationService(t, invitationProjectID)
		s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(&domain.Project{ID: invitationProjectID}, nil)

		_, err := svc.Create(t.Context(), userActivationInput("user_inactive"))
		require.ErrorIs(t, err, domain.ErrInvitationLoginURLRequired())
	})

	t.Run("the platform project refuses a project_member invitation", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _ := newMockedInvitationService(t, invitationProjectID)

		_, err := svc.Create(t.Context(), projectMemberInput("admin"))
		require.ErrorIs(t, err, domain.ErrInvitationInvalid())
		assert.Contains(t, err.Error(), "no roles of its own")
	})

	refusals := []struct {
		name     string
		platform string
		input    service.CreateInvitationInput
		setup    func(s *servicemocks.MockAllStatements)
		wantErr  error
	}{
		{
			name:     "team_member is not implemented",
			platform: grantPlatformProjID,
			input:    service.CreateInvitationInput{ProjectID: invitationProjectID, Type: "team_member"},
			wantErr:  domain.ErrNotImplemented(),
		},
		{
			name:     "unknown relation",
			platform: grantPlatformProjID,
			input:    projectMemberInput("owner"),
			wantErr:  domain.ErrInvitationInvalid(),
		},
		{
			name:     "blank metadata name",
			platform: grantPlatformProjID,
			input: func() service.CreateInvitationInput {
				in := projectMemberInput("viewer")
				in.Metadata = &domain.InvitationMetadata{Name: "   "}
				return in
			}(),
			wantErr: domain.ErrInvitationInvalid(),
		},
		{
			name:     "no platform project",
			platform: "",
			input:    projectMemberInput("viewer"),
			wantErr:  domain.ErrInvitationPlatformRequired(),
		},
		{
			name:     "unclaimed project",
			platform: grantPlatformProjID,
			input:    projectMemberInput("viewer"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProject(gomock.Any(), invitationProjectID, service.ProjectQueryOptions{OwningTeam: true}).Return(&domain.Project{ID: invitationProjectID}, nil)
			},
			wantErr: domain.ErrInvitationProjectUnclaimed(),
		},
		{
			name:     "pending cap reached",
			platform: grantPlatformProjID,
			input:    projectMemberInput("viewer"),
			setup: func(s *servicemocks.MockAllStatements) {
				expectClaimedProject(s, invitationProjectID)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().CountPendingInvitations(gomock.Any(), invitationProjectID, gomock.Any()).Return(int64(service.MaxPendingInvitations), nil)
			},
			wantErr: domain.ErrInvitationPendingLimit(),
		},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, s, _, _ := newMockedInvitationService(t, tc.platform)
			if tc.setup != nil {
				tc.setup(s)
			}
			got, err := svc.Create(t.Context(), tc.input)
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, got)
		})
	}
}

func TestInvitationService_CreateUserActivation(t *testing.T) {
	t.Parallel()

	t.Run("mints a login link with purpose=invite and the token fragment", func(t *testing.T) {
		t.Parallel()
		// Platform project is the invitation's project so claim is exempt and
		// GetProjectByID is only the activation login-URL load.
		svc, s, _, events := newMockedInvitationService(t, invitationProjectID)
		s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
		written := expectActivationInsert(s, "user_inactive", 0)

		got, err := svc.Create(t.Context(), userActivationInput("user_inactive"))
		require.NoError(t, err)

		require.True(t, strings.HasPrefix(got.Link, activationLoginURL+"?purpose=invite#token="), got.Link)
		token, ok := strings.CutPrefix(got.Link, activationLoginURL+"?purpose=invite#token=")
		require.True(t, ok, got.Link)
		assert.Equal(t, domain.HashOf(token), written.TokenHash)
		assert.Equal(t, domain.InvitationTypeUserActivation, written.Type)
		require.NotNil(t, written.UserActivation)
		assert.Equal(t, "user_inactive", written.UserActivation.UserID)

		require.Len(t, *events, 1)
		created := invitationEvent[domain.InvitationCreatedPayload](t, (*events)[0], domain.EventTypeInvitationCreated, "inv_new")
		assert.Equal(t, "user_activation", created.Type)
		require.NotNil(t, created.UserActivation)
		assert.Equal(t, "user_inactive", created.UserActivation.UserID)
	})

	refusals := []struct {
		name    string
		input   service.CreateInvitationInput
		setup   func(s *servicemocks.MockAllStatements)
		wantErr error
	}{
		{
			name:    "blank user_id",
			input:   userActivationInput("  "),
			wantErr: domain.ErrInvitationInvalid(),
		},
		{
			name:  "missing invitation_login_url",
			input: userActivationInput("user_inactive"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(&domain.Project{ID: invitationProjectID}, nil)
			},
			wantErr: domain.ErrInvitationLoginURLRequired(),
		},
		{
			name:  "login URL host outside project origins",
			input: userActivationInput("user_inactive"),
			setup: func(s *servicemocks.MockAllStatements) {
				project := activationProject()
				project.InvitationLoginURL = "https://evil.example.com/login"
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(project, nil)
			},
			wantErr: domain.ErrInvitationLoginURLInvalid(),
		},
		{
			name:  "user missing from the project",
			input: userActivationInput("user_missing"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrUserNotFound(),
		},
		{
			name:  "user already has a password",
			input: userActivationInput("user_active"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
					ProjectID: invitationProjectID,
					ID:        "user_active",
					Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
				}, nil)
				s.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(&domain.UserPassword{EncodedHash: domaintest.Hashed(t, "hash")}, nil)
			},
			wantErr: domain.ErrInvitationUserAlreadyActive(),
		},
		{
			name:  "user already has a passkey",
			input: userActivationInput("user_active"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
					ProjectID: invitationProjectID,
					ID:        "user_active",
					Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
				}, nil)
				s.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
				s.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{
					Items: []*domain.UserPasskey{{ID: "upk_1"}},
				}, nil)
			},
			wantErr: domain.ErrInvitationUserAlreadyActive(),
		},
		{
			name:  "user already has an identity link",
			input: userActivationInput("user_active"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
					ProjectID: invitationProjectID,
					ID:        "user_active",
					Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
				}, nil)
				s.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))
				s.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{}, nil)
				s.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.IDPIdentityLink]{
					Items: []*domain.IDPIdentityLink{{ID: "idl_1"}},
				}, nil)
			},
			wantErr: domain.ErrInvitationUserAlreadyActive(),
		},
		{
			name:  "deactivated user",
			input: userActivationInput("user_deactivated"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
					ProjectID: invitationProjectID,
					ID:        "user_deactivated",
					Metadata:  domain.UserMetadata{Status: domain.UserStatusDeactivated},
				}, nil)
			},
			wantErr: domain.ErrInvitationUserNotActive(),
		},
		{
			name:  "suspended user",
			input: userActivationInput("user_suspended"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
					ProjectID: invitationProjectID,
					ID:        "user_suspended",
					Metadata:  domain.UserMetadata{Status: domain.UserStatusSuspended},
				}, nil)
			},
			wantErr: domain.ErrInvitationUserNotActive(),
		},
		{
			name:  "pending activation already exists for the user",
			input: userActivationInput("user_inactive"),
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				expectActivationUser(s, "user_inactive")
				s.EXPECT().HasPendingUserActivation(gomock.Any(), invitationProjectID, "user_inactive", gomock.Any()).Return(true, nil)
			},
			wantErr: domain.ErrInvitationPendingExists(),
		},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, s, _, _ := newMockedInvitationService(t, invitationProjectID)
			if tc.setup != nil {
				tc.setup(s)
			}
			got, err := svc.Create(t.Context(), tc.input)
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, got)
		})
	}
}

func TestInvitationService_Replace(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	original := func(status domain.InvitationStatus, expiresAt time.Time, metadata *string) *domain.Invitation {
		return &domain.Invitation{
			ProjectID:         invitationProjectID,
			ID:                "inv_old",
			Type:              domain.InvitationTypeProjectMember,
			ProjectMember:     &domain.InvitationProjectMember{Relation: "viewer"},
			EncryptedMetadata: metadata,
			Status:            status,
			ExpiresAt:         expiresAt,
			JourneyID:         "journey_old",
		}
	}
	replaceInput := func() service.CreateInvitationInput {
		in := projectMemberInput("editor")
		in.ReplacesInvitationID = "inv_old"
		return in
	}

	t.Run("deletes the original and moves its journey and metadata", func(t *testing.T) {
		t.Parallel()
		svc, s, keys, events := newMockedInvitationService(t, grantPlatformProjID)
		keys.EXPECT().GetCrypter(gomock.Any(), invitationKeyID, jose.A256GCM).Return(testCrypter(invitationKeyID), nil)
		expectClaimedProject(s, invitationProjectID)
		metadata := encryptedInvitationMetadata(t, "John Doe")
		s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_old").
			Return(original(domain.InvitationStatusPending, now.Add(time.Hour), metadata), nil).Times(2)
		// The delete runs before the count, so a replace never trips the cap.
		gomock.InOrder(
			s.EXPECT().DeleteUnacceptedInvitation(gomock.Any(), invitationProjectID, "inv_old").Return(nil),
			s.EXPECT().CountPendingInvitations(gomock.Any(), invitationProjectID, gomock.Any()).Return(int64(service.MaxPendingInvitations-1), nil),
		)
		var written domain.Invitation
		s.EXPECT().CreateInvitation(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, entity *domain.Invitation) error {
				entity.ID = "inv_new"
				written = *entity
				return nil
			})

		got, err := svc.Create(t.Context(), replaceInput())
		require.NoError(t, err)
		assert.Equal(t, &domain.InvitationMetadata{Name: "John Doe"}, got.Metadata)
		assert.Equal(t, "journey_old", written.JourneyID)
		assert.Equal(t, metadata, written.EncryptedMetadata)
		assert.Equal(t, "editor", written.ProjectMember.Relation)

		require.Len(t, *events, 2)
		cancelled := invitationEvent[domain.InvitationCancelledPayload](t, (*events)[0], domain.EventTypeInvitationCancelled, "inv_old")
		assert.Equal(t, domain.InvitationCancelledPayload{
			JourneyID:              "journey_old",
			Reason:                 domain.InvitationCancelReasonReplaced,
			ReplacedByInvitationID: "inv_new",
		}, cancelled)
		created := invitationEvent[domain.InvitationCreatedPayload](t, (*events)[1], domain.EventTypeInvitationCreated, "inv_new")
		assert.Equal(t, "inv_old", created.ReplacesInvitationID)
		assert.Equal(t, "journey_old", created.JourneyID)
	})

	t.Run("keeps its own metadata and reads the original once", func(t *testing.T) {
		t.Parallel()
		svc, s, keys, _ := newMockedInvitationService(t, grantPlatformProjID)
		keys.EXPECT().GetProjectCrypter(gomock.Any(), invitationProjectID, domain.EncryptionKeyPurposeSecret).Return(testCrypter(invitationKeyID), nil)
		expectClaimedProject(s, invitationProjectID)
		s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_old").
			Return(original(domain.InvitationStatusPending, now.Add(time.Hour), encryptedInvitationMetadata(t, "John Doe")), nil)
		s.EXPECT().DeleteUnacceptedInvitation(gomock.Any(), invitationProjectID, "inv_old").Return(nil)
		s.EXPECT().CountPendingInvitations(gomock.Any(), invitationProjectID, gomock.Any()).Return(int64(0), nil)
		s.EXPECT().CreateInvitation(gomock.Any(), gomock.Any()).Return(nil)

		input := replaceInput()
		input.Metadata = &domain.InvitationMetadata{Name: "Jane Roe"}
		got, err := svc.Create(t.Context(), input)
		require.NoError(t, err)
		assert.Equal(t, &domain.InvitationMetadata{Name: "Jane Roe"}, got.Metadata)
	})

	deletions := []struct {
		name     string
		status   domain.InvitationStatus
		expires  time.Time
		metadata *string
	}{
		{"deletes an expired original", domain.InvitationStatusPending, now.Add(-time.Hour), encryptedInvitationMetadata(t, "John Doe")},
		{"deletes a rejected original, whose metadata is already gone", domain.InvitationStatusRejected, now.Add(time.Hour), nil},
	}
	for _, tc := range deletions {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, s, keys, _ := newMockedInvitationService(t, grantPlatformProjID)
			if tc.metadata != nil {
				keys.EXPECT().GetCrypter(gomock.Any(), invitationKeyID, jose.A256GCM).Return(testCrypter(invitationKeyID), nil)
			}
			expectClaimedProject(s, invitationProjectID)
			s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
			s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_old").
				Return(original(tc.status, tc.expires, tc.metadata), nil).Times(2)
			s.EXPECT().DeleteUnacceptedInvitation(gomock.Any(), invitationProjectID, "inv_old").Return(nil)
			s.EXPECT().CountPendingInvitations(gomock.Any(), invitationProjectID, gomock.Any()).Return(int64(0), nil)
			s.EXPECT().CreateInvitation(gomock.Any(), gomock.Any()).Return(nil)

			_, err := svc.Create(t.Context(), replaceInput())
			require.NoError(t, err)
		})
	}

	refusals := []struct {
		name    string
		setup   func(s *servicemocks.MockAllStatements)
		wantErr error
		input   func() service.CreateInvitationInput
	}{
		{
			name: "accepted original",
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_old").
					Return(original(domain.InvitationStatusAccepted, now.Add(time.Hour), nil), nil).Times(2)
			},
			wantErr: domain.ErrInvitationNotPending(),
		},
		{
			name: "original accepted after the read",
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_old").
					Return(original(domain.InvitationStatusPending, now.Add(time.Hour), nil), nil).Times(2)
				s.EXPECT().DeleteUnacceptedInvitation(gomock.Any(), invitationProjectID, "inv_old").
					Return(database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrInvitationNotPending(),
		},
		{
			name: "unknown original",
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_old").
					Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrInvitationNotFound(),
		},
		{
			name: "activation cannot replace a project_member original",
			setup: func(s *servicemocks.MockAllStatements) {
				// Login URL is validated before the tx; type mismatch fails in
				// releaseReplaced before under-lock eligibility runs.
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_old").
					Return(original(domain.InvitationStatusPending, now.Add(time.Hour), nil), nil).Times(2)
			},
			wantErr: domain.ErrInvitationInvalid(),
			input: func() service.CreateInvitationInput {
				in := userActivationInput("user_inactive")
				in.ReplacesInvitationID = "inv_old"
				return in
			},
		},
		{
			name: "user_activation replace cannot change the user",
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), invitationProjectID).Return(activationProject(), nil)
				s.EXPECT().LockProject(gomock.Any(), invitationProjectID).Return(nil)
				s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_old").Return(&domain.Invitation{
					ProjectID:      invitationProjectID,
					ID:             "inv_old",
					Type:           domain.InvitationTypeUserActivation,
					UserActivation: &domain.InvitationUserActivation{UserID: "user_a"},
					Status:         domain.InvitationStatusPending,
					ExpiresAt:      now.Add(time.Hour),
					JourneyID:      "journey_old",
				}, nil).Times(2)
			},
			wantErr: domain.ErrInvitationInvalid(),
			input: func() service.CreateInvitationInput {
				in := userActivationInput("user_b")
				in.ReplacesInvitationID = "inv_old"
				return in
			},
		},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, s, _, _ := newMockedInvitationService(t, grantPlatformProjID)
			expectClaimedProject(s, invitationProjectID)
			tc.setup(s)
			input := replaceInput()
			if tc.input != nil {
				input = tc.input()
			}
			got, err := svc.Create(t.Context(), input)
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, got)
		})
	}
}

func TestInvitationService_Cancel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(s *servicemocks.MockAllStatements)
		wantErr error
	}{
		{
			name: "deletes an unaccepted invitation",
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_1").Return(&domain.Invitation{ProjectID: invitationProjectID, ID: "inv_1", JourneyID: "journey_1"}, nil)
				s.EXPECT().DeleteUnacceptedInvitation(gomock.Any(), invitationProjectID, "inv_1").Return(nil)
			},
		},
		{
			name: "unknown invitation",
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_1").Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrInvitationNotFound(),
		},
		{
			name: "accepted invitation",
			setup: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_1").Return(&domain.Invitation{ProjectID: invitationProjectID, ID: "inv_1", JourneyID: "journey_1"}, nil)
				s.EXPECT().DeleteUnacceptedInvitation(gomock.Any(), invitationProjectID, "inv_1").Return(database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrInvitationNotPending(),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, s, _, events := newMockedInvitationService(t, grantPlatformProjID)
			tc.setup(s)
			err := svc.Cancel(t.Context(), invitationProjectID, "inv_1")
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, *events)
				return
			}
			require.NoError(t, err)
			require.Len(t, *events, 1)
			cancelled := invitationEvent[domain.InvitationCancelledPayload](t, (*events)[0], domain.EventTypeInvitationCancelled, "inv_1")
			assert.Equal(t, domain.InvitationCancelledPayload{
				JourneyID: "journey_1",
				Reason:    domain.InvitationCancelReasonCancelled,
			}, cancelled)
		})
	}
}

func TestInvitationService_Get(t *testing.T) {
	t.Parallel()

	t.Run("decrypts the metadata with the key that wrote it", func(t *testing.T) {
		t.Parallel()
		svc, s, keys, _ := newMockedInvitationService(t, grantPlatformProjID)
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_1").Return(&domain.Invitation{
			ID:                "inv_1",
			EncryptedMetadata: encryptedInvitationMetadata(t, "John Doe"),
		}, nil)
		keys.EXPECT().GetCrypter(gomock.Any(), invitationKeyID, jose.A256GCM).Return(testCrypter(invitationKeyID), nil)

		got, err := svc.Get(t.Context(), invitationProjectID, "inv_1")
		require.NoError(t, err)
		assert.Equal(t, &domain.InvitationMetadata{Name: "John Doe"}, got.Metadata)
	})

	t.Run("no metadata after accept or decline", func(t *testing.T) {
		t.Parallel()
		svc, s, _, _ := newMockedInvitationService(t, grantPlatformProjID)
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_1").Return(&domain.Invitation{ProjectID: invitationProjectID, ID: "inv_1", JourneyID: "journey_1"}, nil)

		got, err := svc.Get(t.Context(), invitationProjectID, "inv_1")
		require.NoError(t, err)
		assert.Nil(t, got.Metadata)
	})

	t.Run("unknown invitation", func(t *testing.T) {
		t.Parallel()
		svc, s, _, _ := newMockedInvitationService(t, grantPlatformProjID)
		s.EXPECT().GetInvitationByID(gomock.Any(), invitationProjectID, "inv_1").Return(nil, database.NewNoRowFoundError(nil))

		_, err := svc.Get(t.Context(), invitationProjectID, "inv_1")
		require.ErrorIs(t, err, domain.ErrInvitationNotFound())
	})
}

func TestInvitationService_List(t *testing.T) {
	t.Parallel()

	svc, s, _, _ := newMockedInvitationService(t, grantPlatformProjID)
	s.EXPECT().ListInvitations(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, opts *database.ListOptions[domain.InvitationField]) (*database.ListResult[*domain.Invitation], error) {
			assert.Equal(t, []byte("cursor_1"), opts.Pagination.Cursor)
			assert.Equal(t, uint32(5), opts.Pagination.Limit)
			return &database.ListResult[*domain.Invitation]{
				Items:      []*domain.Invitation{{ID: "inv_2"}, {ID: "inv_1"}},
				NextCursor: []byte("cursor_2"),
			}, nil
		})

	got, err := svc.List(t.Context(), service.ListInvitationsRequest{
		ProjectID: invitationProjectID,
		Statuses:  []domain.InvitationStatus{domain.InvitationStatusPending, domain.InvitationStatusRejected},
		Limit:     5,
		PageToken: "cursor_1",
	})
	require.NoError(t, err)
	require.Len(t, got.Invitations, 2)
	assert.Equal(t, "inv_2", got.Invitations[0].ID)
	assert.Nil(t, got.Invitations[0].Inviter, "not expanded")
	assert.Equal(t, "cursor_2", got.NextPageToken)
}

func TestInvitationService_ListExpandsInvitersInABatchPerHome(t *testing.T) {
	t.Parallel()
	svc, s, refs := newMockedInvitationServiceWithRefs(t)
	s.EXPECT().ListInvitations(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Invitation]{
		Items: []*domain.Invitation{
			{ID: "inv_4", CreatedBy: new("user_admin")},
			{ID: "inv_3", CreatedBy: new("user_local")},
			{ID: "inv_2", CreatedBy: new("user_admin")},
			{ID: "inv_1", CreatedBy: new("user_gone")},
		},
	}, nil)

	got, err := svc.List(t.Context(), service.ListInvitationsRequest{ProjectID: invitationProjectID, ExpandInviter: true})
	require.NoError(t, err)
	assert.Equal(t, "Ada Lovelace", got.Invitations[0].Inviter.Display)
	assert.Equal(t, "Grace Hopper", got.Invitations[1].Inviter.Display)
	assert.Equal(t, "Ada Lovelace", got.Invitations[2].Inviter.Display)
	assert.Equal(t, domain.UserRef{UserID: "user_gone"}, *got.Invitations[3].Inviter)
	// Two batches for the page, whatever its size.
	assert.Equal(t, [][2]any{
		{grantPlatformProjID, []string{"user_admin", "user_local", "user_gone"}},
		{invitationProjectID, []string{"user_local", "user_gone"}},
	}, refs.calls)
}

func TestInvitationService_ListExpandsInviter(t *testing.T) {
	svc, s, _, _ := newMockedInvitationService(t, grantPlatformProjID)
	s.EXPECT().ListInvitations(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Invitation]{
		Items: []*domain.Invitation{
			{ID: "inv_3", CreatedBy: new("user_admin")},
			{ID: "inv_2", CreatedBy: new("user_gone")},
			{ID: "inv_1"},
		},
	}, nil)

	got, err := svc.List(t.Context(), service.ListInvitationsRequest{ProjectID: invitationProjectID, ExpandInviter: true})
	require.NoError(t, err)
	require.Len(t, got.Invitations, 3)
	assert.Equal(t, "Ada Lovelace", got.Invitations[0].Inviter.Display)
	// A creator who is gone degrades to their id.
	assert.Equal(t, domain.UserRef{UserID: "user_gone"}, *got.Invitations[1].Inviter)
	// A project secret names no inviter.
	assert.Nil(t, got.Invitations[2].Inviter)
}
