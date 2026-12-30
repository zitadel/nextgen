package service_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ownOrigin is the deployment's own origin the mocked resolver is built with.
const ownOrigin = "https://zitadel.example.com"

func newMockedRuntimeResolver(t *testing.T) (*service.RuntimeResolver, *servicemocks.MockAllStatements) {
	t.Helper()
	return newRuntimeResolverOwning(t, ownOrigin)
}

func newRuntimeResolverOwning(t *testing.T, own string) (*service.RuntimeResolver, *servicemocks.MockAllStatements) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	return service.NewRuntimeResolver(service.NewPool(pool), own), statements
}

func TestRuntimeResolver_Resolve(t *testing.T) {
	const projectID = "proj_1"
	const origin = "https://app.acme.com"

	t.Run("absent origin with no primary deployment", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(&domain.Project{ID: projectID}, nil, nil, nil)
		_, err := resolver.Resolve(t.Context(), projectID, "")
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrReleaseNoDefault()))
	})

	t.Run("absent origin is served the newest primary deployment", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(
			&domain.Project{ID: projectID},
			&domain.Deployment{ID: "dep_primary", ProjectID: projectID, ReleaseID: "rel_primary"},
			&domain.Release{ID: "rel_primary", ProjectID: projectID},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, "")
		require.NoError(t, err)
		require.NotNil(t, got.Release)
		assert.Equal(t, "rel_primary", got.Release.ID)
		assert.Equal(t, "default", got.Source)
		assert.Empty(t, got.Origin)
		assert.Empty(t, got.Target)
	})

	// The boundary line is the only line for a refused resolution, so the
	// project and origin travel as the error's log-only parent.
	t.Run("origin not allowed", func(t *testing.T) {
		errreport.EnableLocation(true)
		t.Cleanup(func() { errreport.EnableLocation(false) })
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
			},
		}, nil)
		var logged bytes.Buffer
		ctx := zlog.WithLoggingContext(t.Context(), slog.New(slog.NewTextHandler(&logged, nil)))

		_, err := resolver.Resolve(ctx, projectID, " https://evil.example ")
		require.ErrorIs(t, err, domain.ErrProjectOriginNotAllowed(nil))
		assert.Empty(t, logged.String())
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		require.NotNil(t, de.Parent)
		assert.Equal(t, `project proj_1, origin "https://evil.example"`, de.Parent.Error())
		// The location stays inside the resolver where the error was made. A
		// new capture in Resolve would name Resolve or its caller.
		require.NotNil(t, de.ReportLocation())
		fn := de.ReportLocation().FunctionName
		assert.Contains(t, fn, "internal/service.(*RuntimeResolver).")
		assert.NotContains(t, fn, ".Resolve")
	})

	t.Run("server fault keeps its parent under project and origin", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		dbErr := errors.New("connection reset")
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(nil, dbErr)

		_, err := resolver.Resolve(t.Context(), projectID, origin)
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		require.ErrorIs(t, de.Parent, dbErr)
		assert.Equal(t, `project proj_1, origin "`+origin+`": connection reset`, de.Parent.Error())
	})

	t.Run("preview not live", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		previewURL := "https://branch-acme.vercel.app"
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview},
			},
		}, nil)
		statements.EXPECT().GetPreview(gomock.Any(), projectID, previewURL).
			Return(nil, &database.NoRowFoundError{})
		_, err := resolver.Resolve(t.Context(), projectID, previewURL)
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		assert.Equal(t, domain.ErrProjectPreviewNotLive(nil).Code, de.Code)
		assert.Equal(t, "no live preview for "+previewURL+"; run zitadel preview on this branch", de.Message)
		assert.Equal(t, map[string]string{"origin": previewURL}, de.Details)
	})

	// The login page shows the message, so it tells an expired preview from
	// one that was never published.
	t.Run("expired preview says when it expired", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		previewURL := "https://branch-acme.vercel.app"
		expiresAt := time.Date(2026, 11, 5, 14, 30, 0, 0, time.FixedZone("CET", 60*60))
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview},
			},
		}, nil)
		statements.EXPECT().GetPreview(gomock.Any(), projectID, previewURL).
			Return(&domain.Preview{ProjectID: projectID, Origin: previewURL, ExpiresAt: expiresAt}, nil)

		_, err := resolver.Resolve(t.Context(), projectID, previewURL)
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		assert.Equal(t, domain.ErrProjectPreviewNotLive(nil).Code, de.Code)
		assert.Equal(t, "the preview for "+previewURL+" expired at 2026-11-05T13:30:00Z; run zitadel preview on this branch to publish it again", de.Message)
		assert.Equal(t, map[string]string{"origin": previewURL, "expired_at": "2026-11-05T13:30:00Z"}, de.Details)
	})

	t.Run("empty allowlist refuses an arbitrary origin", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
		}, nil)

		_, err := resolver.Resolve(t.Context(), projectID, origin)
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrProjectOriginNotAllowed(nil)))
	})

	t.Run("a console on a loopback origin the project does not list is served the newest primary deployment", func(t *testing.T) {
		const console = "http://localhost:8080"
		resolver, statements := newRuntimeResolverOwning(t, console)
		project := &domain.Project{
			ID:      projectID,
			Origins: []domain.Origin{{Pattern: "http://localhost:3000", Kind: domain.OriginKindPrimary}},
		}
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(project, nil)
		statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(
			project,
			&domain.Deployment{ID: "dep_primary", ProjectID: projectID, ReleaseID: "rel_primary"},
			&domain.Release{ID: "rel_primary", ProjectID: projectID},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, console)
		require.NoError(t, err)
		assert.Equal(t, "default", got.Source)
		assert.Equal(t, console, got.Origin)
	})

	t.Run("a console on a loopback origin the project lists as a preview serves its preview", func(t *testing.T) {
		const console = "http://localhost:8080"
		resolver, statements := newRuntimeResolverOwning(t, console)
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID:      projectID,
			Origins: []domain.Origin{{Pattern: console, Kind: domain.OriginKindPreview}},
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, console, gomock.Any()).Return(
			&domain.Deployment{ID: "dep_preview", ProjectID: projectID, ReleaseID: "rel_preview"},
			&domain.Release{ID: "rel_preview", ProjectID: projectID},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, console)
		require.NoError(t, err)
		assert.Equal(t, "origin", got.Source)
		assert.Equal(t, "rel_preview", got.Release.ID)
	})

	t.Run("a loopback origin the project does not list has no deployment", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		loopback := "http://localhost:3000"
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
			},
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, loopback, gomock.Any()).
			Return(nil, nil, &database.NoRowFoundError{})

		_, err := resolver.Resolve(t.Context(), projectID, loopback)
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrReleaseNotDeployed(nil)))
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		assert.Equal(t,
			"nothing is deployed to http://localhost:3000; add it with zitadel origin add http://localhost:3000 --kind primary, then run zitadel deploy",
			de.Message, "no deployment can name an origin the project does not list")
	})

	t.Run("own origin with no deployment is served the newest primary deployment", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		project := &domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
			},
		}
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(project, nil)
		statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(
			project,
			&domain.Deployment{ID: "dep_primary", ProjectID: projectID, ReleaseID: "rel_primary"},
			&domain.Release{ID: "rel_primary", ProjectID: projectID},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, ownOrigin)
		require.NoError(t, err)
		require.NotNil(t, got.Release)
		assert.Equal(t, "rel_primary", got.Release.ID)
		assert.Equal(t, "default", got.Source)
		assert.Equal(t, ownOrigin, got.Origin)
		assert.Empty(t, got.Target)
	})

	t.Run("another console host with no deployment is served the newest primary deployment", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		statements := servicemocks.NewMockAllStatements(ctrl)
		pool.EXPECT().Statements().Return(statements).AnyTimes()
		alias := "https://console-abc123.example.com"
		resolver := service.NewRuntimeResolver(service.NewPool(pool), ownOrigin, " HTTPS://Console-ABC123.example.com ")
		project := &domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
			},
		}
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(project, nil)
		statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(
			project,
			&domain.Deployment{ID: "dep_primary", ProjectID: projectID, ReleaseID: "rel_primary"},
			&domain.Release{ID: "rel_primary", ProjectID: projectID},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, alias)
		require.NoError(t, err)
		assert.Equal(t, "default", got.Source)
		assert.Equal(t, alias, got.Origin)
	})

	t.Run("own origin with neither deployment answers no default", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		project := &domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
			},
		}
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(project, nil)
		statements.EXPECT().GetPrimaryRuntime(gomock.Any(), projectID).Return(project, nil, nil, nil)

		_, err := resolver.Resolve(t.Context(), projectID, ownOrigin)
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrReleaseNoDefault()))
	})

	// A project that lists the deployment's own origin keeps its own rules
	// there: the exemption only opens what the project would refuse.
	t.Run("own origin a project lists serves what is deployed there", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: ownOrigin, Kind: domain.OriginKindPrimary},
			},
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, ownOrigin, gomock.Any()).Return(
			&domain.Deployment{
				ID: "dep_1", ProjectID: projectID, ReleaseID: "rel_1",
				Targets: []domain.DeploymentTarget{{Origin: ownOrigin}},
			},
			&domain.Release{ID: "rel_1", ProjectID: projectID},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, ownOrigin)
		require.NoError(t, err)
		require.NotNil(t, got.Release)
		assert.Equal(t, "rel_1", got.Release.ID)
		assert.Equal(t, ownOrigin, got.Target, "admitted by the project's pattern")
	})

	t.Run("own origin a project lists with no deployment is not deployed", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: ownOrigin, Kind: domain.OriginKindPrimary},
			},
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, ownOrigin, gomock.Any()).
			Return(nil, nil, &database.NoRowFoundError{})

		_, err := resolver.Resolve(t.Context(), projectID, ownOrigin)
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrReleaseNotDeployed(nil)))
	})

	t.Run("own origin under a live preview serves the preview", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		pattern := "https://*.example.com"
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
				{Pattern: pattern, Kind: domain.OriginKindPreview},
			},
		}, nil)
		statements.EXPECT().GetPreview(gomock.Any(), projectID, ownOrigin).Return(&domain.Preview{
			ProjectID: projectID, Origin: ownOrigin, ExpiresAt: time.Now().Add(time.Hour),
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, ownOrigin, gomock.Any()).Return(
			&domain.Deployment{ID: "dep_1", ProjectID: projectID, ReleaseID: "rel_1"},
			&domain.Release{ID: "rel_1", ProjectID: projectID},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, ownOrigin)
		require.NoError(t, err)
		require.NotNil(t, got.Release)
		assert.Equal(t, "rel_1", got.Release.ID)
		assert.Equal(t, pattern, got.Target, "admitted by the project's live preview")
	})

	t.Run("own origin under a preview pattern with no live preview is not live", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
				{Pattern: "https://*.example.com", Kind: domain.OriginKindPreview},
			},
		}, nil)
		statements.EXPECT().GetPreview(gomock.Any(), projectID, ownOrigin).
			Return(nil, &database.NoRowFoundError{})

		_, err := resolver.Resolve(t.Context(), projectID, ownOrigin)
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrProjectPreviewNotLive(nil)))
	})

	t.Run("primary origin with no deployment is not deployed", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
			},
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, origin, gomock.Any()).
			Return(nil, nil, &database.NoRowFoundError{})

		_, err := resolver.Resolve(t.Context(), projectID, origin)
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrReleaseNotDeployed(nil)))
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		assert.Equal(t, "nothing is deployed to "+origin+"; run zitadel deploy", de.Message)
	})

	t.Run("primary origin with deployment seals release", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
			},
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, origin, gomock.Any()).Return(
			&domain.Deployment{
				ID: "dep_1", ProjectID: projectID, ReleaseID: "rel_1",
				Targets: []domain.DeploymentTarget{{Origin: origin}},
			},
			&domain.Release{ID: "rel_1", ProjectID: projectID, ContentHash: "sha256:abc"},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, origin)
		require.NoError(t, err)
		require.NotNil(t, got.Deployment)
		require.NotNil(t, got.Release)
		assert.Equal(t, "dep_1", got.Deployment.ID)
		assert.Equal(t, "rel_1", got.Release.ID)
		assert.Equal(t, "origin", got.Source)
		assert.Equal(t, origin, got.Origin)
		assert.Equal(t, origin, got.Target)
	})

	t.Run("preview wildcard keeps request Origin and matched pattern Target", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		previewURL := "https://branch-acme.vercel.app"
		pattern := "https://*-acme.vercel.app"
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: pattern, Kind: domain.OriginKindPreview},
			},
		}, nil)
		statements.EXPECT().GetPreview(gomock.Any(), projectID, previewURL).Return(&domain.Preview{
			ProjectID: projectID, Origin: previewURL, ExpiresAt: time.Now().Add(time.Hour),
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, previewURL, gomock.Any()).Return(
			&domain.Deployment{ID: "dep_1", ProjectID: projectID, ReleaseID: "rel_1"},
			&domain.Release{ID: "rel_1", ProjectID: projectID, ContentHash: "sha256:abc"},
			nil,
		)

		got, err := resolver.Resolve(t.Context(), projectID, previewURL)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, previewURL, got.Origin)
		assert.Equal(t, pattern, got.Target)
		assert.Equal(t, "origin", got.Source)
		assert.Equal(t, "dep_1", got.Deployment.ID)
	})

	t.Run("revoked release refused", func(t *testing.T) {
		resolver, statements := newMockedRuntimeResolver(t)
		revokedAt := time.Now()
		statements.EXPECT().GetProjectByID(gomock.Any(), projectID).Return(&domain.Project{
			ID: projectID,
			Origins: []domain.Origin{
				{Pattern: origin, Kind: domain.OriginKindPrimary},
			},
		}, nil)
		statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), projectID, origin, gomock.Any()).Return(
			&domain.Deployment{
				ID: "dep_1", ProjectID: projectID, ReleaseID: "rel_1",
				Targets: []domain.DeploymentTarget{{Origin: origin}},
			},
			&domain.Release{ID: "rel_1", ProjectID: projectID, RevokedAt: &revokedAt},
			nil,
		)

		_, err := resolver.Resolve(t.Context(), projectID, origin)
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrReleaseRevoked()))
	})
}

