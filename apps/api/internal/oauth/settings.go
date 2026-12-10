package oauth

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
	"github.com/zitadel/nextgen/internal/service"
)

// runtimeResolver is what ReleaseSettings needs of the RuntimeResolver: the
// release deployed to an origin, or the newest primary one.
type runtimeResolver interface {
	Resolve(ctx context.Context, projectID, origin string) (*service.RuntimeResolution, error)
	ResolvePrimary(ctx context.Context, projectID string) (*service.RuntimeResolution, error)
}

// ReleaseSettings reads an issuer's OAuth settings from the release deployed
// to it: the newest deployment to the issuer's origin for a customer project
// (ADR 085), the newest primary deployment for the platform project. The
// release's `oauth` pin names the revision; no deployment, a revoked release
// or no pin means the authorization server is off there.
type ReleaseSettings struct {
	runtime  runtimeResolver
	settings service.OAuthSettingsReader
	// connections reads the connection revisions a release pins. Nil, no
	// issuer trusts an identity assertion.
	connections connectionRevisions
	// assertions keeps, per project, the identity assertion connections of
	// the release last read for it. A release never changes, so they hold
	// for as long as it is the one deployed.
	assertionsMu sync.Mutex
	assertions   map[string]releaseAssertionConnections
}

// connectionRevisions is what ReleaseSettings needs of the connection
// service: one pinned revision.
type connectionRevisions interface {
	GetRevision(ctx context.Context, projectID, revisionID string) (*domain.IDPConnection, error)
}

type releaseAssertionConnections struct {
	releaseID   string
	connections []idp.AssertionConnection
}

// NewReleaseSettings builds the source over the resolver the API serves
// flows with and the service that reads revisions.
func NewReleaseSettings(runtime runtimeResolver, settings service.OAuthSettingsReader) *ReleaseSettings {
	return &ReleaseSettings{runtime: runtime, settings: settings}
}

// WithConnections lets the source read the identity assertion connections
// a release pins, through the service that reads connection revisions.
func (s *ReleaseSettings) WithConnections(connections connectionRevisions) *ReleaseSettings {
	s.connections = connections
	return s
}

// Get implements [SettingsSource].
func (s *ReleaseSettings) Get(ctx context.Context, issuer Issuer) (Settings, error) {
	resolution, err := s.resolution(ctx, issuer)
	if err != nil || resolution == nil {
		return Settings{}, err
	}
	return s.settingsOf(ctx, issuer.ProjectID, resolution)
}

// resolution is the deployment that serves issuer, or nil when none does.
func (s *ReleaseSettings) resolution(ctx context.Context, issuer Issuer) (*service.RuntimeResolution, error) {
	var (
		resolution *service.RuntimeResolution
		err        error
	)
	if issuer.Platform {
		resolution, err = s.runtime.ResolvePrimary(ctx, issuer.ProjectID)
	} else {
		resolution, err = s.runtime.Resolve(ctx, issuer.ProjectID, issuer.Origin())
	}
	if err != nil {
		return nil, notDeployedIsOff(err)
	}
	if !issuer.Platform && !deployedToIssuer(resolution, issuer) {
		return nil, nil
	}
	return resolution, nil
}

// AssertionConnections implements [AssertionConnections]: the identity
// assertion connections the release deployed to issuer pins, in the order of
// their slugs. A pinned revision that no longer parses is a fault, not a
// connection left out: the release said the issuer is trusted.
func (s *ReleaseSettings) AssertionConnections(ctx context.Context, issuer Issuer) ([]idp.AssertionConnection, error) {
	if s.connections == nil {
		return nil, nil
	}
	resolution, err := s.resolution(ctx, issuer)
	if err != nil || resolution == nil {
		return nil, err
	}
	s.assertionsMu.Lock()
	known, ok := s.assertions[issuer.ProjectID]
	s.assertionsMu.Unlock()
	if ok && known.releaseID == resolution.Release.ID {
		return known.connections, nil
	}
	pins := resolution.Release.Pins(domain.ReleasePointerKindIDP)
	slugs := make([]string, 0, len(pins))
	for slug := range pins {
		slugs = append(slugs, slug)
	}
	slices.Sort(slugs)
	var connections []idp.AssertionConnection
	for _, slug := range slugs {
		revision, err := s.connections.GetRevision(ctx, issuer.ProjectID, pins[slug].RevisionID)
		if err != nil {
			if domain.IsServerFault(err) {
				return nil, err
			}
			return nil, domain.ErrInternal(err).WithMessage("failed to read a connection the release pins")
		}
		document, err := domain.ParseIDPConnectionDocument(revision.Document)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to unmarshal identity provider connection")
		}
		if document.SignsIn() {
			continue
		}
		connection, err := idp.ParseAssertionConnection(revision.RevisionID, revision.Document)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("a pinned identity assertion connection cannot serve a grant")
		}
		connections = append(connections, connection)
	}
	s.assertionsMu.Lock()
	if s.assertions == nil {
		s.assertions = map[string]releaseAssertionConnections{}
	}
	s.assertions[issuer.ProjectID] = releaseAssertionConnections{releaseID: resolution.Release.ID, connections: connections}
	s.assertionsMu.Unlock()
	return connections, nil
}

// Primary implements [PrimarySettings]: the settings of the project's newest
// primary deployment, whichever origin it serves.
func (s *ReleaseSettings) Primary(ctx context.Context, projectID string) (Settings, error) {
	resolution, err := s.runtime.ResolvePrimary(ctx, projectID)
	if err != nil {
		return Settings{}, notDeployedIsOff(err)
	}
	return s.settingsOf(ctx, projectID, resolution)
}

// settingsOf reads the OAuth settings the release of resolution pins.
func (s *ReleaseSettings) settingsOf(ctx context.Context, projectID string, resolution *service.RuntimeResolution) (Settings, error) {
	settings, err := service.ResolveOAuthSettings(ctx, s.settings, projectID, resolution.Release.Pins(domain.ReleasePointerKindOauth))
	if err != nil {
		return Settings{}, err
	}
	if settings == nil {
		return Settings{}, nil
	}
	return Settings{Enabled: settings.Enabled, DeploymentID: resolution.Deployment.ID, ReleaseID: resolution.Release.ID}, nil
}

// deployedToIssuer reports whether resolution is a primary deployment made
// to the issuer's own origin. The resolver also serves the newest primary
// deployment to the console's own origins, and a preview deployment to a
// preview origin; neither makes that origin an issuer, so the metadata stays
// off there whatever the release pins.
func deployedToIssuer(resolution *service.RuntimeResolution, issuer Issuer) bool {
	return resolution.Source == "origin" &&
		resolution.Origin == issuer.Origin() &&
		resolution.Deployment != nil &&
		resolution.Deployment.OriginKind == domain.DeploymentOriginKindPrimary
}

// notDeployedIsOff turns the resolver's refusals into "off": nothing
// deployed to the origin, no primary deployment, a revoked release, an
// origin the project does not list, or a project that does not exist. A
// server fault stays one, so the metadata handler answers 500 rather than
// telling a client the issuer does not exist; any other error is one this
// layer cannot classify, so it is a fault too.
func notDeployedIsOff(err error) error {
	if domain.IsServerFault(err) {
		return err
	}
	if _, ok := errors.AsType[domain.Error](err); ok {
		return nil
	}
	return domain.ErrInternal(err).WithMessage("failed to resolve the issuer's release")
}

var (
	_ SettingsSource       = (*ReleaseSettings)(nil)
	_ PrimarySettings      = (*ReleaseSettings)(nil)
	_ AssertionConnections = (*ReleaseSettings)(nil)
)
