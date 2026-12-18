package service

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/oauthsettings"
	"github.com/zitadel/nextgen/internal/storage/policystore"
)

// CreateLoginInput names a Login and the flow definitions it serves.
type CreateLoginInput struct {
	ProjectID string
	Slug      string
	Flows     []string
}

// SetApplicationLoginInput changes an application's live settings. A nil
// field keeps what the application has; an empty Login removes its Login.
type SetApplicationLoginInput struct {
	ProjectID     string
	ApplicationID string
	Login         *string
	Origins       *[]string
}

// LoginView is a Login with what it serves compared to what was saved since.
type LoginView struct {
	Login *domain.Login
	// Version names what the Login serves, empty before its first update.
	Version string
	// Applications are the applications that chose the Login.
	Applications []*domain.ApplicationLogin
	// Updates are the resources saved since the Login was last updated.
	Updates []LoginUpdate
	// WouldSucceed is whether updating the Login to all of them would hold.
	WouldSucceed bool
	Reasons      []domain.IntegrityFailure
}

// LoginUpdate is one resource a Login can move to, and whether moving to it
// alone would hold.
type LoginUpdate struct {
	Resource     string
	WouldSucceed bool
	Reasons      []domain.IntegrityFailure
}

// LoginToUpdate is a Login that serves an older revision of a saved resource.
type LoginToUpdate struct {
	Login        string
	WouldSucceed bool
	// Only names the saved resource when the Login could take it alone and
	// not everything saved since its last update.
	Only    []string
	Reasons []domain.IntegrityFailure
}

// UpdateLoginInput moves a Login to the newest revisions of what it uses, or
// of Resources only.
type UpdateLoginInput struct {
	ProjectID       string
	Slug            string
	Resources       []string
	ExpectedVersion *string
	DryRun          bool
}

// UpdateLoginOutput reports what an update changed. Updated is false for a
// dry run and for a Login that already served everything.
type UpdateLoginOutput struct {
	Login   string
	Version string
	Updated bool
	Changed []string
	// Reasons is why UpdateAll skipped the Login.
	Reasons []domain.IntegrityFailure
}

// RevertLoginInput names an earlier version of the Login to serve again.
type RevertLoginInput struct {
	ProjectID       string
	Slug            string
	ToVersion       string
	ExpectedVersion *string
}

// LoginService serves projects in the pinned_logins integrity mode: a save
// changes nothing a Login serves, and a Login moves to newer revisions only
// when it is updated.
type LoginService struct {
	v2Pool      *DB
	releases    *releaseService
	deployments *DeploymentService
	now         func() time.Time
}

// NewLoginService builds the service over the release and deployment
// services it drives.
func NewLoginService(v2Pool *DB, releases ReleaseService, deployments *DeploymentService) *LoginService {
	concrete, _ := releases.(*releaseService)
	return &LoginService{v2Pool: v2Pool, releases: concrete, deployments: deployments, now: time.Now}
}

var loginSlug = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// maxLoginUpdateAttempts bounds how often an update retries after losing a race.
const maxLoginUpdateAttempts = 3

// Pinned reports whether the project is in the pinned_logins integrity mode.
func (s *LoginService) Pinned(ctx context.Context, projectID string) (_ bool, err error) {
	ctx, end := startSpan(ctx, "LoginService.Pinned")
	defer end(&err)

	mode, err := projectIntegrityMode(ctx, s.v2Pool.Statements(), projectID)
	return mode == domain.IntegrityModePinnedLogins, err
}

// requireMode refuses a project in any other integrity mode.
func (s *LoginService) requireMode(ctx context.Context, stmts ProjectStatements, projectID string) error {
	mode, err := projectIntegrityMode(ctx, stmts, projectID)
	if err != nil {
		return err
	}
	if mode != domain.IntegrityModePinnedLogins {
		return domain.ErrIntegrityModeMismatch(mode)
	}
	return nil
}

