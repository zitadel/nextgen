package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const grantPlatformProjID = "proj_platform"

func TestRoleAssignmentService_Create(t *testing.T) {
	t.Parallel()

	future := time.Now().Add(time.Hour)
	past := time.Now().Add(-time.Minute)
	userID := "user_grant01"
	teamID := "team_grant01"

	tests := []struct {
		name      string
		input     service.CreateRoleAssignmentInput
		setupStmt func(*servicemocks.MockAllStatements)
		wantErr   error
		check     func(t *testing.T, got *service.RoleAssignment)
	}{
		{
			name: "ok user role assignment",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    userID,
				Relation:  "viewer",
			},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectActiveUserPrincipal(s, userID)
				expectClaimedProject(s, "proj_customer")
				s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, a *domain.AuthzAssignment) error {
						a.ID = "asgn_test01"
						a.CreatedAt = time.Now()
						a.UpdatedAt = a.CreatedAt
						return nil
					})
				s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
			},
			check: func(t *testing.T, got *service.RoleAssignment) {
				assert.Equal(t, "asgn_test01", got.Assignment.ID)
				assert.Equal(t, "proj_customer", got.Assignment.ProjectID)
				assert.Equal(t, domain.AuthzPrincipalTypeUser, got.Assignment.PrincipalType)
				assert.Equal(t, userID, got.Assignment.PrincipalID)
				assert.Equal(t, "project", got.Assignment.ObjectType)
				assert.Equal(t, "viewer", got.Assignment.Relation)
				assert.Equal(t, domain.AuthzScopeKindProject, got.Assignment.ScopeKind)
				require.NotNil(t, got.User)
				assert.Equal(t, userID, got.User.UserID)
				assert.Empty(t, got.User.Identifier)
				assert.Empty(t, got.User.Display)
			},
		},
		{
			name: "ok team role assignment",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				TeamID:    teamID,
				Relation:  "editor",
				ExpiresAt: &future,
			},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectActiveTeamPrincipal(s, teamID)
				expectClaimedProject(s, "proj_customer")
				s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, a *domain.AuthzAssignment) error {
						a.ID = "asgn_test02"
						a.CreatedAt = time.Now()
						a.UpdatedAt = a.CreatedAt
						return nil
					})
				s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
			},
			check: func(t *testing.T, got *service.RoleAssignment) {
				assert.Equal(t, domain.AuthzPrincipalTypeTeam, got.Assignment.PrincipalType)
				assert.Equal(t, teamID, got.Assignment.PrincipalID)
				assert.Equal(t, "editor", got.Assignment.Relation)
				require.NotNil(t, got.Assignment.ExpiresAt)
				require.NotNil(t, got.Team)
				assert.Equal(t, teamID, got.Team.TeamID)
				assert.Empty(t, got.Team.Name)
			},
		},
		{
			name: "reject relation team",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    userID,
				Relation:  "team",
			},
			wantErr: domain.ErrRoleAssignmentInvalid(),
		},
		{
			name: "reject sk_proj principal",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    "proj_customer",
				Relation:  "viewer",
			},
			wantErr: domain.ErrRoleAssignmentInvalid(),
		},
		{
			name: "unknown principal",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    userID,
				Relation:  "viewer",
			},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectClaimedProject(s, "proj_customer")
				s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userID).
					Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrRoleAssignmentPrincipalNotFound(),
		},
		{
			name: "inactive user",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    userID,
				Relation:  "admin",
			},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userID).Return(&domain.ResourceScope{
					ResourceID:   userID,
					ResourceKind: domain.ResourceKindUser,
					ProjectID:    grantPlatformProjID,
				}, nil)
				expectClaimedProject(s, "proj_customer")
				s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).
					Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrRoleAssignmentPrincipalNotFound(),
		},
		{
			name: "unique conflict",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    userID,
				Relation:  "viewer",
			},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectActiveUserPrincipal(s, userID)
				expectClaimedProject(s, "proj_customer")
				s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).
					Return(database.NewUniqueError("authz_assignments", "authz_assignments_unique_active", nil))
			},
			wantErr: domain.ErrRoleAssignmentAlreadyExists(),
		},
		{
			name: "principal id prefix mismatch",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    teamID,
				Relation:  "viewer",
			},
			wantErr: domain.ErrRoleAssignmentInvalid(),
		},
		{
			name: "expires_at in the past",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    userID,
				Relation:  "viewer",
				ExpiresAt: &past,
			},
			wantErr: domain.ErrRoleAssignmentInvalid(),
		},
		{
			name: "principal not found",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    userID,
				Relation:  "viewer",
			},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectClaimedProject(s, "proj_customer")
				s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userID).Return(nil, new(database.NoRowFoundError))
			},
			wantErr: domain.ErrRoleAssignmentPrincipalNotFound(),
		},
		{
			name: "principal home is not the platform project",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				UserID:    userID,
				Relation:  "viewer",
			},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectClaimedProject(s, "proj_customer")
				s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userID).Return(&domain.ResourceScope{
					ResourceID:   userID,
					ResourceKind: domain.ResourceKindUser,
					ProjectID:    "proj_other",
				}, nil)
			},
			wantErr: domain.ErrRoleAssignmentPrincipalNotFound(),
		},
		{
			name: "inactive team",
			input: service.CreateRoleAssignmentInput{
				ProjectID: "proj_customer",
				TeamID:    teamID,
				Relation:  "editor",
			},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindTeam, teamID).Return(&domain.ResourceScope{
					ResourceID:   teamID,
					ResourceKind: domain.ResourceKindTeam,
					ProjectID:    grantPlatformProjID,
				}, nil)
				expectClaimedProject(s, "proj_customer")
				s.EXPECT().GetTeam(gomock.Any(), gomock.Any()).
					Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrRoleAssignmentPrincipalNotFound(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc := newMockedRoleAssignmentService(t, grantPlatformProjID, tc.setupStmt)
			got, err := svc.Create(t.Context(), tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			if tc.check != nil {
				tc.check(t, got)
			}
		})
	}

}

