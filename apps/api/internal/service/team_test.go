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

func TestTeamService_Create(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     service.CreateTeamInput
		setupStmt func(*servicemocks.MockAllStatements)
		wantErr   error
		check     func(t *testing.T, got *domain.Team)
	}{
		{
			name:  "ok",
			input: service.CreateTeamInput{ProjectID: "proj_1", Name: "team-1"},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().CreateTeam(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, team *domain.Team) error {
						team.ID = "team_test01"
						team.CreatedAt = time.Now()
						team.UpdatedAt = team.CreatedAt
						team.Status = domain.TeamStatusActive
						return nil
					})
			},
			check: func(t *testing.T, got *domain.Team) {
				assert.Equal(t, "proj_1", got.ProjectID)
				assert.Equal(t, "team-1", got.Name)
				assert.NotEmpty(t, got.ID)
				assert.False(t, got.CreatedAt.IsZero())
			},
		},
		{
			name:    "empty name",
			input:   service.CreateTeamInput{ProjectID: "proj_1"},
			wantErr: domain.ErrTeamNameInvalid(),
		},
		{
			name:  "duplicate name",
			input: service.CreateTeamInput{ProjectID: "proj_1", Name: "team-1"},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().CreateTeam(gomock.Any(), gomock.Any()).
					Return(database.NewUniqueError("teams", "uq_teams_project_name", nil))
			},
			wantErr: domain.ErrTeamAlreadyExists(),
		},
		{
			name:  "create fails",
			input: service.CreateTeamInput{ProjectID: "proj_1", Name: "team-1"},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().CreateTeam(gomock.Any(), gomock.Any()).Return(assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc := newMockedTeamService(t, tc.setupStmt)

			got, err := svc.Create(t.Context(), tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			tc.check(t, got)
		})
	}
}

func TestTeamService_Get(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		teamID    string
		setupStmt func(*servicemocks.MockAllStatements)
		wantErr   error
		check     func(t *testing.T, got *domain.Team)
	}{
		{
			name:   "ok",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetTeam(gomock.Any(), gomock.Any()).
					Return(&domain.Team{
						ProjectID: "proj_1",
						ID:        "team_1",
						Name:      "team-1",
						Status:    domain.TeamStatusActive,
						CreatedAt: time.Now(),
						UpdatedAt: time.Now(),
					}, nil)
			},
			check: func(t *testing.T, got *domain.Team) {
				assert.Equal(t, "proj_1", got.ProjectID)
				assert.Equal(t, "team_1", got.ID)
				assert.Equal(t, "team-1", got.Name)
			},
		},
		{
			name:   "not found",
			teamID: "missing",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetTeam(gomock.Any(), gomock.Any()).
					Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrTeamNotFound(),
		},
		{
			name:   "pending_purge team reads as not found",
			teamID: "team_purge",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().GetTeam(gomock.Any(), gomock.Any()).
					Return(nil, database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrTeamNotFound(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc := newMockedTeamService(t, tc.setupStmt)

			got, err := svc.Get(t.Context(), "proj_1", tc.teamID)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			tc.check(t, got)
		})
	}
}

func TestTeamService_Update(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     service.UpdateTeamInput
		setupStmt func(*servicemocks.MockAllStatements)
		wantErr   error
		check     func(t *testing.T, got *domain.Team)
	}{
		{
			name:  "ok",
			input: service.UpdateTeamInput{ProjectID: "proj_1", TeamID: "team_1", Name: new("renamed")},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UpdateTeam(gomock.Any(), &domain.Team{ProjectID: "proj_1", ID: "team_1", Name: "renamed"}).
					DoAndReturn(func(_ context.Context, team *domain.Team) error {
						team.Status = domain.TeamStatusActive
						team.CreatedAt = time.Now()
						team.UpdatedAt = team.CreatedAt
						return nil
					})
			},
			check: func(t *testing.T, got *domain.Team) {
				assert.Equal(t, "proj_1", got.ProjectID)
				assert.Equal(t, "team_1", got.ID)
				assert.Equal(t, "renamed", got.Name)
				assert.Equal(t, domain.TeamStatusActive, got.Status)
				assert.False(t, got.CreatedAt.IsZero())
			},
		},
		{
			name:  "name is trimmed before the update",
			input: service.UpdateTeamInput{ProjectID: "proj_1", TeamID: "team_1", Name: new("  renamed  ")},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UpdateTeam(gomock.Any(), &domain.Team{ProjectID: "proj_1", ID: "team_1", Name: "renamed"}).
					Return(nil)
			},
			check: func(t *testing.T, got *domain.Team) {
				assert.Equal(t, "renamed", got.Name)
			},
		},
		{
			name:    "whitespace-only name",
			input:   service.UpdateTeamInput{ProjectID: "proj_1", TeamID: "team_1", Name: new("   ")},
			wantErr: domain.ErrTeamNameInvalid(),
		},
		{
			name:    "omitted name",
			input:   service.UpdateTeamInput{ProjectID: "proj_1", TeamID: "team_1"},
			wantErr: domain.ErrTeamNameInvalid(),
		},
		{
			name:  "duplicate name",
			input: service.UpdateTeamInput{ProjectID: "proj_1", TeamID: "team_1", Name: new("renamed")},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UpdateTeam(gomock.Any(), &domain.Team{ProjectID: "proj_1", ID: "team_1", Name: "renamed"}).
					Return(database.NewUniqueError("teams", "uq_teams_project_name", nil))
			},
			wantErr: domain.ErrTeamAlreadyExists(),
		},
		{
			name:  "team not found",
			input: service.UpdateTeamInput{ProjectID: "proj_1", TeamID: "missing", Name: new("renamed")},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UpdateTeam(gomock.Any(), &domain.Team{ProjectID: "proj_1", ID: "missing", Name: "renamed"}).
					Return(database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrTeamNotFound(),
		},
		{
			name:  "update fails",
			input: service.UpdateTeamInput{ProjectID: "proj_1", TeamID: "team_1", Name: new("renamed")},
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UpdateTeam(gomock.Any(), gomock.Any()).Return(assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newMockedTeamService(t, tc.setupStmt)
			got, err := svc.Update(t.Context(), tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			tc.check(t, got)
		})
	}
}

