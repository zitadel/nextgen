package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestProjectService_AddOrigin(t *testing.T) {
	t.Parallel()

	project := &domain.Project{ID: "proj_aaa", Name: "aaa"}
	origin := domain.Origin{Pattern: "https://preview.example.com", Kind: domain.OriginKindPreview}

	t.Run("inserts and emits", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().LockProject(gomock.Any(), project.ID).Return(nil)
		statements.EXPECT().InsertOrigin(gomock.Any(), project.ID, origin).Return(true, nil)
		// The registry of projects takes the project's origins as they stand.
		statements.EXPECT().GetProjectByID(gomock.Any(), project.ID).
			Return(&domain.Project{ID: project.ID, Name: project.Name, Origins: []domain.Origin{origin}}, nil)
		statements.EXPECT().UpdateProjectRegistrySummary(gomock.Any(), project.ID, project.Name, []domain.Origin{{Pattern: origin.Pattern, Kind: origin.Kind}}, gomock.Any()).Return(nil)

		got, err := svc.AddOrigin(context.Background(), project.ID, origin)
		require.NoError(t, err)
		assert.Equal(t, &origin, got)
	})

	t.Run("idempotent same kind", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().LockProject(gomock.Any(), project.ID).Return(nil)
		statements.EXPECT().InsertOrigin(gomock.Any(), project.ID, origin).Return(false, nil)
		statements.EXPECT().GetOrigin(gomock.Any(), gomock.Any()).
			Return(&origin, nil)

		got, err := svc.AddOrigin(context.Background(), project.ID, origin)
		require.NoError(t, err)
		assert.Equal(t, &origin, got)
	})

	t.Run("kind conflict", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		existing := domain.Origin{Pattern: origin.Pattern, Kind: domain.OriginKindPrimary}
		statements.EXPECT().LockProject(gomock.Any(), project.ID).Return(nil)
		statements.EXPECT().InsertOrigin(gomock.Any(), project.ID, origin).Return(false, nil)
		statements.EXPECT().GetOrigin(gomock.Any(), gomock.Any()).
			Return(&existing, nil)

		got, err := svc.AddOrigin(context.Background(), project.ID, origin)
		require.ErrorIs(t, err, domain.ErrOriginKindConflict())
		assert.Nil(t, got)
	})

	t.Run("accepts shared-host preview wildcard as written", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		wildcard := domain.Origin{Pattern: "https://*.vercel.app", Kind: domain.OriginKindPreview}
		statements.EXPECT().LockProject(gomock.Any(), project.ID).Return(nil)
		statements.EXPECT().InsertOrigin(gomock.Any(), project.ID, wildcard).Return(true, nil)
		statements.EXPECT().GetProjectByID(gomock.Any(), project.ID).Return(project, nil)
		statements.EXPECT().UpdateProjectRegistrySummary(gomock.Any(), project.ID, gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		got, err := svc.AddOrigin(context.Background(), project.ID, wildcard)
		require.NoError(t, err)
		assert.Equal(t, &wildcard, got)
	})

	t.Run("rejects primary wildcard", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, _ := createMockedProjectService(t)
		got, err := svc.AddOrigin(context.Background(), project.ID, domain.Origin{
			Pattern: "https://*.example.com",
			Kind:    domain.OriginKindPrimary,
		})
		require.ErrorIs(t, err, domain.ErrOriginPrimaryNotExact())
		assert.Nil(t, got)
	})

	t.Run("project missing", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().LockProject(gomock.Any(), project.ID).Return(database.NewNoRowFoundError(nil))

		got, err := svc.AddOrigin(context.Background(), project.ID, origin)
		require.ErrorIs(t, err, domain.ErrProjectNotFound())
		assert.Nil(t, got)
	})

	t.Run("unique race classifies outside aborted txn", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().LockProject(gomock.Any(), project.ID).Return(nil)
		statements.EXPECT().InsertOrigin(gomock.Any(), project.ID, origin).
			Return(false, database.NewUniqueError("project_origins", "PRIMARY KEY", errors.New("already exists")))
		statements.EXPECT().GetOrigin(gomock.Any(), gomock.Any()).
			Return(&origin, nil)

		got, err := svc.AddOrigin(context.Background(), project.ID, origin)
		require.NoError(t, err)
		assert.Equal(t, &origin, got)
	})
}

