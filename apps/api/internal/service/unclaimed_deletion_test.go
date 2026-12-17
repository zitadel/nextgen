package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// unclaimedFixture is a pool whose transactions run on stmts, and the clock
// the job reads.
type unclaimedFixture struct {
	ctrl  *gomock.Controller
	pool  *servicemocks.MockStatementPool
	stmts *servicemocks.MockAllStatements
	now   time.Time
}

func newUnclaimedFixture(t *testing.T) *unclaimedFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	f := &unclaimedFixture{
		ctrl:  ctrl,
		pool:  servicemocks.NewMockStatementPool(ctrl),
		stmts: servicemocks.NewMockAllStatements(ctrl),
		now:   time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC),
	}
	f.pool.EXPECT().Statements().Return(f.stmts).AnyTimes()
	f.pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			tx := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			tx.EXPECT().Statements().Return(f.stmts).AnyTimes()
			return fn(ctx, tx)
		}).AnyTimes()
	return f
}

func (f *unclaimedFixture) job(cfg service.UnclaimedDeletionConfig) *service.UnclaimedDeletion {
	return service.NewUnclaimedDeletionWithClock(f.pool, service.CellOutbox{PlatformProjectID: domain.PlatformProjectID},
		"us1", cfg, func() time.Time { return f.now })
}

// lists has the job's read answer pages in turn, checking the cutoff.
func (f *unclaimedFixture) lists(t *testing.T, pages ...[]domain.UnclaimedProject) {
	t.Helper()
	call := 0
	f.stmts.EXPECT().ListUnclaimedProjects(gomock.Any(), "us1", gomock.Any(), gomock.Any(), gomock.Any()).Times(len(pages)).DoAndReturn(
		func(_ context.Context, _ string, createdBefore time.Time, after domain.UnclaimedProject, _ int) ([]domain.UnclaimedProject, error) {
			assert.Equal(t, f.now.Add(-domain.ClaimWindow), createdBefore, "the window is 14 days")
			if call > 0 {
				prev := pages[call-1]
				assert.Equal(t, prev[len(prev)-1], after, "the next page starts after the last project read")
			} else {
				assert.Zero(t, after)
			}
			page := pages[call]
			call++
			return page, nil
		})
}

// unheld has projectID be a project no team holds.
func (f *unclaimedFixture) unheld(projectID string) {
	f.stmts.EXPECT().LockProject(gomock.Any(), projectID).Return(nil)
	f.stmts.EXPECT().GetActiveOwningTeamGrant(gomock.Any(), projectID).Return(nil, new(database.NoRowFoundError))
	f.stmts.EXPECT().GetProjectRegistryEntry(gomock.Any(), projectID).Return(&domain.ProjectRegistryEntry{ProjectID: projectID, CellID: "us1"}, nil)
}

func TestUnclaimedDeletion_NothingBeforeTheWindow(t *testing.T) {
	t.Parallel()
	f := newUnclaimedFixture(t)
	f.lists(t, nil)

	report, err := f.job(service.UnclaimedDeletionConfig{}).Perform(t.Context())
	require.NoError(t, err)
	assert.Empty(t, report.Deleted)
}

func TestUnclaimedDeletion_DeletesEmitsAndTellsThePlatform(t *testing.T) {
	t.Parallel()
	f := newUnclaimedFixture(t)
	created := f.now.Add(-15 * 24 * time.Hour)
	project := domain.UnclaimedProject{ProjectID: "proj_us1_old", CreatedAt: created}
	f.lists(t, []domain.UnclaimedProject{project})
	f.unheld(project.ProjectID)
	gomock.InOrder(
		f.stmts.EXPECT().DeleteProjectByID(gomock.Any(), project.ProjectID).Return(true, nil),
		f.stmts.EXPECT().DeleteProjectRegistryEntry(gomock.Any(), project.ProjectID).Return(true, nil),
		f.stmts.EXPECT().EnqueueCellOutbox(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *domain.CellOutboxItem) error {
			assert.Equal(t, domain.CellOutboxDeletion, item.Kind)
			assert.Equal(t, project.ProjectID, item.ProjectID)
			var deletion cell.ProjectDeletion
			require.NoError(t, json.Unmarshal(item.Payload, &deletion))
			assert.Equal(t, project.ProjectID, deletion.ProjectID)
			assert.Equal(t, f.now, deletion.DeletedAt)
			return nil
		}),
		f.stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			assert.Equal(t, domain.EventTypeProjectExpired, ev.EventType)
			assert.Equal(t, project.ProjectID, ev.ProjectID)
			require.NotNil(t, ev.EntityID)
			assert.Equal(t, project.ProjectID, *ev.EntityID)
			require.NotNil(t, ev.ActorType)
			assert.Equal(t, domain.EventActorTypeSystem, *ev.ActorType)
			var payload map[string]any
			require.NoError(t, json.Unmarshal(ev.Payload, &payload))
			assert.Equal(t, created.Add(domain.ClaimWindow).Format(time.RFC3339), payload["claim_deadline"])
			return nil
		}),
	)

	report, err := f.job(service.UnclaimedDeletionConfig{}).Perform(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []domain.UnclaimedProject{project}, report.Deleted)
	assert.Zero(t, report.Skipped)
}