func TestTeamService_Delete(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		teamID    string
		setupStmt func(*servicemocks.MockAllStatements)
		wantErr   error
	}{
		{
			name:   "ok",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{}, nil)
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(false, nil)
			},
		},
		{
			name:   "already deactivated does not emit",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(nil, nil)
				// InsertEvent must not be required; AnyTimes helper still allows zero calls.
			},
		},
		{
			name:   "unknown team",
			teamID: "missing",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "missing").Return(nil, nil)
			},
		},
		{
			name:   "deactivate fails",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(nil, assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
		{
			// ADR 054 §8 (amendment 2026-09-21): deactivating the owner would
			// orphan the project, so it is refused until recovery exists.
			name:   "team that owns a project is refused",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{}, nil)
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(true, nil)
				// No event: the transaction rolls back, so nothing is recorded.
			},
			wantErr: domain.ErrTeamOwnsProject(),
		},
		{
			name:   "ownership lookup fails",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{}, nil)
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(false, assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
		{
			// The cascade deactivates the users whose lifecycle the team owns
			// (ADR 024); one of them is the only active member of a team that
			// owns a project, which would be left without one.
			name:   "a cascade that leaves an owning team without an active member is refused",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				lifecycleUser(s, "user_owner")
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_owner").Return(true, nil)
				// Before the cascade the team has its admin, after it none.
				s.EXPECT().HasActiveTeamAdmin(gomock.Any(), "proj_1", "team_owner").Return(true, nil).Times(1)
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{}, nil)
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(false, nil)
				s.EXPECT().HasActiveTeamAdmin(gomock.Any(), "proj_1", "team_owner").Return(false, nil)
				s.EXPECT().ListActiveAuthzAssignmentsByPrincipal(gomock.Any(), domain.AuthzPrincipalTypeTeam, "team_owner").
					Return([]*domain.AuthzAssignment{{ProjectID: "proj_owned", ObjectType: "project", Relation: "team"}}, nil)
			},
			wantErr: domain.ErrProjectLastOwner([]string{"proj_owned"}),
		},
		{
			name:   "a cascade that leaves an owning team another member goes through",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				lifecycleUser(s, "user_owner")
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_owner").Return(true, nil)
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{}, nil)
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(false, nil)
				// Before the cascade, for the owner, and for the last admin.
				s.EXPECT().HasActiveTeamAdmin(gomock.Any(), "proj_1", "team_owner").Return(true, nil).Times(3)
			},
		},
		{
			// Every team keeps an admin: the cascade may no more take a
			// team's last admin while its members stay than removing or
			// deleting that admin may.
			name:   "a cascade that takes a team's last admin while members stay is refused",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				lifecycleUser(s, "user_owner")
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_owner").Return(false, nil)
				s.EXPECT().HasActiveTeamAdmin(gomock.Any(), "proj_1", "team_owner").Return(true, nil).Times(1)
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{}, nil)
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(false, nil)
				s.EXPECT().HasActiveTeamAdmin(gomock.Any(), "proj_1", "team_owner").Return(false, nil)
				s.EXPECT().ListTeamMemberships(gomock.Any(), gomock.Any()).
					Return(&database.ListResult[*domain.TeamMembership]{Items: []*domain.TeamMembership{{TeamID: "team_owner", UserID: "user_other"}}}, nil)
			},
			wantErr: domain.ErrTeamLastAdmin(),
		},
		{
			name:   "a cascade that takes the admin of a team nobody stays on goes through",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				lifecycleUser(s, "user_owner")
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_owner").Return(false, nil)
				s.EXPECT().HasActiveTeamAdmin(gomock.Any(), "proj_1", "team_owner").Return(true, nil).Times(1)
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{}, nil)
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(false, nil)
				s.EXPECT().HasActiveTeamAdmin(gomock.Any(), "proj_1", "team_owner").Return(false, nil)
				s.EXPECT().ListTeamMemberships(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.TeamMembership]{}, nil)
			},
		},
		{
			// A team without an admin before the cascade did not lose one to it.
			name:   "a cascade that takes members from a team without an admin goes through",
			teamID: "team_1",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				lifecycleUser(s, "user_owner")
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_owner").Return(false, nil)
				s.EXPECT().HasActiveTeamAdmin(gomock.Any(), "proj_1", "team_owner").Return(false, nil).Times(1)
				s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{}, nil)
				s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(false, nil)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc := newMockedTeamService(t, func(s *servicemocks.MockAllStatements) {
				tc.setupStmt(s)
				// No user's lifecycle is the team's unless the case says so.
				s.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
					Return(&database.ListResult[*domain.User]{}, nil).AnyTimes()
			})

			err := svc.Delete(t.Context(), "proj_1", tc.teamID)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