func TestRoleAssignmentService_CreateLocators(t *testing.T) {
	t.Parallel()

	userID := "user_grant_ident"
	teamID := "team_grant_name"
	schemaDoc := `{"x-identifier":"email"}`

	t.Run("identifier locates active user", func(t *testing.T) {
		t.Parallel()
		refs := &roleAssignmentRefStub{}
		svc := newMockedRoleAssignmentServiceWithRefs(t, grantPlatformProjID, refs, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			s.EXPECT().ListJSONSchemas(gomock.Any(), userSchemaListFilter(), gomock.Any()).Return(&database.ListResult[*domain.JSONSchema]{
				Items: []*domain.JSONSchema{{
					ProjectID: grantPlatformProjID,
					URL:       "https://s/human",
					Kind:      domain.JSONSchemaKindUserSchema,
					Schema:    []byte(schemaDoc),
				}},
			}, nil)
			s.EXPECT().GetUser(gomock.Any(), userLocatorFilter(true), gomock.Any()).Return(&domain.User{
				ProjectID: grantPlatformProjID,
				ID:        userID,
				Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
			}, nil)
			s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, a *domain.AuthzAssignment) error {
					assert.Equal(t, domain.AuthzPrincipalTypeUser, a.PrincipalType)
					assert.Equal(t, userID, a.PrincipalID)
					a.ID = "asgn_ident"
					a.CreatedAt = time.Now()
					a.UpdatedAt = a.CreatedAt
					return nil
				})
			s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:  "proj_customer",
			Identifier: "Alice@Acme.com",
			Relation:   "viewer",
		})
		require.NoError(t, err)
		assert.Nil(t, got)
		assert.Empty(t, refs.gotUserIDs)
	})

	t.Run("identifier duplicate writes nothing new", func(t *testing.T) {
		t.Parallel()
		refs := &roleAssignmentRefStub{}
		svc := newMockedRoleAssignmentServiceWithRefs(t, grantPlatformProjID, refs, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			expectIdentifierSchema(s, schemaDoc)
			s.EXPECT().GetUser(gomock.Any(), userLocatorFilter(true), gomock.Any()).Return(&domain.User{
				ProjectID: grantPlatformProjID,
				ID:        userID,
				Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
			}, nil)
			s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).
				Return(database.NewUniqueError("authz_assignments", "authz_assignments_unique_active", nil))
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:  "proj_customer",
			Identifier: "alice@acme.com",
			Relation:   "viewer",
		})
		require.NoError(t, err)
		assert.Nil(t, got)
		assert.Empty(t, refs.gotUserIDs)
	})

	t.Run("identifier self-assignment is invalid", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			expectIdentifierSchema(s, schemaDoc)
			s.EXPECT().GetUser(gomock.Any(), userLocatorFilter(true), gomock.Any()).Return(&domain.User{
				ProjectID: grantPlatformProjID,
				ID:        userID,
				Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
			}, nil)
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:    "proj_customer",
			Identifier:   "alice@acme.com",
			Relation:     "admin",
			CallerUserID: userID,
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
		assert.Nil(t, got)
		var de domain.Error
		require.ErrorAs(t, err, &de)
		assert.Equal(t, "you cannot assign a role to yourself", de.Message)
	})

	t.Run("user_id self-assignment is invalid", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectActiveUserPrincipal(s, userID)
			expectClaimedProject(s, "proj_customer")
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:    "proj_customer",
			UserID:       userID,
			Relation:     "admin",
			CallerUserID: userID,
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
		assert.Nil(t, got)
		var de domain.Error
		require.ErrorAs(t, err, &de)
		assert.Equal(t, "you cannot assign a role to yourself", de.Message)
	})

	t.Run("identifier miss is accepted without a write", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			expectIdentifierSchema(s, schemaDoc)
			s.EXPECT().GetUser(gomock.Any(), userLocatorFilter(true), gomock.Any()).
				Return(nil, database.NewNoRowFoundError(nil))
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:  "proj_customer",
			Identifier: "missing@acme.com",
			Relation:   "viewer",
		})
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("ambiguous identifier is accepted without a write", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			s.EXPECT().ListJSONSchemas(gomock.Any(), userSchemaListFilter(), gomock.Any()).Return(&database.ListResult[*domain.JSONSchema]{
				Items: []*domain.JSONSchema{
					{
						ProjectID: grantPlatformProjID,
						URL:       "https://s/human",
						Kind:      domain.JSONSchemaKindUserSchema,
						Schema:    []byte(`{"x-identifier":"email"}`),
					},
					{
						ProjectID: grantPlatformProjID,
						URL:       "https://s/admin",
						Kind:      domain.JSONSchemaKindUserSchema,
						Schema:    []byte(`{"x-identifier":"username"}`),
					},
				},
			}, nil)
			s.EXPECT().GetUser(gomock.Any(), userLocatorFilter(true), gomock.Any()).Return(&domain.User{
				ID: "user_email_match", Metadata: domain.UserMetadata{Status: domain.UserStatusActive},
			}, nil)
			s.EXPECT().GetUser(gomock.Any(), userLocatorFilter(true), gomock.Any()).Return(&domain.User{
				ID: "user_username_match", Metadata: domain.UserMetadata{Status: domain.UserStatusActive},
			}, nil)
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:  "proj_customer",
			Identifier: "alice",
			Relation:   "viewer",
		})
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("identifier skips unique value on undesignated schema", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			s.EXPECT().ListJSONSchemas(gomock.Any(), userSchemaListFilter(), gomock.Any()).Return(&database.ListResult[*domain.JSONSchema]{
				Items: []*domain.JSONSchema{
					{
						ProjectID: grantPlatformProjID,
						URL:       "https://s/human",
						Kind:      domain.JSONSchemaKindUserSchema,
						Schema:    []byte(schemaDoc),
					},
					{
						ProjectID: grantPlatformProjID,
						URL:       "https://s/machine",
						Kind:      domain.JSONSchemaKindUserSchema,
						Schema:    []byte(`{"properties":{"email":{"type":"string","x-unique":"project"}}}`),
					},
				},
			}, nil)
			s.EXPECT().GetUser(gomock.Any(), userLocatorFilter(true), gomock.Any()).DoAndReturn(
				func(_ context.Context, filter database.Filter[domain.UserField], opts service.UserQueryOptions) (*domain.User, error) {
					assert.True(t, filter.Restricts(database.Col(domain.UserFieldSchemaURL)))
					assert.Equal(t, []string{"https://s/human"}, schemaURLEquals(t, filter))
					require.Len(t, opts.Attributes, 1)
					assert.Equal(t, domain.AttributeKey("email"), opts.Attributes[0].Key)
					return &domain.User{
						ProjectID: grantPlatformProjID,
						ID:        userID,
						SchemaURL: "https://s/human",
						Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
					}, nil
				})
			s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, a *domain.AuthzAssignment) error {
					assert.Equal(t, userID, a.PrincipalID)
					a.ID = "asgn_designated"
					a.CreatedAt = time.Now()
					a.UpdatedAt = a.CreatedAt
					return nil
				})
			s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:  "proj_customer",
			Identifier: "alice@acme.com",
			Relation:   "viewer",
		})
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("identifier matches among schemas that share a designation", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			s.EXPECT().ListJSONSchemas(gomock.Any(), userSchemaListFilter(), gomock.Any()).Return(&database.ListResult[*domain.JSONSchema]{
				Items: []*domain.JSONSchema{
					{
						ProjectID: grantPlatformProjID,
						URL:       "https://s/human",
						Kind:      domain.JSONSchemaKindUserSchema,
						Schema:    []byte(schemaDoc),
					},
					{
						ProjectID: grantPlatformProjID,
						URL:       "https://s/admin",
						Kind:      domain.JSONSchemaKindUserSchema,
						Schema:    []byte(schemaDoc),
					},
				},
			}, nil)
			s.EXPECT().GetUser(gomock.Any(), userLocatorFilter(true), gomock.Any()).DoAndReturn(
				func(_ context.Context, filter database.Filter[domain.UserField], opts service.UserQueryOptions) (*domain.User, error) {
					assert.True(t, filter.Restricts(database.Col(domain.UserFieldSchemaURL)))
					assert.ElementsMatch(t, []string{"https://s/human", "https://s/admin"}, schemaURLEquals(t, filter))
					require.Len(t, opts.Attributes, 1)
					assert.Equal(t, domain.AttributeKey("email"), opts.Attributes[0].Key)
					return &domain.User{
						ProjectID: grantPlatformProjID,
						ID:        userID,
						SchemaURL: "https://s/human",
						Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
					}, nil
				})
			s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, a *domain.AuthzAssignment) error {
					assert.Equal(t, userID, a.PrincipalID)
					a.ID = "asgn_shared"
					a.CreatedAt = time.Now()
					a.UpdatedAt = a.CreatedAt
					return nil
				})
			s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:  "proj_customer",
			Identifier: "alice@acme.com",
			Relation:   "viewer",
		})
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("team name locates active team", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			s.EXPECT().GetTeam(gomock.Any(), teamLocatorFilter(true)).Return(&domain.Team{
				ProjectID: grantPlatformProjID,
				ID:        teamID,
				Name:      "Acme AI Admins",
				Status:    domain.TeamStatusActive,
			}, nil)
			s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, a *domain.AuthzAssignment) error {
					assert.Equal(t, domain.AuthzPrincipalTypeTeam, a.PrincipalType)
					assert.Equal(t, teamID, a.PrincipalID)
					a.ID = "asgn_name"
					a.CreatedAt = time.Now()
					a.UpdatedAt = a.CreatedAt
					return nil
				})
			s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID: "proj_customer",
			TeamName:  "acme ai admins",
			Relation:  "admin",
		})
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, teamID, got.Assignment.PrincipalID)
		require.NotNil(t, got.Team)
		assert.Equal(t, teamID, got.Team.TeamID)
		assert.Empty(t, got.Team.Name)
	})

	t.Run("team name miss is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			s.EXPECT().GetTeam(gomock.Any(), teamLocatorFilter(true)).
				Return(nil, database.NewNoRowFoundError(nil))
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID: "proj_customer",
			TeamName:  "no such team",
			Relation:  "admin",
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentPrincipalNotFound())
		assert.Nil(t, got)
	})

	t.Run("both user locators is invalid", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID:  "proj_customer",
			UserID:     userID,
			Identifier: "alice@acme.com",
			Relation:   "viewer",
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
		assert.Nil(t, got)
	})

	t.Run("neither locator is invalid", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID: "proj_customer",
			Relation:  "viewer",
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
		assert.Nil(t, got)
	})

	t.Run("user_id miss is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectClaimedProject(s, "proj_customer")
			s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userID).
				Return(nil, database.NewNoRowFoundError(nil))
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID: "proj_customer",
			UserID:    userID,
			Relation:  "viewer",
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentPrincipalNotFound())
		assert.Nil(t, got)
	})

	t.Run("user_id unique is already exists", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			expectActiveUserPrincipal(s, userID)
			expectClaimedProject(s, "proj_customer")
			s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).
				Return(database.NewUniqueError("authz_assignments", "authz_assignments_unique_active", nil))
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID: "proj_customer",
			UserID:    userID,
			Relation:  "viewer",
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentAlreadyExists())
		assert.Nil(t, got)
	})

	// Refused before any lookup, for every locator: gomock fails on any other
	// call, so the answer cannot tell a known principal from an unknown one.
	for name, input := range map[string]service.CreateRoleAssignmentInput{
		"user_id":    {UserID: userID},
		"identifier": {Identifier: "alice@acme.com"},
		"team_id":    {TeamID: teamID},
		"team name":  {TeamName: "acme ai admins"},
	} {
		t.Run("unclaimed project cannot assign a role to a foreign principal by "+name, func(t *testing.T) {
			t.Parallel()
			svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetProjectByID(gomock.Any(), "proj_customer").Return(&domain.Project{ID: "proj_customer"}, nil)
				s.EXPECT().GetActiveOwningTeamGrant(gomock.Any(), "proj_customer").Return(nil, database.NewNoRowFoundError(nil))
				s.EXPECT().GetProjectRegistryEntry(gomock.Any(), "proj_customer").Return(nil, database.NewNoRowFoundError(nil))
			})
			input.ProjectID = "proj_customer"
			input.Relation = "viewer"
			got, err := svc.Create(t.Context(), input)
			require.ErrorIs(t, err, domain.ErrRoleAssignmentProjectUnclaimed())
			assert.Nil(t, got)
		})
	}

	t.Run("without a platform project a cross-project role assignment needs no claim", func(t *testing.T) {
		t.Parallel()
		// Nothing can be claimed without a platform project (gomock fails on
		// GetActiveOwningTeamGrant).
		svc := newMockedRoleAssignmentService(t, "", func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userID).Return(&domain.ResourceScope{
				ResourceID: userID, ResourceKind: domain.ResourceKindUser, ProjectID: "proj_other",
			}, nil)
			s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
				ProjectID: "proj_other", ID: userID, Metadata: domain.UserMetadata{Status: domain.UserStatusActive},
			}, nil)
			s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).Return(nil)
			s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID: "proj_customer",
			UserID:    userID,
			Relation:  "viewer",
		})
		require.NoError(t, err)
		require.NotNil(t, got)
	})

	t.Run("unclaimed project role assignments its own principal", func(t *testing.T) {
		t.Parallel()
		// No platform project: the user is homed in the assigning project, so
		// no claim is asked for (gomock fails on GetActiveOwningTeamGrant).
		svc := newMockedRoleAssignmentService(t, "", func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userID).Return(&domain.ResourceScope{
				ResourceID: userID, ResourceKind: domain.ResourceKindUser, ProjectID: "proj_customer",
			}, nil)
			s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
				ProjectID: "proj_customer", ID: userID, Metadata: domain.UserMetadata{Status: domain.UserStatusActive},
			}, nil)
			s.EXPECT().CreatePlatformGrant(gomock.Any(), gomock.Any()).Return(nil)
			s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
		})
		got, err := svc.Create(t.Context(), service.CreateRoleAssignmentInput{
			ProjectID: "proj_customer",
			UserID:    userID,
			Relation:  "viewer",
		})
		require.NoError(t, err)
		require.NotNil(t, got)
	})
}

