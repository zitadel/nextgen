package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
)

// ServedAPI is an API or MCP server a project's login config serves: the
// application that declares it, at the revision the serving release pins,
// and its entry in that application's `apis`.
type ServedAPI struct {
	// Application is the declaring application at the served revision; its
	// RevisionID is the one whose rules decide.
	Application *domain.Application
	API         domain.ApplicationAPIDocument
}

// apiReader reads what finding a served API needs.
type apiReader interface {
	deploymentReleaseReader
	GetApplicationRevision(ctx context.Context, projectID, revisionID string) (*domain.Application, error)
}

// ServedAPI finds the API whose identifier is identifier among the
// applications the release of deploymentID serves, or, with deploymentID
// empty, the project's live login config. An identifier no served
// application declares, or a revoked release, is
// [domain.ErrApplicationAPINotFound].
func (s *applicationService) ServedAPI(ctx context.Context, projectID, deploymentID, identifier string) (_ *ServedAPI, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.ServedAPI")
	defer end(&err)

	stmts := s.v2Pool.Statements()
	release, err := servingRelease(ctx, stmts, projectID, deploymentID)
	if err != nil {
		return nil, err
	}
	if release == nil {
		return nil, domain.ErrApplicationAPINotFound()
	}
	return releaseAPI(ctx, stmts, projectID, release, identifier)
}

// ServedAPIs lists the APIs the release of deploymentID serves, or, with
// deploymentID empty, the project's live login config: none for a revoked
// release or none at all.
func (s *applicationService) ServedAPIs(ctx context.Context, projectID, deploymentID string) (_ []*ServedAPI, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.ServedAPIs")
	defer end(&err)

	stmts := s.v2Pool.Statements()
	release, err := servingRelease(ctx, stmts, projectID, deploymentID)
	if err != nil || release == nil {
		return nil, err
	}
	var served []*ServedAPI
	err = eachReleaseAPI(ctx, stmts, projectID, release, func(application *domain.Application, api domain.ApplicationAPIDocument) bool {
		served = append(served, &ServedAPI{Application: application, API: api})
		return false
	})
	return served, err
}

// HasThirdPartyAPI reports whether the project's live login config serves
// an API open to third-party clients.
func (s *applicationService) HasThirdPartyAPI(ctx context.Context, projectID string) (_ bool, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.HasThirdPartyAPI")
	defer end(&err)

	stmts := s.v2Pool.Statements()
	release, err := servingRelease(ctx, stmts, projectID, "")
	if err != nil || release == nil {
		return false, err
	}
	found := false
	err = eachReleaseAPI(ctx, stmts, projectID, release, func(_ *domain.Application, api domain.ApplicationAPIDocument) bool {
		found = api.ThirdParty
		return found
	})
	return found, err
}

// servingRelease is the release deploymentID serves, or the one the
// project's newest primary deployment serves when deploymentID is empty.
// Nil when there is none, or it was revoked.
func servingRelease(ctx context.Context, stmts AllStatements, projectID, deploymentID string) (*domain.Release, error) {
	if deploymentID == "" {
		deployment, err := newestPrimary(ctx, stmts, projectID)
		if err != nil {
			return nil, applicationReadError(err)
		}
		if deployment == nil {
			return nil, nil
		}
		deploymentID = deployment.ID
	}
	ctx, err := withDeploymentRelease(ctx, stmts, projectID, deploymentID)
	if err != nil {
		if errors.Is(err, domain.ErrDeploymentNotFound()) {
			return nil, nil
		}
		return nil, applicationReadError(err)
	}
	release := RuntimeResolutionFromContext(ctx).Release
	if release == nil || release.Revoked() {
		return nil, nil
	}
	return release, nil
}

// releaseAPI finds the API identifier names among the applications release
// pins.
func releaseAPI(ctx context.Context, stmts apiReader, projectID string, release *domain.Release, identifier string) (*ServedAPI, error) {
	var served *ServedAPI
	err := eachReleaseAPI(ctx, stmts, projectID, release, func(application *domain.Application, api domain.ApplicationAPIDocument) bool {
		if api.Identifier != identifier {
			return false
		}
		served = &ServedAPI{Application: application, API: api}
		return true
	})
	if err != nil {
		return nil, err
	}
	if served == nil {
		return nil, domain.ErrApplicationAPINotFound()
	}
	return served, nil
}

// eachReleaseAPI calls visit with each API of each application release pins,
// until visit returns true.
func eachReleaseAPI(ctx context.Context, stmts apiReader, projectID string, release *domain.Release, visit func(*domain.Application, domain.ApplicationAPIDocument) bool) error {
	for _, pin := range release.Pins(domain.ReleasePointerKindApplication) {
		application, err := stmts.GetApplicationRevision(ctx, projectID, pin.RevisionID)
		if err != nil {
			return applicationReadError(err)
		}
		doc, err := domain.ParseApplicationDocument(application.Document)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to parse stored application")
		}
		for _, api := range doc.APIs {
			if visit(application, api) {
				return nil
			}
		}
	}
	return nil
}