func TestProjectService_RemoveOrigin(t *testing.T) {
	t.Parallel()

	project := &domain.Project{ID: "proj_aaa", Name: "aaa"}
	origin := domain.Origin{Pattern: "https://tmp.example.com", Kind: domain.OriginKindPrimary}

	t.Run("deletes and emits", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		// A link target on another origin does not block the removal.
		statements.EXPECT().LockAndGetProject(gomock.Any(), project.ID).Return(&domain.Project{
			ID:         project.ID,
			LinkTarget: new(domain.LinkTarget("https://app.example.com/login")),
		}, nil)
		statements.EXPECT().DeleteOriginByPattern(gomock.Any(), project.ID, origin.Pattern).
			Return(true, &origin, nil)
		statements.EXPECT().GetProjectByID(gomock.Any(), project.ID).Return(project, nil)
		statements.EXPECT().UpdateProjectRegistrySummary(gomock.Any(), project.ID, project.Name, []domain.Origin{}, gomock.Any()).Return(nil)

		require.NoError(t, svc.RemoveOrigin(context.Background(), project.ID, origin.Pattern))
	})

	t.Run("idempotent when missing", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().LockAndGetProject(gomock.Any(), project.ID).Return(project, nil)
		statements.EXPECT().DeleteOriginByPattern(gomock.Any(), project.ID, origin.Pattern).
			Return(false, nil, nil)

		require.NoError(t, svc.RemoveOrigin(context.Background(), project.ID, origin.Pattern))
	})

	t.Run("refused while the link target uses the origin", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		// No DeleteOriginByPattern: the origin stays.
		statements.EXPECT().LockAndGetProject(gomock.Any(), project.ID).Return(&domain.Project{
			ID:         project.ID,
			LinkTarget: new(domain.LinkTarget(origin.Pattern + "/login")),
		}, nil)

		err := svc.RemoveOrigin(context.Background(), project.ID, origin.Pattern)
		require.ErrorIs(t, err, domain.ErrOriginUsedByLinkTarget())
	})

	t.Run("a pattern that only prefixes the link target is not refused", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, statements := createMockedProjectService(t)
		statements.EXPECT().LockAndGetProject(gomock.Any(), project.ID).Return(&domain.Project{
			ID:         project.ID,
			LinkTarget: new(domain.LinkTarget(origin.Pattern + "/login")),
		}, nil)
		statements.EXPECT().DeleteOriginByPattern(gomock.Any(), project.ID, "https:").
			Return(false, nil, nil)

		require.NoError(t, svc.RemoveOrigin(context.Background(), project.ID, "https:"))
	})

	t.Run("empty pattern", func(t *testing.T) {
		t.Parallel()
		svc, _, _, _, _, _, _, _, _, _ := createMockedProjectService(t)
		err := svc.RemoveOrigin(context.Background(), project.ID, "  ")
		require.ErrorIs(t, err, domain.ErrOriginInvalid())
	})
}

func TestProjectService_Create_RejectsInvalidOrigins(t *testing.T) {
	t.Parallel()
	svc, _, _, _, _, _, _, _, _, _ := createMockedProjectService(t)
	got, err := svc.Create(context.Background(), "test", []domain.Origin{
		{Pattern: "https://*.example.com", Kind: domain.OriginKindPrimary},
	}, false, nil)
	require.ErrorIs(t, err, domain.ErrOriginPrimaryNotExact())
	assert.Nil(t, got)
}
