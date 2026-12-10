package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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

const (
	assertionProject = "prj_platform"
	assertionIssuer  = "https://assertions.example/issuers/test-org"
	assertionTeam    = "team_trusted"
	assertionUserID  = "user_1"
	assertionEmail   = "Ada@Example.com"
)

func assertionInput() service.AssertionGrantInput {
	return service.AssertionGrantInput{
		ProjectID:       assertionProject,
		Issuer:          "https://zitadel.example/oauth",
		AssertionIssuer: assertionIssuer,
		TeamIDs:         []string{assertionTeam},
		Email:           "ada@example.com",
		JTI:             "jti-1",
		ExpiresAt:       time.Now().Add(45 * time.Second),
		ClientID:        "https://client.example/metadata.json",
		Resource:        "https://zitadel.example/api/v1/mcp",
		Scopes:          []string{"user.read"},
	}
}

func assertionUser(change func(*domain.User)) *domain.User {
	u := &domain.User{
		ProjectID:  assertionProject,
		ID:         assertionUserID,
		Metadata:   domain.UserMetadata{Status: domain.UserStatusActive},
		Attributes: domain.Attributes{{Key: "email", Value: assertionEmail}},
	}
	if change != nil {
		change(u)
	}
	return u
}

// The service signs in the one active user whose email is the assertion's,
// when they are an active member of the trusted issuer's team, and uses each
// jti once.
func TestAssertionGrantService_Grant(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	type step int
	const (
		stepJTI step = iota
		stepUser
		stepTeam
		stepMembership
		stepIssue
	)
	tests := []struct {
		name          string
		fresh         bool
		jtiErr        error
		user          *domain.User
		userErr       error
		team          *domain.Team
		teamErr       error
		membership    *domain.TeamMembership
		membershipErr error
		reach         step
		wantRefused   string
		wantReplayed  bool
		wantErr       error
	}{
		{name: "a member of the team", fresh: true, reach: stepIssue},
		{name: "a jti used before", reach: stepJTI, wantReplayed: true},
		{
			name: "an email no user has", fresh: true, userErr: database.NewNoRowFoundError(nil), reach: stepUser,
			wantRefused: "no account has this email address",
		},
		{
			name: "an email several users have", fresh: true, userErr: database.NewMultipleRowsFoundError(nil), reach: stepUser,
			wantRefused: "the email address does not name one account",
		},
		{
			name: "a user whose email only folds to the assertion's", fresh: true, reach: stepUser,
			user:        assertionUser(func(u *domain.User) { u.Attributes = domain.Attributes{{Key: "email", Value: "ada@example.org"}} }),
			wantRefused: "no account has this email address",
		},
		{
			name: "an inactive user", fresh: true, reach: stepUser,
			user:        assertionUser(func(u *domain.User) { u.Metadata.Status = domain.UserStatusDeactivated }),
			wantRefused: "the account is not active",
		},
		{
			name: "a team that is gone", fresh: true, teamErr: database.NewNoRowFoundError(nil), reach: stepTeam,
			wantRefused: "the account is not a member of a team this organization signs in to",
		},
		{
			name: "a deactivated team", fresh: true, reach: stepTeam,
			team:        &domain.Team{ProjectID: assertionProject, ID: assertionTeam, Status: domain.TeamStatusDeactivated},
			wantRefused: "the team this organization signs in to is not active",
		},
		{
			name: "a user not in the team", fresh: true, membershipErr: database.NewNoRowFoundError(nil), reach: stepMembership,
			wantRefused: "the account is not a member of a team this organization signs in to",
		},
		{
			name: "an inactive member", fresh: true, reach: stepMembership,
			membership:  &domain.TeamMembership{Status: domain.MembershipStatusInactive},
			wantRefused: "the account is not an active member of a team this organization signs in to",
		},
		{name: "the jti store fails", jtiErr: boom, reach: stepJTI, wantErr: domain.ErrInternal(nil)},
		{name: "the jti store is unavailable", jtiErr: database.NewUnavailableError(nil), reach: stepJTI, wantErr: domain.ErrUnavailable()},
		{name: "the user store fails", fresh: true, userErr: boom, reach: stepUser, wantErr: domain.ErrInternal(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			keys := servicemocks.NewMockKeyService(ctrl)
			signer, verifyKey := refreshSigner(t)
			keys.EXPECT().GetProjectSigner(gomock.Any(), assertionProject, domain.SigningKeyPurposeToken, gomock.Any()).Return(signer, nil)
			pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
					return fn(ctx, statementer)
				},
			)
			statementer.EXPECT().Statements().Return(stmts).AnyTimes()
			input := assertionInput()

			sum := sha256.Sum256([]byte(input.JTI))
			stmts.EXPECT().UseAssertionJTI(gomock.Any(), assertionProject, assertionIssuer, hex.EncodeToString(sum[:]),
				input.ExpiresAt.Add(domain.AssertionClockSkew), gomock.Any()).Return(tt.fresh, tt.jtiErr)
			if tt.reach >= stepUser {
				user := tt.user
				if user == nil {
					user = assertionUser(nil)
				}
				stmts.EXPECT().GetUser(gomock.Any(), database.Equal(database.Col(domain.UserFieldProjectID), assertionProject), service.UserQueryOptions{
					Attributes:           []domain.Attribute{{Key: "email", Value: "ada@example.com"}},
					UniqueAttributesOnly: true,
				}).Return(user, tt.userErr)
			}
			if tt.reach >= stepTeam {
				team := tt.team
				if team == nil {
					team = &domain.Team{ProjectID: assertionProject, ID: assertionTeam, Status: domain.TeamStatusActive}
				}
				stmts.EXPECT().GetTeam(gomock.Any(), database.And(
					database.Equal(database.Col(domain.TeamFieldProjectID), assertionProject),
					database.Equal(database.Col(domain.TeamFieldID), assertionTeam),
				)).Return(team, tt.teamErr)
			}
			if tt.reach >= stepMembership {
				membership := tt.membership
				if membership == nil {
					membership = &domain.TeamMembership{Status: domain.MembershipStatusActive}
				}
				stmts.EXPECT().GetTeamMembership(gomock.Any(), assertionProject, assertionTeam, assertionUserID).Return(membership, tt.membershipErr)
			}
			var events []*domain.Event
			if tt.reach == stepIssue {
				stmts.EXPECT().GetAssertionGrant(gomock.Any(), assertionProject, assertionUserID, input.ClientID, assertionIssuer).
					Return(nil, database.NewNoRowFoundError(nil))
				stmts.EXPECT().CreateRefreshGrant(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, g *domain.RefreshGrant) error {
					assert.Equal(t, assertionIssuer, g.AssertionIssuer)
					assert.Empty(t, g.SessionID)
					assert.Empty(t, g.TokenID)
					g.ID = "refresh_1"
					return nil
				})
				stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_access", nil)
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
					events = append(events, ev)
					return nil
				})
			}

			issued, err := service.NewAssertionGrantService(pool, keys).Grant(context.Background(), input)
			switch {
			case tt.wantErr != nil:
				require.ErrorIs(t, err, tt.wantErr)
				return
			case tt.wantReplayed:
				require.ErrorIs(t, err, service.ErrAssertionReplayed)
				return
			case tt.wantRefused != "":
				refused, ok := errors.AsType[*service.AssertionUserRefusedError](err)
				require.True(t, ok, "%v", err)
				assert.Equal(t, tt.wantRefused, refused.Cause)
				return
			}
			require.NoError(t, err)
			assert.Empty(t, issued.RefreshToken, "an assertion buys no refresh token")
			assert.Equal(t, domain.AssertionAccessTokenTTL, issued.ExpiresIn)
			assert.Equal(t, []string{"user.read"}, issued.Scopes)

			claims := accessTokenClaims(t, issued.AccessToken, verifyKey)
			assert.Equal(t, assertionUserID, claims["sub"])
			assert.Equal(t, []any{input.Resource}, claims["aud"])
			assert.Equal(t, input.ClientID, claims["client_id"])
			assert.Equal(t, "refresh_1", claims[service.AccessTokenGrantClaim])
			assert.NotContains(t, claims, service.AccessTokenSessionClaim, "the grant has no session")
			assert.Equal(t, "user.read", claims["scope"])

			require.Len(t, events, 1)
			assert.Equal(t, domain.EventTypeAuthTokenIssued, events[0].EventType)
			assert.Nil(t, events[0].SessionID)
		})
	}
}

