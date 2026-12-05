//go:build sqlite_integration

package platform

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/secrets"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dbtest"
)

// consoleOrigin is where the console runs in these tests.
const consoleOrigin = "https://console.example.com"

// testBuild is when the server in these tests was built.
var testBuild = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

// TestEnsureDeployedSQLiteServesTheServersBundle runs the start-up bootstrap
// against real services: the release the server's bundle builds into carries
// the platform user schema and the default login flows, it is live on the
// console origin, and a restart that changes nothing deploys nothing.
func TestEnsureDeployedSQLiteServesTheServersBundle(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))

	deploy := func() {
		t.Helper()
		require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{}, projects, releases, deployments))
	}
	served := func() []domain.OriginDeployment {
		t.Helper()
		read, err := pool.Statements().GetNewestPerOrigin(ctx, domain.PlatformProjectID, []string{consoleOrigin})
		require.NoError(t, err)
		return read
	}

	deploy()
	first := served()
	require.Len(t, first, 1, "the console origin is served")
	deploy()
	assert.Equal(t, first, served(), "a restart that changes nothing deploys nothing")

	release, err := releases.Get(ctx, domain.PlatformProjectID, first[0].ReleaseID)
	require.NoError(t, err)
	kinds := map[domain.ReleasePointerKind]int{}
	schemaID := ""
	for _, pointer := range release.Pointers {
		kinds[pointer.Kind]++
		if pointer.Kind == domain.ReleasePointerKindSchema {
			schemaID = pointer.RevisionID
		}
	}
	assert.Equal(t, 1, kinds[domain.ReleasePointerKindSchema], "the platform user schema")
	assert.Positive(t, kinds[domain.ReleasePointerKindFlowDefinition], "the default login flows")
	assert.Equal(t, 2, kinds[domain.ReleasePointerKindPolicy], "the recommended password policy and the default sign-up policy")

	// The project starts empty: everything it serves came with the release.
	flows, err := pool.Statements().ListFlowDefinitions(
		service.WithAuthzListUnrestricted(ctx),
		&database.ListOptions[domain.FlowDefinitionField]{
			Filter: database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), domain.PlatformProjectID),
		}, service.FlowDefinitionQueryOptions{})
	require.NoError(t, err)
	assert.Len(t, flows.Items, kinds[domain.ReleasePointerKindFlowDefinition])

	// Stored under an id the build minted, as for any project's schema, and the
	// platform variant, not the default (its shape is pinned in
	// platform_schema_test.go).
	assert.True(t, strings.HasPrefix(schemaID, "sch_"), schemaID)
	userSchema, err := pool.Statements().GetJSONSchemaByID(ctx, domain.PlatformProjectID, schemaID)
	require.NoError(t, err)
	assert.Equal(t, []string{schemas.PlatformDisplayNameProperty}, domain.DesignatedDisplay(userSchema.Schema))
}

// A server started with oauth.enabled deploys the platform issuer's OAuth
// settings with the login flows, and a restart keeps both.
func TestEnsureDeployedSQLiteKeepsOAuthAcrossRestarts(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))

	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{Enabled: true}, projects, releases, deployments))
	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{Enabled: true}, projects, releases, deployments))

	served, err := pool.Statements().GetNewestPerOrigin(ctx, domain.PlatformProjectID, []string{consoleOrigin})
	require.NoError(t, err)
	require.Len(t, served, 1)
	release, err := releases.Get(ctx, domain.PlatformProjectID, served[0].ReleaseID)
	require.NoError(t, err)
	require.Len(t, release.Pins(domain.ReleasePointerKindOauth), 1, "the OAuth settings are pinned")
	assert.NotEmpty(t, release.Pins(domain.ReleasePointerKindFlowDefinition), "the login flows stay")
}

