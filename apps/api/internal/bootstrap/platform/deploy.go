package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"
	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	configdefaults "github.com/zitadel/nextgen/packages/config/defaults"
)

// platformDeployPrefix starts the message of a platform deployment, which ends
// in when the server that made it was built.
const platformDeployPrefix = "Platform configuration built "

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
	// AssertionIssuers is oauth.trusted_assertion_issuers: the release
	// carries one identity assertion connection per issuer, so the platform
	// issuer trades that issuer's assertions for access tokens (ADR 082,
	// amendment of 2026-12-04). They need Enabled.
	AssertionIssuers []AssertionIssuer
}

// AssertionIssuer is an issuer of identity assertions and the teams of the
// platform project whose active members its assertions sign in.
type AssertionIssuer struct {
	// Issuer is the issuer's https URL, spelled as its assertions spell iss.
	Issuer  string
	TeamIDs []string
}

// connection is the identity assertion connection the release carries for
// the issuer, as a connection file would declare it. Its slug comes from
// the issuer's URL, which a connection can never change, so an issuer keeps
// its connection whatever else the setting lists.
func (i AssertionIssuer) connection() ([]byte, error) {
	type team struct {
		Team string `json:"team"`
	}
	teams := make([]team, len(i.TeamIDs))
	for at, teamID := range i.TeamIDs {
		teams[at] = team{Team: teamID}
	}
	name := i.Issuer
	if u, err := url.Parse(i.Issuer); err == nil && u.Host != "" {
		name = u.Host
	}
	sum := sha256.Sum256([]byte(i.Issuer))
	return json.Marshal(map[string]any{
		"slug":               "assertion-issuer-" + hex.EncodeToString(sum[:6]),
		"protocol":           domain.IDPProtocolIdentityAssertion,
		"display_name":       name,
		"identity_assertion": map[string]string{"issuer": i.Issuer},
		"teams":              teams,
	})
}

// EnsureDeployed deploys the platform project the way the CLI deploys any
// project: the configuration this server ships (the platform user schema, the
// default login flows, the recommended password policy and the default sign-up
// policy, and with oauth.Enabled the platform issuer's OAuth settings and the
// client admission policy the server's settings ask for) is built
// into one release and deployed to consoleOrigin, the project's one primary origin. It
// runs on every seeding, so an upgrade's defaults go live. A seeding that changes
// nothing deploys nothing, and a server built before the one that made the live
// deployment leaves it alone.
func EnsureDeployed(
	ctx context.Context,
	builtinBase string,
	builtAt time.Time,
	consoleOrigin string,
	oauth OAuth,
	projects service.ProjectService,
	releases service.ReleaseService,
	deployments *service.DeploymentService,
) error {
	ctx = service.WithAuthzListUnrestricted(ctx)
	live, err := deployments.List(ctx, service.ListDeploymentsInput{ProjectID: domain.PlatformProjectID, Live: true})
	if err != nil {
		return fmt.Errorf("read the platform deployment: %w", err)
	}
	if deployedByNewerBuild(live.Items, builtAt) {
		slog.Info("platform bootstrap: a newer server deployed the platform project")
		return nil
	}

	bundle, err := platformBundle(builtinBase, oauth)
	if err != nil {
		return err
	}
	built, err := buildRelease(ctx, releases, bundle)
	if len(bundle.IDPs) > 0 && onlyConnectionsRefused(err) {
		// A team the setting names may be gone or not active. The platform
		// project is deployed without the connections, so no assertion is
		// accepted, which beats a seeding that cannot finish.
		slog.Error("platform bootstrap: oauth.trusted_assertion_issuers was refused and is left out, so no identity assertion is accepted",
			slog.String("error", err.Error()))
		bundle.IDPs = nil
		built, err = buildRelease(ctx, releases, bundle)
	}
	if err != nil {
		return fmt.Errorf("build platform release: %w", err)
	}

	// Last, and together: an origin with nothing deployed to it refuses sign-in.
	if err := ownPrimaryOrigin(ctx, projects, consoleOrigin); err != nil {
		return err
	}
	message := platformDeployPrefix + builtAt.UTC().Format(time.RFC3339)
	_, err = deployments.Deploy(ctx, service.DeployInput{
		ProjectID: domain.PlatformProjectID,
		ReleaseID: built.Release.ID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
		Message:   &message,
	})
	if errors.Is(err, domain.ErrReleaseRevoked()) {
		// Content someone revoked builds back to that release. What serves now
		// keeps serving, which beats a server that cannot start.
		slog.Warn("platform bootstrap: this server's configuration is a revoked release", slog.String("release_id", built.Release.ID))
		return nil
	}
	if errors.Is(err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{})) {
		// Replicas that start together can each mint a schema, so their releases
		// differ and keep replacing each other. Another start is deploying.
		slog.Info("platform bootstrap: another start deployed the platform project")
		return nil
	}
	if err != nil {
		return fmt.Errorf("deploy platform release: %w", err)
	}
	return nil
}