// A connection that maps several teams signs in a person who is an active
// member of any of them: a team that is gone, or one they are not in, does
// not stand in the way of the next.
func TestAssertionGrantService_SeveralTeams(t *testing.T) {
	t.Parallel()
	const second, third = "team_second", "team_third"
	for name, tc := range map[string]struct {
		thirdMembership *domain.TeamMembership
		wantRefused     string
	}{
		"a member of the last team": {thirdMembership: &domain.TeamMembership{Status: domain.MembershipStatusActive}},
		"an inactive member of the last team": {
			thirdMembership: &domain.TeamMembership{Status: domain.MembershipStatusInactive},
			wantRefused:     "the account is not an active member of a team this organization signs in to",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			keys := servicemocks.NewMockKeyService(ctrl)
			signer, _ := refreshSigner(t)
			keys.EXPECT().GetProjectSigner(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(signer, nil)
			pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
					return fn(ctx, statementer)
				},
			)
			statementer.EXPECT().Statements().Return(stmts).AnyTimes()
			input := assertionInput()
			input.TeamIDs = []string{assertionTeam, second, third}

			team := func(id string) any {
				return database.And(
					database.Equal(database.Col(domain.TeamFieldProjectID), assertionProject),
					database.Equal(database.Col(domain.TeamFieldID), id),
				)
			}
			stmts.EXPECT().UseAssertionJTI(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(true, nil)
			stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(assertionUser(nil), nil)
			gomock.InOrder(
				stmts.EXPECT().GetTeam(gomock.Any(), team(assertionTeam)).Return(nil, database.NewNoRowFoundError(nil)),
				stmts.EXPECT().GetTeam(gomock.Any(), team(second)).
					Return(&domain.Team{ProjectID: assertionProject, ID: second, Status: domain.TeamStatusActive}, nil),
				stmts.EXPECT().GetTeamMembership(gomock.Any(), assertionProject, second, assertionUserID).
					Return(nil, database.NewNoRowFoundError(nil)),
				stmts.EXPECT().GetTeam(gomock.Any(), team(third)).
					Return(&domain.Team{ProjectID: assertionProject, ID: third, Status: domain.TeamStatusActive}, nil),
				stmts.EXPECT().GetTeamMembership(gomock.Any(), assertionProject, third, assertionUserID).Return(tc.thirdMembership, nil),
			)
			if tc.wantRefused == "" {
				stmts.EXPECT().GetAssertionGrant(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
					Return(nil, database.NewNoRowFoundError(nil))
				stmts.EXPECT().CreateRefreshGrant(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, g *domain.RefreshGrant) error {
					g.ID = "refresh_1"
					return nil
				})
				stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_access", nil)
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
			}

			issued, err := service.NewAssertionGrantService(pool, keys).Grant(context.Background(), input)
			if tc.wantRefused != "" {
				refused, ok := errors.AsType[*service.AssertionUserRefusedError](err)
				require.True(t, ok, "%v", err)
				assert.Equal(t, tc.wantRefused, refused.Cause)
				return
			}
			require.NoError(t, err)
			assert.NotEmpty(t, issued.AccessToken)
		})
	}
}