// Create adds a Login. It serves nothing until its first update.
func (s *LoginService) Create(ctx context.Context, input CreateLoginInput) (_ *LoginView, err error) {
	ctx, end := startSpan(ctx, "LoginService.Create")
	defer end(&err)

	if !loginSlug.MatchString(input.Slug) {
		return nil, domain.ErrLoginInvalid().WithMessage("slug must start with a lowercase letter and use only lowercase letters, digits and -")
	}
	if len(input.Flows) == 0 {
		return nil, domain.ErrLoginInvalid().WithMessage("a Login needs at least one flow")
	}
	entity := &domain.Login{ProjectID: input.ProjectID, Slug: input.Slug, CreatedAt: s.now().UTC()}
	for _, flow := range input.Flows {
		if !slices.Contains(entity.Flows, flow) {
			entity.Flows = append(entity.Flows, flow)
		}
	}
	slices.Sort(entity.Flows)

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.LockProject(ctx, input.ProjectID); err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		if err := s.requireMode(ctx, stmts, input.ProjectID); err != nil {
			return err
		}
		return stmts.CreateLogin(ctx, entity)
	})
	if err != nil {
		if _, taken := errors.AsType[*database.UniqueError](err); taken {
			return nil, domain.ErrLoginAlreadyExists()
		}
		return nil, loginError(err, "failed to create the Login")
	}
	return s.view(ctx, s.v2Pool.Statements(), s.releases, entity)
}

// SetApplicationLogin changes the Login an application chose and the origins
// that belong to it. It applies at once: the application is served by the
// Login's live version from the next request on. A Login that does not exist
// or was never updated is refused with domain.ErrIntegrityWouldBreak.
func (s *LoginService) SetApplicationLogin(ctx context.Context, input SetApplicationLoginInput) (_ *domain.ApplicationLogin, err error) {
	ctx, end := startSpan(ctx, "LoginService.SetApplicationLogin")
	defer end(&err)

	var settings *domain.ApplicationLogin
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		// Under the project lock, so two applications cannot take one origin.
		project, err := stmts.LockAndGetProject(ctx, input.ProjectID)
		if err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		settings, err = s.applicationLogin(ctx, stmts, project, input)
		if err != nil {
			return err
		}
		return stmts.SetApplicationLogin(ctx, settings)
	})
	if err != nil {
		return nil, loginError(err, "failed to set the application's Login")
	}
	return settings, nil
}

// CheckApplicationLogin reports whether SetApplicationLogin would accept the
// Login, for a caller that creates the application first. chooses is false
// when the caller sets origins only.
func (s *LoginService) CheckApplicationLogin(ctx context.Context, projectID, applicationSlug, login string, chooses bool) (err error) {
	ctx, end := startSpan(ctx, "LoginService.CheckApplicationLogin")
	defer end(&err)

	stmts := s.v2Pool.Statements()
	if err := s.requireMode(ctx, stmts, projectID); err != nil {
		return err
	}
	if !chooses || login == "" {
		return nil
	}
	if err := chosenLogin(ctx, stmts, projectID, applicationSlug, login); err != nil {
		return loginError(err, "failed to read the Login")
	}
	return nil
}

// GetApplicationLogin returns an application's live settings, empty ones for
// an application that never set any.
func (s *LoginService) GetApplicationLogin(ctx context.Context, projectID, applicationID string) (_ *domain.ApplicationLogin, err error) {
	ctx, end := startSpan(ctx, "LoginService.GetApplicationLogin")
	defer end(&err)

	settings, err := s.v2Pool.Statements().GetApplicationLogin(ctx, projectID, applicationID)
	if isNoRowFound(err) {
		return &domain.ApplicationLogin{ProjectID: projectID, ApplicationID: applicationID, Origins: []string{}}, nil
	}
	if err != nil {
		return nil, loginError(err, "failed to read the application's Login")
	}
	return settings, nil
}

