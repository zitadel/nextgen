package api

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/require"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"go.uber.org/mock/gomock"
)

// safeRequestContext is the request state WithCSRFRequest records for a safe
// (GET) request, which checkSessionCSRF requires before it lets one through.
func safeRequestContext(t *testing.T) context.Context {
	return context.WithValue(t.Context(), csrfRequestKey{}, csrfRequest{})
}

// rejectedCredentialErrors are the IntrospectToken failures that mean the
// credential itself does not work, which the security handlers refuse as an
// unsatisfied requirement.
var rejectedCredentialErrors = []struct {
	name string
	err  error
}{
	{name: "invalid token", err: domain.ErrInvalidToken()},
	{name: "revoked or expired token", err: domain.ErrTokenRevoked()},
	{name: "unknown encryption key", err: domain.ErrEncryptionKeyNotFound()},
	{name: "mismatched token identifiers", err: domain.ErrInvalidTokenIdentifiers()},
}

// serverFaults are IntrospectToken failures that say nothing about the
// credential because the server failed, so the security handlers pass them on
// unchanged and the error handler answers each with its own status.
var serverFaults = []struct {
	name string
	err  error
}{
	{name: "token store down", err: domain.ErrInternal(errors.New("connection refused")).WithMessage("failed to read token record")},
	{name: "token store unavailable", err: domain.ErrUnavailable().WithParent(errors.New("retry budget spent"))},
	{name: "token store not implemented", err: domain.ErrNotImplemented()},
	{name: "key decryption failure", err: domain.ErrDecryptionFailed(errors.New("bad master key"))},
}