func TestRoleAssignmentService_Get(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_1").Return(
				testManagedGrant("asgn_1", "user_grant01"), nil)
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_1", false, nil)
		require.NoError(t, err)
		assert.Equal(t, "asgn_1", got.Assignment.ID)
	})

	t.Run("a denied expand loads no principal", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_1").Return(
				testManagedGrant("asgn_1", "user_grant01"), nil)
		})
		check, homes := recordPrincipalReads(domain.ErrUserPermissionDenied())
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_1", true, check)
		require.ErrorIs(t, err, domain.ErrUserPermissionDenied())
		assert.Nil(t, got)
		assert.Equal(t, []string{grantPlatformProjID}, *homes)
	})

	t.Run("revoked is not found", func(t *testing.T) {
		t.Parallel()
		revoked := time.Now()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_1").Return(&domain.AuthzAssignment{
				ID:        "asgn_1",
				ProjectID: "proj_customer",
				RevokedAt: &revoked,
			}, nil)
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_1", false, nil)
		require.ErrorIs(t, err, domain.ErrRoleAssignmentNotFound())
		assert.Nil(t, got)
	})

	t.Run("missing is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_missing").
				Return(nil, database.NewNoRowFoundError(nil))
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_missing", false, nil)
		require.ErrorIs(t, err, domain.ErrRoleAssignmentNotFound())
		assert.Nil(t, got)
	})

	t.Run("sk_proj setup is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_setup").Return(
				domain.NewSKProjProjectSetupAssignment("proj_customer"), nil)
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_setup", false, nil)
		require.ErrorIs(t, err, domain.ErrRoleAssignmentNotFound())
		assert.Nil(t, got)
	})

	t.Run("owning-team role assignment is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_own").Return(
				domain.NewClaimTeamAssignment("proj_customer", "team_owner"), nil)
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_own", false, nil)
		require.ErrorIs(t, err, domain.ErrRoleAssignmentNotFound())
		assert.Nil(t, got)
	})

	t.Run("expired managed role assignment is still returned", func(t *testing.T) {
		t.Parallel()
		expired := time.Now().Add(-time.Hour)
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			asgn := testManagedGrant("asgn_exp", "user_grant01")
			asgn.ExpiresAt = &expired
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_exp").Return(asgn, nil)
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_exp", false, nil)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "asgn_exp", got.Assignment.ID)
		require.NotNil(t, got.Assignment.ExpiresAt)
	})

	t.Run("non-project object type is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_user").Return(&domain.AuthzAssignment{
				ID:            "asgn_user",
				ProjectID:     "proj_customer",
				PrincipalType: domain.AuthzPrincipalTypeUser,
				PrincipalID:   "user_grant01",
				ObjectType:    "user",
				Relation:      "viewer",
			}, nil)
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_user", false, nil)
		require.ErrorIs(t, err, domain.ErrRoleAssignmentNotFound())
		assert.Nil(t, got)
	})

	t.Run("non-system catalog is not found", func(t *testing.T) {
		t.Parallel()
		asgn := testManagedGrant("asgn_app", "user_grant01")
		asgn.CatalogID = "cat_app_other"
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_app").Return(asgn, nil)
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_app", false, nil)
		require.ErrorIs(t, err, domain.ErrRoleAssignmentNotFound())
		assert.Nil(t, got)
	})

	t.Run("team-scoped role assignment is not found", func(t *testing.T) {
		t.Parallel()
		teamID := "team_scoped"
		asgn := testManagedGrant("asgn_ts", "user_grant01")
		asgn.ScopeKind = domain.AuthzScopeKindTeam
		asgn.ScopeTeamID = &teamID
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_ts").Return(asgn, nil)
		})
		got, err := svc.Get(t.Context(), "proj_customer", "asgn_ts", false, nil)
		require.ErrorIs(t, err, domain.ErrRoleAssignmentNotFound())
		assert.Nil(t, got)
	})
}