// applicationLogin is the application's live settings with input applied,
// checked against the project and its other applications.
func (s *LoginService) applicationLogin(ctx context.Context, stmts AllStatements, project *domain.Project, input SetApplicationLoginInput) (*domain.ApplicationLogin, error) {
	if err := s.requireMode(ctx, stmts, project.ID); err != nil {
		return nil, err
	}
	application, err := stmts.GetApplication(ctx, applicationBy(project.ID, domain.ApplicationFieldID, input.ApplicationID))
	if err != nil {
		if isNoRowFound(err) {
			return nil, domain.ErrApplicationNotFound()
		}
		return nil, err
	}
	others, err := stmts.ListApplicationLogins(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	settings := &domain.ApplicationLogin{ProjectID: project.ID, ApplicationID: application.ID, Slug: application.Slug, Origins: []string{}}
	for _, other := range others {
		if other.ApplicationID == application.ID {
			settings.Login, settings.Origins = other.Login, other.Origins
		}
	}
	if input.Login != nil {
		if *input.Login != "" {
			if err := chosenLogin(ctx, stmts, project.ID, application.Slug, *input.Login); err != nil {
				return nil, err
			}
		}
		settings.Login = *input.Login
	}
	if input.Origins == nil {
		return settings, nil
	}
	primary, err := domain.PrimaryOrigins(project.Origins)
	if err != nil {
		return nil, err
	}
	settings.Origins = []string{}
	for _, origin := range *input.Origins {
		normalized, err := domain.NormalizeOrigin(origin)
		if err != nil {
			return nil, domain.ErrLoginInvalid().WithMessage(origin + " is not an origin")
		}
		if !slices.Contains(primary, normalized) {
			return nil, domain.ErrLoginInvalid().WithMessage(normalized + " is not a primary origin of the project")
		}
		for _, other := range others {
			if other.ApplicationID != application.ID && slices.Contains(other.Origins, normalized) {
				return nil, domain.ErrLoginInvalid().WithMessage(normalized + " already belongs to the application " + other.Slug)
			}
		}
		if !slices.Contains(settings.Origins, normalized) {
			settings.Origins = append(settings.Origins, normalized)
		}
	}
	slices.Sort(settings.Origins)
	return settings, nil
}

// chosenLogin refuses a Login an application cannot choose: one the project
// does not have, or one that was never updated and so serves nothing.
func chosenLogin(ctx context.Context, stmts LoginStatements, projectID, applicationSlug, login string) error {
	failure := domain.IntegrityFailure{Resource: "application/" + applicationSlug, Field: "login"}
	if _, err := stmts.GetLogin(ctx, projectID, login); err != nil {
		if !isNoRowFound(err) {
			return err
		}
		failure.Rule, failure.Message = domain.IntegrityRuleLoginNotFound, "the project has no Login "+login
		return domain.ErrIntegrityWouldBreak([]domain.IntegrityFailure{failure})
	}
	if _, err := stmts.GetLiveLoginVersion(ctx, projectID, login); err != nil {
		if !isNoRowFound(err) {
			return err
		}
		failure.Rule, failure.Message = domain.IntegrityRuleLoginNotLive, "the Login "+login+" was never updated, so it serves nothing yet"
		return domain.ErrIntegrityWouldBreak([]domain.IntegrityFailure{failure})
	}
	return nil
}

// List returns the project's Logins, each as Get returns it.
func (s *LoginService) List(ctx context.Context, projectID string) (_ []*LoginView, err error) {
	ctx, end := startSpan(ctx, "LoginService.List")
	defer end(&err)

	stmts := s.v2Pool.Statements()
	if err := s.requireMode(ctx, stmts, projectID); err != nil {
		return nil, err
	}
	logins, err := stmts.ListLogins(ctx, projectID)
	if err != nil {
		return nil, loginError(err, "failed to list the Logins")
	}
	views := make([]*LoginView, len(logins))
	for i, login := range logins {
		if views[i], err = s.view(ctx, stmts, s.releases, login); err != nil {
			return nil, err
		}
	}
	return views, nil
}

// Get returns one Login, with the resources saved since it was last updated
// and whether it can move to them.
func (s *LoginService) Get(ctx context.Context, projectID, slug string) (_ *LoginView, err error) {
	ctx, end := startSpan(ctx, "LoginService.Get")
	defer end(&err)

	stmts := s.v2Pool.Statements()
	if err := s.requireMode(ctx, stmts, projectID); err != nil {
		return nil, err
	}
	login, err := getLogin(ctx, stmts, projectID, slug)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, stmts, s.releases, login)
}