func TestHandleOAuth2(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		token *domain.Token
	}{
		{
			name: "project token mints sk_proj scope",
			token: &domain.Token{
				ProjectID: "project-1",
				TokenID:   "token-1",
				Type:      domain.TokenTypeProjectToken,
				Scope:     []string{"project.write", "project.read"},
			},
		},
		{
			name: "preview token mints sk_proj scope",
			token: &domain.Token{
				ProjectID: "project-1",
				TokenID:   "token-preview",
				Type:      domain.TokenTypeProjectPreview,
				Scope:     []string{"project.read"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(tc.token, nil)

			handler := NewSecurityHandler(tokenService)
			ctx, err := handler.HandleOAuth2(t.Context(), api.CreateProjectClaimOperation, api.OAuth2{Token: "raw-bearer"})
			require.NoError(t, err)

			got, ok := GetScopeContext(ctx)
			require.True(t, ok)
			require.Equal(t, tc.token.ProjectID, got.ProjectID)
			require.Equal(t, domain.AuthzPrincipalTypeSKProj, got.PrincipalType)
			require.Equal(t, tc.token.ProjectID, got.PrincipalID)
			require.Equal(t, tc.token.Scope, got.Scope)
			require.Equal(t, domain.HashOf("raw-bearer"), got.SecretHash)
		})
	}

	// Every operation of the runtime plane but the exchange of a handoff needs
	// the project secret, except that a login page makes the sign-in calls
	// itself: there the publishable key counts as no credential. On a server of
	// the caller's own machine, the CLI opens an attempt on the platform project
	// with the publishable key.
	localSignIn := []api.OperationName{
		api.CreateAuthAttemptOperation,
		api.CreateAuthAttemptChallengeOperation,
		api.VerifyAuthAttemptChallengeOperation,
		api.CreateAuthAttemptHandoffOperation,
	}
	for _, tc := range []struct {
		name       string
		publicBase string
		tokenType  domain.TokenType
		projectID  string
		opens      func(api.OperationName) bool
	}{
		{name: "publishable key", publicBase: "https://zitadel.example", tokenType: domain.TokenTypeProjectPreview, projectID: "project-1"},
		{name: "publishable key of the platform project", publicBase: "https://zitadel.example", tokenType: domain.TokenTypeProjectPreview, projectID: "platform"},
		{name: "publishable key on a local server", publicBase: "http://127.0.0.1:8080", tokenType: domain.TokenTypeProjectPreview, projectID: "project-1"},
		{
			name: "publishable key of the platform project on a local server", publicBase: "http://127.0.0.1:8080", tokenType: domain.TokenTypeProjectPreview, projectID: "platform",
			opens: func(operation api.OperationName) bool { return slices.Contains(localSignIn, operation) },
		},
		{
			name: "project secret", publicBase: "https://zitadel.example", tokenType: domain.TokenTypeProjectToken, projectID: "project-1",
			opens: func(api.OperationName) bool { return true },
		},
	} {
		t.Run(tc.name+" on the runtime plane", func(t *testing.T) {
			t.Parallel()

			for _, row := range runtimePlaneOperations {
				tokenService := mocks.NewMockTokenService(gomock.NewController(t))
				tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").
					Return(&domain.Token{ProjectID: tc.projectID, TokenID: "token-1", Type: tc.tokenType}, nil)
				handler := NewSecurityHandler(tokenService).WithPlatformProject("platform").WithLocalSignIn(tc.publicBase)

				operation := api.OperationName(row.op)
				_, err := handler.HandleOAuth2(t.Context(), operation, api.OAuth2{Token: "raw-bearer"})
				switch {
				case operation == api.ExchangeHandoffOperation || tc.opens != nil && tc.opens(operation):
					require.NoError(t, err, operation)
				case signInOperations[operation]:
					require.ErrorIs(t, err, ogenerrors.ErrSkipServerSecurity, operation)
				default:
					require.ErrorIs(t, err, domain.ErrAuthUnauthorized(nil), operation)
				}
			}
		})
	}

	t.Run("secret hash is only computed for the claim operations", func(t *testing.T) {
		t.Parallel()

		token := &domain.Token{
			ProjectID: "project-1",
			TokenID:   "token-1",
			Type:      domain.TokenTypeProjectToken,
			Scope:     []string{"project.write", "project.read"},
		}
		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(token, nil)

		handler := NewSecurityHandler(tokenService)
		ctx, err := handler.HandleOAuth2(t.Context(), api.GetProjectOperation, api.OAuth2{Token: "raw-bearer"})
		require.NoError(t, err)

		got, ok := GetScopeContext(ctx)
		require.True(t, ok)
		require.Empty(t, got.SecretHash)
	})

	t.Run("a path naming another project is refused as the secret's own project", func(t *testing.T) {
		t.Parallel()

		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(&domain.Token{
			ProjectID: "project-1",
			TokenID:   "token-1",
			Type:      domain.TokenTypeProjectToken,
			Scope:     []string{"project.write", "project.read"},
		}, nil)

		reqCtx := withPathProject(audit.WithActorSlot(t.Context()), "project-2")
		_, err := NewSecurityHandler(tokenService).HandleOAuth2(reqCtx, api.GetProjectOperation, api.OAuth2{Token: "raw-bearer"})
		require.ErrorIs(t, err, domain.ErrAuthProjectMismatch())

		// The request event is written from the slot.
		actor, ok := audit.ActorSlotFromContext(reqCtx)
		require.True(t, ok)
		require.Equal(t, "project-1", actor.ProjectID)
		require.Equal(t, "token-1", actor.TokenID)
	})

	t.Run("empty token is an unsatisfied requirement", func(t *testing.T) {
		t.Parallel()

		handler := NewSecurityHandler(nil)
		_, err := handler.HandleOAuth2(t.Context(), api.GetProjectOperation, api.OAuth2{Token: ""})
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
	})

	for _, tc := range serverFaults {
		t.Run(tc.name+" passes on unchanged", func(t *testing.T) {
			t.Parallel()

			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(nil, tc.err)

			handler := NewSecurityHandler(tokenService)
			_, err := handler.HandleOAuth2(t.Context(), api.GetProjectOperation, api.OAuth2{Token: "raw-bearer"})
			require.Equal(t, tc.err, err)
		})
	}

	t.Run("unclassified error is an internal error", func(t *testing.T) {
		t.Parallel()

		unclassified := errors.New("connection refused")
		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(nil, unclassified)

		handler := NewSecurityHandler(tokenService)
		_, err := handler.HandleOAuth2(t.Context(), api.GetProjectOperation, api.OAuth2{Token: "raw-bearer"})
		require.NotErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
		require.ErrorIs(t, err, domain.ErrInternal(nil))
		require.ErrorIs(t, err, unclassified)
	})

	for _, tc := range rejectedCredentialErrors {
		t.Run(tc.name+" is an unsatisfied requirement", func(t *testing.T) {
			t.Parallel()

			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(nil, tc.err)

			handler := NewSecurityHandler(tokenService)
			_, err := handler.HandleOAuth2(t.Context(), api.GetProjectOperation, api.OAuth2{Token: "raw-bearer"})
			require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
		})
	}

	for _, tc := range []struct {
		name      string
		tokenType domain.TokenType
	}{
		{name: "unspecified token", tokenType: domain.TokenTypeUnspecified},
		{name: "session token", tokenType: domain.TokenTypeSessionToken},
		{name: "oidc access token", tokenType: domain.TokenTypeOIDCAccessToken},
		{name: "personal access token", tokenType: domain.TokenTypePersonalAccessToken},
	} {
		t.Run(tc.name+" is rejected", func(t *testing.T) {
			t.Parallel()

			token := &domain.Token{Type: tc.tokenType, ProjectID: "project-1"}
			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(token, nil)

			handler := NewSecurityHandler(tokenService)
			_, err := handler.HandleOAuth2(t.Context(), api.GetProjectOperation, api.OAuth2{Token: "raw-bearer"})
			require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
		})
	}
}