func TestGrantService_WriteUserGrant_RefusesUnknownRelation(t *testing.T) {
	t.Parallel()
	// No statement may run: the mock fails on any call.
	statements := servicemocks.NewMockAllStatements(gomock.NewController(t))
	svc := newMockedRoleAssignmentService(t, grantPlatformProjID, nil)
	err := svc.WriteUserGrant(t.Context(), statements, "proj_customer", "user_1", "team")
	require.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
}

func TestRoleAssignmentService_Revoke(t *testing.T) {
	t.Parallel()

	t.Run("already revoked is not found", func(t *testing.T) {
		t.Parallel()
		revoked := time.Now()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_1").Return(&domain.AuthzAssignment{
				ID:        "asgn_1",
				ProjectID: "proj_customer",
				RevokedAt: &revoked,
			}, nil)
		})
		require.ErrorIs(t, svc.Revoke(t.Context(), "proj_customer", "asgn_1"), domain.ErrRoleAssignmentNotFound())
	})

	t.Run("sk_proj setup is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_setup").Return(
				domain.NewSKProjProjectSetupAssignment("proj_customer"), nil)
		})
		require.ErrorIs(t, svc.Revoke(t.Context(), "proj_customer", "asgn_setup"), domain.ErrRoleAssignmentNotFound())
	})

	t.Run("owning-team role assignment is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_own").Return(
				domain.NewClaimTeamAssignment("proj_customer", "team_owner"), nil)
		})
		require.ErrorIs(t, svc.Revoke(t.Context(), "proj_customer", "asgn_own"), domain.ErrRoleAssignmentNotFound())
	})

	t.Run("non-project object type is not found", func(t *testing.T) {
		t.Parallel()
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_user").Return(&domain.AuthzAssignment{
				ID:            "asgn_user",
				ProjectID:     "proj_customer",
				PrincipalType: domain.AuthzPrincipalTypeUser,
				PrincipalID:   "user_grant01",
				ObjectType:    "user",
				Relation:      "viewer",
			}, nil)
		})
		require.ErrorIs(t, svc.Revoke(t.Context(), "proj_customer", "asgn_user"), domain.ErrRoleAssignmentNotFound())
	})

	t.Run("non-system catalog is not found", func(t *testing.T) {
		t.Parallel()
		asgn := testManagedGrant("asgn_app", "user_grant01")
		asgn.CatalogID = "cat_app_other"
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_app").Return(asgn, nil)
		})
		require.ErrorIs(t, svc.Revoke(t.Context(), "proj_customer", "asgn_app"), domain.ErrRoleAssignmentNotFound())
	})

	t.Run("team-scoped role assignment is not found", func(t *testing.T) {
		t.Parallel()
		teamID := "team_scoped"
		asgn := testManagedGrant("asgn_ts", "user_grant01")
		asgn.ScopeKind = domain.AuthzScopeKindTeam
		asgn.ScopeTeamID = &teamID
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().GetAuthzAssignment(gomock.Any(), "proj_customer", "asgn_ts").Return(asgn, nil)
		})
		require.ErrorIs(t, svc.Revoke(t.Context(), "proj_customer", "asgn_ts"), domain.ErrRoleAssignmentNotFound())
	})
}

