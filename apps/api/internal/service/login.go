package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/oauthsettings"
	"github.com/zitadel/nextgen/internal/storage/policystore"
)

// POC: logins instead of releases.
//
// A login is what a person or an agent edits; saving one makes it live. The
// server keeps the release and deployment machinery underneath, out of
// sight: a save compiles the login revision, together with the project's
// library at its newest revisions (connections, policies, declared
// applications, OAuth settings, the user schemas its flows need), into a
// release and deploys it to the login's targets. So everything the sign-in
// path does today still holds: a flow keeps the release it opened with, which
// pins the login revision and every resource revision it started on, and an
// authorization code still names its deployment.
//
// A write to the library (a connection, a policy, an application, a schema)
// relinks every login of the project: each is compiled again and deployed if
// its release changed. That is how the library is live on write.

// loginRevisionsLimit caps the history a revision list returns.
const loginRevisionsLimit = 100

// libraryPageLimit caps how many policies and applications a compile reads.
// The release itself pins at most maxReleasePointers.
const libraryPageLimit = 100

// LoginFlowRef names a flow definition a login runs. An empty RevisionID
// takes the definition's newest revision at the time of the save.
type LoginFlowRef struct {
	Name       string
	RevisionID string
}

// LoginPolicyInput is one policy a login tightens, as the API decoded it.
type LoginPolicyInput struct {
	Operation string
	Config    map[string]any
}

// SaveLoginInput is one save of a login: its whole content, which becomes
// the login's newest revision and goes live.
type SaveLoginInput struct {
	ProjectID string
	Slug      string
	Targets   domain.LoginTargets
	Flows     []LoginFlowRef
	// Branding is the branding revision the login renders: nil takes the
	// project's newest branding revision, if any; a pointer to "" uses the
	// built-in branding.
	Branding    *string
	Connections []string
	Policies    []LoginPolicyInput
	Message     *string
}

// LoginOutput is a login revision and where it is live.
type LoginOutput struct {
	Login *domain.Login
	// Live is where the revision went live; empty for an older revision read
	// from the history.
	Live domain.LoginLive
	// Created is false when the save changed nothing.
	Created bool
}

// LoginService saves, reads and reverts logins, and relinks them when the
// project's library changes.
type LoginService struct {
	v2Pool      *DB
	releases    *releaseService
	deployments *DeploymentService
	policies    *PolicyService
}

// NewLoginService wires the login service. releases must be the service
// NewReleaseService returns.
func NewLoginService(v2Pool *DB, releases ReleaseService, deployments *DeploymentService, policies *PolicyService) *LoginService {
	concrete, _ := releases.(*releaseService)
	return &LoginService{v2Pool: v2Pool, releases: concrete, deployments: deployments, policies: policies}
}

// Save validates the login against the project, appends it as the login's
// newest revision (creating the login on its first save) and makes it live.
// Nothing is stored when a check fails: a missing connection, a policy that
// loosens the floor, a target another login serves.
func (s *LoginService) Save(ctx context.Context, in SaveLoginInput) (_ *LoginOutput, err error) {
	ctx, end := startSpan(ctx, "LoginService.Save")
	defer end(&err)

	if !domain.ValidLoginSlug(in.Slug) {
		return nil, domain.ErrLoginInvalid(map[string]string{"slug": in.Slug}).
			WithMessage("a login slug is lower case letters, digits and dashes, 1 to 64 characters")
	}
	body, err := s.prepareBody(ctx, in)
	if err != nil {
		return nil, err
	}
	return s.store(ctx, in.ProjectID, in.Slug, body)
}

// Revert saves the content of an earlier revision as the login's newest
// revision and makes it live: a rollback is a save, so the history keeps
// both. The revision's flow definitions and branding stay pinned as they
// were; its connections and the floor are read at their newest, as for any
// save.
func (s *LoginService) Revert(ctx context.Context, projectID, slug, revisionID string, message *string) (_ *LoginOutput, err error) {
	ctx, end := startSpan(ctx, "LoginService.Revert")
	defer end(&err)

	current, err := s.getLogin(ctx, projectID, slug)
	if err != nil {
		return nil, err
	}
	old, err := s.v2Pool.Statements().GetLoginRevision(ctx, projectID, revisionID)
	if isNoRowFound(err) || (err == nil && old.ID != current.ID) {
		return nil, domain.ErrLoginNotFound().WithMessage("login " + slug + " has no revision " + revisionID)
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the login revision")
	}
	body := old.Body
	body.RevertedFrom = &old.RevisionID
	body.Message = message
	if err := s.checkBody(ctx, projectID, slug, body); err != nil {
		return nil, err
	}
	return s.store(ctx, projectID, slug, body)
}

