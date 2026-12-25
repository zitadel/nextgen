package oauth

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// projectReader is the project lookup the admission needs; the
// ProjectService satisfies it.
type projectReader interface {
	Get(ctx context.Context, id string, opts service.ProjectQueryOptions) (*domain.Project, error)
}

// ProjectAdmission admits an origin as an issuer of a project from the
// project's own origins: a primary origin, matched literally, or the
// project's custom domain the request arrived on (ADR 103). A preview
// origin is never an issuer, and neither is any of the server's own
// origins, which only the platform project's issuer sits on. An issuer on a
// primary origin assumes that origin's SDK proxy forwards only its own
// project's /__nextgen/oauth/{project} paths (issue #2931); Admit does not
// check that no other project lists the same origin.
type ProjectAdmission struct {
	projects projectReader
	// ownOrigins are the server's console origins, normalized, the public
	// base's first; empty when the server has none, in which case the
	// platform project has no issuer.
	ownOrigins []string
}

// NewProjectAdmission builds the admission over projects, with ownOrigins
// as the server's own console origins, normalized.
func NewProjectAdmission(projects projectReader, ownOrigins []string) *ProjectAdmission {
	return &ProjectAdmission{projects: projects, ownOrigins: ownOrigins}
}

// Admit implements [Admission]. origin is normalized already, as
// deriveIssuer leaves it.
func (a *ProjectAdmission) Admit(ctx context.Context, projectID, origin string) error {
	_, err := a.AdmitContext(ctx, projectID, origin)
	return err
}

// AdmitContext admits origin as an issuer of projectID and attaches the loaded
// project onto the returned context so downstream runtime resolution reuses it
// without reading the project a second time.
func (a *ProjectAdmission) AdmitContext(ctx context.Context, projectID, origin string) (context.Context, error) {
	own := slices.Contains(a.ownOrigins, withoutDefaultPort(origin))
	if projectID == domain.PlatformProjectID {
		// The platform project's issuer sits on the server's own origins
		// and nothing else: it is reached directly, never through an app.
		if !own {
			return ctx, domain.ErrOriginNotFound()
		}
		return ctx, nil
	}
	if own {
		return ctx, domain.ErrOriginNotFound()
	}
	project, err := a.projects.Get(ctx, projectID, service.ProjectQueryOptions{})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok || errors.Is(err, domain.ErrProjectNotFound()) {
			return ctx, domain.ErrProjectNotFound()
		}
		if domain.IsServerFault(err) {
			return ctx, err
		}
		return ctx, domain.ErrInternal(err).WithMessage("failed to read the project")
	}
	// The custom domain the request arrived on, or a literal primary origin: a
	// preview or a wildcard is never an issuer.
	if !service.HostedDomainFromContext(ctx).Is(projectID, origin) && !slices.ContainsFunc(project.Origins, func(o domain.Origin) bool {
		return o.Kind == domain.OriginKindPrimary && o.Pattern == origin
	}) {
		return ctx, domain.ErrOriginNotFound()
	}
	resolution := service.RuntimeResolution{}
	if served := service.RuntimeResolutionFromContext(ctx); served != nil {
		resolution = *served
	}
	resolution.Project = project
	return service.WithRuntimeResolution(ctx, &resolution), nil
}

// withoutDefaultPort spells origin as a browser does, as the server's own
// origins are: https://host:443 is https://host.
func withoutDefaultPort(origin string) string {
	if rest, ok := strings.CutSuffix(origin, ":443"); ok && strings.HasPrefix(origin, "https://") {
		return rest
	}
	if rest, ok := strings.CutSuffix(origin, ":80"); ok && strings.HasPrefix(origin, "http://") {
		return rest
	}
	return origin
}

var _ Admission = (*ProjectAdmission)(nil)
