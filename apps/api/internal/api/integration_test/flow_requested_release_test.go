//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestFlowServesRequestedRelease requests releases on one project deployed with
// keep 0, 2, 0 and 2; the subtests run in order.
func TestFlowServesRequestedRelease(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: fixture.project, Name: helpers.TeamName()})
	require.NoError(t, err)
	// A claimed project: its events are listed.
	harness.SeedOwningTeam(t, fixture.project, team.ID)

	var releases, deployments []string
	for i, keep := range []int{0, 2, 0, 2} {
		release := fixture.buildKeeping(t, string(rune('1'+i)), keep)
		created := fixture.deploy(t, release)
		require.IsType(t, &api.CreateDeploymentCreated{}, created, helpers.MustMarshal(t, created))
		releases = append(releases, string(release))
		deployments = append(deployments, string(created.(*api.CreateDeploymentCreated).ID))
	}

	t.Run("each deploy retains the deployments its release sets", func(t *testing.T) {
		for i, want := range [][]string{nil, {deployments[0]}, nil, {deployments[2]}} {
			got, err := fixture.client.GetDeployment(t.Context(), api.GetDeploymentParams{
				ProjectID: api.ProjectID(fixture.project), DeploymentID: api.DeploymentID(deployments[i]),
			})
			require.NoError(t, err)
			require.IsType(t, &api.Deployment{}, got, helpers.MustMarshal(t, got))
			retained := got.(*api.Deployment).RetainedDeployments
			if want == nil {
				assert.Empty(t, retained, "deployment %d", i+1)
				continue
			}
			require.Len(t, retained, 2, "both primary origins retain deployments")
			for _, target := range retained {
				require.Len(t, target.Deployments, 1)
				assert.Equal(t, want[0], string(target.Deployments[0].DeploymentID))
				assert.Equal(t, releases[i-1], string(target.Deployments[0].ReleaseID))
			}
		}
	})

	t.Run("a retained release is served, and the flow stays on it", func(t *testing.T) {
		resp, body, events := fixture.openRequesting(t, appOrigin, releases[2])
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, releases[2], resp.Header.Get("X-Zitadel-Release"))
		assert.Empty(t, events)

		step, err := fixture.client.GetFlowStep(helpers.WithFlowCookie(t.Context(), flowCookie(t, resp)), api.GetFlowStepParams{FlowID: flowIDOf(t, body)})
		require.NoError(t, err)
		require.IsType(t, &api.FlowResponseHeaders{}, step, helpers.MustMarshal(t, step))
		assert.Equal(t, releases[2], step.(*api.FlowResponseHeaders).XZitadelRelease)
	})

	t.Run("the newest deployment's own release is served without an event", func(t *testing.T) {
		resp, body, events := fixture.openRequesting(t, appOrigin, releases[3])
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, releases[3], resp.Header.Get("X-Zitadel-Release"))
		assert.Empty(t, events)
	})

	t.Run("a release the newest deployment does not retain is served the newest, with an event", func(t *testing.T) {
		for name, tc := range map[string]struct{ origin, requested string }{
			"a release cut by keep 0": {appOrigin, releases[0]},
			"no origin":               {"", releases[2]},
		} {
			resp, body, events := fixture.openRequesting(t, tc.origin, tc.requested)
			require.Equal(t, http.StatusCreated, resp.StatusCode, "%s: %s", name, body)
			assert.Equal(t, releases[3], resp.Header.Get("X-Zitadel-Release"), name)
			assert.Equal(t, []domain.FlowRequestedReleaseNotServedPayload{{RequestedRelease: tc.requested, ServedReleaseID: releases[3]}}, events, name)
		}
	})

	t.Run("a start without a requested release is served the newest without an event", func(t *testing.T) {
		resp, body, events := fixture.openRequesting(t, appOrigin, "")
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, releases[3], resp.Header.Get("X-Zitadel-Release"))
		assert.Empty(t, events)
	})

	t.Run("a revoked retained release is served the newest", func(t *testing.T) {
		revoked, err := fixture.client.RevokeRelease(t.Context(), api.RevokeReleaseParams{
			ProjectID: api.ProjectID(fixture.project), ReleaseID: api.ReleaseID(releases[2]),
		})
		require.NoError(t, err)
		require.IsType(t, &api.Release{}, revoked, helpers.MustMarshal(t, revoked))

		resp, body, events := fixture.openRequesting(t, appOrigin, releases[2])
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, releases[3], resp.Header.Get("X-Zitadel-Release"))
		assert.Equal(t, []domain.FlowRequestedReleaseNotServedPayload{{RequestedRelease: releases[2], ServedReleaseID: releases[3]}}, events)
	})

	t.Run("a release keeping 0 cuts the retained deployments for good", func(t *testing.T) {
		cut := fixture.deploy(t, fixture.buildKeeping(t, "5", 0))
		require.IsType(t, &api.CreateDeploymentCreated{}, cut, helpers.MustMarshal(t, cut))
		assert.Empty(t, cut.(*api.CreateDeploymentCreated).RetainedDeployments)

		resp, body, events := fixture.openRequesting(t, appOrigin, releases[3])
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, string(cut.(*api.CreateDeploymentCreated).ReleaseID), resp.Header.Get("X-Zitadel-Release"))
		assert.Len(t, events, 1)
	})

	t.Run("a preview URL serves its newest deployment, whatever is requested", func(t *testing.T) {
		older := fixture.buildKeeping(t, "6", domain.MaxRetentionKeep)
		fixture.deployPreview(t, older)
		newer := fixture.buildKeeping(t, "7", domain.MaxRetentionKeep)
		deployed := fixture.deployPreview(t, newer)
		for _, target := range deployed.Deployment.Targets {
			assert.Empty(t, target.RetainedDeployments, target.Origin)
		}

		resp, body, events := fixture.openRequesting(t, previewOrigin, string(older))
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, string(newer), resp.Header.Get("X-Zitadel-Release"))
		assert.Equal(t, []domain.FlowRequestedReleaseNotServedPayload{{RequestedRelease: string(older), ServedReleaseID: string(newer)}}, events)
	})
}