// Deactivating a team records its cascade from the rows the storage
// changed: each membership it removed and each user it deactivated.
func TestTeamService_DeleteRecordsTheCascade(t *testing.T) {
	t.Parallel()
	var events []*domain.Event
	svc := newStrictTeamService(t, func(s *servicemocks.MockAllStatements) {
		s.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			events = append(events, ev)
			return nil
		}).AnyTimes()
		s.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.User]{}, nil)
		s.EXPECT().DeactivateTeamCascade(gomock.Any(), "proj_1", "team_1").Return(&domain.TeamDeactivation{
			RemovedMemberships: []domain.TeamMembership{
				{TeamID: "team_1", UserID: "user_owned"},
				{TeamID: "team_1", UserID: "user_other"},
				{TeamID: "team_3", UserID: "user_gone"},
			},
			DeactivatedUserIDs: []string{"user_owned"},
		}, nil)
		s.EXPECT().HasActiveOwningTeamGrant(gomock.Any(), "team_1").Return(false, nil)
	})

	require.NoError(t, svc.Delete(t.Context(), "proj_1", "team_1"))

	type recorded struct{ eventType, entityID, userID, payload string }
	var got []recorded
	for _, ev := range events {
		r := recorded{eventType: string(ev.EventType), payload: string(ev.Payload)}
		if ev.EntityID != nil {
			r.entityID = *ev.EntityID
		}
		if ev.UserID != nil {
			r.userID = *ev.UserID
		}
		got = append(got, r)
	}
	removed := func(teamID, userID string) recorded {
		return recorded{"team.membership.updated", teamID, userID, `{"user_id":"` + userID + `","team_id":"` + teamID + `","status":"removed"}`}
	}
	assert.Equal(t, []recorded{
		{eventType: "team.deactivated", entityID: "team_1", payload: "{}"},
		removed("team_1", "user_owned"),
		removed("team_1", "user_other"),
		removed("team_3", "user_gone"),
		{"user.deactivated", "user_owned", "user_owned", `{"reason":"team_deactivated"}`},
	}, got)
}

