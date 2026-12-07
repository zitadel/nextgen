//go:build postgres_integration

package service_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const liveAppOrigin = "https://app.live.example.test"

// minLength is the min_length the password policy resolves to for a request
// of ctx.
func minLength(t *testing.T, policies *service.PolicyService, ctx context.Context, projectID string) string {
	t.Helper()
	resolved, err := policies.ResolvePolicy(ctx, projectID, "auth.factor.password.set")
	require.NoError(t, err)
	require.NotNil(t, resolved.Instance, "a password policy resolves")
	return fmt.Sprint(resolved.Instance.Config["min_length"])
}

// TestLiveConfig_integration walks the live engine: nothing is deployed, a
// save is live on the next request, a sign-in in progress reads policies
// live (a tightening reaches it, there is no older release to fall back to),
// and a login can tighten the floor but never loosen it.
func TestLiveConfig_integration(t *testing.T) {
	pool := integrationPoolOrFail(t)
	// The login service lists flows as its caller would; this caller may
	// read the whole project.
	ctx := service.WithAuthzListUnrestricted(t.Context())
	projectID := "p-live-" + uniqueIntegrationSuffix(t)
	require.NoError(t, pool.Statements().CreateProject(ctx, &domain.Project{
		ID:      projectID,
		Name:    "project-" + projectID,
		Origins: []domain.Origin{{Pattern: liveAppOrigin, Kind: domain.OriginKindPrimary}},
	}))

	flow, err := domain.NewFlowDefinition("", projectID, "login", "1", "user",
		map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"},
		domain.FlowDefinitionAudience{},
		[]domain.FlowDefinitionStep{{Name: "identify"}})
	require.NoError(t, err)
	require.NoError(t, pool.Statements().CreateFlowDefinition(ctx, flow))

	policies := service.NewPolicyService(pool, mustPolicyEngine(t))
	publishFloor := func(minLength int) {
		t.Helper()
		_, err := policies.Publish(ctx, service.PublishPolicyInput{
			ProjectID: projectID,
			Operation: "auth.factor.password.set",
			Config:    map[string]any{"min_length": minLength},
		})
		require.NoError(t, err)
	}
	publishFloor(8)

	resolver := service.NewRuntimeResolver(pool, nil).WithLiveConfig(true)
	logins := service.NewLoginService(pool, policies, true)

	// Nothing deployed: a request is served the project's live config.
	served, err := resolver.Resolve(ctx, projectID, liveAppOrigin)
	require.NoError(t, err)
	assert.Equal(t, domain.LiveDeploymentID, served.Deployment.ID)
	assert.Equal(t, domain.LiveReleaseID, served.Release.ID, "no login: the project's configuration as a whole")
	assert.Equal(t, "8", minLength(t, policies, service.WithRuntimeResolution(ctx, served), projectID))

	// A login that tightens the floor is live on the next request.
	saved, err := logins.Save(ctx, service.SaveLoginInput{
		ProjectID: projectID,
		Slug:      "web",
		Targets:   domain.LoginTargets{Primary: true},
		Flows:     []service.LoginFlowRef{{Name: "login"}},
		Policies: []service.LoginPolicyInput{{
			Operation: "auth.factor.password.set",
			Config:    map[string]any{"min_length": 12},
		}},
	})
	require.NoError(t, err)
	assert.Equal(t, domain.LiveReleaseIDFor("web"), saved.Live.ReleaseID)

	opened, err := resolver.Resolve(ctx, projectID, liveAppOrigin)
	require.NoError(t, err)
	assert.Equal(t, domain.LiveReleaseIDFor("web"), opened.Release.ID, "the primary origins' login serves")
	assert.Equal(t, "12", minLength(t, policies, service.WithRuntimeResolution(ctx, opened), projectID))

	// A sign-in opened above seals the live release id. The floor is
	// tightened past the login while it runs: its next step gets the new
	// floor, with no older configuration left to fall back to.
	publishFloor(14)
	next, err := resolver.ResolveSealedLive(ctx, projectID, opened.Release.ID)
	require.NoError(t, err)
	assert.Equal(t, "14", minLength(t, policies, service.WithRuntimeResolution(ctx, next), projectID))

	// A login cannot loosen the floor, so neither can a revert to a
	// revision that the floor has since overtaken weaken a sign-in.
	_, err = logins.Save(ctx, service.SaveLoginInput{
		ProjectID: projectID,
		Slug:      "web",
		Targets:   domain.LoginTargets{Primary: true},
		Flows:     []service.LoginFlowRef{{Name: "login"}},
		Policies: []service.LoginPolicyInput{{
			Operation: "auth.factor.password.set",
			Config:    map[string]any{"min_length": 10},
		}},
	})
	require.ErrorIs(t, err, domain.ErrLoginLoosensFloor(domain.LoginLoosensFloorDetails{}))

	// The first revision asked for 12, which the floor has since passed:
	// reverting to it is refused rather than served below the floor.
	_, err = logins.Revert(ctx, projectID, "web", saved.Login.RevisionID, nil)
	require.ErrorIs(t, err, domain.ErrLoginLoosensFloor(domain.LoginLoosensFloorDetails{}))

	// A preview login: its URL is an origin of the project, served live.
	const preview = "https://pr-1.live.example.test"
	inserted, err := pool.Statements().InsertOrigin(ctx, projectID,
		domain.Origin{Pattern: "https://*.live.example.test", Kind: domain.OriginKindPreview})
	require.NoError(t, err)
	require.True(t, inserted)
	_, err = logins.Save(ctx, service.SaveLoginInput{
		ProjectID: projectID,
		Slug:      "pr-1",
		Targets:   domain.LoginTargets{PreviewURLs: []string{preview}},
		Flows:     []service.LoginFlowRef{{Name: "login"}},
	})
	require.NoError(t, err)
	onPreview, err := resolver.Resolve(ctx, projectID, preview)
	require.NoError(t, err)
	assert.Equal(t, domain.LiveReleaseIDFor("pr-1"), onPreview.Release.ID)
	assert.Equal(t, "14", minLength(t, policies, service.WithRuntimeResolution(ctx, onPreview), projectID),
		"a login without policies gets the floor")
}