// openRequesting opens a flow requesting release and returns the
// flow.requested_release_not_served
// payloads it added to the project's events. The harness binds no request
// to a flow, so the events are told apart by count, not by flow_id.
func (f deploymentFixture) openRequesting(t *testing.T, origin, release string) (*http.Response, []byte, []domain.FlowRequestedReleaseNotServedPayload) {
	t.Helper()
	before := len(requestedReleaseNotServed(t, f))
	resp, body := openRequestingFlow(t, f.project, origin, release)
	after := requestedReleaseNotServed(t, f)
	return resp, body, after[:len(after)-before]
}

// buildKeeping builds a release from a bundle whose branding says version
// and whose release retention settings keep keep earlier deployments.
func (f deploymentFixture) buildKeeping(t *testing.T, version string, keep int) api.ReleaseID {
	t.Helper()
	resp, err := f.client.BuildRelease(t.Context(), &api.BuildReleaseRequest{
		Bundle: api.ConfigurationBundle{
			FlowDefinitions: []api.FlowDefinition{newFlowDefinitionFixture("requested-login", "human-user")},
			Branding: api.NewOptBranding(api.Branding{
				Layout:         api.NewOptBrandingLayout(api.BrandingLayoutCentered),
				LiquidTemplate: api.NewOptString(`<zl-page-shell>v` + version + ` {% mandatory_gates %}</zl-page-shell>`),
			}),
			ReleaseRetention: api.NewOptReleaseRetentionSettings(api.ReleaseRetentionSettings{Keep: api.NewOptInt(keep)}),
		},
	}, api.BuildReleaseParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	require.IsType(t, &api.BuildReleaseCreated{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.BuildReleaseCreated).ID
}

// openRequestingFlow starts a login flow from origin, requesting release unless
// it is empty. Sent raw: the generated client cannot leave Origin out.
func openRequestingFlow(t *testing.T, projectID, origin, release string) (*http.Response, []byte) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"project_id": projectID, "purpose": "login"})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.APIBaseURL(t)+"/flows", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if release != "" {
		req.Header.Set("X-Zitadel-Release", release)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, respBody
}

func flowIDOf(t *testing.T, body []byte) string {
	t.Helper()
	var flow api.FlowResponse
	require.NoError(t, flow.UnmarshalJSON(body), string(body))
	return flow.ID
}

// requestedReleaseNotServed is the payloads of the project's
// flow.requested_release_not_served events,
// newest first.
func requestedReleaseNotServed(t *testing.T, f deploymentFixture) []domain.FlowRequestedReleaseNotServedPayload {
	t.Helper()
	listed, err := f.client.ListEvents(t.Context(), api.ListEventsParams{
		ProjectID: api.ProjectID(f.project),
		EventType: []string{string(domain.EventTypeFlowRequestedReleaseNotServed)},
	})
	require.NoError(t, err)
	page, ok := listed.(*api.ListEventsResponse)
	require.True(t, ok, helpers.MustMarshal(t, listed))
	var payloads []domain.FlowRequestedReleaseNotServedPayload
	for _, event := range page.Events {
		raw, err := event.MarshalJSON()
		require.NoError(t, err)
		var envelope struct {
			EntityType string                                      `json:"entity_type"`
			Payload    domain.FlowRequestedReleaseNotServedPayload `json:"payload"`
		}
		require.NoError(t, json.Unmarshal(raw, &envelope))
		assert.Equal(t, "auth_attempt", envelope.EntityType)
		payloads = append(payloads, envelope.Payload)
	}
	return payloads
}