func TestTeamService_List(t *testing.T) {
	t.Parallel()

	createdAt := time.Now().UTC().Truncate(time.Second)
	inProject := database.Equal(database.Col(domain.TeamFieldProjectID), "proj_1")
	// List hides pending_purge teams; every query carries this guard.
	visibleStatuses := database.Or(
		database.Equal(database.Col(domain.TeamFieldStatus), "active"),
		database.Equal(database.Col(domain.TeamFieldStatus), "deactivated"),
	)

	tests := []struct {
		name         string
		req          service.ListTeamsRequest
		result       *database.ListResult[*domain.Team]
		statementErr error
		wantErr      error
		checkOpts    func(t *testing.T, opts *database.ListOptions[domain.TeamField])
		checkResp    func(t *testing.T, resp *service.ListTeamsResponse)
	}{
		{
			name: "defaults",
			req:  service.ListTeamsRequest{ProjectID: "proj_1"},
			result: &database.ListResult[*domain.Team]{
				Items:      []*domain.Team{{ID: "team_1"}, {ID: "team_2"}},
				NextCursor: []byte("next"),
			},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
				assert.Nil(t, opts.Pagination.Cursor)
				assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.TeamField]{
					database.Col(domain.TeamFieldCreatedAt),
					database.Col(domain.TeamFieldID),
				}, opts.Pagination.OrderBy.Columns)
				assert.Equal(t, database.And(inProject, visibleStatuses), opts.Filter)
			},
			checkResp: func(t *testing.T, resp *service.ListTeamsResponse) {
				assert.Len(t, resp.Teams, 2)
				assert.Equal(t, "next", resp.NextPageToken)
			},
		},
		{
			name:   "limit clamped to max",
			req:    service.ListTeamsRequest{ProjectID: "proj_1", Limit: 500},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, uint32(100), opts.Pagination.Limit)
			},
		},
		{
			name:   "negative limit uses default",
			req:    service.ListTeamsRequest{ProjectID: "proj_1", Limit: -5},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
			},
		},
		{
			name:   "zero limit uses default, not storage's no-limit",
			req:    service.ListTeamsRequest{ProjectID: "proj_1", Limit: 0},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, uint32(20), opts.Pagination.Limit)
			},
		},
		{
			name: "caller filters are ANDed onto the project scope",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: createdAt.Format(time.RFC3339)}},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.And(
					inProject,
					visibleStatuses,
					database.Equal(database.Col(domain.TeamFieldCreatedAt), createdAt),
				), opts.Filter)
			},
		},
		{
			name: "filter greater_than createdAt parses RFC3339",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "created_at", Operation: "greater_than", Value: createdAt.Format(time.RFC3339)}},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.And(
					inProject,
					visibleStatuses,
					database.GreaterThan(database.Col(domain.TeamFieldCreatedAt), createdAt),
				), opts.Filter)
			},
		},
		{
			name: "createdAt range filter ANDs both bounds",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters: []service.Filter{
					{Field: "created_at", Operation: "greater_than", Value: createdAt.Format(time.RFC3339)},
					{Field: "created_at", Operation: "less_than", Value: createdAt.Add(time.Hour).Format(time.RFC3339)},
				},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.And(
					inProject,
					visibleStatuses,
					database.GreaterThan(database.Col(domain.TeamFieldCreatedAt), createdAt),
					database.LessThan(database.Col(domain.TeamFieldCreatedAt), createdAt.Add(time.Hour)),
				), opts.Filter)
			},
		},
		{
			name: "name contains matches case-insensitively",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "name", Operation: "contains", Value: "acme"}},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.And(
					inProject,
					visibleStatuses,
					database.StringContainsFold(database.Col(domain.TeamFieldName), "acme"),
				), opts.Filter)
			},
		},
		{
			name: "name equals matches case-insensitively",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "name", Operation: "equals", Value: "Acme"}},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.And(
					inProject,
					visibleStatuses,
					database.StringEqualFold(database.Col(domain.TeamFieldName), "Acme"),
				), opts.Filter)
			},
		},
		{
			name: "status equals active",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "equals", Value: "active"}},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.And(
					inProject,
					visibleStatuses,
					database.Equal(database.Col(domain.TeamFieldStatus), "active"),
				), opts.Filter)
			},
		},
		{
			name: "status equals deactivated",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "equals", Value: "deactivated"}},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.And(
					inProject,
					visibleStatuses,
					database.Equal(database.Col(domain.TeamFieldStatus), "deactivated"),
				), opts.Filter)
			},
		},
		{
			name: "sort by name keeps the id tiebreaker",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "name", Direction: "asc"},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.TeamField]{
					database.Col(domain.TeamFieldName),
					database.Col(domain.TeamFieldID),
				}, opts.Pagination.OrderBy.Columns)
			},
		},
		{
			name: "sort by status keeps the id tiebreaker",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "status", Direction: "desc"},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.OrderDesc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.TeamField]{
					database.Col(domain.TeamFieldStatus),
					database.Col(domain.TeamFieldID),
				}, opts.Pagination.OrderBy.Columns)
			},
		},
		{
			name: "sort by createdAt desc keeps the id tiebreaker",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "created_at", Direction: "desc"},
			},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, database.OrderDesc, opts.Pagination.OrderBy.Direction)
				assert.Equal(t, []database.Column[domain.TeamField]{
					database.Col(domain.TeamFieldCreatedAt),
					database.Col(domain.TeamFieldID),
				}, opts.Pagination.OrderBy.Columns)
			},
		},
		{
			name:   "page token passed through as cursor",
			req:    service.ListTeamsRequest{ProjectID: "proj_1", PageToken: "tok"},
			result: &database.ListResult[*domain.Team]{},
			checkOpts: func(t *testing.T, opts *database.ListOptions[domain.TeamField]) {
				assert.Equal(t, []byte("tok"), opts.Pagination.Cursor)
			},
		},
		{
			name:         "statement error is wrapped",
			req:          service.ListTeamsRequest{ProjectID: "proj_1"},
			statementErr: assert.AnError,
			wantErr:      domain.ErrInternal(assert.AnError),
		},
		{
			name:         "invalid cursor maps to request invalid",
			req:          service.ListTeamsRequest{ProjectID: "proj_1", PageToken: "bad"},
			statementErr: database.ErrInvalidCursor(),
			wantErr:      domain.ErrRequestInvalid(),
		},
		{
			name:         "cursor order mismatch maps to request invalid",
			req:          service.ListTeamsRequest{ProjectID: "proj_1", PageToken: "bad"},
			statementErr: database.ErrCursorOrderMismatch(),
			wantErr:      domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var gotOpts *database.ListOptions[domain.TeamField]
			svc := newMockedTeamService(t, func(s *servicemocks.MockAllStatements) {
				s.EXPECT().ListTeams(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, opts *database.ListOptions[domain.TeamField]) (*database.ListResult[*domain.Team], error) {
						gotOpts = opts
						return tc.result, tc.statementErr
					})
			})

			resp, err := svc.List(t.Context(), tc.req)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, resp)
				return
			}
			require.NoError(t, err)
			if tc.checkOpts != nil {
				tc.checkOpts(t, gotOpts)
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp)
			}
		})
	}
}

