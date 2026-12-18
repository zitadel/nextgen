//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// configurationFixture is a project with one primary origin and a client that
// holds its secret.
type configurationFixture struct {
	project *domain.Project
	client  *helpers.ApiClient
}

func newConfigurationFixture(t *testing.T, origins ...domain.Origin) configurationFixture {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), origins, false)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	return configurationFixture{project: project, client: client}
}

func primaryOriginFixture() domain.Origin {
	return domain.Origin{Pattern: primaryOriginForTests, Kind: domain.OriginKindPrimary}
}

func brandingBundle(template string) api.ConfigurationBundle {
	return api.ConfigurationBundle{
		Branding: api.NewOptBranding(api.Branding{
			Layout:         api.NewOptBrandingLayout(api.BrandingLayoutCentered),
			LiquidTemplate: api.NewOptString(template),
		}),
	}
}

func (f configurationFixture) set(t *testing.T, req *api.ApplyRequest) api.PublishConfigurationRes {
	t.Helper()
	resp, err := f.client.PublishConfiguration(t.Context(), req, api.PublishConfigurationParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	return resp
}

func (f configurationFixture) applied(t *testing.T, req *api.ApplyRequest) *api.ApplyResponse {
	t.Helper()
	resp := f.set(t, req)
	require.IsType(t, &api.ApplyResponse{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.ApplyResponse)
}

func (f configurationFixture) get(t *testing.T) *api.Configuration {
	t.Helper()
	resp, err := f.client.GetConfiguration(t.Context(), api.GetConfigurationParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.Configuration{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.Configuration)
}

func (f configurationFixture) releaseCount(t *testing.T) int {
	t.Helper()
	listed, err := harness.EnsureReleaseService(t).List(service.WithAuthzListUnrestricted(t.Context()), service.ListReleasesInput{ProjectID: f.project.ID, Limit: 100})
	require.NoError(t, err)
	return len(listed.Items)
}

const (
	configurationTemplate      = `<zl-page-shell>{% mandatory_gates %}</zl-page-shell>`
	configurationTemplateOther = `<zl-page-shell><h1>Welcome</h1>{% mandatory_gates %}</zl-page-shell>`
)

// TestApplyConfiguration saves a bundle in one call: the project serves it
// when the call answers, the same bundle again changes nothing, and a dry run
// writes nothing.
func TestApplyConfiguration(t *testing.T) {
	t.Parallel()

	fixture := newConfigurationFixture(t, primaryOriginFixture())

	empty := fixture.get(t)
	assert.True(t, empty.Version.Null, helpers.MustMarshal(t, empty))
	assert.True(t, empty.AppliedAt.Null)
	assert.True(t, empty.Message.Null)
	assert.True(t, empty.GitSha.Null)
	assert.False(t, empty.GitDirty)
	assert.Empty(t, empty.Resources)
	assert.Empty(t, empty.Origins, "nothing is served anywhere yet")

	dry := fixture.applied(t, &api.ApplyRequest{
		Bundle: brandingBundle(configurationTemplate),
		DryRun: api.NewOptBool(true),
	})
	assert.False(t, dry.Live)
	assert.True(t, dry.Changed)
	assert.Equal(t, []api.ConfigurationChange{
		{Kind: api.ReleasePointerKindBranding, Handle: "default", Change: api.ConfigurationChangeChangeAdded},
	}, dry.Changes)
	assert.Empty(t, dry.Version, "nothing is live yet")
	assert.Equal(t, []api.Origin{primaryOriginForTests}, dry.Origins, "a dry run names where the bundle would be served")
	assert.True(t, fixture.get(t).Version.Null, "a dry run makes nothing live")
	assert.Zero(t, fixture.releaseCount(t), "a dry run writes no release")

	first := fixture.applied(t, &api.ApplyRequest{
		Bundle:   brandingBundle(configurationTemplate),
		Message:  api.NewOptString("first apply"),
		GitSha:   api.NewOptString("4a5b6c7d8e9f0a1b2c3d4e5f60718293a4b5c6d7"),
		GitDirty: api.NewOptBool(true),
	})
	assert.True(t, first.Live)
	assert.True(t, first.Changed)
	assert.NotEmpty(t, first.Version)
	assert.Equal(t, []api.Origin{primaryOriginForTests}, first.Origins)
	assert.Equal(t, dry.Changes, first.Changes)

	live := fixture.get(t)
	assert.Equal(t, first.Version, live.Version.Value)
	assert.False(t, live.AppliedAt.Null)
	assert.Equal(t, "first apply", live.Message.Value)
	assert.Equal(t, "4a5b6c7d8e9f0a1b2c3d4e5f60718293a4b5c6d7", live.GitSha.Value, "the files came from a repository")
	assert.True(t, live.GitDirty, "the files differ from that commit")
	require.Len(t, live.Resources, 1)
	assert.Equal(t, api.ReleasePointerKindBranding, live.Resources[0].Kind)
	assert.Equal(t, "default", live.Resources[0].Handle)
	assert.Equal(t, []api.Origin{primaryOriginForTests}, live.Origins, "the origins the save reached serve it")

	again := fixture.applied(t, &api.ApplyRequest{
		Bundle:  brandingBundle(configurationTemplate),
		Message: api.NewOptString("the same again"),
	})
	assert.False(t, again.Changed)
	assert.Equal(t, first.Version, again.Version)
	assert.Empty(t, again.Changes)
	assert.Equal(t, "first apply", fixture.get(t).Message.Value, "an unchanged save records nothing")
	assert.Equal(t, 1, fixture.releaseCount(t))

	dryAgain := fixture.applied(t, &api.ApplyRequest{
		Bundle: brandingBundle(configurationTemplate),
		DryRun: api.NewOptBool(true),
	})
	assert.False(t, dryAgain.Changed)
	assert.Equal(t, first.Version, dryAgain.Version, "a dry run answers the live version")

	second := fixture.applied(t, &api.ApplyRequest{
		Bundle:          brandingBundle(configurationTemplateOther),
		ExpectedVersion: api.NewOptString(first.Version),
	})
	assert.True(t, second.Changed)
	assert.NotEqual(t, first.Version, second.Version)
	assert.Equal(t, []api.ConfigurationChange{
		{Kind: api.ReleasePointerKindBranding, Handle: "default", Change: api.ConfigurationChangeChangeChanged},
	}, second.Changes)
	assert.Equal(t, second.Version, fixture.get(t).Version.Value)
}

// TestGetConfigurationDescribesTheLiveSave reads the commit and message of
// the save that made the configuration live, and lists only the origins the
// project still has.
func TestGetConfigurationDescribesTheLiveSave(t *testing.T) {
	t.Parallel()

	const second = "https://second.acme.test"
	fixture := newConfigurationFixture(t, primaryOriginFixture(), domain.Origin{Pattern: second, Kind: domain.OriginKindPrimary})
	apply := func(t *testing.T, template, sha string, dirty bool, message string) *api.ApplyResponse {
		t.Helper()
		return fixture.applied(t, &api.ApplyRequest{
			Bundle:   brandingBundle(template),
			Message:  api.NewOptString(message),
			GitSha:   api.NewOptString(sha),
			GitDirty: api.NewOptBool(dirty),
			Force:    api.NewOptBool(true),
		})
	}
	const (
		dirtySHA  = "1111111111111111111111111111111111111111"
		cleanSHA  = "2222222222222222222222222222222222222222"
		laterSHA  = "3333333333333333333333333333333333333333"
		changeSHA = "4444444444444444444444444444444444444444"
		revertSHA = "5555555555555555555555555555555555555555"
	)

	first := apply(t, configurationTemplate, dirtySHA, true, "from a dirty tree")
	require.True(t, first.Changed)
	assert.True(t, fixture.get(t).GitDirty)

	committed := apply(t, configurationTemplate, cleanSHA, false, "committed")
	assert.True(t, committed.Changed, "a committed tree replaces the record of a dirty one")
	assert.Empty(t, committed.Changes, "the configuration is the same")
	live := fixture.get(t)
	assert.Equal(t, cleanSHA, live.GitSha.Value)
	assert.False(t, live.GitDirty)
	assert.Equal(t, "committed", live.Message.Value)

	later := apply(t, configurationTemplate, laterSHA, false, "a later commit, same files")
	assert.False(t, later.Changed, "a later clean commit of the same files records nothing")
	assert.Equal(t, cleanSHA, fixture.get(t).GitSha.Value)

	require.True(t, apply(t, configurationTemplateOther, changeSHA, false, "change").Changed)

	reverted := apply(t, configurationTemplate, revertSHA, false, "revert the change")
	assert.True(t, reverted.Changed)
	live = fixture.get(t)
	assert.Equal(t, first.Resources, reverted.Resources, "the earlier files serve the earlier resources")
	assert.Equal(t, revertSHA, live.GitSha.Value, "the revert is the save that made it live")
	assert.Equal(t, "revert the change", live.Message.Value)
	assert.Equal(t, []api.Origin{primaryOriginForTests, second}, live.Origins)

	require.NoError(t, harness.EnsureProjectService(t).RemoveOrigin(t.Context(), fixture.project.ID, second))
	assert.Equal(t, []api.Origin{primaryOriginForTests}, fixture.get(t).Origins, "a removed origin serves nothing")
}

// TestApplyConfigurationExpectedVersion refuses a save when the project
// serves another version than the caller expects.
func TestApplyConfigurationExpectedVersion(t *testing.T) {
	t.Parallel()

	fixture := newConfigurationFixture(t, primaryOriginFixture())

	refused := fixture.set(t, &api.ApplyRequest{
		Bundle:          brandingBundle(configurationTemplate),
		ExpectedVersion: api.NewOptString("dep_other"),
	})
	require.IsType(t, &api.PublishConfigurationConflict{}, refused, helpers.MustMarshal(t, refused))
	assert.Equal(t, api.IntegrityVersionConflictPublishConfigurationConflict, refused.(*api.PublishConfigurationConflict).Type)
	assert.True(t, fixture.get(t).Version.Null)
	assert.Zero(t, fixture.releaseCount(t), "a refused save writes no release")

	first := fixture.applied(t, &api.ApplyRequest{Bundle: brandingBundle(configurationTemplate)})
	assert.True(t, first.Changed)

	for _, dryRun := range []bool{false, true} {
		refused := fixture.set(t, &api.ApplyRequest{
			Bundle:          brandingBundle(configurationTemplateOther),
			ExpectedVersion: api.NewOptString("dep_other"),
			DryRun:          api.NewOptBool(dryRun),
		})
		require.IsType(t, &api.PublishConfigurationConflict{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.IntegrityVersionConflictPublishConfigurationConflict, refused.(*api.PublishConfigurationConflict).Type)
	}
	assert.Equal(t, first.Version, fixture.get(t).Version.Value)
}

// TestApplyConfigurationRefusals leaves the project serving what it served
// when a bundle cannot be saved.
func TestApplyConfigurationRefusals(t *testing.T) {
	t.Parallel()

	t.Run("a bundle resource that fails validation", func(t *testing.T) {
		fixture := newConfigurationFixture(t, primaryOriginFixture())
		first := fixture.applied(t, &api.ApplyRequest{Bundle: brandingBundle(configurationTemplate)})

		bundle := brandingBundle(configurationTemplateOther)
		bundle.FlowDefinitions = []api.FlowDefinition{newFlowDefinitionFixture("orphan-login", "no-such-schema")}
		failures := refusedFailures(t, fixture.set(t, &api.ApplyRequest{Bundle: bundle}))
		require.Len(t, failures, 1, "%+v", failures)
		assert.Equal(t, "flow_definition/orphan-login", failures[0].Resource)

		assert.Equal(t, first.Version, fixture.get(t).Version.Value)
		assert.Equal(t, 1, fixture.releaseCount(t))
	})

	t.Run("a project with no primary origin", func(t *testing.T) {
		fixture := newConfigurationFixture(t)
		refused := fixture.set(t, &api.ApplyRequest{Bundle: brandingBundle(configurationTemplate)})
		require.IsType(t, &api.PublishConfigurationBadRequest{}, refused, helpers.MustMarshal(t, refused))
		assert.Equal(t, api.DepInvalidPublishConfigurationBadRequest, refused.(*api.PublishConfigurationBadRequest).Type)
		assert.Zero(t, fixture.releaseCount(t), "the release is rolled back with the deployment")
	})

	t.Run("a variable the project holds no value for", func(t *testing.T) {
		fixture := newConfigurationFixture(t, primaryOriginFixture())
		connection := helpers.OIDCConnection("google")
		oidc := connection.Oidc.Value
		oidc.ClientID = "${{ ZEBRA }}"
		oidc.ClientSecret = "${{ GONE }}"
		connection.Oidc = api.NewOptConnectionOidc(oidc)
		bundle := brandingBundle(configurationTemplate)
		bundle.Connections = []api.Connection{connection}

		failures := refusedFailures(t, fixture.set(t, &api.ApplyRequest{Bundle: bundle}))
		require.Len(t, failures, 1, "%+v", failures)
		assert.Contains(t, failures[0].Message, "GONE, ZEBRA")
		assert.True(t, fixture.get(t).Version.Null)
		assert.Zero(t, fixture.releaseCount(t))
	})

	t.Run("a credential that may save branding alone but not apply", func(t *testing.T) {
		fixture := newConfigurationFixture(t, primaryOriginFixture())
		denied, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetScopedTokenOnApiClient(t, denied, fixture.project, "branding.write")
		resp, err := denied.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: brandingBundle(configurationTemplate),
		}, api.PublishConfigurationParams{ProjectID: api.ProjectID(fixture.project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.PublishConfigurationForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.True(t, fixture.get(t).Version.Null)
	})
}

// refusedFailures reads what an apply refused with integrity.would_break
// names.
func refusedFailures(t *testing.T, resp api.PublishConfigurationRes) []domain.IntegrityFailure {
	t.Helper()
	refused, ok := resp.(*api.PublishConfigurationUnprocessableEntity)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	wouldBreak, ok := refused.GetIntegrityWouldBreak()
	require.True(t, ok, helpers.MustMarshal(t, resp))
	var details domain.IntegrityRefusalDetails
	require.NoError(t, json.Unmarshal(wouldBreak.Details.Value["details"], &details), helpers.MustMarshal(t, resp))
	return details.Failures
}