// ToUpdate lists the Logins that serve an older revision of the resource
// just saved, or nothing yet. WouldSucceed is about everything saved since
// the Login's last update; Only names the saved resource when it alone would hold.
func (s *LoginService) ToUpdate(ctx context.Context, projectID string, kind domain.ReleasePointerKind, handle string) (_ []LoginToUpdate, err error) {
	ctx, end := startSpan(ctx, "LoginService.ToUpdate")
	defer end(&err)

	stmts := s.v2Pool.Statements()
	logins, err := stmts.ListLogins(ctx, projectID)
	if err != nil {
		return nil, loginError(err, "failed to list the Logins")
	}
	resource := loginResource(kind, handle)
	listed := []LoginToUpdate{}
	for _, login := range logins {
		plan, err := s.plan(ctx, stmts, s.releases, login)
		if err != nil {
			return nil, err
		}
		if plan.current != nil && !slices.Contains(plan.changed, resource) {
			continue
		}
		entry := LoginToUpdate{Login: login.Slug}
		if plan.current != nil {
			alone, err := s.check(ctx, s.releases, projectID, plan.moved([]string{resource}))
			if err != nil {
				return nil, err
			}
			if len(alone) == 0 {
				entry.WouldSucceed = true
				// Everything saved since may not hold where the resource alone does.
				if len(plan.changed) > 1 && len(plan.reasons) > 0 {
					entry.WouldSucceed, entry.Reasons, entry.Only = false, plan.reasons, []string{resource}
				}
				listed = append(listed, entry)
				continue
			}
			entry.Reasons = alone
		} else {
			entry.Reasons = plan.reasons
		}
		entry.WouldSucceed = len(plan.reasons) == 0
		if entry.WouldSucceed {
			entry.Reasons = nil
		}
		listed = append(listed, entry)
	}
	return listed, nil
}

// Update moves a Login to the newest revisions of what it uses, or of the
// named resources only, and serves them on its origins. It answers
// domain.ErrIntegrityWouldBreak when the Login would not work and
// domain.ErrIntegrityVersionConflict for a stale ExpectedVersion.
func (s *LoginService) Update(ctx context.Context, input UpdateLoginInput) (_ *UpdateLoginOutput, err error) {
	ctx, end := startSpan(ctx, "LoginService.Update")
	defer end(&err)

	return s.write(ctx, input.ProjectID, input.Slug, input.ExpectedVersion, input.DryRun,
		func(ctx context.Context, releases *releaseService, plan *loginPlan) (string, []string, *string, error) {
			target, changed := plan.newest, plan.changed
			if len(input.Resources) > 0 {
				for _, resource := range input.Resources {
					if !plan.knows(resource) {
						return "", nil, nil, domain.ErrIntegrityWouldBreak([]domain.IntegrityFailure{{
							Resource: resource,
							Rule:     domain.IntegrityRuleUnresolvedReference,
							Message:  "the Login does not use " + resource,
						}})
					}
				}
				target = plan.moved(input.Resources)
				changed = slices.DeleteFunc(slices.Clone(plan.changed), func(resource string) bool {
					return !slices.Contains(input.Resources, resource)
				})
			}
			if plan.current != nil && len(changed) == 0 {
				return "", nil, nil, nil
			}
			if len(target) == 0 {
				return "", nil, nil, domain.ErrIntegrityWouldBreak(plan.reasons)
			}
			built, err := releases.Create(ctx, CreateReleaseInput{ProjectID: input.ProjectID, Pointers: createPointers(target)})
			if err != nil {
				return "", nil, nil, err
			}
			return built.Release.ID, changed, nil, nil
		})
}