func TestUnclaimedDeletion_LeavesHeldAndGoneProjects(t *testing.T) {
	t.Parallel()
	f := newUnclaimedFixture(t)
	old := f.now.Add(-20 * 24 * time.Hour)
	granted := domain.UnclaimedProject{ProjectID: "proj_us1_granted", CreatedAt: old}
	registered := domain.UnclaimedProject{ProjectID: "proj_us1_registered", CreatedAt: old.Add(time.Second)}
	gone := domain.UnclaimedProject{ProjectID: "proj_us1_gone", CreatedAt: old.Add(2 * time.Second)}
	deletedMeanwhile := domain.UnclaimedProject{ProjectID: "proj_us1_raced", CreatedAt: old.Add(3 * time.Second)}
	f.lists(t, []domain.UnclaimedProject{granted, registered, gone, deletedMeanwhile})

	// A team holds it on the platform's database (the built-in cell).
	f.stmts.EXPECT().LockProject(gomock.Any(), granted.ProjectID).Return(nil)
	f.stmts.EXPECT().GetActiveOwningTeamGrant(gomock.Any(), granted.ProjectID).Return(&domain.AuthzAssignment{}, nil)
	// A team came to hold it since the read.
	f.stmts.EXPECT().LockProject(gomock.Any(), registered.ProjectID).Return(nil)
	f.stmts.EXPECT().GetActiveOwningTeamGrant(gomock.Any(), registered.ProjectID).Return(nil, new(database.NoRowFoundError))
	f.stmts.EXPECT().GetProjectRegistryEntry(gomock.Any(), registered.ProjectID).Return(&domain.ProjectRegistryEntry{HoldingTeamID: "team_1"}, nil)
	// Another run deleted it.
	f.stmts.EXPECT().LockProject(gomock.Any(), gone.ProjectID).Return(new(database.NoRowFoundError))
	f.unheld(deletedMeanwhile.ProjectID)
	f.stmts.EXPECT().DeleteProjectByID(gomock.Any(), deletedMeanwhile.ProjectID).Return(false, nil)

	report, err := f.job(service.UnclaimedDeletionConfig{}).Perform(t.Context())
	require.NoError(t, err)
	assert.Empty(t, report.Deleted)
	assert.Equal(t, 4, report.Skipped)
}

func TestUnclaimedDeletion_DryRunDeletesNothing(t *testing.T) {
	t.Parallel()
	f := newUnclaimedFixture(t)
	first := domain.UnclaimedProject{ProjectID: "proj_us1_a", CreatedAt: f.now.Add(-30 * 24 * time.Hour)}
	second := domain.UnclaimedProject{ProjectID: "proj_us1_b", CreatedAt: f.now.Add(-29 * 24 * time.Hour)}
	// Pages of one: a dry run deletes nothing, so it pages on past what it read.
	f.lists(t, []domain.UnclaimedProject{first}, []domain.UnclaimedProject{second}, nil)

	report, err := f.job(service.UnclaimedDeletionConfig{DryRun: true, BatchSize: 1}).Perform(t.Context())
	require.NoError(t, err)
	assert.True(t, report.DryRun)
	assert.Equal(t, []domain.UnclaimedProject{first, second}, report.Deleted, "reports what it would delete")
}

func TestUnclaimedDeletionConfig(t *testing.T) {
	t.Parallel()
	assert.Equal(t, service.DefaultUnclaimedDeletionConfig(), service.ApplyUnclaimedDeletionDefaults(service.UnclaimedDeletionConfig{}))
	assert.Equal(t, domain.ClaimWindow, service.DefaultUnclaimedDeletionConfig().Window)
	require.NoError(t, service.UnclaimedDeletionConfig{}.Validate())
	require.NoError(t, service.UnclaimedDeletionConfig{Window: 30 * 24 * time.Hour}.Validate())
	require.Error(t, service.UnclaimedDeletionConfig{Window: time.Hour}.Validate(), "never before the claim window closes")
	require.Error(t, service.UnclaimedDeletionConfig{BatchSize: -1}.Validate())
}
