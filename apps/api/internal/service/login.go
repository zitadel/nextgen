package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// POC: logins on live config.
//
// A login is what a person or an agent edits: which flows run, which
// connections are offered, the branding, and policies that tighten the
// project's floor. Saving one is a plain write of a new revision; with live
// config on (RuntimeResolver.WithLiveConfig) the next request is served it.
// Nothing is compiled, released or deployed, and a write to anything a login
// uses (a connection, a policy, a flow) is live the same way.
//
// The history is kept for audit and undo: Revert writes an earlier
// revision's content as the newest one.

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

// LoginService saves, reads and reverts logins.
type LoginService struct {
	v2Pool   *DB
	policies *PolicyService
	// live is whether the server serves live config; without it a saved
	// login serves nothing.
	live bool
}

// NewLoginService wires the login service.
func NewLoginService(v2Pool *DB, policies *PolicyService, live bool) *LoginService {
	return &LoginService{v2Pool: v2Pool, policies: policies, live: live}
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
	return &LoginOutput{Login: login, Live: s.liveAt(login)}, nil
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
		out = append(out, &LoginOutput{Login: login, Live: s.liveAt(login)})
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
		if err := admitLoginPreviews(ctx, stmts, projectID, body.Targets); err != nil {
			return err
		}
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
	return &LoginOutput{Login: login, Live: s.liveAt(login), Created: true}, nil
}

// liveAt is where a login's newest revision is live: on live config, at
// once, under the live ids a sign-in seals; otherwise nowhere.
func (s *LoginService) liveAt(login *domain.Login) domain.LoginLive {
	if !s.live {
		return domain.LoginLive{}
	}
	return domain.LoginLive{ReleaseID: domain.LiveReleaseIDFor(login.Slug), DeploymentID: domain.LiveDeploymentID}
}

// admitLoginPreviews opens a login's preview URLs to the project's origin
// gate for the longest lifetime a preview may have, renewed on every save.
// A preview URL is only an origin here: it is served live config like any
// other.
func admitLoginPreviews(ctx context.Context, stmts AllStatements, projectID string, targets domain.LoginTargets) error {
	if len(targets.PreviewURLs) == 0 {
		return nil
	}
	now := time.Now()
	return stmts.UpsertPreviews(ctx, projectID, targets.PreviewURLs, now.Add(domain.MaxPreviewTTL), now)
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