func testManagedGrant(id, principalID string) *domain.AuthzAssignment {
	return &domain.AuthzAssignment{
		ID:            id,
		ProjectID:     "proj_customer",
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   principalID,
		ObjectType:    "project",
		Relation:      "viewer",
		ScopeKind:     domain.AuthzScopeKindProject,
	}
}

// expectClaimedProject answers projectIsClaimed with yes: the project exists
// and has an active owning team.
func expectClaimedProject(s *servicemocks.MockAllStatements, projectID string) {
	s.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{ID: projectID}, nil)
	s.EXPECT().GetActiveOwningTeamGrant(gomock.Any(), projectID).Return(&domain.AuthzAssignment{PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: "team_owner"}, nil)
}

func expectActiveUserPrincipal(s *servicemocks.MockAllStatements, userID string) {
	s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userID).Return(&domain.ResourceScope{
		ResourceID:   userID,
		ResourceKind: domain.ResourceKindUser,
		ProjectID:    grantPlatformProjID,
	}, nil)
	s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
		ProjectID: grantPlatformProjID,
		ID:        userID,
		Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
	}, nil)
}

func expectActiveTeamPrincipal(s *servicemocks.MockAllStatements, teamID string) {
	s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindTeam, teamID).Return(&domain.ResourceScope{
		ResourceID:   teamID,
		ResourceKind: domain.ResourceKindTeam,
		ProjectID:    grantPlatformProjID,
	}, nil)
	s.EXPECT().GetTeam(gomock.Any(), gomock.Any()).Return(&domain.Team{
		ProjectID: grantPlatformProjID,
		ID:        teamID,
		Status:    domain.TeamStatusActive,
	}, nil)
}

func userLocatorFilter(schemaURL bool) gomock.Matcher {
	return gomock.Cond(func(filter database.Filter[domain.UserField]) bool {
		if filter == nil {
			return false
		}
		if !filter.Restricts(database.Col(domain.UserFieldProjectID)) ||
			!filter.Restricts(database.Col(domain.UserFieldStatus)) {
			return false
		}
		return !schemaURL || filter.Restricts(database.Col(domain.UserFieldSchemaURL))
	})
}

func teamLocatorFilter(name bool) gomock.Matcher {
	return gomock.Cond(func(filter database.Filter[domain.TeamField]) bool {
		if filter == nil {
			return false
		}
		if !filter.Restricts(database.Col(domain.TeamFieldProjectID)) ||
			!filter.Restricts(database.Col(domain.TeamFieldStatus)) {
			return false
		}
		return !name || filter.Restricts(database.Col(domain.TeamFieldName))
	})
}

func userSchemaListFilter() gomock.Matcher {
	return gomock.Cond(func(opts *database.ListOptions[domain.JSONSchemaField]) bool {
		return opts != nil && opts.Filter != nil &&
			opts.Filter.Restricts(database.Col(domain.JSONSchemaFieldProjectID)) &&
			opts.Filter.Restricts(database.Col(domain.JSONSchemaFieldKind))
	})
}

func schemaURLEquals(t *testing.T, filter database.Filter[domain.UserField]) []string {
	t.Helper()
	var urls []string
	var walk func(database.Filter[domain.UserField])
	walk = func(f database.Filter[domain.UserField]) {
		switch v := f.(type) {
		case database.AndFilter[domain.UserField]:
			for _, child := range v.Filters {
				walk(child)
			}
		case database.OrFilter[domain.UserField]:
			for _, child := range v.Filters {
				walk(child)
			}
		case *database.CompareFilter[domain.UserField]:
			if v.Op != database.OpEqual {
				return
			}
			col := database.Col(domain.UserFieldSchemaURL)
			for _, term := range v.Terms {
				if term.Column != col {
					continue
				}
				url, ok := term.Value.(string)
				require.True(t, ok, "schema_url filter value must be a string")
				urls = append(urls, url)
			}
		}
	}
	walk(filter)
	return urls
}

func expectIdentifierSchema(s *servicemocks.MockAllStatements, schemaDoc string) {
	s.EXPECT().ListJSONSchemas(gomock.Any(), userSchemaListFilter(), gomock.Any()).Return(&database.ListResult[*domain.JSONSchema]{
		Items: []*domain.JSONSchema{{
			ProjectID: grantPlatformProjID,
			URL:       "https://s/human",
			Kind:      domain.JSONSchemaKindUserSchema,
			Schema:    []byte(schemaDoc),
		}},
	}, nil)
}