// UpdateAll runs Update for every Login that would work on the newest
// revisions of what it uses, and reports each Login it skipped with why.
func (s *LoginService) UpdateAll(ctx context.Context, projectID string) (_ []*UpdateLoginOutput, err error) {
	ctx, end := startSpan(ctx, "LoginService.UpdateAll")
	defer end(&err)

	views, err := s.List(ctx, projectID)
	if err != nil {
		return nil, err
	}
	results := make([]*UpdateLoginOutput, 0, len(views))
	for _, view := range views {
		if !view.WouldSucceed {
			results = append(results, &UpdateLoginOutput{Login: view.Login.Slug, Version: view.Version, Reasons: view.Reasons})
			continue
		}
		result, err := s.Update(ctx, UpdateLoginInput{ProjectID: projectID, Slug: view.Login.Slug})
		if err != nil {
			refusal, refused := errors.AsType[domain.Error](err)
			details, _ := refusal.Details.(domain.IntegrityRefusalDetails)
			if !refused || len(details.Failures) == 0 {
				return nil, err
			}
			result = &UpdateLoginOutput{Login: view.Login.Slug, Version: view.Version, Reasons: details.Failures}
		}
		results = append(results, result)
	}
	return results, nil
}

// Revert makes an earlier version of the Login its live version again.
func (s *LoginService) Revert(ctx context.Context, input RevertLoginInput) (_ *UpdateLoginOutput, err error) {
	ctx, end := startSpan(ctx, "LoginService.Revert")
	defer end(&err)

	return s.write(ctx, input.ProjectID, input.Slug, input.ExpectedVersion, false,
		func(ctx context.Context, releases *releaseService, plan *loginPlan) (string, []string, *string, error) {
			stmts := releases.v2Pool.Statements()
			earlier, err := stmts.GetLoginVersion(ctx, input.ProjectID, input.Slug, input.ToVersion)
			if err != nil {
				if isNoRowFound(err) {
					return "", nil, nil, domain.ErrLoginVersionNotFound()
				}
				return "", nil, nil, err
			}
			release, err := stmts.GetReleaseByID(ctx, input.ProjectID, earlier.ReleaseID)
			if err != nil {
				return "", nil, nil, err
			}
			return release.ID, pointerChanges(plan.live, release.Pointers), &earlier.DeploymentID, nil
		})
}

// write runs one change of what a Login serves: decide picks the release, and
// write records it as the Login's newest version. The version is compared and
// written under the project lock, in one transaction.
func (s *LoginService) write(
	ctx context.Context, projectID, slug string, expected *string, dryRun bool,
	decide func(ctx context.Context, releases *releaseService, plan *loginPlan) (releaseID string, changed []string, revertedTo *string, err error),
) (*UpdateLoginOutput, error) {
	if s.releases == nil {
		return nil, domain.ErrInternal(errors.New("logins: no release service"))
	}
	for attempt := 1; ; attempt++ {
		output, err := s.writeOnce(ctx, projectID, slug, expected, dryRun, decide)
		if _, lost := errors.AsType[*database.UniqueError](err); lost && attempt < maxLoginUpdateAttempts {
			continue
		}
		if err != nil {
			return nil, loginError(err, "failed to update the Login")
		}
		return output, nil
	}
}

var errLoginDryRun = errors.New("logins: dry run")