// A server started with oauth.trusted_assertion_issuers deploys one identity
// assertion connection per issuer, pinned by the platform release; a restart
// with other teams revises it, and one that names no issuer takes it away.
func TestEnsureDeployedSQLiteDeploysTheAssertionConnections(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))
	teams := service.NewTeamService(pool)
	staff, err := teams.Create(ctx, service.CreateTeamInput{ProjectID: domain.PlatformProjectID, Name: "Staff"})
	require.NoError(t, err)
	support, err := teams.Create(ctx, service.CreateTeamInput{ProjectID: domain.PlatformProjectID, Name: "Support"})
	require.NoError(t, err)

	const issuer = "https://assertions.example/issuers/org-1"
	connections := func(teamIDs ...string) []idp.AssertionConnection {
		t.Helper()
		oauth := OAuth{Enabled: true}
		if len(teamIDs) > 0 {
			oauth.AssertionIssuers = []AssertionIssuer{{Issuer: issuer, TeamIDs: teamIDs}}
		}
		require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, oauth, projects, releases, deployments))
		served, err := pool.Statements().GetNewestPerOrigin(ctx, domain.PlatformProjectID, []string{consoleOrigin})
		require.NoError(t, err)
		require.Len(t, served, 1)
		release, err := releases.Get(ctx, domain.PlatformProjectID, served[0].ReleaseID)
		require.NoError(t, err)
		assert.NotEmpty(t, release.Pins(domain.ReleasePointerKindFlowDefinition), "the login flows stay")
		var pinned []idp.AssertionConnection
		for _, pin := range release.Pins(domain.ReleasePointerKindIDP) {
			revision, err := pool.Statements().GetIDPConnectionRevision(ctx, domain.PlatformProjectID, pin.RevisionID)
			require.NoError(t, err)
			connection, err := idp.ParseAssertionConnection(revision.RevisionID, revision.Document)
			require.NoError(t, err)
			pinned = append(pinned, connection)
		}
		return pinned
	}

	first := connections(staff.ID)
	require.Len(t, first, 1)
	assert.Equal(t, issuer, first[0].Issuer)
	assert.Equal(t, []string{staff.ID}, first[0].TeamIDs)
	assert.Equal(t, first, connections(staff.ID), "a restart that changes nothing keeps the revision")

	second := connections(staff.ID, support.ID)
	require.Len(t, second, 1)
	assert.Equal(t, first[0].Slug, second[0].Slug, "the same connection")
	assert.NotEqual(t, first[0].RevisionID, second[0].RevisionID, "at a new revision")
	assert.Equal(t, []string{staff.ID, support.ID}, second[0].TeamIDs)

	assert.Empty(t, connections(), "no issuer named: the release pins no connection")
}

// A team the setting names may be gone. The platform project is deployed all
// the same, without the connections, so the console still signs people in
// and no assertion is accepted.
func TestEnsureDeployedSQLiteLeavesOutConnectionsOfMissingTeams(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))

	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{
		Enabled:          true,
		AssertionIssuers: []AssertionIssuer{{Issuer: "https://assertions.example/issuers/org-1", TeamIDs: []string{"team_gone"}}},
	}, projects, releases, deployments))

	served, err := pool.Statements().GetNewestPerOrigin(ctx, domain.PlatformProjectID, []string{consoleOrigin})
	require.NoError(t, err)
	require.Len(t, served, 1, "the console origin is served")
	release, err := releases.Get(ctx, domain.PlatformProjectID, served[0].ReleaseID)
	require.NoError(t, err)
	assert.Empty(t, release.Pins(domain.ReleasePointerKindIDP))
	assert.Len(t, release.Pins(domain.ReleasePointerKindOauth), 1, "the OAuth settings are pinned")
	assert.NotEmpty(t, release.Pins(domain.ReleasePointerKindFlowDefinition))
}

// A server started with oauth.client_document_hosts deploys the platform
// project's client admission policy, a restart with other hosts deploys
// those, and one that names none takes the policy away.
func TestEnsureDeployedSQLiteDeploysTheClientAdmissionPolicy(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))

	// admitted reads the hosts the live release's policy names, nil when it
	// pins no client admission policy.
	admitted := func() []any {
		t.Helper()
		served, err := pool.Statements().GetNewestPerOrigin(ctx, domain.PlatformProjectID, []string{consoleOrigin})
		require.NoError(t, err)
		require.Len(t, served, 1)
		release, err := releases.Get(ctx, domain.PlatformProjectID, served[0].ReleaseID)
		require.NoError(t, err)
		pin, ok := release.Pins(domain.ReleasePointerKindPolicy)[service.OperationClientAdmit]
		if !ok {
			return nil
		}
		revision, err := pool.Statements().GetPolicyRevision(ctx, domain.PlatformProjectID, pin.RevisionID)
		require.NoError(t, err)
		var config map[string][]any
		require.NoError(t, json.Unmarshal(revision.Config, &config))
		return config["document_hosts"]
	}
	deploy := func(hosts ...string) {
		t.Helper()
		require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin,
			OAuth{Enabled: true, ClientDocumentHosts: hosts}, projects, releases, deployments))
	}

	deploy("claude.ai", "chatgpt.com")
	assert.Equal(t, []any{"claude.ai", "chatgpt.com"}, admitted())
	deploy("claude.ai", "chatgpt.com")
	assert.Equal(t, []any{"claude.ai", "chatgpt.com"}, admitted(), "a restart keeps it")

	deploy("claude.ai")
	assert.Equal(t, []any{"claude.ai"}, admitted(), "a restart with other hosts deploys those")

	deploy()
	assert.Nil(t, admitted(), "no host named: the policy is gone, and a document from any host is admitted")

	// A host no policy takes fails the release build, so the start stops.
	require.Error(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin,
		OAuth{Enabled: true, ClientDocumentHosts: []string{"https://claude.ai"}}, projects, releases, deployments))
}