// onlyConnectionsRefused reports whether a build failed on its connections
// and on nothing else.
func onlyConnectionsRefused(err error) bool {
	failures, ok := errors.AsType[*service.BundleValidationError](err)
	if !ok || len(failures.Resources) == 0 {
		return false
	}
	for _, failure := range failures.Resources {
		if failure.Kind != domain.ReleasePointerKindIDP {
			return false
		}
	}
	return true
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

// deployedByNewerBuild reports whether the newest primary deployment came from
// a server built after builtAt: an older binary still starting, in a rollout or
// on an old deployment's own URL, must not take the console back. A build with
// no date, such as a development one, always deploys.
func deployedByNewerBuild(live []*domain.Deployment, builtAt time.Time) bool {
	primary := primaryDeployment(live)
	if primary == nil || primary.Metadata.Message == nil || builtAt.IsZero() {
		return false
	}
	stamp, ok := strings.CutPrefix(*primary.Metadata.Message, platformDeployPrefix)
	if !ok {
		return false
	}
	deployedBy, err := time.Parse(time.RFC3339, stamp)
	return err == nil && deployedBy.After(builtAt)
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
// origin: the server owns this project's configuration, and a public base it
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

// platformBundle is the configuration this server ships for the platform
// project, as a release bundle: the documents a `.zitadel/` directory would
// hold, so the build stores them under ids it mints, as for any project. The
// OAuth settings and the client admission policy come from the server's
// oauth settings, so a restart keeps the platform issuer as configured and
// no admin deploy has to drop the login flows.
func platformBundle(builtinBase string, oauth OAuth) (service.BuildReleaseInput, error) {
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
	if oauth.Enabled {
		bundle.OAuth = &service.CreateOAuthSettingsInput{ProjectID: domain.PlatformProjectID, Enabled: true}
		// No host named admits a document from any: the policy is left out,
		// not published empty, which would admit none.
		if len(oauth.ClientDocumentHosts) > 0 {
			bundle.Policies = append(bundle.Policies, service.BuildPolicy{
				Operation: service.OperationClientAdmit,
				Config:    service.ClientAdmissionConfig(oauth.ClientDocumentHosts),
			})
		}
		for i, issuer := range oauth.AssertionIssuers {
			connection, err := issuer.connection()
			if err != nil {
				return service.BuildReleaseInput{}, fmt.Errorf("platform assertion issuer: %w", err)
			}
			bundle.IDPs = append(bundle.IDPs, service.BuildIDP{Index: i, Document: connection})
		}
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

// platformPolicies are the policies `zitadel setup` writes for a new project:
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
			Operation string         `json:"operation"`
			Config    map[string]any `json:"config"`
		}
		if err := json.Unmarshal(def.doc, &policy); err != nil {
			return nil, fmt.Errorf("platform %s: %w", def.name, err)
		}
		out = append(out, service.BuildPolicy{Operation: policy.Operation, Config: policy.Config})
	}
	return out, nil
}