func (s *LoginService) writeOnce(
	ctx context.Context, projectID, slug string, expected *string, dryRun bool,
	decide func(ctx context.Context, releases *releaseService, plan *loginPlan) (string, []string, *string, error),
) (*UpdateLoginOutput, error) {
	var output *UpdateLoginOutput
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		output = nil
		stmts := tx.Statements()
		// The release and the deployment each open a transaction of their
		// own; bound to this one they join it.
		bound := NewPool(joinedPool{tx})
		releases := *s.releases
		releases.v2Pool = bound
		deployments := *s.deployments
		deployments.v2Pool = bound

		if err := stmts.LockProject(ctx, projectID); err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		if err := s.requireMode(ctx, stmts, projectID); err != nil {
			return err
		}
		login, err := getLogin(ctx, stmts, projectID, slug)
		if err != nil {
			return err
		}
		plan, err := s.plan(ctx, stmts, &releases, login)
		if err != nil {
			return err
		}
		version := ""
		if plan.current != nil {
			version = plan.current.ID
		}
		// Compared with this Login's version, which no other Login moves.
		if expected != nil && *expected != version {
			return domain.ErrIntegrityVersionConflict(version)
		}
		releaseID, changed, revertedTo, err := decide(ctx, &releases, plan)
		if err != nil {
			return err
		}
		output = &UpdateLoginOutput{Login: slug, Version: version, Changed: changed}
		if releaseID == "" {
			return nil
		}
		if dryRun {
			return errLoginDryRun
		}
		// The deployment is for the code that reads one; its targets do not
		// decide who the version serves.
		create := CreateDeploymentInput{
			ProjectID:             projectID,
			ReleaseID:             releaseID,
			OriginKind:            domain.DeploymentOriginKindPrimary,
			CurrentPrimaryOrigins: true,
			Reason:                domain.DeploymentReasonDeploy,
		}
		if revertedTo != nil {
			create.Reason, create.RollbackTo = domain.DeploymentReasonRollback, revertedTo
		}
		deployed, err := deployments.Create(ctx, create)
		if err != nil {
			return err
		}
		written := &domain.LoginVersion{
			ProjectID:    projectID,
			Login:        slug,
			ReleaseID:    releaseID,
			DeploymentID: deployed.Deployment.ID,
			CreatedAt:    s.now().UTC(),
		}
		if err := stmts.CreateLoginVersion(ctx, written); err != nil {
			return err
		}
		output.Version, output.Updated = written.ID, true
		return nil
	})
	if err != nil && !errors.Is(err, errLoginDryRun) {
		return nil, err
	}
	return output, nil
}

// loginPlan is what a Login serves next to the newest revisions of what it uses.
type loginPlan struct {
	login *domain.Login
	// current is the Login's live version, nil before its first update.
	current *domain.LoginVersion
	live    []domain.ReleasePointer
	newest  []domain.ReleasePointer
	// changed are the resources whose newest revision the Login does not serve.
	changed []string
	// reasons is why the Login would not work on newest, empty when it would.
	reasons []domain.IntegrityFailure
}

// knows reports whether the Login uses the resource, now or after an update.
func (p *loginPlan) knows(resource string) bool {
	named := func(pointer domain.ReleasePointer) bool {
		return loginResource(pointer.Kind, pointer.Handle) == resource
	}
	return slices.ContainsFunc(p.newest, named) || slices.ContainsFunc(p.live, named)
}

// moved is what the Login serves with only the named resources at their
// newest revision.
func (p *loginPlan) moved(resources []string) []domain.ReleasePointer {
	target := slices.Clone(p.live)
	for _, pointer := range p.newest {
		resource := loginResource(pointer.Kind, pointer.Handle)
		if !slices.Contains(resources, resource) {
			continue
		}
		at := slices.IndexFunc(target, func(live domain.ReleasePointer) bool {
			return live.Kind == pointer.Kind && live.Handle == pointer.Handle
		})
		if at < 0 {
			target = append(target, pointer)
		} else {
			target[at] = pointer
		}
	}
	return target
}