type roleAssignmentRefStub struct {
	byID        map[string]domain.UserRef
	err         error
	gotUserIDs  []string
	gotProjects []string
}

func (s *roleAssignmentRefStub) ResolveUserRefs(_ context.Context, projectID string, userIDs []string) (map[string]domain.UserRef, error) {
	s.gotUserIDs = append([]string(nil), userIDs...)
	s.gotProjects = append(s.gotProjects, projectID)
	if s.err != nil {
		return nil, s.err
	}
	out := make(map[string]domain.UserRef, len(userIDs))
	for _, id := range userIDs {
		if r, ok := s.byID[id]; ok {
			out[id] = r
		}
	}
	return out, nil
}

func (s *roleAssignmentRefStub) ResolveRefsForUsers(_ context.Context, _ string, users []*domain.User) (map[string]domain.UserRef, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make(map[string]domain.UserRef, len(users))
	for _, user := range users {
		if user == nil {
			continue
		}
		if r, ok := s.byID[user.ID]; ok {
			out[user.ID] = r
			continue
		}
		out[user.ID] = domain.UserRef{UserID: user.ID}
	}
	return out, nil
}

// recordPrincipalReads is a PrincipalReadCheck that records each home it is
// asked about and answers err.
func recordPrincipalReads(err error) (service.PrincipalReadCheck, *[]string) {
	homes := &[]string{}
	return func(_ context.Context, home string) error {
		*homes = append(*homes, home)
		return err
	}, homes
}

func allowPrincipalReads(context.Context, string) error { return nil }

func newMockedRoleAssignmentService(t *testing.T, platformProjectID string, setupStmt func(*servicemocks.MockAllStatements)) *service.RoleAssignmentService {
	t.Helper()
	return newMockedRoleAssignmentServiceWithRefs(t, platformProjectID, &roleAssignmentRefStub{}, setupStmt)
}

func newMockedRoleAssignmentServiceWithRefs(t *testing.T, platformProjectID string, refs service.UserRefResolver, setupStmt func(*servicemocks.MockAllStatements)) *service.RoleAssignmentService {
	t.Helper()

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	if setupStmt != nil {
		statements := servicemocks.NewMockAllStatements(ctrl)
		statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
		pool.EXPECT().Statements().Return(statements).AnyTimes()
		pool.EXPECT().
			Transaction(gomock.Any(), gomock.Any()).
			DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
				return fn(ctx, statementer)
			}).
			AnyTimes()
		statementer.EXPECT().Statements().Return(statements).AnyTimes()
		// Every role assignment write takes the project lock.
		statements.EXPECT().LockProject(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
		setupStmt(statements)
	}

	return service.NewRoleAssignmentService(service.NewPool(pool), refs, platformProjectID)
}