// Get is the login's newest revision and where it is live.
func (s *LoginService) Get(ctx context.Context, projectID, slug string) (_ *LoginOutput, err error) {
	ctx, end := startSpan(ctx, "LoginService.Get")
	defer end(&err)

	login, err := s.getLogin(ctx, projectID, slug)
	if err != nil {
		return nil, err
	}
	return &LoginOutput{Login: login, Live: s.live(ctx, login)}, nil
}

// List is every login of the project at its newest revision.
func (s *LoginService) List(ctx context.Context, projectID string) (_ []*LoginOutput, err error) {
	ctx, end := startSpan(ctx, "LoginService.List")
	defer end(&err)

	logins, err := s.v2Pool.Statements().ListLogins(ctx, projectID)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list logins")
	}
	out := make([]*LoginOutput, 0, len(logins))
	for _, login := range logins {
		out = append(out, &LoginOutput{Login: login, Live: s.live(ctx, login)})
	}
	return out, nil
}

// ListRevisions is the login's history, newest first: who saved what, and
// when.
func (s *LoginService) ListRevisions(ctx context.Context, projectID, slug string) (_ []*domain.Login, err error) {
	ctx, end := startSpan(ctx, "LoginService.ListRevisions")
	defer end(&err)

	login, err := s.getLogin(ctx, projectID, slug)
	if err != nil {
		return nil, err
	}
	revisions, err := s.v2Pool.Statements().ListLoginRevisions(ctx, projectID, login.ID, loginRevisionsLimit)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list login revisions")
	}
	return revisions, nil
}

// Relink compiles every login of the project again and deploys each whose
// release changed, so a write to the project's library is live on every
// login at once. A project without logins is left alone. A login that no
// longer compiles (its connection was removed, say) keeps serving what it
// served, and the failure is logged and returned.
func (s *LoginService) Relink(ctx context.Context, projectID string) (err error) {
	ctx, end := startSpan(ctx, "LoginService.Relink")
	defer end(&err)

	logins, err := s.v2Pool.Statements().ListLogins(ctx, projectID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to list logins")
	}
	var errs []error
	for _, login := range logins {
		if _, err := s.goLive(ctx, login, "relink: the project's library changed"); err != nil {
			getLoggingContext(ctx, "login").Warn("login relink failed",
				slog.String("project_id", projectID), slog.String("login", login.Slug), slog.Any("error", err))
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *LoginService) getLogin(ctx context.Context, projectID, slug string) (*domain.Login, error) {
	login, err := s.v2Pool.Statements().GetLogin(ctx, projectID, slug)
	if isNoRowFound(err) {
		return nil, domain.ErrLoginNotFound()
	}
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the login")
	}
	return login, nil
}

// prepareBody resolves what the save names (flow definitions by name, the
// branding) to revisions and checks the result against the project.
func (s *LoginService) prepareBody(ctx context.Context, in SaveLoginInput) (domain.LoginBody, error) {
	stmts := s.v2Pool.Statements()
	body := domain.LoginBody{
		Targets:     in.Targets,
		Connections: in.Connections,
		Message:     in.Message,
	}
	for _, ref := range in.Flows {
		flow, err := resolveLoginFlow(ctx, stmts, in.ProjectID, ref)
		if err != nil {
			return body, err
		}
		body.Flows = append(body.Flows, domain.LoginFlow{Name: flow.Name, RevisionID: flow.ID})
	}
	switch {
	case in.Branding == nil:
		result, err := stmts.ListBrandings(ctx, branding.ListOptions(in.ProjectID, 1))
		if err != nil {
			return body, domain.ErrInternal(err).WithMessage("failed to read the branding")
		}
		if len(result.Items) > 0 {
			body.BrandingRevisionID = result.Items[0].ID
		}
	case *in.Branding != "":
		if _, err := stmts.GetBrandingByID(ctx, in.ProjectID, *in.Branding); err != nil {
			if isNoRowFound(err) {
				return body, domain.ErrLoginInvalid(map[string]string{"branding": *in.Branding}).
					WithMessage("the project has no branding revision " + *in.Branding)
			}
			return body, domain.ErrInternal(err).WithMessage("failed to read the branding")
		}
		body.BrandingRevisionID = *in.Branding
	}
	for _, p := range in.Policies {
		if !domain.LoginTightenableOperation(p.Operation) {
			return body, domain.ErrLoginInvalid(map[string]string{"operation": p.Operation}).
				WithMessage("a login cannot tighten operation " + p.Operation)
		}
		raw, err := s.policies.canonicalConfig(ctx, p.Operation, p.Config)
		if err != nil {
			return body, err
		}
		body.Policies = append(body.Policies, domain.LoginPolicy{Operation: p.Operation, Config: raw})
	}
	if err := s.checkBody(ctx, in.ProjectID, in.Slug, body); err != nil {
		return body, err
	}
	return domain.NormalizeLoginBody(body)
}

func resolveLoginFlow(ctx context.Context, stmts AllStatements, projectID string, ref LoginFlowRef) (*domain.FlowDefinition, error) {
	if ref.RevisionID != "" {
		flow, err := stmts.GetFlowDefinitionByID(ctx, projectID, ref.RevisionID)
		if isNoRowFound(err) || (err == nil && ref.Name != "" && flow.Name != ref.Name) {
			return nil, domain.ErrLoginInvalid(map[string]string{"flow_definition": ref.RevisionID}).
				WithMessage("the project has no flow definition revision " + ref.RevisionID + " named " + ref.Name)
		}
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the flow definition")
		}
		return flow, nil
	}
	result, err := stmts.ListFlowDefinitions(ctx, &database.ListOptions[domain.FlowDefinitionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
			database.Equal(database.Col(domain.FlowDefinitionFieldName), ref.Name),
		),
		Pagination: database.Page[domain.FlowDefinitionField]{Limit: 1},
	}, FlowDefinitionQueryOptions{LatestRevisionPerName: true})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the flow definition")
	}
	if len(result.Items) == 0 {
		return nil, domain.ErrLoginInvalid(map[string]string{"flow_definition": ref.Name}).
			WithMessage("the project has no flow definition named " + ref.Name)
	}
	return result.Items[0], nil
}

