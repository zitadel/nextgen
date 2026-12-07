package service

import (
	"context"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/oauthsettings"
	"github.com/zitadel/nextgen/internal/storage/policystore"
)

// Live config (POC). With live config on, nothing is released or deployed:
// a request is served the newest revision of every resource of its project,
// read when the request arrives. A sign-in keeps only the shape of its flow
// (the flow definition revision its state names); policies, connections,
// branding and applications are read live on every step, so a policy
// tightened mid-sign-in applies to it, and no request can choose an older
// configuration.
//
// The live configuration is still handed to the rest of the server as a
// release (in memory, never stored) on a synthetic deployment, so every
// reader that asks what "the request's release" pins keeps working. The
// release and deployment ids are the constants domain.LiveReleaseID and
// domain.LiveDeploymentID; whatever sealed them reads live config again.

// liveResolution is the live configuration a request from origin is served.
// matched is the origin the gate admitted, nil for a request with none or
// the console's own origin; it picks the login that serves the request.
func liveResolution(ctx context.Context, stmts AllStatements, project *domain.Project, origin string, matched *matchedOrigin, now time.Time) (*RuntimeResolution, error) {
	login, kind, err := liveLoginFor(ctx, stmts, project, matched)
	if err != nil {
		return nil, err
	}
	return liveResolutionWith(ctx, stmts, project, origin, matched, login, kind, now)
}

func liveResolutionWith(ctx context.Context, stmts AllStatements, project *domain.Project, origin string, matched *matchedOrigin, login *domain.Login, kind domain.DeploymentOriginKind, now time.Time) (*RuntimeResolution, error) {
	content, err := liveContent(ctx, stmts, project.ID, login)
	if err != nil {
		return nil, err
	}
	slug := ""
	if login != nil {
		slug = login.Slug
	}
	release, ok := domain.NewLiveRelease(project.ID, domain.LiveReleaseIDFor(slug), content)
	if !ok {
		// A project with nothing configured yet: the same answer a project
		// with nothing deployed got.
		return nil, domain.ErrReleaseNoDefault()
	}
	release.CreatedAt = now
	deployment := &domain.Deployment{
		ProjectID:  project.ID,
		ID:         domain.LiveDeploymentID,
		ReleaseID:  release.ID,
		OriginKind: kind,
		DeployedAt: now,
	}
	if origin != "" {
		deployment.Targets = []domain.DeploymentTarget{{Origin: origin}}
	}
	source := "live"
	if login != nil {
		source = "live:" + login.Slug
	}
	target := ""
	if matched != nil {
		target = matched.pattern
	}
	return &RuntimeResolution{
		Project:    project,
		Origin:     origin,
		Target:     target,
		Source:     source,
		Deployment: deployment,
		Release:    release,
	}, nil
}

// liveLoginFor is the login that serves an admitted origin: the one that
// names it as a preview URL, else, for a primary origin or none, the one
// that serves the primary origins. Nil when no login does: the project is
// then served all of its configuration, as a project without logins is.
func liveLoginFor(ctx context.Context, stmts AllStatements, project *domain.Project, matched *matchedOrigin) (*domain.Login, domain.DeploymentOriginKind, error) {
	kind := domain.DeploymentOriginKindPrimary
	preview := false
	if matched != nil && matched.pattern != "" {
		if entry, ok := domain.MatchOrigin(project.Origins, matched.origin); ok && entry.Kind == domain.OriginKindPreview {
			kind = domain.DeploymentOriginKindPreview
			preview = true
		}
	}
	logins, err := stmts.ListLogins(ctx, project.ID)
	if err != nil {
		return nil, kind, domain.ErrInternal(err).WithMessage("failed to list logins")
	}
	for _, login := range logins {
		if preview {
			for _, url := range login.Body.Targets.PreviewURLs {
				if url == matched.origin {
					return login, kind, nil
				}
			}
			continue
		}
		if login.Body.Targets.Primary {
			return login, kind, nil
		}
	}
	return nil, kind, nil
}