func TestRoleAssignmentService_List(t *testing.T) {
	t.Parallel()

	userID := "user_grant_list"
	teamID := "team_grant_list"
	now := time.Now().UTC().Truncate(time.Second)
	expired := now.Add(-time.Hour)

	userAsgn := &domain.AuthzAssignment{
		ID: "asgn_user1", ProjectID: "proj_customer", CatalogID: domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: userID,
		ObjectType: "project", Relation: "viewer", CreatedAt: now,
	}
	teamAsgn := &domain.AuthzAssignment{
		ID: "asgn_team1", ProjectID: "proj_customer", CatalogID: domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: teamID,
		ObjectType: "project", Relation: "editor", CreatedAt: now,
	}
	expiredAsgn := &domain.AuthzAssignment{
		ID: "asgn_exp1", ProjectID: "proj_customer", CatalogID: domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_gone",
		ObjectType: "project", Relation: "admin", CreatedAt: now, ExpiresAt: &expired,
	}

	t.Run("empty page", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{}, nil)
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer"}, nil)
		require.NoError(t, err)
		assert.Empty(t, got.RoleAssignments)
		assert.Empty(t, got.NextPageToken)
	})

	t.Run("mixed page hydrates user and team refs", func(t *testing.T) {
		refs := &roleAssignmentRefStub{byID: map[string]domain.UserRef{
			userID: {
				UserID:             userID,
				Identifier:         "ada@example.com",
				IdentifierProperty: "email",
				Display:            "Ada Lovelace",
			},
		}}
		svc := newMockedRoleAssignmentServiceWithRefs(t, grantPlatformProjID, refs, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items:      []*domain.AuthzAssignment{userAsgn, teamAsgn},
				NextCursor: []byte("next"),
			}, nil)
			s.EXPECT().ListTeams(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Team]{
				Items: []*domain.Team{{ID: teamID, Name: "Platform admins"}},
			}, nil)
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer"}, nil)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 2)
		assert.Equal(t, "next", got.NextPageToken)
		require.NotNil(t, got.RoleAssignments[0].User)
		assert.Equal(t, userID, got.RoleAssignments[0].User.UserID)
		assert.Equal(t, "ada@example.com", got.RoleAssignments[0].User.Identifier)
		assert.Equal(t, "email", got.RoleAssignments[0].User.IdentifierProperty)
		assert.Equal(t, "Ada Lovelace", got.RoleAssignments[0].User.Display)
		assert.Nil(t, got.RoleAssignments[0].Team)
		require.NotNil(t, got.RoleAssignments[1].Team)
		assert.Equal(t, teamID, got.RoleAssignments[1].Team.TeamID)
		assert.Equal(t, "Platform admins", got.RoleAssignments[1].Team.Name)
		assert.Nil(t, got.RoleAssignments[1].User)
	})

	t.Run("default path resolves refs by id", func(t *testing.T) {
		refs := &roleAssignmentRefStub{byID: map[string]domain.UserRef{userID: {UserID: userID}}}
		svc := newMockedRoleAssignmentServiceWithRefs(t, grantPlatformProjID, refs, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{userAsgn},
			}, nil)
		})
		check, homes := recordPrincipalReads(nil)
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer"}, check)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 1)
		assert.Nil(t, got.RoleAssignments[0].Principal)
		require.NotNil(t, got.RoleAssignments[0].User)
		assert.Equal(t, userID, got.RoleAssignments[0].User.UserID)
		assert.Equal(t, []string{userID}, refs.gotUserIDs)
		assert.Empty(t, *homes, "no expand, no principal read check")
	})

	t.Run("a denied expand loads no principal", func(t *testing.T) {
		// gomock fails the test on any ListUsers or ListTeams call.
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{userAsgn, teamAsgn},
			}, nil)
		})
		check, homes := recordPrincipalReads(domain.ErrUserPermissionDenied())
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer", IncludePrincipal: true}, check)
		require.ErrorIs(t, err, domain.ErrUserPermissionDenied())
		assert.Nil(t, got)
		assert.Equal(t, []string{grantPlatformProjID}, *homes)
	})

	t.Run("expand without a principal read check is refused", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{userAsgn},
			}, nil)
		})
		_, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer", IncludePrincipal: true}, nil)
		require.ErrorIs(t, err, domain.ErrInternal(nil))
	})

	t.Run("unpinned expand checks each principal home once", func(t *testing.T) {
		homeA, homeB := "proj_home_a", "proj_home_b"
		asgn := func(id, userID string) *domain.AuthzAssignment {
			return &domain.AuthzAssignment{
				ID: id, ProjectID: "proj_customer", CatalogID: domain.SystemCatalogID,
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: userID,
				ObjectType: "project", Relation: "viewer", ScopeKind: domain.AuthzScopeKindProject, CreatedAt: now,
			}
		}
		homeOf := map[string]string{"user_a1": homeA, "user_a2": homeA, "user_b1": homeB}
		svc := newMockedRoleAssignmentService(t, "", func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{asgn("asgn_a1", "user_a1"), asgn("asgn_a2", "user_a2"), asgn("asgn_b1", "user_b1")},
			}, nil)
			s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, gomock.Any()).DoAndReturn(
				func(_ context.Context, _ domain.ResourceKind, id string) (*domain.ResourceScope, error) {
					return &domain.ResourceScope{ResourceID: id, ResourceKind: domain.ResourceKindUser, ProjectID: homeOf[id]}, nil
				}).Times(3)
			s.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.User]{}, nil).Times(2)
		})
		check, homes := recordPrincipalReads(nil)
		_, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer", IncludePrincipal: true}, check)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{homeA, homeB}, *homes)
	})

	t.Run("expand hydrates full user and team bodies", func(t *testing.T) {
		refs := &roleAssignmentRefStub{byID: map[string]domain.UserRef{
			userID: {
				UserID:             userID,
				Identifier:         "ada@example.com",
				IdentifierProperty: "email",
				Display:            "Ada Lovelace",
			},
		}}
		svc := newMockedRoleAssignmentServiceWithRefs(t, grantPlatformProjID, refs, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{userAsgn, teamAsgn},
			}, nil)
			s.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, _ *database.ListOptions[domain.UserField], opts service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
					require.Empty(t, opts.AttributeKeys)
					return &database.ListResult[*domain.User]{
						Items: []*domain.User{{
							ID:        userID,
							SchemaURL: "urn:zitadel:schema:user",
							Attributes: []domain.Attribute{
								{Key: "email", Value: "ada@example.com"},
								{Key: "name", Value: "Ada Lovelace"},
							},
						}},
					}, nil
				})
			s.EXPECT().ListTeams(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Team]{
				Items: []*domain.Team{{ID: teamID, Name: "Platform admins", Status: domain.TeamStatusActive}},
			}, nil)
		})
		check, homes := recordPrincipalReads(nil)
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer", IncludePrincipal: true}, check)
		require.NoError(t, err)
		assert.Equal(t, []string{grantPlatformProjID}, *homes, "one check for the pinned platform home")
		require.Len(t, got.RoleAssignments, 2)
		require.NotNil(t, got.RoleAssignments[0].Principal)
		require.NotNil(t, got.RoleAssignments[0].Principal.User)
		assert.Equal(t, userID, got.RoleAssignments[0].Principal.User.ID)
		require.NotNil(t, got.RoleAssignments[0].User)
		assert.Equal(t, "ada@example.com", got.RoleAssignments[0].User.Identifier)
		require.NotNil(t, got.RoleAssignments[1].Principal)
		require.NotNil(t, got.RoleAssignments[1].Principal.Team)
		assert.Equal(t, teamID, got.RoleAssignments[1].Principal.Team.ID)
		require.NotNil(t, got.RoleAssignments[1].Team)
		assert.Equal(t, "Platform admins", got.RoleAssignments[1].Team.Name)
	})

	t.Run("expand missing principal is requested but empty", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{expiredAsgn},
			}, nil)
			s.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.User]{}, nil)
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer", IncludePrincipal: true}, allowPrincipalReads)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 1)
		require.NotNil(t, got.RoleAssignments[0].Principal)
		assert.Nil(t, got.RoleAssignments[0].Principal.User)
		require.NotNil(t, got.RoleAssignments[0].User)
		assert.Equal(t, "user_gone", got.RoleAssignments[0].User.UserID)
		assert.Empty(t, got.RoleAssignments[0].User.Identifier)
	})

	t.Run("missing principal degrades to id-only", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{expiredAsgn},
			}, nil)
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer"}, nil)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 1)
		require.NotNil(t, got.RoleAssignments[0].User)
		assert.Equal(t, "user_gone", got.RoleAssignments[0].User.UserID)
		assert.Empty(t, got.RoleAssignments[0].User.Identifier)
		assert.Empty(t, got.RoleAssignments[0].User.Display)
		assert.Equal(t, expiredAsgn.ID, got.RoleAssignments[0].Assignment.ID)
	})

	t.Run("rejects unknown filter field", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {})
		_, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{
			ProjectID: "proj_customer",
			Filters:   []service.Filter{{Field: "object_type", Operation: "equals", Value: "project"}},
		}, nil)
		require.Error(t, err)
		assert.Equal(t, domain.ErrRequestInvalid().Code, err.(domain.Error).Code)
	})

	t.Run("maps invalid page token", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, database.ErrInvalidCursor())
		})
		_, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer", PageToken: "nope"}, nil)
		require.Error(t, err)
		assert.Equal(t, domain.ErrRequestInvalid().Code, err.(domain.Error).Code)
	})

	t.Run("filters by user_id", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, projectID string, opts *database.ListOptions[domain.AuthzAssignmentField]) (*database.ListResult[*domain.AuthzAssignment], error) {
					require.Equal(t, "proj_customer", projectID)
					require.NotNil(t, opts.Filter)
					return &database.ListResult[*domain.AuthzAssignment]{Items: []*domain.AuthzAssignment{userAsgn}}, nil
				})
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{
			ProjectID: "proj_customer",
			Filters:   []service.Filter{{Field: "user_id", Operation: "equals", Value: userID}},
		}, nil)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 1)
		assert.Equal(t, userAsgn.ID, got.RoleAssignments[0].Assignment.ID)
	})

	t.Run("user_id accepts contains", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, projectID string, opts *database.ListOptions[domain.AuthzAssignmentField]) (*database.ListResult[*domain.AuthzAssignment], error) {
					require.NotNil(t, opts.Filter)
					return &database.ListResult[*domain.AuthzAssignment]{Items: []*domain.AuthzAssignment{userAsgn}}, nil
				})
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{
			ProjectID: "proj_customer",
			Filters:   []service.Filter{{Field: "user_id", Operation: "contains", Value: "user_"}},
		}, nil)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 1)
	})

	t.Run("filters by team_id", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, projectID string, opts *database.ListOptions[domain.AuthzAssignmentField]) (*database.ListResult[*domain.AuthzAssignment], error) {
					require.Equal(t, "proj_customer", projectID)
					require.NotNil(t, opts.Filter)
					return &database.ListResult[*domain.AuthzAssignment]{Items: []*domain.AuthzAssignment{teamAsgn}}, nil
				})
			s.EXPECT().ListTeams(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Team]{
				Items: []*domain.Team{{ID: teamID, Name: "Platform admins"}},
			}, nil)
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{
			ProjectID: "proj_customer",
			Filters:   []service.Filter{{Field: "team_id", Operation: "equals", Value: teamID}},
		}, nil)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 1)
		assert.Equal(t, teamAsgn.ID, got.RoleAssignments[0].Assignment.ID)
	})

	t.Run("filters by relation", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, projectID string, opts *database.ListOptions[domain.AuthzAssignmentField]) (*database.ListResult[*domain.AuthzAssignment], error) {
					require.Equal(t, "proj_customer", projectID)
					require.NotNil(t, opts.Filter)
					return &database.ListResult[*domain.AuthzAssignment]{Items: []*domain.AuthzAssignment{teamAsgn}}, nil
				})
			s.EXPECT().ListTeams(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Team]{
				Items: []*domain.Team{{ID: teamID, Name: "Platform admins"}},
			}, nil)
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{
			ProjectID: "proj_customer",
			Filters:   []service.Filter{{Field: "role", Operation: "equals", Value: "editor"}},
		}, nil)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 1)
		assert.Equal(t, teamAsgn.ID, got.RoleAssignments[0].Assignment.ID)
		require.NotNil(t, got.RoleAssignments[0].Team)
		assert.Equal(t, "Platform admins", got.RoleAssignments[0].Team.Name)
	})

	t.Run("rejects missing project_id", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {})
		_, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{}, nil)
		require.Error(t, err)
		assert.Equal(t, domain.ErrRoleAssignmentInvalid().Code, err.(domain.Error).Code)
	})

	t.Run("rejects invalid expires_at value naming the field", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {})
		_, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{
			ProjectID: "proj_customer",
			Filters:   []service.Filter{{Field: "expires_at", Operation: "equals", Value: "not-a-timestamp"}},
		}, nil)
		require.Error(t, err)
		de := err.(domain.Error)
		assert.Equal(t, domain.ErrRequestInvalid().Code, de.Code)
		detail, ok := de.Details.(string)
		require.True(t, ok)
		assert.Contains(t, detail, "expires_at")
		assert.NotContains(t, detail, "created_at")
	})

	t.Run("unpinned mixed-home page hydrates per principal home", func(t *testing.T) {
		homeA, homeB := "proj_home_a", "proj_home_b"
		userA, userB := "user_home_a", "user_home_b"
		asgnA := &domain.AuthzAssignment{
			ID: "asgn_home_a", ProjectID: "proj_customer", CatalogID: domain.SystemCatalogID,
			PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: userA,
			ObjectType: "project", Relation: "viewer", ScopeKind: domain.AuthzScopeKindProject, CreatedAt: now,
		}
		asgnB := &domain.AuthzAssignment{
			ID: "asgn_home_b", ProjectID: "proj_customer", CatalogID: domain.SystemCatalogID,
			PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: userB,
			ObjectType: "project", Relation: "viewer", ScopeKind: domain.AuthzScopeKindProject, CreatedAt: now,
		}
		refs := &roleAssignmentRefStub{byID: map[string]domain.UserRef{
			userA: {UserID: userA, Display: "Ada"},
			userB: {UserID: userB, Display: "Ben"},
		}}
		svc := newMockedRoleAssignmentServiceWithRefs(t, "", refs, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{asgnA, asgnB},
			}, nil)
			s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userA).Return(&domain.ResourceScope{
				ResourceID: userA, ResourceKind: domain.ResourceKindUser, ProjectID: homeA,
			}, nil)
			s.EXPECT().GetResourceScope(gomock.Any(), domain.ResourceKindUser, userB).Return(&domain.ResourceScope{
				ResourceID: userB, ResourceKind: domain.ResourceKindUser, ProjectID: homeB,
			}, nil)
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer"}, nil)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 2)
		require.NotNil(t, got.RoleAssignments[0].User)
		assert.Equal(t, "Ada", got.RoleAssignments[0].User.Display)
		require.NotNil(t, got.RoleAssignments[1].User)
		assert.Equal(t, "Ben", got.RoleAssignments[1].User.Display)
		assert.ElementsMatch(t, []string{homeA, homeB}, refs.gotProjects)
	})

	t.Run("pending_purge team degrades to id-only", func(t *testing.T) {
		svc := newMockedRoleAssignmentService(t, grantPlatformProjID, func(s *servicemocks.MockAllStatements) {
			s.EXPECT().ListManagedGrants(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.AuthzAssignment]{
				Items: []*domain.AuthzAssignment{teamAsgn},
			}, nil)
			s.EXPECT().ListTeams(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.Team]{}, nil)
		})
		got, err := svc.List(t.Context(), service.ListRoleAssignmentsRequest{ProjectID: "proj_customer", IncludePrincipal: true}, allowPrincipalReads)
		require.NoError(t, err)
		require.Len(t, got.RoleAssignments, 1)
		require.NotNil(t, got.RoleAssignments[0].Team)
		assert.Equal(t, teamID, got.RoleAssignments[0].Team.TeamID)
		assert.Empty(t, got.RoleAssignments[0].Team.Name)
		require.NotNil(t, got.RoleAssignments[0].Principal)
		assert.Nil(t, got.RoleAssignments[0].Principal.Team)
	})
}