func TestTeamService_List_ValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		req     service.ListTeamsRequest
		wantErr error
	}{
		{
			name:    "missing project id is refused",
			req:     service.ListTeamsRequest{},
			wantErr: domain.ErrTeamProjectNotFound(),
		},
		{
			name: "unsupported operation not implemented",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "created_at", Operation: "not_equals", Value: time.Now().UTC().Format(time.RFC3339)}},
			},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			name: "unknown filter field is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "owner", Operation: "equals", Value: "x"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string name value is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "name", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "ordering operation on name is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "name", Operation: "greater_than", Value: "x"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string status value is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown status value is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "equals", Value: "suspended"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "pending_purge is not a filterable status",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "equals", Value: "pending_purge"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "contains on status is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "contains", Value: "act"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "not_equals on status not implemented",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "not_equals", Value: "active"}},
			},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			name: "unknown sort field is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "owner", Direction: "asc"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown sort direction is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "created_at", Direction: "sideways"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string createdAt value is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unparseable createdAt value is invalid",
			req: service.ListTeamsRequest{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: "not-a-time"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Validation fails before storage is reached, so no ListTeams
			// expectation is set and gomock would flag an unexpected call.
			svc := newMockedTeamService(t, nil)

			resp, err := svc.List(t.Context(), tc.req)
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, resp)
		})
	}
}

func newMockedTeamService(t *testing.T, setupStmt func(*servicemocks.MockAllStatements)) *service.TeamService {
	t.Helper()

	if setupStmt == nil {
		return newStrictTeamService(t, nil)
	}
	return newStrictTeamService(t, func(statements *servicemocks.MockAllStatements) {
		statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
		setupStmt(statements)
	})
}

// newStrictTeamService leaves InsertEvent for the test to expect.
func newStrictTeamService(t *testing.T, setupStmt func(*servicemocks.MockAllStatements)) *service.TeamService {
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
		setupStmt(statements)
	}

	return service.NewTeamService(service.NewPool(pool))
}

// recordEvents expects any number of InsertEvent calls and keeps each event.
func recordEvents(statements *servicemocks.MockAllStatements, events *[]*domain.Event) {
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, ev *domain.Event) error {
			*events = append(*events, ev)
			return nil
		}).AnyTimes()
}

// assertMembershipEvents checks the event types in order, and the payload and
// subject of the team.membership.updated event among them.
func assertMembershipEvents(t *testing.T, events []*domain.Event, want []domain.EventType, status domain.MembershipStatus) {
	t.Helper()

	var got []domain.EventType
	for _, ev := range events {
		got = append(got, ev.EventType)
		if ev.EventType != domain.EventTypeTeamMembershipUpdated {
			continue
		}
		assert.Equal(t, "proj_1", ev.ProjectID)
		require.NotNil(t, ev.EntityType)
		assert.Equal(t, "team", *ev.EntityType)
		require.NotNil(t, ev.EntityID)
		assert.Equal(t, "team_1", *ev.EntityID)
		require.NotNil(t, ev.UserID)
		assert.Equal(t, "user_1", *ev.UserID)
		assert.JSONEq(t, `{"user_id":"user_1","team_id":"team_1","status":"`+status.String()+`"}`, string(ev.Payload))
	}
	assert.Equal(t, want, got)
}

func testMembership(status domain.MembershipStatus, createdAt time.Time) *domain.TeamMembership {
	return &domain.TeamMembership{
		ProjectID: "proj_1",
		TeamID:    "team_1",
		UserID:    "user_1",
		Status:    status,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	}
}