// Gate is what the steps of an attempt answer to, not only its opening. The
// deployment's own origin opens a flow (Resolve above) but passes no Gate of
// a project that lists its origins.
func TestRuntimeResolver_Gate(t *testing.T) {
	resolver, _ := newMockedRuntimeResolver(t)
	project := &domain.Project{
		ID: "proj_1",
		Origins: []domain.Origin{
			{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary},
		},
	}

	_, err := resolver.Gate(t.Context(), project, ownOrigin)
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrProjectOriginNotAllowed(nil)))

	_, err = resolver.Gate(t.Context(), &domain.Project{ID: "proj_1"}, "https://app.acme.com")
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrProjectOriginNotAllowed(nil)))
}

// A request that arrived on the project's custom domain is served the newest
// primary deployment, though the project lists no such origin. Nothing but the
// router's mark opens it, and only for that hostname, that project and https.
func TestRuntimeResolver_HostedDomain(t *testing.T) {
	const hostedOrigin = "https://auth.acme.com"
	project := &domain.Project{ID: "proj_1"}
	ctx := service.WithHostedDomain(t.Context(), &service.HostedDomain{ProjectID: project.ID, Hostname: "auth.acme.com"})

	resolver, statements := newMockedRuntimeResolver(t)
	statements.EXPECT().GetProjectByID(gomock.Any(), project.ID).Return(project, nil)
	statements.EXPECT().GetPrimaryRuntime(gomock.Any(), project.ID).Return(project,
		&domain.Deployment{ID: "dep_primary", ProjectID: project.ID, ReleaseID: "rel_primary"},
		&domain.Release{ID: "rel_primary", ProjectID: project.ID}, nil)
	got, err := resolver.Resolve(ctx, project.ID, hostedOrigin)
	require.NoError(t, err)
	assert.Equal(t, "domain", got.Source)
	assert.Equal(t, hostedOrigin, got.Origin)
	assert.Equal(t, "dep_primary", got.Deployment.ID)

	_, err = resolver.Gate(ctx, project, hostedOrigin)
	require.NoError(t, err, "every later step passes too")

	for name, refused := range map[string]struct {
		ctx     context.Context
		project *domain.Project
		origin  string
	}{
		"arrived elsewhere": {t.Context(), project, hostedOrigin},
		"another project":   {ctx, &domain.Project{ID: "proj_2"}, hostedOrigin},
		"another hostname":  {ctx, project, "https://evil.example.com"},
		"another port":      {ctx, project, hostedOrigin + ":8443"},
		"plain http":        {ctx, project, "http://auth.acme.com"},
	} {
		_, err := resolver.Gate(refused.ctx, refused.project, refused.origin)
		assert.ErrorIs(t, err, domain.ErrProjectOriginNotAllowed(nil), name)
	}
}

func TestRuntimeResolver_Resolve_ReusesProjectFromContext(t *testing.T) {
	resolver, statements := newMockedRuntimeResolver(t)
	project := &domain.Project{
		ID: "proj_1",
		Origins: []domain.Origin{
			{Pattern: "https://app.acme.com", Kind: domain.OriginKindPrimary},
		},
	}

	// GetProjectByID must NOT be called when ctx already carries the matching project.
	statements.EXPECT().GetProjectByID(gomock.Any(), gomock.Any()).Times(0)
	statements.EXPECT().GetLiveDeploymentWithRelease(gomock.Any(), "proj_1", "https://app.acme.com", gomock.Any()).Return(
		&domain.Deployment{
			ID: "dep_1", ProjectID: "proj_1", ReleaseID: "rel_1",
			Targets: []domain.DeploymentTarget{{Origin: "https://app.acme.com"}},
		},
		&domain.Release{ID: "rel_1", ProjectID: "proj_1"},
		nil,
	)

	ctx := service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{Project: project})
	got, err := resolver.Resolve(ctx, "proj_1", "https://app.acme.com")
	require.NoError(t, err)
	assert.Same(t, project, got.Project)
	assert.Equal(t, "rel_1", got.Release.ID)
}
