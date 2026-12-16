//go:build postgres_integration || sqlite_integration

package helpers

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func (h *Harness) EnsureUserService(t testing.TB) service.UserService {
	t.Helper()
	h.userService.mutex.Lock()
	defer h.userService.mutex.Unlock()

	if h.userService.value == nil {
		h.userService.value = service.NewUserService(
			h.EnsureServiceDB(t),
			h.EnsureSchemaStore(t),
			h.EnsureProjectHashers(t),
			h.EnsurePasswordPolicy(t),
			service.StatementsUserRefResolver{Pool: h.EnsureServiceDB(t)},
			BuiltinSchemaBases(),
			// As the server wires it: the platform project's people hold
			// the personal access tokens a password set ends, and a
			// deployment without that project names none.
			service.WithPersonalAccessTokenProject(h.platformProjectID(t)),
		)
	}
	return h.userService.value
}

// CreateUserWithTeam seeds a builtin-schema user on the roster of a team of its
// own and returns its id. The user stays self-owned — see
// [Harness.CreateUserOwnedByTeam] for the team-owned shape. The id and email
// are randomized, so repeated calls in one project stay unique.
func (h *Harness) CreateUserWithTeam(t testing.TB, projectID string) string {
	t.Helper()

	userID, _ := h.createUserInTeam(t, projectID, false)
	return userID
}

// CreateUserOwnedByTeam seeds a builtin-schema user whose lifecycle a team of
// its own owns (ADR 024) and returns both ids. Ownership is what the session
// team filter reads, so this is the shape that filter's tests need; roster
// membership alone is [Harness.CreateUserWithTeam].
func (h *Harness) CreateUserOwnedByTeam(t testing.TB, projectID string) (userID, teamID string) {
	t.Helper()

	return h.createUserInTeam(t, projectID, true)
}

func (h *Harness) createUserInTeam(t testing.TB, projectID string, owned bool) (userID, teamID string) {
	t.Helper()

	_, onPlatform := platformProjects.Load(projectID)
	userID = "user_" + RandString(8)
	emailAttr, err := domain.NewCreateAttribute("email", RandString(8)+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	user := &domain.CreateUser{
		ProjectID:  projectID,
		SchemaURL:  apischemas.DefaultHumanUserSchemaURL(BuiltinSchemaBaseURL),
		ID:         userID,
		Attributes: domain.CreateAttributes{*emailAttr},
	}

	if onPlatform && !owned {
		// A person of the platform project as sign-in leaves them: their
		// personal team, made by the product's own ensure, which names them
		// its owner and admin.
		require.NoError(t, h.EnsureUserFixture(t).Create(t.Context(), user))
		require.NoError(t, service.NewPersonalTeamService(h.EnsureServiceDB(t), projectID).
			EnsurePersonalTeam(t.Context(), projectID, userID))
		membership, err := h.EnsureServiceDB(t).Statements().GetPersonalTeamMembership(t.Context(), projectID, userID)
		require.NoError(t, err)
		return userID, membership.TeamID
	}

	team, err := h.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: projectID,
		Name:      TeamName(),
	})
	require.NoError(t, err)
	user.InitialMembershipTeamID = &team.ID
	if owned {
		user.LifecycleOwnerTeamID = &team.ID
	}
	require.NoError(t, h.EnsureUserFixture(t).Create(t.Context(), user))
	// In the platform project the user is the team's admin, as a team's
	// creator is (ADR 099 §2): membership alone gives nothing on the projects
	// the team holds. A team of any other project gives its members no role.
	if onPlatform {
		require.NoError(t, h.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(),
			domain.NewTeamAdminAssignment(projectID, team.ID, userID)))
	}
	return userID, team.ID
}

// UserFixture exposes UserStatements helpers for integration tests.
type UserFixture struct {
	Pool *service.DB
}

func (h *Harness) EnsureUserFixture(t testing.TB) UserFixture {
	t.Helper()
	return UserFixture{Pool: h.EnsureServiceDB(t)}
}

func (f UserFixture) Create(ctx context.Context, user *domain.CreateUser) error {
	return f.Pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		return tx.Statements().CreateUser(ctx, user)
	})
}

func (f UserFixture) GetByID(ctx context.Context, projectID, userID string) (*domain.User, error) {
	return f.Pool.Statements().GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), userID),
	), service.UserQueryOptions{})
}

func (f UserFixture) GetByAttributes(ctx context.Context, projectID string, attrs []domain.Attribute) (*domain.User, error) {
	return f.Pool.Statements().GetUser(ctx,
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		service.UserQueryOptions{Attributes: attrs},
	)
}

func (f UserFixture) SetPassword(ctx context.Context, pw *domain.SetUserPassword) error {
	return f.Pool.Statements().SetUserPassword(ctx, pw)
}