// plan reads what the Login serves and the newest revisions of what it uses.
func (s *LoginService) plan(ctx context.Context, stmts AllStatements, releases *releaseService, login *domain.Login) (*loginPlan, error) {
	plan := &loginPlan{login: login}
	current, err := stmts.GetLiveLoginVersion(ctx, login.ProjectID, login.Slug)
	switch {
	case err == nil:
		release, err := stmts.GetReleaseByID(ctx, login.ProjectID, current.ReleaseID)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the Login's live version")
		}
		plan.current, plan.live = current, release.Pointers
	case !isNoRowFound(err):
		return nil, domain.ErrInternal(err).WithMessage("failed to read the Login's live version")
	}
	newest, missing, err := s.newestContent(ctx, stmts, releases, login)
	if err != nil {
		return nil, err
	}
	if plan.newest, err = newest.Pointers(); err != nil {
		return nil, err
	}
	plan.changed = pointerChanges(plan.live, plan.newest)
	if plan.reasons = missing; len(missing) == 0 {
		if plan.reasons, err = s.checkContent(ctx, releases, login.ProjectID, newest); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

// view is the Login as a read answers it.
func (s *LoginService) view(ctx context.Context, stmts AllStatements, releases *releaseService, login *domain.Login) (*LoginView, error) {
	plan, err := s.plan(ctx, stmts, releases, login)
	if err != nil {
		return nil, err
	}
	view := &LoginView{Login: login, Updates: []LoginUpdate{}, WouldSucceed: len(plan.reasons) == 0, Reasons: plan.reasons}
	chosen, err := stmts.ListApplicationLogins(ctx, login.ProjectID)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the applications of the Login")
	}
	view.Applications = slices.DeleteFunc(chosen, func(application *domain.ApplicationLogin) bool {
		return application.Login != login.Slug
	})
	if plan.current != nil {
		view.Version = plan.current.ID
	}
	for _, resource := range plan.changed {
		update := LoginUpdate{Resource: resource}
		if plan.current == nil {
			// Nothing is served yet, so no resource can move alone.
			update.WouldSucceed, update.Reasons = view.WouldSucceed, plan.reasons
		} else {
			if update.Reasons, err = s.check(ctx, releases, login.ProjectID, plan.moved([]string{resource})); err != nil {
				return nil, err
			}
			update.WouldSucceed = len(update.Reasons) == 0
		}
		view.Updates = append(view.Updates, update)
	}
	return view, nil
}

// newestContent assembles what the Login would serve on the newest revisions:
// its flows, every schema and identity provider those name, and the
// project's policies, branding, OAuth settings and declared applications.
// missing names each flow of the Login that does not exist.
func (s *LoginService) newestContent(ctx context.Context, stmts AllStatements, releases *releaseService, login *domain.Login) (_ domain.ReleaseContent, missing []domain.IntegrityFailure, _ error) {
	var content domain.ReleaseContent
	projectID := login.ProjectID
	// The caller's access to the project is decided; these reads are the
	// server's own, of every revision the Login would serve.
	ctx = WithAuthzListUnrestricted(ctx)
	for _, name := range login.Flows {
		flows, err := stmts.ListFlowDefinitions(ctx, &database.ListOptions[domain.FlowDefinitionField]{
			Filter: database.And(
				database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
				database.Equal(database.Col(domain.FlowDefinitionFieldName), name),
			),
			Pagination: database.Page[domain.FlowDefinitionField]{Limit: 1},
		}, FlowDefinitionQueryOptions{LatestRevisionPerName: true})
		if err != nil {
			return content, nil, domain.ErrInternal(err).WithMessage("failed to read the Login's flows")
		}
		if len(flows.Items) == 0 {
			missing = append(missing, domain.IntegrityFailure{
				Resource: loginResource(domain.ReleasePointerKindFlowDefinition, name),
				Rule:     domain.IntegrityRuleUnresolvedReference,
				Message:  "the flow " + name + " does not exist",
			})
			continue
		}
		content.FlowDefinitions = append(content.FlowDefinitions, flows.Items[0])
	}
	if err := releases.autoPinReferences(ctx, stmts, projectID, &content); err != nil {
		return content, nil, err
	}
	policies, err := stmts.ListPolicies(ctx, policystore.ListOptions(projectID, "", maxLoginResources))
	if err != nil {
		return content, nil, domain.ErrInternal(err).WithMessage("failed to read the project's policies")
	}
	content.Policies = policies.Items
	brandings, err := stmts.ListBrandings(ctx, branding.ListOptions(projectID, 1))
	if err != nil {
		return content, nil, domain.ErrInternal(err).WithMessage("failed to read the project's branding")
	}
	if len(brandings.Items) > 0 {
		content.Branding = brandings.Items[0]
	}
	settings, err := stmts.ListOAuthSettings(ctx, oauthsettings.ListOptions(projectID, 1))
	if err != nil {
		return content, nil, domain.ErrInternal(err).WithMessage("failed to read the project's OAuth settings")
	}
	if len(settings.Items) > 0 {
		content.OAuth = settings.Items[0]
	}
	return content, missing, nil
}

