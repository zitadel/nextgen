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

// OAuth is what the server's oauth settings make of the platform project's
// release.
type OAuth struct {
	// Enabled is oauth.enabled: the release carries the platform issuer's
	// OAuth settings.
	Enabled bool
	// ClientDocumentHosts is oauth.client_document_hosts: when it names a
	// host, the release carries the policy that admits a client's metadata
	// document from those hosts only (ADR 082 §9).
	ClientDocumentHosts []string
}

// EnsureDeployed makes the console's sign-in work: it deploys the platform
// project to consoleOrigin, the project's one primary origin. The first time,
// the release is what `zitadel project create` writes for a new project, with a
// display name on the user schema. From then on the project's configuration is
// its admins' to change, as any project's is, and a start keeps the release
// that is live. Only what the server's own oauth settings name is brought up to
// date in it. A seeding that changes nothing deploys nothing.
func EnsureDeployed(
	ctx context.Context,
	builtinBase string,
	consoleOrigin string,
	oauth OAuth,
	projects service.ProjectService,
	releases service.ReleaseService,
	deployments *service.DeploymentService,
) error {
	ctx = service.WithAuthzListUnrestricted(ctx)
	list, err := deployments.List(ctx, service.ListDeploymentsInput{ProjectID: domain.PlatformProjectID, Live: true})
	if err != nil {
		return fmt.Errorf("read the platform deployment: %w", err)
	}

	// What the settings name goes over what is live, or over the defaults.
	bundle := oauthBundle(oauth)
	deploy := service.DeployInput{
		ProjectID: domain.PlatformProjectID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
	}
	live := primaryDeployment(list.Items)
	if live != nil {
		deploy.ReleaseID, deploy.ExpectedDeploymentID = live.ReleaseID, &live.ID
	} else if err := addDefaults(&bundle, builtinBase); err != nil {
		return err
	}
	if live == nil || oauth.Enabled {
		built, err := buildRelease(ctx, releases, bundle)
		if err == nil && live != nil {
			built, err = overlayRelease(ctx, releases, live.ReleaseID, built.Release)
		}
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

// overlayRelease is the release that pins what over pins, and what the live
// release pins beside it.
func overlayRelease(ctx context.Context, releases service.ReleaseService, liveID string, over *domain.Release) (*service.CreateReleaseOutput, error) {
	live, err := releases.Get(ctx, domain.PlatformProjectID, liveID)
	if err != nil {
		return nil, err
	}
	input := service.CreateReleaseInput{ProjectID: domain.PlatformProjectID}
	pin := func(pointer domain.ReleasePointer) {
		input.Pointers = append(input.Pointers, service.CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID})
	}
	for _, pointer := range over.Pointers {
		pin(pointer)
	}
	for _, pointer := range live.Pointers {
		if _, replaced := over.Pins(pointer.Kind)[pointer.Handle]; !replaced {
			pin(pointer)
		}
	}
	return releases.Create(ctx, input)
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

// oauthBundle is what the server's oauth settings ask of the platform
// project's release: the issuer's OAuth settings and the client admission
// policy. It is empty while oauth is off, which closes the issuer by itself.
func oauthBundle(oauth OAuth) service.BuildReleaseInput {
	bundle := service.BuildReleaseInput{ProjectID: domain.PlatformProjectID}
	if !oauth.Enabled {
		return bundle
	}
	bundle.OAuth = &service.CreateOAuthSettingsInput{ProjectID: domain.PlatformProjectID, Enabled: true}
	// No host named leaves the policy alone, not published empty, which would
	// admit none.
	if len(oauth.ClientDocumentHosts) > 0 {
		bundle.Policies = append(bundle.Policies, service.BuildPolicy{
			Name:   domain.PolicyClientAdmission,
			Config: service.ClientAdmissionConfig(oauth.ClientDocumentHosts),
		})
	}
	return bundle
}

// addDefaults adds what a new project starts with: the user schema, the login
// flow and the policies.
func addDefaults(bundle *service.BuildReleaseInput, builtinBase string) error {
	schema, err := schemas.PlatformHumanUserSchema(builtinBase)
	if err != nil {
		return fmt.Errorf("platform user schema: %w", err)
	}
	flows, err := flow_definitions.DefaultLoginFlowDefinitions(builtinBase, domain.PlatformProjectID)
	if err != nil {
		return fmt.Errorf("platform login flows: %w", err)
	}
	policies, err := platformPolicies()
	if err != nil {
		return err
	}
	bundle.Schemas = []service.BuildSchema{{Document: schema}}
	bundle.Policies = append(policies, bundle.Policies...)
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
	return nil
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