// A server built before the one that made the live deployment leaves the
// project alone, even when it was started with another public base.
func TestEnsureDeployedSQLiteOlderBuildLeavesTheProjectAlone(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))
	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{}, projects, releases, deployments))

	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild.Add(-time.Hour), "https://old.example.com", OAuth{}, projects, releases, deployments))

	project, err := projects.Get(ctx, domain.PlatformProjectID, service.ProjectQueryOptions{})
	require.NoError(t, err)
	assert.Equal(t, []domain.Origin{{Pattern: consoleOrigin, Kind: domain.OriginKindPrimary}}, project.Origins)
}

// Content someone revoked builds back to that release, which cannot be
// deployed. The server starts all the same, and what serves keeps serving.
func TestEnsureDeployedSQLiteStartsWhenItsContentIsRevoked(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))
	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{}, projects, releases, deployments))

	read, err := pool.Statements().GetNewestPerOrigin(ctx, domain.PlatformProjectID, []string{consoleOrigin})
	require.NoError(t, err)
	revoked, err := releases.Get(ctx, domain.PlatformProjectID, read[0].ReleaseID)
	require.NoError(t, err)
	var withoutPolicy []service.CreateReleasePointer
	for _, pointer := range revoked.Pointers {
		if pointer.Kind != domain.ReleasePointerKindPolicy {
			withoutPolicy = append(withoutPolicy, service.CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID})
		}
	}
	other, err := releases.Create(ctx, service.CreateReleaseInput{ProjectID: domain.PlatformProjectID, Pointers: withoutPolicy})
	require.NoError(t, err)
	_, err = deployments.Deploy(ctx, service.DeployInput{
		ProjectID: domain.PlatformProjectID,
		ReleaseID: other.Release.ID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
	_, err = releases.Revoke(ctx, domain.PlatformProjectID, revoked.ID)
	require.NoError(t, err)

	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{}, projects, releases, deployments))
}

// Every start leaves public_base's origin the one primary origin, so a public
// base the deployment has left is no longer admitted. Preview origins stay.
func TestEnsureDeployedSQLiteOwnsThePrimaryOrigins(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))

	const preview = "https://*-console.example.com"
	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, "https://old.example.com", OAuth{}, projects, releases, deployments))
	_, err = projects.AddOrigin(ctx, domain.PlatformProjectID, domain.Origin{Pattern: preview, Kind: domain.OriginKindPreview})
	require.NoError(t, err)

	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{}, projects, releases, deployments))

	project, err := projects.Get(ctx, domain.PlatformProjectID, service.ProjectQueryOptions{})
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.Origin{
		{Pattern: consoleOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: preview, Kind: domain.OriginKindPreview},
	}, project.Origins)
}

// conflictOnce is a release service whose first build loses the race another
// replica won, the way a concurrent start does.
type conflictOnce struct {
	service.ReleaseService
	lost bool
}

func (s *conflictOnce) Build(ctx context.Context, input service.BuildReleaseInput) (*service.CreateReleaseOutput, error) {
	if !s.lost {
		s.lost = true
		return nil, domain.ErrPolicyRevisionConflict()
	}
	return s.ReleaseService.Build(ctx, input)
}

// A replica that loses the race to store the revisions still starts: its second
// build finds what the winner stored.
func TestEnsureDeployedSQLiteRetriesALostBuild(t *testing.T) {
	ctx := t.Context()
	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	projects, keys := newTestProjects(t, pool)
	releases, deployments := newTestReleases(t, pool, keys)
	require.NoError(t, Ensure(ctx, projects, pool, true))

	losing := &conflictOnce{ReleaseService: releases}
	require.NoError(t, EnsureDeployed(ctx, testSchemaBase, testBuild, consoleOrigin, OAuth{}, projects, losing, deployments))
	assert.True(t, losing.lost)
}

// newTestReleases wires the release and deployment services the way the
// server does, over the given pool.
func newTestReleases(t *testing.T, pool *service.DB, keys service.KeyService) (service.ReleaseService, *service.DeploymentService) {
	t.Helper()
	base, err := url.Parse(testSchemaBase)
	require.NoError(t, err)
	cache, err := lru.New2Q[string, *jsonschema.Schema](64)
	require.NoError(t, err)
	validator, err := domain.NewSchemaValidator(testSchemaBase)
	require.NoError(t, err)
	bases := domain.BuiltinSchemaBasesFor(testSchemaBase)
	engine, err := policy.New()
	require.NoError(t, err)

	schemaService := service.NewSchemaService(pool, domain.NewJSONSchemaResolver(cache, 10, 0, nil, base), validator, bases)
	releases := service.NewReleaseService(
		pool,
		schemaService,
		service.NewFlowDefinitionService(pool, validator, nil, bases),
		service.NewBrandingService(pool),
		service.NewIDPConnectionService(pool, validator),
		service.NewApplicationService(pool, validator, secrets.NewRandomSecretGenerator(), service.NewVariableService(pool, keys), keys),
		service.NewPolicyService(pool, engine),
		service.NewOAuthSettingsService(pool),
		bases,
	)
	return releases, service.NewDeploymentService(pool, service.NewVariableService(pool, keys))
}
