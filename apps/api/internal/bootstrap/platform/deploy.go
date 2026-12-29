package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"
	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	configdefaults "github.com/zitadel/nextgen/packages/config/defaults"
)

// maxBuildAttempts bounds how often a start builds the platform release.
const maxBuildAttempts = 3

// EnsureDeployed makes the console's sign-in work: it deploys the platform
// project to consoleOrigin, the project's one primary origin. The first time,
// the release is what `zitadel project create` writes for a new project, with a
// display name on the user schema. From then on the project's configuration is
// its admins' to change, as any project's is, and a start keeps the release
// that is live. A seeding that changes nothing deploys nothing.
func EnsureDeployed(
	ctx context.Context,
	builtinBase string,
	consoleOrigin string,
	projects service.ProjectService,
	releases service.ReleaseService,
	deployments *service.DeploymentService,
) error {
	ctx = service.WithAuthzListUnrestricted(ctx)
	list, err := deployments.List(ctx, service.ListDeploymentsInput{ProjectID: domain.PlatformProjectID, Live: true})
	if err != nil {
		return fmt.Errorf("read the platform deployment: %w", err)
	}
	deploy := service.DeployInput{
		ProjectID: domain.PlatformProjectID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
	}
	if live := primaryDeployment(list.Items); live != nil {
		deploy.ReleaseID, deploy.ExpectedDeploymentID = live.ReleaseID, &live.ID
	} else {
		bundle, err := platformBundle(builtinBase)
		if err != nil {
			return err
		}
		built, err := buildRelease(ctx, releases, bundle)
		if err != nil {
			return fmt.Errorf("build platform release: %w", err)
		}
		deploy.ReleaseID = built.Release.ID
	}

	// Last, and together: an origin with nothing deployed to it refuses sign-in.
	if err := ownPrimaryOrigin(ctx, projects, consoleOrigin); err != nil {
		return err
	}
	_, err = deployments.Deploy(ctx, deploy)
	if errors.Is(err, domain.ErrReleaseRevoked()) {
		// Content someone revoked builds back to that release. What serves now
		// keeps serving, which beats a server that cannot start.
		slog.Warn("platform bootstrap: this server's configuration is a revoked release", slog.String("release_id", deploy.ReleaseID))
		return nil
	}
	if errors.Is(err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{})) {
		// Another start deployed it, or an admin did just now.
		slog.Info("platform bootstrap: the platform project was deployed meanwhile")
		return nil
	}
	if err != nil {
		return fmt.Errorf("deploy platform release: %w", err)
	}
	return nil
}

// buildRelease builds bundle, retrying because replicas that start together race
// to store the same revisions: a loser's next build finds what the winner stored.
func buildRelease(ctx context.Context, releases service.ReleaseService, bundle service.BuildReleaseInput) (*service.CreateReleaseOutput, error) {
	for attempt := 1; ; attempt++ {
		built, err := releases.Build(ctx, bundle)
		if err == nil || attempt == maxBuildAttempts {
			return built, err
		}
	}
}

// primaryDeployment is the newest primary deployment among live, what the
// console is served; nil when there is none.
func primaryDeployment(live []*domain.Deployment) *domain.Deployment {
	for _, deployment := range live {
		if deployment.OriginKind == domain.DeploymentOriginKindPrimary {
			return deployment
		}
	}
	return nil
}

// ownPrimaryOrigin makes consoleOrigin the platform project's one primary
// origin: the console is served from the public base alone, and one the server
// has since left must not stay admitted. Preview origins are left alone.
func ownPrimaryOrigin(ctx context.Context, projects service.ProjectService, consoleOrigin string) error {
	if _, err := projects.AddOrigin(ctx, domain.PlatformProjectID, domain.Origin{Pattern: consoleOrigin, Kind: domain.OriginKindPrimary}); err != nil {
		return fmt.Errorf("add %s to the platform project: %w", consoleOrigin, err)
	}
	project, err := projects.Get(ctx, domain.PlatformProjectID, service.ProjectQueryOptions{})
	if err != nil {
		return fmt.Errorf("read platform project: %w", err)
	}
	for _, origin := range project.Origins {
		if origin.Kind != domain.OriginKindPrimary || origin.Pattern == consoleOrigin {
			continue
		}
		// Every start of a server with another public base would do this too:
		// one database has one public base.
		slog.Warn("platform bootstrap: removing an origin this server's public base replaced", slog.String("origin", origin.Pattern))
		if err := projects.RemoveOrigin(ctx, domain.PlatformProjectID, origin.Pattern); err != nil {
			return fmt.Errorf("remove %s from the platform project: %w", origin.Pattern, err)
		}
	}
	return nil
}

// platformBundle is what the platform project starts with, as a release bundle:
// the documents a `.zitadel/` directory would hold, so the build stores them
// under ids it mints, as for any project.
func platformBundle(builtinBase string) (service.BuildReleaseInput, error) {
	schema, err := schemas.PlatformHumanUserSchema(builtinBase)
	if err != nil {
		return service.BuildReleaseInput{}, fmt.Errorf("platform user schema: %w", err)
	}
	flows, err := flow_definitions.DefaultLoginFlowDefinitions(builtinBase, domain.PlatformProjectID)
	if err != nil {
		return service.BuildReleaseInput{}, fmt.Errorf("platform login flows: %w", err)
	}
	policies, err := platformPolicies()
	if err != nil {
		return service.BuildReleaseInput{}, err
	}
	bundle := service.BuildReleaseInput{
		ProjectID: domain.PlatformProjectID,
		Schemas:   []service.BuildSchema{{Document: schema}},
		Policies:  policies,
	}
	for i, flow := range flows {
		purposes := make(map[string]string, len(flow.Purposes))
		for purpose, entryStep := range flow.Purposes {
			purposes[purpose.String()] = entryStep
		}
		bundle.FlowDefinitions = append(bundle.FlowDefinitions, service.BuildFlowDefinition{
			Index: i,
			Request: service.FlowDefinitionRequest{
				Name:          flow.Name,
				SchemaVersion: "1.0.0",
				UserSchema:    flow.UserSchema,
				Purposes:      purposes,
				Audience:      flow.Audience,
				Steps:         flow.Steps,
			},
		})
	}
	return bundle, nil
}

// platformPolicies are the policies `zitadel project create` writes for a new project:
// the recommended password policy, and the free sign-up protection, which
// restates the guard (ADR 088 §5).
func platformPolicies() ([]service.BuildPolicy, error) {
	var out []service.BuildPolicy
	for _, def := range []struct {
		name string
		doc  []byte
	}{
		{"password policy", configdefaults.DefaultPasswordPolicy()},
		{"sign-up policy", configdefaults.DefaultUserCreatePolicy()},
	} {
		var policy struct {
			Name   string         `json:"policy"`
			Config map[string]any `json:"config"`
		}
		if err := json.Unmarshal(def.doc, &policy); err != nil {
			return nil, fmt.Errorf("platform %s: %w", def.name, err)
		}
		out = append(out, service.BuildPolicy{Name: policy.Name, Config: policy.Config})
	}
	return out, nil
}