func (f UserFixture) GetPasswordByUserID(ctx context.Context, projectID, userID string) (*domain.UserPassword, error) {
	return f.Pool.Statements().GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
}

// ProvePasswordOnSession creates an attempt on the session, checks the password
// in it and returns the attempt's ID: the proof a password change needs
// (ADR 097 §4.6). The attempt copies the session's checks, and the password check
// it runs is the only fresh one.
func ProvePasswordOnSession(t testing.TB,
	authAttempts service.AuthAttemptService,
	projectID, sessionID, userPassword string) (string, error) {
	attempt, err := authAttempts.Create(t.Context(), service.CreateAuthAttemptInput{
		ProjectID:      projectID,
		SessionID:      new(sessionID),
		RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
	})
	if err != nil {
		return "", err
	}
	attempt, err = authAttempts.IssueChallenge(t.Context(), service.IssueChallengeInput{
		ProjectID: projectID,
		AttemptID: attempt.ID,
		Challenge: service.PasswordChallenge{},
	})
	if err != nil {
		return "", err
	}
	passwordChallenge, ok := attempt.ChallengeByType(domain.AuthCheckTypePassword)
	require.True(t, ok)
	attempt, err = authAttempts.VerifyProof(t.Context(), service.VerifyProofInput{
		ProjectID:   projectID,
		AttemptID:   attempt.ID,
		ChallengeID: passwordChallenge.GetID(),
		Proof:       service.PasswordProof{Password: userPassword},
	})
	if err != nil {
		return "", err
	}
	return attempt.ID, nil
}

func CreateSessionUsingPassword(t testing.TB,
	authAttempts service.AuthAttemptService,
	sessionService service.SessionService,
	projectID string, userEmail string, userPassword string) (*domain.Session, error) {
	attempt, err := authAttempts.Create(t.Context(), service.CreateAuthAttemptInput{
		ProjectID:      projectID,
		RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword},
	})
	if err != nil {
		return nil, err
	}

	attempt, err = authAttempts.IssueChallenge(t.Context(), service.IssueChallengeInput{
		ProjectID: projectID,
		AttemptID: attempt.ID,
		Challenge: service.UserChallenge{},
	})
	if err != nil {
		return nil, err
	}
	userChallenge, ok := attempt.ChallengeByType(domain.AuthCheckTypeUser)
	require.True(t, ok)

	attempt, err = authAttempts.VerifyProof(t.Context(), service.VerifyProofInput{
		ProjectID:   projectID,
		AttemptID:   attempt.ID,
		ChallengeID: userChallenge.GetID(),
		// The direct-API proof: no flow, so no bound schema to scope a
		// property lookup to.
		Proof: service.UserProof{LoginName: userEmail},
	})
	if err != nil {
		return nil, err
	}

	attempt, err = authAttempts.IssueChallenge(t.Context(), service.IssueChallengeInput{
		ProjectID: projectID,
		AttemptID: attempt.ID,
		Challenge: service.PasswordChallenge{},
	})
	if err != nil {
		return nil, err
	}
	passwordChallenge, ok := attempt.ChallengeByType(domain.AuthCheckTypePassword)
	require.True(t, ok)

	attempt, err = authAttempts.VerifyProof(t.Context(), service.VerifyProofInput{
		ProjectID:   projectID,
		AttemptID:   attempt.ID,
		ChallengeID: passwordChallenge.GetID(),
		Proof:       service.PasswordProof{Password: userPassword},
	})
	if err != nil {
		return nil, err
	}
	assert.True(t, attempt.IsCompleted())

	attempt, err = authAttempts.Handoff(t.Context(), service.HandoffInput{
		ProjectID: projectID,
		AttemptID: attempt.ID,
	})
	if err != nil {
		return nil, err
	}
	require.NotNil(t, attempt.HandoffToken)

	session, err := sessionService.Exchange(t.Context(), service.ExchangeInput{
		ProjectID:    projectID,
		HandoffToken: attempt.HandoffToken.Plain(),
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

// CreatePersonalTeam gives userID, who must exist, the personal team sign-in
// makes for them in projectID through the product's own ensure: the team
// names them its owner, and they are its active member and admin.
func (h *Harness) CreatePersonalTeam(t testing.TB, projectID, userID string) *domain.Team {
	t.Helper()
	require.NoError(t, service.NewPersonalTeamService(h.EnsureServiceDB(t), projectID).
		EnsurePersonalTeam(t.Context(), projectID, userID))
	team, err := h.EnsureServiceDB(t).Statements().GetPersonalTeamForUser(t.Context(), projectID, userID)
	require.NoError(t, err)
	return team
}