// liveContent is the newest revision of everything a request of projectID
// is served. With a login: its flows and connections at their newest
// revisions, and its branding; without: every flow, connection and the
// newest branding. Either way every policy (the floor), the OAuth settings,
// the declared applications, and the schemas the flows run against.
func liveContent(ctx context.Context, stmts AllStatements, projectID string, login *domain.Login) (domain.ReleaseContent, error) {
	// A runtime read of what the project serves, not a listing for a caller.
	ctx = WithAuthzListUnrestricted(ctx)
	var content domain.ReleaseContent
	newestBranding := true
	if login != nil {
		content.Login = login
		names := make([]database.Filter[domain.FlowDefinitionField], 0, len(login.Body.Flows))
		for _, flow := range login.Body.Flows {
			names = append(names, database.Equal(database.Col(domain.FlowDefinitionFieldName), flow.Name))
		}
		// Each flow at its newest revision; a flow deleted since the save is
		// no longer run.
		flows, err := stmts.ListFlowDefinitions(ctx, &database.ListOptions[domain.FlowDefinitionField]{
			Filter: database.And(
				database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
				database.Or(names...),
			),
			Pagination: database.Page[domain.FlowDefinitionField]{Limit: libraryPageLimit},
		}, FlowDefinitionQueryOptions{LatestRevisionPerName: true})
		if err != nil {
			return content, domain.ErrInternal(err).WithMessage("failed to read the login's flow definitions")
		}
		content.FlowDefinitions = flows.Items
		for _, slug := range login.Body.Connections {
			connection, err := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldSlug, slug))
			if isNoRowFound(err) {
				// A connection deleted since the login was saved is no longer
				// offered; the login does not stop signing people in.
				continue
			}
			if err != nil {
				return content, domain.ErrInternal(err).WithMessage("failed to read the connection " + slug)
			}
			content.IDPConnections = append(content.IDPConnections, connection)
		}
		// A login saved with the built-in branding keeps it.
		newestBranding = login.Body.BrandingRevisionID != ""
	} else {
		flows, err := stmts.ListFlowDefinitions(ctx, &database.ListOptions[domain.FlowDefinitionField]{
			Filter:     database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
			Pagination: database.Page[domain.FlowDefinitionField]{Limit: libraryPageLimit},
		}, FlowDefinitionQueryOptions{LatestRevisionPerName: true})
		if err != nil {
			return content, domain.ErrInternal(err).WithMessage("failed to read the flow definitions")
		}
		content.FlowDefinitions = flows.Items
		connections, err := stmts.ListIDPConnections(ctx, &database.ListOptions[domain.IDPConnectionField]{
			Filter:     database.Equal(database.Col(domain.IDPConnectionFieldProjectID), projectID),
			Pagination: database.Page[domain.IDPConnectionField]{Limit: libraryPageLimit},
		})
		if err != nil {
			return content, domain.ErrInternal(err).WithMessage("failed to read the connections")
		}
		content.IDPConnections = connections.Items
	}
	if newestBranding {
		result, err := stmts.ListBrandings(ctx, branding.ListOptions(projectID, 1))
		if err != nil {
			return content, domain.ErrInternal(err).WithMessage("failed to read the branding")
		}
		if len(result.Items) > 0 {
			content.Branding = result.Items[0]
		}
	}

	policies, err := stmts.ListPolicies(ctx, policystore.ListOptions(projectID, "", libraryPageLimit))
	if err != nil {
		return content, domain.ErrInternal(err).WithMessage("failed to read the project's policies")
	}
	content.Policies = policies.Items

	settings, err := stmts.ListOAuthSettings(ctx, oauthsettings.ListOptions(projectID, 1))
	if err != nil {
		return content, domain.ErrInternal(err).WithMessage("failed to read the OAuth settings")
	}
	if len(settings.Items) > 0 {
		content.OAuth = settings.Items[0]
	}

	orderBy, err := listOrderBy(nil, domain.ApplicationFieldCreatedAt, database.OrderAsc, applicationField, domain.ApplicationFieldID)
	if err != nil {
		return content, err
	}
	applications, err := stmts.ListApplications(ctx, &database.ListOptions[domain.ApplicationField]{
		Filter:     database.Equal(database.Col(domain.ApplicationFieldProjectID), projectID),
		Pagination: database.Page[domain.ApplicationField]{Limit: libraryPageLimit, OrderBy: orderBy},
	})
	if err != nil {
		return content, domain.ErrInternal(err).WithMessage("failed to read the project's applications")
	}
	for _, application := range applications.Items {
		if application.IsDeclared {
			content.Applications = append(content.Applications, application)
		}
	}

	if err := autoPinReferences(ctx, stmts, projectID, &content); err != nil {
		return content, err
	}
	return content, nil
}

// liveResolutionFor is the live configuration for a caller that holds a
// sealed live deployment and no origin to pick a login by, such as the
// OAuth token endpoint: the primary origins' login.
func liveResolutionFor(ctx context.Context, stmts AllStatements, projectID string) (*RuntimeResolution, error) {
	project, err := stmts.GetProjectByID(ctx, projectID)
	if isNoRowFound(err) {
		return nil, domain.ErrProjectNotFound()
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the project")
	}
	return liveResolution(ctx, stmts, project, "", nil, time.Now())
}

// ResolveSealedLive is the live configuration for a later step of a sign-in
// that sealed releaseID, a live release id: read again now, through the
// login the sign-in started on. A login deleted since serves the project's
// configuration without a login.
func (r *RuntimeResolver) ResolveSealedLive(ctx context.Context, projectID, releaseID string) (*RuntimeResolution, error) {
	slug, ok := domain.ParseLiveReleaseID(releaseID)
	if !ok {
		return nil, domain.ErrInternal(errors.New("not a live release id: " + releaseID))
	}
	stmts := r.v2Pool.Statements()
	project, err := stmts.GetProjectByID(ctx, projectID)
	if isNoRowFound(err) {
		return nil, domain.ErrProjectNotFound()
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the project")
	}
	var login *domain.Login
	kind := domain.DeploymentOriginKindPrimary
	if slug != "" {
		login, err = stmts.GetLogin(ctx, projectID, slug)
		switch {
		case isNoRowFound(err):
			login = nil
		case err != nil:
			return nil, domain.ErrInternal(err).WithMessage("failed to read the login")
		case !login.Body.Targets.Primary:
			kind = domain.DeploymentOriginKindPreview
		}
	}
	return liveResolutionWith(ctx, stmts, project, "", nil, login, kind, r.now())
}
