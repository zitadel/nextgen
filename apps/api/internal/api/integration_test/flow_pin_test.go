//go:build postgres_integration || spanner_integration || sqlite_integration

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

// TestFlowPinsRelease pins releases on one project deployed with keep 0, 2, 0
// and 2; the subtests run in order.
func TestFlowPinsRelease(t *testing.T) {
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

	t.Run("each deploy keeps the pin list its release sets", func(t *testing.T) {
		for i, want := range [][]string{nil, {deployments[0]}, nil, {deployments[2]}} {
			got, err := fixture.client.GetDeployment(t.Context(), api.GetDeploymentParams{
				ProjectID: api.ProjectID(fixture.project), DeploymentID: api.DeploymentID(deployments[i]),
			})
			require.NoError(t, err)
			require.IsType(t, &api.Deployment{}, got, helpers.MustMarshal(t, got))
			pinList := got.(*api.Deployment).PinList
			if want == nil {
				assert.Empty(t, pinList, "deployment %d", i+1)
				continue
			}
			require.Len(t, pinList, 2, "both primary origins keep a list")
			for _, target := range pinList {
				require.Len(t, target.Deployments, 1)
				assert.Equal(t, want[0], string(target.Deployments[0].DeploymentID))
				assert.Equal(t, releases[i-1], string(target.Deployments[0].ReleaseID))
			}
		}
	})

	t.Run("a pin on the list is served, and the flow stays on it", func(t *testing.T) {
		resp, body, events := fixture.openPinned(t, appOrigin, releases[2])
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, releases[2], resp.Header.Get("X-Zitadel-Release"))
		assert.Empty(t, events)

		step, err := fixture.client.GetFlowStep(t.Context(), api.GetFlowStepParams{FlowID: flowIDOf(t, body), Zflow: flowCookie(t, resp)})
		require.NoError(t, err)
		require.IsType(t, &api.FlowResponseHeaders{}, step, helpers.MustMarshal(t, step))
		assert.Equal(t, releases[2], step.(*api.FlowResponseHeaders).XZitadelRelease)
	})

	t.Run("the newest deployment's own release is served without an event", func(t *testing.T) {
		resp, body, events := fixture.openPinned(t, appOrigin, releases[3])
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, releases[3], resp.Header.Get("X-Zitadel-Release"))
		assert.Empty(t, events)
	})

	t.Run("a pin the newest deployment does not list is served the newest, with an event", func(t *testing.T) {
		for name, tc := range map[string]struct{ origin, pin string }{
			"a release cut by keep 0": {appOrigin, releases[0]},
			"not a release id":        {appOrigin, "main"},
			"no origin":               {"", releases[2]},
		} {
			resp, body, events := fixture.openPinned(t, tc.origin, tc.pin)
			require.Equal(t, http.StatusCreated, resp.StatusCode, "%s: %s", name, body)
			assert.Equal(t, releases[3], resp.Header.Get("X-Zitadel-Release"), name)
			assert.Equal(t, []domain.FlowPinNotServedPayload{{RequestedRelease: tc.pin, ServedReleaseID: releases[3]}}, events, name)
		}
	})

	t.Run("no pin is served the newest without an event", func(t *testing.T) {
		resp, body, events := fixture.openPinned(t, appOrigin, "")
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, releases[3], resp.Header.Get("X-Zitadel-Release"))
		assert.Empty(t, events)
	})

	t.Run("a revoked listed release is served the newest", func(t *testing.T) {
		revoked, err := fixture.client.RevokeRelease(t.Context(), api.RevokeReleaseParams{
			ProjectID: api.ProjectID(fixture.project), ReleaseID: api.ReleaseID(releases[2]),
		})
		require.NoError(t, err)
		require.IsType(t, &api.Release{}, revoked, helpers.MustMarshal(t, revoked))

		resp, body, events := fixture.openPinned(t, appOrigin, releases[2])
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, releases[3], resp.Header.Get("X-Zitadel-Release"))
		assert.Equal(t, []domain.FlowPinNotServedPayload{{RequestedRelease: releases[2], ServedReleaseID: releases[3]}}, events)
	})

	t.Run("a release keeping 0 cuts the list for good", func(t *testing.T) {
		cut := fixture.deploy(t, fixture.buildKeeping(t, "5", 0))
		require.IsType(t, &api.CreateDeploymentCreated{}, cut, helpers.MustMarshal(t, cut))
		assert.Empty(t, cut.(*api.CreateDeploymentCreated).PinList)

		resp, body, events := fixture.openPinned(t, appOrigin, releases[3])
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
		assert.Equal(t, string(cut.(*api.CreateDeploymentCreated).ReleaseID), resp.Header.Get("X-Zitadel-Release"))
		assert.Len(t, events, 1)
	})
}

// openPinned opens a pinned flow and returns the flow.pin_not_served
// payloads it added to the project's events. The harness binds no request
// to a flow, so the events are told apart by count, not by flow_id.
func (f deploymentFixture) openPinned(t *testing.T, origin, release string) (*http.Response, []byte, []domain.FlowPinNotServedPayload) {
	t.Helper()
	before := len(pinNotServed(t, f))
	resp, body := openPinnedFlow(t, f.project, origin, release)
	after := pinNotServed(t, f)
	return resp, body, after[:len(after)-before]
}

// buildKeeping builds a release from a bundle whose branding says version
// and whose pinning settings keep keep earlier deployments.
func (f deploymentFixture) buildKeeping(t *testing.T, version string, keep int) api.ReleaseID {
	t.Helper()
	resp, err := f.client.BuildRelease(t.Context(), &api.BuildReleaseRequest{
		Bundle: api.ConfigurationBundle{
			FlowDefinitions: []api.FlowDefinition{newFlowDefinitionFixture("pin-login", "human-user")},
			Branding: api.NewOptBranding(api.Branding{
				Layout:         api.NewOptBrandingLayout(api.BrandingLayoutCentered),
				LiquidTemplate: api.NewOptString(`<zl-page-shell>v` + version + ` {% mandatory_gates %}</zl-page-shell>`),
			}),
			Pinning: api.NewOptPinningSettings(api.PinningSettings{Keep: api.NewOptInt(keep)}),
		},
	}, api.BuildReleaseParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	require.IsType(t, &api.BuildReleaseCreated{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.BuildReleaseCreated).ID
}

// openPinnedFlow starts a login flow from origin, pinning release unless it
// is empty. Sent raw: the generated client cannot leave Origin out.
func openPinnedFlow(t *testing.T, projectID, origin, release string) (*http.Response, []byte) {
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

// pinNotServed is the payloads of the project's flow.pin_not_served events,
// newest first.
func pinNotServed(t *testing.T, f deploymentFixture) []domain.FlowPinNotServedPayload {
	t.Helper()
	listed, err := f.client.ListEvents(t.Context(), api.ListEventsParams{
		ProjectID: api.ProjectID(f.project),
		EventType: []string{string(domain.EventTypeFlowPinNotServed)},
	})
	require.NoError(t, err)
	page, ok := listed.(*api.ListEventsResponse)
	require.True(t, ok, helpers.MustMarshal(t, listed))
	var payloads []domain.FlowPinNotServedPayload
	for _, event := range page.Events {
		raw, err := event.MarshalJSON()
		require.NoError(t, err)
		var envelope struct {
			EntityType string                         `json:"entity_type"`
			Payload    domain.FlowPinNotServedPayload `json:"payload"`
		}
		require.NoError(t, json.Unmarshal(raw, &envelope))
		assert.Equal(t, "auth_attempt", envelope.EntityType)
		payloads = append(payloads, envelope.Payload)
	}
	return payloads
}