// maxLoginResources bounds the policies one Login reads.
const maxLoginResources = 200

// check reports why the Login would not work on the pointers, empty when it would.
func (s *LoginService) check(ctx context.Context, releases *releaseService, projectID string, pointers []domain.ReleasePointer) ([]domain.IntegrityFailure, error) {
	content, err := releases.loadContent(ctx, projectID, createPointers(pointers))
	if err != nil {
		return failuresOf(err)
	}
	return s.checkContent(ctx, releases, projectID, content)
}

func (s *LoginService) checkContent(ctx context.Context, releases *releaseService, projectID string, content domain.ReleaseContent) ([]domain.IntegrityFailure, error) {
	if _, err := releases.newReleaseEntity(ctx, projectID, content, domain.ReleaseMetadata{}); err != nil {
		return failuresOf(err)
	}
	return failuresOf(domain.ValidateRelease(content))
}

// failuresOf reads the failures of a refused check. Any other error stays one.
func failuresOf(err error) ([]domain.IntegrityFailure, error) {
	if err == nil {
		return nil, nil
	}
	refusal, ok := IntegrityRefusal(err)
	if !ok {
		return nil, err
	}
	details, _ := refusal.Details.(domain.IntegrityRefusalDetails)
	return details.Failures, nil
}

// loginResource names a resource as a Login's updates do: kind/handle.
func loginResource(kind domain.ReleasePointerKind, handle string) string {
	return kind.String() + "/" + handle
}

// pointerChanges names the resources of to that from pins at another
// revision, or not at all.
func pointerChanges(from, to []domain.ReleasePointer) []string {
	changed := []string{}
	for _, pointer := range to {
		if !slices.Contains(from, pointer) {
			changed = append(changed, loginResource(pointer.Kind, pointer.Handle))
		}
	}
	return changed
}

func createPointers(pointers []domain.ReleasePointer) []CreateReleasePointer {
	requested := make([]CreateReleasePointer, len(pointers))
	for i, pointer := range pointers {
		requested[i] = CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID}
	}
	return requested
}

func getLogin(ctx context.Context, stmts LoginStatements, projectID, slug string) (*domain.Login, error) {
	login, err := stmts.GetLogin(ctx, projectID, slug)
	if err != nil {
		if isNoRowFound(err) {
			return nil, domain.ErrLoginNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to read the Login")
	}
	return login, nil
}

// loginError keeps release and deployment codes from reaching the client of
// a project in the pinned_logins mode.
func loginError(err error, message string) error {
	if refusal, ok := IntegrityRefusal(err); ok {
		return refusal
	}
	de, ok := errors.AsType[domain.Error](err)
	if !ok {
		return domain.ErrInternal(err).WithMessage(message)
	}
	if domain.IsServerFault(err) {
		return de
	}
	if strings.HasPrefix(de.Code, domain.PrefixRelease.ErrorCodePrefix("")) ||
		strings.HasPrefix(de.Code, domain.PrefixDeployment.ErrorCodePrefix("")) {
		return domain.ErrIntegrityWouldBreak(integrityFailures("project", de))
	}
	return de
}

// joinedPool runs every transaction on the one it wraps.
type joinedPool struct {
	tx Statementer[AllStatements]
}

func (p joinedPool) Transaction(ctx context.Context, fn func(ctx context.Context, tx Statementer[AllStatements]) error) error {
	return fn(ctx, p.tx)
}

func (p joinedPool) Statements() AllStatements { return p.tx.Statements() }