func TestHandleSessionCookie(t *testing.T) {
	t.Parallel()

	t.Run("valid token is stashed in context", func(t *testing.T) {
		t.Parallel()

		token := &domain.Token{
			ProjectID: "project-1",
			TokenID:   "token-1",
			Type:      domain.TokenTypeSessionToken,
			SessionID: new("session-1"),
		}

		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(token, nil)

		handler := NewSecurityHandler(tokenService)
		ctx, err := handler.HandleSessionCookie(safeRequestContext(t), api.GetMySessionOperation, api.SessionCookie{APIKey: "raw-cookie"})
		require.NoError(t, err)

		got, ok := sessionTokenFromContext(ctx)
		require.True(t, ok)
		require.Equal(t, token, got)
		_, ok = GetScopeContext(ctx)
		require.False(t, ok, "anonymous session must not mint ScopeContext")
	})

	t.Run("user-bound session mints user ScopeContext", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			name  string
			scope []string
		}{
			{"empty scope", nil},
			{"write scopes still user", []string{"project.write", "project.read"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				token := &domain.Token{
					ProjectID: "project-1",
					TokenID:   "token-1",
					UserID:    "user-1",
					Type:      domain.TokenTypeSessionToken,
					Scope:     tc.scope,
					SessionID: new("session-1"),
				}

				mock := gomock.NewController(t)
				tokenService := mocks.NewMockTokenService(mock)
				tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(token, nil)

				handler := NewSecurityHandler(tokenService)
				ctx, err := handler.HandleSessionCookie(safeRequestContext(t), api.GetMySessionOperation, api.SessionCookie{APIKey: "raw-cookie"})
				require.NoError(t, err)

				scope, ok := GetScopeContext(ctx)
				require.True(t, ok)
				require.Equal(t, "project-1", scope.ProjectID)
				require.Equal(t, domain.AuthzPrincipalTypeUser, scope.PrincipalType)
				require.Equal(t, "user-1", scope.PrincipalID)
				if len(tc.scope) == 0 {
					require.Empty(t, scope.Scope, "session tokens mint an empty Scope; the user skip must not depend on project.write")
				} else {
					require.Equal(t, tc.scope, scope.Scope)
				}

				actor, ok := audit.ActorFromContext(ctx)
				require.True(t, ok)
				require.Equal(t, "token-1", actor.TokenID)
				require.NotNil(t, actor.ActorType)
				require.Equal(t, domain.EventActorTypeHuman, *actor.ActorType)
				require.NotNil(t, actor.ActorID)
				require.Equal(t, "user-1", *actor.ActorID)
			})
		}
	})

	t.Run("user-bound session mints user ScopeContext on dual-scheme ops", func(t *testing.T) {
		t.Parallel()

		token := &domain.Token{
			ProjectID: "project-1",
			TokenID:   "token-1",
			UserID:    "user-1",
			Type:      domain.TokenTypeSessionToken,
			SessionID: new("session-1"),
		}

		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(token, nil)

		handler := NewSecurityHandler(tokenService)
		ctx, err := handler.HandleSessionCookie(safeRequestContext(t), api.QueryUsersOperation, api.SessionCookie{APIKey: "raw-cookie"})
		require.NoError(t, err)

		scope, ok := GetScopeContext(ctx)
		require.True(t, ok)
		require.Equal(t, domain.AuthzPrincipalTypeUser, scope.PrincipalType)
		require.Equal(t, "user-1", scope.PrincipalID)
	})

	t.Run("anonymous session skips grant and user-query ops", func(t *testing.T) {
		t.Parallel()

		for _, op := range []api.OperationName{
			api.CreateRoleAssignmentOperation,
			api.GetRoleAssignmentOperation,
			api.DeleteRoleAssignmentOperation,
			api.QueryRoleAssignmentsOperation,
			api.QueryUsersOperation,
			api.ListMyProjectsOperation,
			api.GetProjectOperation,
			api.UpdateProjectOperation,
			api.ListProjectMembersOperation,
			api.CreateTeamMembershipOperation,
			api.DeleteTeamMembershipOperation,
			// #2320: the project settings page's origin writes and variable
			// reads, and the policy reads, which a session without a user
			// answered with the resource's not found before they were listed.
			api.AddProjectOriginOperation,
			api.RemoveProjectOriginOperation,
			api.ListVariablesOperation,
			api.GetVariableOperation,
			api.ListPoliciesOperation,
			api.GetPolicyOperation,
			api.ListPolicyRevisionsOperation,
			api.GetPolicyRevisionOperation,
			// Declared ahead of its handler, so it is listed before the
			// handler could ever run without a principal.
			api.GetOAuthSettingsOperation,
			// #3504: answered with the resource's not found before they were
			// listed.
			api.CreateInvitationOperation,
			api.ListInvitationsOperation,
			api.GetInvitationOperation,
			api.CancelInvitationOperation,
			api.EvaluatePolicyOperation,
			api.GetApplicationRevisionOperation,
		} {
			t.Run(string(op), func(t *testing.T) {
				t.Parallel()

				token := &domain.Token{
					ProjectID: "project-1",
					TokenID:   "token-1",
					Type:      domain.TokenTypeSessionToken,
					SessionID: new("session-1"),
				}

				mock := gomock.NewController(t)
				tokenService := mocks.NewMockTokenService(mock)
				tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(token, nil)

				handler := NewSecurityHandler(tokenService)
				ctx, err := handler.HandleSessionCookie(safeRequestContext(t), op, api.SessionCookie{APIKey: "raw-cookie"})
				require.ErrorIs(t, err, ogenerrors.ErrSkipServerSecurity)
				_, ok := GetScopeContext(ctx)
				require.False(t, ok)
			})
		}
	})

	for _, tc := range serverFaults {
		t.Run(tc.name+" passes on unchanged", func(t *testing.T) {
			t.Parallel()

			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(nil, tc.err)

			handler := NewSecurityHandler(tokenService)
			_, err := handler.HandleSessionCookie(safeRequestContext(t), api.GetMySessionOperation, api.SessionCookie{APIKey: "raw-cookie"})
			require.Equal(t, tc.err, err)
		})
	}

	t.Run("unclassified error is an internal error", func(t *testing.T) {
		t.Parallel()

		unclassified := errors.New("connection refused")
		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "garbage").Return(nil, unclassified)

		handler := NewSecurityHandler(tokenService)
		_, err := handler.HandleSessionCookie(safeRequestContext(t), api.GetMySessionOperation, api.SessionCookie{APIKey: "garbage"})
		require.NotErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
		require.ErrorIs(t, err, domain.ErrInternal(nil))
		require.ErrorIs(t, err, unclassified)
	})

	for _, tc := range rejectedCredentialErrors {
		t.Run(tc.name+" is an unsatisfied requirement", func(t *testing.T) {
			t.Parallel()

			mock := gomock.NewController(t)
			tokenService := mocks.NewMockTokenService(mock)
			tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(nil, tc.err)

			handler := NewSecurityHandler(tokenService)
			_, err := handler.HandleSessionCookie(safeRequestContext(t), api.GetMySessionOperation, api.SessionCookie{APIKey: "raw-cookie"})
			require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
		})
	}

	t.Run("does not replace oauth2 ScopeContext", func(t *testing.T) {
		t.Parallel()

		project := &domain.Token{
			ProjectID: "proj_operator",
			TokenID:   "token-secret",
			Type:      domain.TokenTypeProjectToken,
			Scope:     []string{"project.write", "project.read", "user.read"},
		}
		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(project, nil)
		// No expectation for the cookie: a Bearer that satisfied the operation
		// is the credential, and the cookie is not consulted.

		handler := NewSecurityHandler(tokenService)
		ctx, err := handler.HandleOAuth2(t.Context(), api.QueryUsersOperation, api.OAuth2{Token: "raw-bearer"})
		require.NoError(t, err)
		ctx, err = handler.HandleSessionCookie(ctx, api.QueryUsersOperation, api.SessionCookie{APIKey: "raw-cookie"})
		require.NoError(t, err)

		scope, ok := GetScopeContext(ctx)
		require.True(t, ok)
		require.Equal(t, domain.AuthzPrincipalTypeSKProj, scope.PrincipalType)
		require.Equal(t, "proj_operator", scope.PrincipalID)
		require.Equal(t, project.Scope, scope.Scope)

		_, ok = sessionTokenFromContext(ctx)
		require.False(t, ok, "the cookie is not parsed once the Bearer authenticated")

		actor, ok := audit.ActorFromContext(ctx)
		require.True(t, ok)
		require.Equal(t, "token-secret", actor.TokenID)
		require.NotNil(t, actor.ActorType)
		require.Equal(t, domain.EventActorTypeService, *actor.ActorType)
		require.Nil(t, actor.ActorID)
	})

	// A stale or malformed cookie riding along with a valid Bearer must not
	// 401 a dual-scheme operation the Bearer authorized.
	t.Run("ignores an invalid cookie once oauth2 authenticated", func(t *testing.T) {
		t.Parallel()

		project := &domain.Token{
			ProjectID: "proj_operator",
			TokenID:   "token-secret",
			Type:      domain.TokenTypeProjectToken,
			Scope:     []string{"project.write", "project.read"},
		}

		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(project, nil)

		handler := NewSecurityHandler(tokenService)
		ctx, err := handler.HandleOAuth2(t.Context(), api.CreateTeamOperation, api.OAuth2{Token: "raw-bearer"})
		require.NoError(t, err)
		ctx, err = handler.HandleSessionCookie(ctx, api.CreateTeamOperation, api.SessionCookie{APIKey: "garbage"})
		require.NoError(t, err)

		scope, ok := GetScopeContext(ctx)
		require.True(t, ok)
		require.Equal(t, domain.AuthzPrincipalTypeSKProj, scope.PrincipalType)
	})

	t.Run("does not replace oauth2 ActorContext for anonymous session", func(t *testing.T) {
		t.Parallel()

		project := &domain.Token{
			ProjectID: "proj_operator",
			TokenID:   "token-secret",
			Type:      domain.TokenTypeProjectToken,
			Scope:     []string{"project.write", "project.read"},
		}
		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-bearer").Return(project, nil)

		handler := NewSecurityHandler(tokenService)
		ctx, err := handler.HandleOAuth2(t.Context(), api.QueryUsersOperation, api.OAuth2{Token: "raw-bearer"})
		require.NoError(t, err)
		ctx, err = handler.HandleSessionCookie(ctx, api.QueryUsersOperation, api.SessionCookie{APIKey: "raw-cookie"})
		require.NoError(t, err)

		scope, ok := GetScopeContext(ctx)
		require.True(t, ok)
		require.Equal(t, domain.AuthzPrincipalTypeSKProj, scope.PrincipalType)
		require.Equal(t, "proj_operator", scope.PrincipalID)

		actor, ok := audit.ActorFromContext(ctx)
		require.True(t, ok)
		require.Equal(t, "token-secret", actor.TokenID)
		require.NotNil(t, actor.ActorType)
		require.Equal(t, domain.EventActorTypeService, *actor.ActorType)
		require.Nil(t, actor.ActorID)
	})

	t.Run("non-session token type is rejected", func(t *testing.T) {
		t.Parallel()

		token := &domain.Token{Type: domain.TokenTypeOIDCAccessToken}

		mock := gomock.NewController(t)
		tokenService := mocks.NewMockTokenService(mock)
		tokenService.EXPECT().IntrospectToken(gomock.Any(), "raw-cookie").Return(token, nil)

		handler := NewSecurityHandler(tokenService)
		_, err := handler.HandleSessionCookie(safeRequestContext(t), api.GetMySessionOperation, api.SessionCookie{APIKey: "raw-cookie"})
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
	})
}

func TestOwnPasskeyOperations_AreSessionOnly(t *testing.T) {
	t.Parallel()

	for _, op := range []api.OperationName{api.DeleteMyIdentityLinkOperation, api.DeleteMyPasskeyOperation, api.UpdateMyPasskeyOperation, api.CreateMyPasskeyRegistrationOperation, api.CompleteMyPasskeyRegistrationOperation} {
		require.True(t, sessionCookieOperations[op], "%s", op)
		require.True(t, userBoundSessionOperations[op], "%s", op)
	}
}