// checkBody checks a body against the project as it is now: the targets are
// the project's and no other login serves them, every connection exists, and
// no policy loosens the floor.
func (s *LoginService) checkBody(ctx context.Context, projectID, slug string, body domain.LoginBody) error {
	normalized, err := domain.NormalizeLoginBody(body)
	if err != nil {
		return err
	}
	stmts := s.v2Pool.Statements()
	project, err := stmts.GetProjectByID(ctx, projectID)
	if isNoRowFound(err) {
		return domain.ErrProjectNotFound()
	}
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read the project")
	}
	if _, _, err := domain.ResolveDeploymentTargets(project.Origins, normalized.Targets.DeployTo()); err != nil {
		return err
	}
	others, err := stmts.ListLogins(ctx, projectID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to list logins")
	}
	for _, other := range others {
		if other.Slug == slug {
			continue
		}
		if normalized.Targets.Primary && other.Body.Targets.Primary {
			return domain.ErrLoginTargetTaken(map[string]string{"target": "primary", "login": other.Slug}).
				WithMessage("login " + other.Slug + " already serves the primary origins")
		}
		for _, url := range normalized.Targets.PreviewURLs {
			if slices.Contains(other.Body.Targets.PreviewURLs, url) {
				return domain.ErrLoginTargetTaken(map[string]string{"target": url, "login": other.Slug}).
					WithMessage("login " + other.Slug + " already serves " + url)
			}
		}
	}
	for _, slug := range normalized.Connections {
		if _, err := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldSlug, slug)); err != nil {
			if isNoRowFound(err) {
				return domain.ErrLoginConnectionNotFound(map[string]string{"connection": slug}).
					WithMessage("the project has no connection " + slug)
			}
			return domain.ErrInternal(err).WithMessage("failed to read the connection")
		}
	}
	for _, p := range normalized.Policies {
		floor, err := getPolicy(ctx, stmts, projectID, p.Operation)
		var floorConfig []byte
		switch {
		case isNoRowFound(err):
		case err != nil:
			return domain.ErrInternal(err).WithMessage("failed to read the project's policy")
		default:
			floorConfig = floor.Config
		}
		loosened, err := domain.LoginPolicyLoosens(p.Operation, floorConfig, p.Config)
		if err != nil {
			return err
		}
		if len(loosened) > 0 {
			return domain.ErrLoginLoosensFloor(domain.LoginLoosensFloorDetails{Operation: p.Operation, Settings: loosened}).
				WithMessage("login policy " + p.Operation + " is weaker than the project's in " + joinSettings(loosened))
		}
	}
	return nil
}