// One grant per person, client and issuer: a later assertion reuses it, and
// one that would outlast it ends it and gives a new one.
func TestAssertionGrantService_GrantReuse(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		expiresIn time.Duration
		createErr error
		wantNew   bool
	}{
		"a standing grant is reused":         {expiresIn: 24 * time.Hour},
		"a grant that ends within the token": {expiresIn: 10 * time.Minute, wantNew: true},
		"a grant another request gave first": {createErr: database.NewUniqueError("", "", nil)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			keys := servicemocks.NewMockKeyService(ctrl)
			signer, verifyKey := refreshSigner(t)
			keys.EXPECT().GetProjectSigner(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(signer, nil)
			pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
					return fn(ctx, statementer)
				},
			).AnyTimes()
			statementer.EXPECT().Statements().Return(stmts).AnyTimes()
			input := assertionInput()
			existing := &domain.RefreshGrant{
				ProjectID: assertionProject, ID: "refresh_old", ClientID: input.ClientID, UserID: assertionUserID,
				AssertionIssuer: assertionIssuer, ExpiresAt: time.Now().Add(tc.expiresIn),
			}

			stmts.EXPECT().UseAssertionJTI(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(true, nil).AnyTimes()
			stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(assertionUser(nil), nil).AnyTimes()
			stmts.EXPECT().GetTeam(gomock.Any(), gomock.Any()).Return(&domain.Team{Status: domain.TeamStatusActive}, nil).AnyTimes()
			stmts.EXPECT().GetTeamMembership(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
				Return(&domain.TeamMembership{Status: domain.MembershipStatusActive}, nil).AnyTimes()
			stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
			stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_access", nil)
			wantGrant := "refresh_old"
			switch {
			case tc.createErr != nil:
				gomock.InOrder(
					stmts.EXPECT().GetAssertionGrant(gomock.Any(), assertionProject, assertionUserID, input.ClientID, assertionIssuer).
						Return(nil, database.NewNoRowFoundError(nil)),
					stmts.EXPECT().GetAssertionGrant(gomock.Any(), assertionProject, assertionUserID, input.ClientID, assertionIssuer).
						Return(existing, nil),
				)
				stmts.EXPECT().CreateRefreshGrant(gomock.Any(), gomock.Any()).Return(tc.createErr)
				existing.ExpiresAt = time.Now().Add(24 * time.Hour)
			case tc.wantNew:
				stmts.EXPECT().GetAssertionGrant(gomock.Any(), assertionProject, assertionUserID, input.ClientID, assertionIssuer).Return(existing, nil)
				stmts.EXPECT().DeleteRefreshGrant(gomock.Any(), assertionProject, "refresh_old").Return(nil)
				stmts.EXPECT().CreateRefreshGrant(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, g *domain.RefreshGrant) error {
					g.ID = "refresh_new"
					return nil
				})
				wantGrant = "refresh_new"
			default:
				stmts.EXPECT().GetAssertionGrant(gomock.Any(), assertionProject, assertionUserID, input.ClientID, assertionIssuer).Return(existing, nil)
			}

			issued, err := service.NewAssertionGrantService(pool, keys).Grant(context.Background(), input)
			require.NoError(t, err)
			assert.Equal(t, wantGrant, accessTokenClaims(t, issued.AccessToken, verifyKey)[service.AccessTokenGrantClaim])
		})
	}
}