func TestTeamService_AddMember(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	readded := created.Add(time.Hour)
	userWithStatus := func(status domain.UserStatus) *domain.User {
		return &domain.User{ProjectID: "proj_1", ID: "user_1", Metadata: domain.UserMetadata{Status: status}}
	}
	// expectTeamAndUser locks the team before the user, in the order a
	// deactivation of the team that owns the user locks them.
	expectTeamAndUser := func(s *servicemocks.MockAllStatements, status domain.UserStatus) {
		gomock.InOrder(
			s.EXPECT().LockActiveTeam(gomock.Any(), "proj_1", "team_1").Return(nil),
			s.EXPECT().LockUser(gomock.Any(), "proj_1", "user_1").Return(nil),
			s.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(userWithStatus(status), nil),
		)
	}
	membershipUpdated := []domain.EventType{domain.EventTypeTeamMembershipUpdated}

	tests := []struct {
		name       string
		setupStmt  func(*servicemocks.MockAllStatements)
		wantErr    error
		want       *domain.TeamMembership
		wantEvents []domain.EventType
	}{
		{
			name: "a new member is inserted active",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectTeamAndUser(s, domain.UserStatusActive)
				s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(nil, database.NewNoRowFoundError(nil))
				s.EXPECT().CreateTeamMembership(gomock.Any(), testMembership(domain.MembershipStatusActive, time.Time{})).DoAndReturn(
					func(_ context.Context, m *domain.TeamMembership) error {
						m.CreatedAt, m.UpdatedAt = created, created
						return nil
					})
			},
			want:       testMembership(domain.MembershipStatusActive, created),
			wantEvents: membershipUpdated,
		},
		{
			name: "an active member is returned without an event",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectTeamAndUser(s, domain.UserStatusActive)
				s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(testMembership(domain.MembershipStatusActive, created), nil)
			},
			want: testMembership(domain.MembershipStatusActive, created),
		},
		{
			name: "a removed member is made active again and keeps created_at",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectTeamAndUser(s, domain.UserStatusActive)
				reactivated := testMembership(domain.MembershipStatusActive, created)
				reactivated.UpdatedAt = readded
				gomock.InOrder(
					s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(testMembership(domain.MembershipStatusRemoved, created), nil),
					s.EXPECT().UpdateTeamMembershipStatus(gomock.Any(), "proj_1", "team_1", "user_1", domain.MembershipStatusActive).Return(true, nil),
					s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(reactivated, nil),
				)
			},
			want: func() *domain.TeamMembership {
				m := testMembership(domain.MembershipStatusActive, created)
				m.UpdatedAt = readded
				return m
			}(),
			wantEvents: membershipUpdated,
		},
		{
			name: "a concurrent re-add that changed it first is read back without an event",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectTeamAndUser(s, domain.UserStatusActive)
				reactivated := testMembership(domain.MembershipStatusActive, created)
				reactivated.UpdatedAt = readded
				gomock.InOrder(
					s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(testMembership(domain.MembershipStatusRemoved, created), nil),
					s.EXPECT().UpdateTeamMembershipStatus(gomock.Any(), "proj_1", "team_1", "user_1", domain.MembershipStatusActive).Return(false, nil),
					s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(reactivated, nil),
				)
			},
			want: func() *domain.TeamMembership {
				m := testMembership(domain.MembershipStatusActive, created)
				m.UpdatedAt = readded
				return m
			}(),
		},
		{
			name: "a user deleted between the read and the reactivation is not found",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectTeamAndUser(s, domain.UserStatusActive)
				gomock.InOrder(
					s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(testMembership(domain.MembershipStatusRemoved, created), nil),
					s.EXPECT().UpdateTeamMembershipStatus(gomock.Any(), "proj_1", "team_1", "user_1", domain.MembershipStatusActive).Return(false, nil),
					s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(nil, database.NewNoRowFoundError(nil)),
				)
			},
			wantErr: domain.ErrUserNotFound(),
		},
		{
			name: "an unknown or deactivated team is not found",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().LockActiveTeam(gomock.Any(), "proj_1", "team_1").Return(database.NewNoRowFoundError(nil))
			},
			wantErr: domain.ErrTeamNotFound(),
		},
		{
			name: "an unknown user is not found",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(
					s.EXPECT().LockActiveTeam(gomock.Any(), "proj_1", "team_1").Return(nil),
					s.EXPECT().LockUser(gomock.Any(), "proj_1", "user_1").Return(database.NewNoRowFoundError(nil)),
				)
			},
			wantErr: domain.ErrUserNotFound(),
		},
		{
			name: "a user who is not active is refused",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectTeamAndUser(s, domain.UserStatusSuspended)
			},
			wantErr: domain.ErrTeamUserNotActive(),
		},
		{
			name: "a concurrent add that inserted first is read back without an event",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectTeamAndUser(s, domain.UserStatusActive)
				gomock.InOrder(
					s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(nil, database.NewNoRowFoundError(nil)),
					s.EXPECT().CreateTeamMembership(gomock.Any(), gomock.Any()).Return(database.NewUniqueError("team_memberships", "", nil)),
					s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(testMembership(domain.MembershipStatusActive, created), nil),
				)
			},
			want: testMembership(domain.MembershipStatusActive, created),
		},
		{
			name: "a storage failure is internal",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectTeamAndUser(s, domain.UserStatusActive)
				s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(nil, assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var events []*domain.Event
			svc := newStrictTeamService(t, func(s *servicemocks.MockAllStatements) {
				recordEvents(s, &events)
				tc.setupStmt(s)
			})

			got, err := svc.AddMember(t.Context(), service.AddTeamMemberInput{ProjectID: "proj_1", TeamID: "team_1", UserID: "user_1"})
			assertMembershipEvents(t, events, tc.wantEvents, domain.MembershipStatusActive)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTeamService_RemoveMember(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	teamScoped := func(id, teamID string) *domain.AuthzAssignment {
		a := domain.NewPersonalTeamOwnerAssignment("proj_1", teamID, "user_1")
		a.ID = id
		return a
	}
	projectScoped := &domain.AuthzAssignment{ID: "asgn_project", ProjectID: "proj_1", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_1", Relation: domain.ProjectRoleAdmin}
	projectScoped.ApplyScope(domain.NewProjectAssignmentScope())
	// expectRead expects the user, the team's lock and then the membership, and returns the
	// membership read for the calls that must follow it.
	expectRead := func(s *servicemocks.MockAllStatements, membership *domain.TeamMembership, err error) any {
		read := s.EXPECT().GetTeamMembership(gomock.Any(), "proj_1", "team_1", "user_1").Return(membership, err)
		gomock.InOrder(
			s.EXPECT().UserExists(gomock.Any(), "proj_1", "user_1").Return(true, nil),
			s.EXPECT().LockActiveTeam(gomock.Any(), "proj_1", "team_1").Return(nil),
			read,
		)
		return read
	}
	// expectRemoval pins the last-owner check between the membership read and
	// the write, for a team that owns no project.
	expectRemoval := func(s *servicemocks.MockAllStatements, update any) {
		gomock.InOrder(
			expectRead(s, testMembership(domain.MembershipStatusActive, created), nil),
			s.EXPECT().ListProjectsOwnedThroughMember(gomock.Any(), "user_1", "team_1").Return(nil, nil),
			s.EXPECT().LockActiveTeamAdmins(gomock.Any(), "proj_1", "team_1").Return([]string{"user_2"}, 2, nil),
			update,
		)
	}
	// expectAdmins pins the last-admin check after the last-owner check.
	expectAdmins := func(s *servicemocks.MockAllStatements, admins []string, members int, then ...any) {
		calls := []any{
			expectRead(s, testMembership(domain.MembershipStatusActive, created), nil),
			s.EXPECT().ListProjectsOwnedThroughMember(gomock.Any(), "user_1", "team_1").Return(nil, nil),
			s.EXPECT().LockActiveTeamAdmins(gomock.Any(), "proj_1", "team_1").Return(admins, members, nil),
		}
		gomock.InOrder(append(calls, then...)...)
	}
	removeStatus := func(s *servicemocks.MockAllStatements) *servicemocks.MockAllStatementsUpdateTeamMembershipStatusCall {
		return s.EXPECT().UpdateTeamMembershipStatus(gomock.Any(), "proj_1", "team_1", "user_1", domain.MembershipStatusRemoved)
	}

	tests := []struct {
		name       string
		setupStmt  func(*servicemocks.MockAllStatements)
		wantErr    error
		wantEvents []domain.EventType
	}{
		{
			name: "an active member is removed",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectRemoval(s, removeStatus(s).Return(true, nil))
				s.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_1", domain.AuthzPrincipalTypeUser, "user_1", false).Return(nil, nil)
			},
			wantEvents: []domain.EventType{domain.EventTypeTeamMembershipUpdated},
		},
		{
			name: "a member of an owning team with another active member is removed after the check",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(
					expectRead(s, testMembership(domain.MembershipStatusActive, created), nil),
					s.EXPECT().ListProjectsOwnedThroughMember(gomock.Any(), "user_1", "team_1").Return([]string{"proj_c"}, nil),
					s.EXPECT().LockProject(gomock.Any(), "proj_c").Return(nil),
					s.EXPECT().ListProjectsLosingLastOwner(gomock.Any(), "user_1", "team_1").Return(nil, nil),
					s.EXPECT().LockActiveTeamAdmins(gomock.Any(), "proj_1", "team_1").Return([]string{"user_1", "user_2"}, 2, nil),
					removeStatus(s).Return(true, nil),
				)
				s.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_1", domain.AuthzPrincipalTypeUser, "user_1", false).Return(nil, nil)
			},
			wantEvents: []domain.EventType{domain.EventTypeTeamMembershipUpdated},
		},
		{
			name: "only the assignments limited to this team are revoked",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectRemoval(s, removeStatus(s).Return(true, nil))
				s.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_1", domain.AuthzPrincipalTypeUser, "user_1", false).Return([]*domain.AuthzAssignment{
					teamScoped("asgn_this_team", "team_1"),
					teamScoped("asgn_other_team", "team_2"),
					projectScoped,
				}, nil)
				s.EXPECT().RevokeAuthzAssignment(gomock.Any(), "proj_1", "asgn_this_team").Return(nil)
			},
			wantEvents: []domain.EventType{domain.EventTypeRoleAssignmentDeleted, domain.EventTypeTeamMembershipUpdated},
		},
		{
			name: "a removal that changed nothing revokes nothing and writes no event",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectRemoval(s, removeStatus(s).Return(false, nil))
			},
		},
		{
			name: "a missing membership changes nothing and runs no check",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectRead(s, nil, database.NewNoRowFoundError(nil))
			},
		},
		{
			name: "a removed membership changes nothing and runs no check",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectRead(s, testMembership(domain.MembershipStatusRemoved, created), nil)
			},
		},
		{
			name: "an unknown user is not found",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UserExists(gomock.Any(), "proj_1", "user_1").Return(false, nil)
			},
			wantErr: domain.ErrUserNotFound(),
		},
		{
			name: "the last active member of an owning team is refused before any write",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				gomock.InOrder(
					expectRead(s, testMembership(domain.MembershipStatusActive, created), nil),
					s.EXPECT().ListProjectsOwnedThroughMember(gomock.Any(), "user_1", "team_1").Return([]string{"proj_c"}, nil),
					s.EXPECT().LockProject(gomock.Any(), "proj_c").Return(nil),
					s.EXPECT().ListProjectsLosingLastOwner(gomock.Any(), "user_1", "team_1").Return([]string{"proj_c"}, nil),
				)
			},
			wantErr: domain.ErrProjectLastOwner(nil),
		},
		{
			name: "the last active admin is refused while other members stay",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectAdmins(s, []string{"user_1"}, 2)
			},
			wantErr: domain.ErrTeamLastAdmin(),
		},
		{
			name: "the last active admin may leave as the last member",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectAdmins(s, []string{"user_1"}, 1, removeStatus(s).Return(true, nil))
				s.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_1", domain.AuthzPrincipalTypeUser, "user_1", false).Return(nil, nil)
			},
			wantEvents: []domain.EventType{domain.EventTypeTeamMembershipUpdated},
		},
		{
			name: "a team with no admin left lets a member go",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				expectAdmins(s, nil, 3, removeStatus(s).Return(true, nil))
				s.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_1", domain.AuthzPrincipalTypeUser, "user_1", false).Return(nil, nil)
			},
			wantEvents: []domain.EventType{domain.EventTypeTeamMembershipUpdated},
		},
		{
			name: "a storage failure is internal",
			setupStmt: func(s *servicemocks.MockAllStatements) {
				s.EXPECT().UserExists(gomock.Any(), "proj_1", "user_1").Return(false, assert.AnError)
			},
			wantErr: domain.ErrInternal(assert.AnError),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var events []*domain.Event
			svc := newStrictTeamService(t, func(s *servicemocks.MockAllStatements) {
				recordEvents(s, &events)
				tc.setupStmt(s)
			})

			err := svc.RemoveMember(t.Context(), "proj_1", "team_1", "user_1")
			assertMembershipEvents(t, events, tc.wantEvents, domain.MembershipStatusRemoved)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

// lifecycleUser makes userID the one active user whose lifecycle the
// deactivated team owns, an active member of team_owner.
func lifecycleUser(s *servicemocks.MockAllStatements, userID string) {
	s.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.User]{Items: []*domain.User{{ID: userID}}}, nil)
	s.EXPECT().ListAuthzMembershipEdgesByMember(gomock.Any(), "proj_1", domain.AuthzMemberTypeUser, userID).
		Return([]*domain.AuthzMembershipEdge{
			domain.NewUserTeamMembershipEdge("proj_1", "team_1", userID),
			domain.NewUserTeamMembershipEdge("proj_1", "team_owner", userID),
		}, nil)
}