func joinSettings(settings []string) string {
	out := ""
	for i, s := range settings {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

// store appends body as the login's newest revision, creating the login on
// its first save, and makes it live.
func (s *LoginService) store(ctx context.Context, projectID, slug string, body domain.LoginBody) (*LoginOutput, error) {
	body, err := domain.NormalizeLoginBody(body)
	if err != nil {
		return nil, err
	}
	actor, _ := audit.ActorFromContext(ctx)
	var login *domain.Login
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		current, err := stmts.GetLogin(ctx, projectID, slug)
		if isNoRowFound(err) {
			login = &domain.Login{ProjectID: projectID, Slug: slug, Body: body, CreatedBy: actor.ActorID, CreatedByType: actor.ActorType}
			return stmts.CreateLogin(ctx, login)
		}
		if err != nil {
			return err
		}
		if err := stmts.LockLogin(ctx, projectID, current.ID); err != nil {
			return err
		}
		login = &domain.Login{
			ProjectID: projectID, ID: current.ID, Slug: slug, Body: body,
			CreatedBy: actor.ActorID, CreatedByType: actor.ActorType, CreatedAt: current.CreatedAt,
		}
		return stmts.ReviseLogin(ctx, login)
	})
	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil, domain.ErrLoginRevisionConflict()
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to save the login")
	}
	message := "save"
	if body.RevertedFrom != nil {
		message = "revert to " + *body.RevertedFrom
	}
	live, err := s.goLive(ctx, login, "login "+slug+": "+message)
	if err != nil {
		return nil, err
	}
	return &LoginOutput{Login: login, Live: live, Created: true}, nil
}

// goLive compiles the login revision with the project's library into a
// release and deploys it to the login's targets. A release that pins the
// same set as one already served is not deployed again.
func (s *LoginService) goLive(ctx context.Context, login *domain.Login, message string) (domain.LoginLive, error) {
	release, err := s.compile(ctx, login, message)
	if err != nil {
		return domain.LoginLive{}, err
	}
	in := DeployInput{
		ProjectID: login.ProjectID,
		ReleaseID: release.ID,
		To:        login.Body.Targets.DeployTo(),
		Reason:    domain.DeploymentReasonDeploy,
		Message:   &message,
	}
	if !login.Body.Targets.Primary {
		// A login is live until it is saved elsewhere, so its preview URLs
		// take the longest lifetime a deploy may give.
		ttl := domain.MaxPreviewTTL
		in.TTL = &ttl
	}
	out, err := s.deployments.Deploy(ctx, in)
	if err != nil {
		return domain.LoginLive{}, err
	}
	return domain.LoginLive{ReleaseID: release.ID, DeploymentID: out.Deployment.ID}, nil
}

// compile is the release a login revision serves: the revision itself, its
// flow definitions and branding as it pinned them, and the project's library
// at its newest revisions.
func (s *LoginService) compile(ctx context.Context, login *domain.Login, message string) (*domain.Release, error) {
	if s.releases == nil {
		return nil, domain.ErrInternal(errors.New("login service has no release service"))
	}
	stmts := s.v2Pool.Statements()
	projectID := login.ProjectID
	content := domain.ReleaseContent{Login: login}

	for _, flow := range login.Body.Flows {
		definition, err := stmts.GetFlowDefinitionByID(ctx, projectID, flow.RevisionID)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the login's flow definition " + flow.Name)
		}
		content.FlowDefinitions = append(content.FlowDefinitions, definition)
	}
	if login.Body.BrandingRevisionID != "" {
		b, err := stmts.GetBrandingByID(ctx, projectID, login.Body.BrandingRevisionID)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the login's branding")
		}
		content.Branding = b
	}
	for _, slug := range login.Body.Connections {
		connection, err := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldSlug, slug))
		if err != nil {
			if isNoRowFound(err) {
				return nil, domain.ErrLoginConnectionNotFound(map[string]string{"connection": slug}).
					WithMessage("login " + login.Slug + " offers connection " + slug + ", which the project no longer has")
			}
			return nil, domain.ErrInternal(err).WithMessage("failed to read the connection " + slug)
		}
		content.IDPConnections = append(content.IDPConnections, connection)
	}

	// The floor: every policy of the project at its newest revision. The
	// login's own policies tighten it at sign-in (ResolvePolicy), read from
	// the login revision the release pins.
	policies, err := stmts.ListPolicies(ctx, policystore.ListOptions(projectID, "", libraryPageLimit))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the project's policies")
	}
	content.Policies = policies.Items

	settings, err := stmts.ListOAuthSettings(ctx, oauthsettings.ListOptions(projectID, 1))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the OAuth settings")
	}
	if len(settings.Items) > 0 {
		content.OAuth = settings.Items[0]
	}

	// Declared applications are pinned at their newest revision; a
	// registered one is served at its newest revision anyway.
	orderBy, err := listOrderBy(nil, domain.ApplicationFieldCreatedAt, database.OrderAsc, applicationField, domain.ApplicationFieldID)
	if err != nil {
		return nil, err
	}
	applications, err := stmts.ListApplications(ctx, &database.ListOptions[domain.ApplicationField]{
		Filter:     database.Equal(database.Col(domain.ApplicationFieldProjectID), projectID),
		Pagination: database.Page[domain.ApplicationField]{Limit: libraryPageLimit, OrderBy: orderBy},
	})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the project's applications")
	}
	for _, application := range applications.Items {
		if application.IsDeclared {
			content.Applications = append(content.Applications, application)
		}
	}

	// The user schemas the flows run against, and the connections the flows
	// and schemas name, at their newest revisions.
	if err := s.releases.autoPinReferences(ctx, stmts, projectID, &content); err != nil {
		return nil, err
	}
	out, err := s.releases.createFromContent(ctx, projectID, content, domain.ReleaseMetadata{Message: &message})
	if err != nil {
		return nil, err
	}
	return out.Release, nil
}

// live is where a login's newest revision is served: the newest deployment
// whose release pins that revision. Best effort: a read failure answers
// empty.
func (s *LoginService) live(ctx context.Context, login *domain.Login) domain.LoginLive {
	stmts := s.v2Pool.Statements()
	var origin string
	if login.Body.Targets.Primary {
		project, err := stmts.GetProjectByID(ctx, login.ProjectID)
		if err != nil {
			return domain.LoginLive{}
		}
		primary, err := domain.PrimaryOrigins(project.Origins)
		if err != nil || len(primary) == 0 {
			return domain.LoginLive{}
		}
		origin = primary[0]
	} else if len(login.Body.Targets.PreviewURLs) > 0 {
		origin = login.Body.Targets.PreviewURLs[0]
	}
	if origin == "" {
		return domain.LoginLive{}
	}
	dep, err := stmts.GetLiveDeployment(ctx, login.ProjectID, origin, time.Now())
	if err != nil {
		return domain.LoginLive{}
	}
	release, err := stmts.GetReleaseByID(ctx, login.ProjectID, dep.ReleaseID)
	if err != nil {
		return domain.LoginLive{}
	}
	pin, ok := release.Pins(domain.ReleasePointerKindLogin)[login.Slug]
	if !ok || pin.RevisionID != login.RevisionID {
		return domain.LoginLive{}
	}
	return domain.LoginLive{ReleaseID: release.ID, DeploymentID: dep.ID}
}

// loginPolicy is the policy the login revision a request's release pins
// adds to the floor for operation, nil when the release pins no login or the
// login tightens nothing for it.
func loginPolicy(ctx context.Context, stmts AllStatements, projectID, operation string) (*domain.Login, *domain.LoginPolicy, error) {
	pins, err := runtimePins(ctx, domain.ReleasePointerKindLogin)
	if err != nil {
		return nil, nil, err
	}
	for _, pin := range pins {
		login, err := stmts.GetLoginRevision(ctx, projectID, pin.RevisionID)
		if err != nil {
			return nil, nil, domain.ErrInternal(err).WithMessage("release pins a missing login revision")
		}
		return login, login.Body.Policy(operation), nil
	}
	return nil, nil, nil
}
