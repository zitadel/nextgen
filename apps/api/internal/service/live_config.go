package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"
	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/authz/appmodel"
	"github.com/zitadel/nextgen/internal/domain"
	configdefaults "github.com/zitadel/nextgen/packages/config/defaults"
)

// LiveConfigService serves a project's login config: the one configuration
// document of a project (schemas, flows, branding, identity providers,
// applications, policies and OAuth settings) that is live the moment it is
// applied. There is no release to build and no deployment to make: applying
// validates the whole config as a release build does, then serves it on every
// primary origin of the project in the same call.
//
// Underneath, a release still pins the revisions and a primary deployment
// still serves it, so the flow engine, the caches and the history are the
// ones a deploy used. Neither is part of the contract any more: a caller
// applies, reads and undoes a login config.
type LiveConfigService struct {
	releases    ReleaseService
	deployments *DeploymentService
	// builtinBase is the base the default schema and flows name their
	// built-in documents under (schema.builtin_public_base).
	builtinBase string
	// undone ends what an undone version let in; nil ends nothing.
	undone *UndoneVersionEnder
}

// NewLiveConfigService builds the service over the release and deployment
// services it drives. undone, when not nil, makes an undo end what the
// version it takes back let in (agent-authority.md §7).
func NewLiveConfigService(releases ReleaseService, deployments *DeploymentService, builtinBase string, undone *UndoneVersionEnder) *LiveConfigService {
	return &LiveConfigService{releases: releases, deployments: deployments, builtinBase: builtinBase, undone: undone}
}

// LiveConfig is what serves a project now: the release the newest primary
// deployment serves, and that deployment. A project with no primary origin
// yet has its login config applied but served nowhere: Release is the
// project's newest release and Deployment is nil, and the first primary
// origin added serves it. Both are nil for a project whose login config was
// never applied.
type LiveConfig struct {
	Release    *domain.Release
	Deployment *domain.Deployment
}

// ResourceKey names one resource of a login config: its kind and handle.
type ResourceKey struct {
	Kind   domain.ReleasePointerKind
	Handle string
}

// ApplyLoginConfigInput is a change to a project's login config. Bundle holds
// the resources to set: each replaces the live resource of the same kind and
// handle, or adds it. Remove names resources to drop. A resource neither
// names stays as it is live.
type ApplyLoginConfigInput struct {
	ProjectID string
	Bundle    BuildReleaseInput
	Remove    []ResourceKey
	Message   *string
	// ExpectedVersion, when set, applies only while that version is live, so
	// two writers cannot overwrite each other unseen.
	ExpectedVersion *string
}

// ApplyLoginConfigOutput is the login config live after an apply.
type ApplyLoginConfigOutput struct {
	Live LiveConfig
	// Changed is false when the config applied is the one already live.
	Changed bool
}

// Live reads what serves the project now.
func (s *LiveConfigService) Live(ctx context.Context, projectID string) (_ LiveConfig, err error) {
	ctx, end := startSpan(ctx, "LiveConfigService.Live")
	defer end(&err)

	deployment, err := newestPrimary(ctx, s.deployments.v2Pool.Statements(), projectID)
	if err != nil {
		return LiveConfig{}, domain.ErrInternal(err).WithMessage("failed to read the live login config")
	}
	if deployment == nil {
		// Applied before the project had a primary origin to serve it on.
		listed, err := s.releases.List(WithAuthzListUnrestricted(ctx), ListReleasesInput{ProjectID: projectID, Limit: 1})
		if err != nil {
			return LiveConfig{}, err
		}
		if len(listed.Items) == 0 {
			return LiveConfig{}, nil
		}
		return LiveConfig{Release: listed.Items[0]}, nil
	}
	release, err := s.releases.Get(ctx, projectID, deployment.ReleaseID)
	if err != nil {
		return LiveConfig{}, err
	}
	return LiveConfig{Release: release, Deployment: deployment}, nil
}

// Apply validates the project's login config with the change applied and
// makes it live on every primary origin of the project, in one step.
func (s *LiveConfigService) Apply(ctx context.Context, input ApplyLoginConfigInput) (_ *ApplyLoginConfigOutput, err error) {
	ctx, end := startSpan(ctx, "LiveConfigService.Apply")
	defer end(&err)

	live, err := s.Live(ctx, input.ProjectID)
	if err != nil {
		return nil, err
	}
	if input.ExpectedVersion != nil {
		current := ""
		if live.Release != nil {
			current = live.Release.ID
		}
		if current != *input.ExpectedVersion {
			return nil, domain.ErrLoginConfigConflict(current)
		}
	}

	// What stays: the live config minus what the change removes.
	var base []domain.ReleasePointer
	removed := make(map[ResourceKey]bool, len(input.Remove))
	if live.Release != nil {
		for _, key := range input.Remove {
			removed[key] = true
		}
	}
	if live.Release != nil {
		for _, pointer := range live.Release.Pointers {
			if !removed[ResourceKey{Kind: pointer.Kind, Handle: pointer.Handle}] {
				base = append(base, pointer)
			}
		}
	}
	for _, key := range input.Remove {
		if !live.has(key) {
			return nil, domain.ErrLoginConfigInvalid(fmt.Sprintf("remove: the live login config has no %s %q", key.Kind, key.Handle))
		}
	}

	if err := s.checkAuthorizationChange(ctx, input, live, removed); err != nil {
		return nil, err
	}

	var release *domain.Release
	if !domain.BundleEmpty(bundleShapeInput(input.Bundle)) {
		// What changes: the resources the bundle carries, each stored as a
		// revision (an unchanged one reuses the revision it matches), merged
		// with what stays and checked as one config, in one transaction: a
		// refused change stores nothing.
		input.Bundle.ProjectID = input.ProjectID
		input.Bundle.Message = input.Message
		input.Bundle.Base = base
		built, err := s.releases.Build(ctx, input.Bundle)
		if err != nil {
			return nil, err
		}
		release = built.Release
	} else {
		if len(base) == 0 {
			return nil, domain.ErrLoginConfigInvalid("the login config would hold nothing: send at least one resource")
		}
		create := CreateReleaseInput{ProjectID: input.ProjectID, Message: input.Message}
		for _, pointer := range base {
			create.Pointers = append(create.Pointers, CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID})
		}
		// The whole config is checked here, as one: a flow and the schema
		// it names, the identity providers a step offers, and so on.
		created, err := s.releases.Create(ctx, create)
		if err != nil {
			return nil, err
		}
		release = created.Release
	}

	// An unchanged config is served again on the origins the project lists
	// now, which an origin added since may have changed.
	changed := live.Release == nil || live.Release.ID != release.ID
	deployment, err := s.serve(ctx, input.ProjectID, release.ID, input.Message, live.Deployment)
	if err != nil {
		return nil, err
	}
	if err := s.emitModelUpdated(ctx, live.Release, release); err != nil {
		return nil, err
	}
	return &ApplyLoginConfigOutput{Live: LiveConfig{Release: release, Deployment: deployment}, Changed: changed}, nil
}

// has reports whether the live config holds the resource.
func (l LiveConfig) has(key ResourceKey) bool {
	if l.Release == nil {
		return false
	}
	for _, pointer := range l.Release.Pointers {
		if pointer.Kind == key.Kind && pointer.Handle == key.Handle {
			return true
		}
	}
	return false
}

// Serve makes the live login config live again on the origins the project
// lists now, after an origin was added or removed. A project with nothing
// live is left alone.
func (s *LiveConfigService) Serve(ctx context.Context, projectID string) (err error) {
	ctx, end := startSpan(ctx, "LiveConfigService.Serve")
	defer end(&err)

	// A change applied between the read and the serve served the origins
	// it saw; read again and serve what is live now.
	for attempt := 0; ; attempt++ {
		live, err := s.Live(ctx, projectID)
		if err != nil || live.Release == nil {
			return err
		}
		_, err = s.serve(ctx, projectID, live.Release.ID, nil, live.Deployment)
		if err == nil || attempt == 2 || !errors.Is(err, domain.ErrLoginConfigConflict("")) {
			return err
		}
	}
}

// Undo makes the login config that was live before the current change live
// again, on the project's primary origins. Undoing twice goes back two
// changes: an undo records the deployment it went back to, and the next undo
// starts from there.
func (s *LiveConfigService) Undo(ctx context.Context, projectID string, expectedVersion *string) (_ LiveConfig, err error) {
	ctx, end := startSpan(ctx, "LiveConfigService.Undo")
	defer end(&err)

	live, err := s.Live(ctx, projectID)
	if err != nil {
		return LiveConfig{}, err
	}
	if live.Release == nil || live.Deployment == nil {
		return LiveConfig{}, domain.ErrLoginConfigInvalid("the project has no login config to undo")
	}
	if expectedVersion != nil && *expectedVersion != live.Release.ID {
		return LiveConfig{}, domain.ErrLoginConfigConflict(live.Release.ID)
	}
	// The caller checked access to the project; the history read is the
	// service's own, not a list the caller filters.
	history, err := s.deployments.List(WithAuthzListUnrestricted(ctx), ListDeploymentsInput{ProjectID: projectID, Limit: undoHistory})
	if err != nil {
		return LiveConfig{}, err
	}
	target := undoTarget(history.Items, live.Deployment)
	if target == nil {
		return LiveConfig{}, domain.ErrLoginConfigInvalid("there is no earlier login config to go back to")
	}
	message := "undo"
	out, err := s.deployments.Create(ctx, CreateDeploymentInput{
		ProjectID:             projectID,
		ReleaseID:             target.ReleaseID,
		OriginKind:            domain.DeploymentOriginKindPrimary,
		CurrentPrimaryOrigins: true,
		Reason:                domain.DeploymentReasonRollback,
		Message:               &message,
		RollbackTo:            &target.ID,
		ExpectedDeploymentID:  &live.Deployment.ID,
	})
	if err != nil {
		if errors.Is(err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{})) {
			return LiveConfig{}, domain.ErrLoginConfigConflict("")
		}
		return LiveConfig{}, err
	}
	release, err := s.releases.Get(ctx, projectID, target.ReleaseID)
	if err != nil {
		return LiveConfig{}, err
	}
	if err := s.endUndone(ctx, live.Release, release); err != nil {
		return LiveConfig{}, err
	}
	if err := s.emitModelUpdated(ctx, live.Release, release); err != nil {
		return LiveConfig{}, err
	}
	return LiveConfig{Release: release, Deployment: out.Deployment}, nil
}

// endUndone ends the sessions and grants undone issued, when it let more in
// than target, the version the undo went back to. It runs after the old
// config is live again, so no sign-in can start under undone any more; an
// error leaves the undo done and says so, and the caller can undo nothing
// twice without expected_version naming the version now live.
func (s *LiveConfigService) endUndone(ctx context.Context, undone, target *domain.Release) error {
	if s.undone == nil || undone.ID == target.ID {
		return nil
	}
	letIn, err := s.undone.LetIn(ctx, undone, target)
	if err != nil {
		return err
	}
	if !letIn {
		return nil
	}
	return s.undone.End(ctx, undone.ProjectID, undone.ID)
}

// undoHistory is how many deployments back an undo looks.
const undoHistory = 100

// undoTarget is the primary deployment an undo from current goes back to, in
// history newest first. Two kinds of deployment are no change of their own:
// an undo stands for the deployment it went back to, so a second undo
// continues from there; and a deployment that served the release the one
// before it served, as an origin change or an unchanged apply does, stands
// for that one.
func undoTarget(history []*domain.Deployment, current *domain.Deployment) *domain.Deployment {
	var primaries []*domain.Deployment
	for _, deployment := range history {
		if deployment.OriginKind == domain.DeploymentOriginKindPrimary {
			primaries = append(primaries, deployment)
		}
	}
	index := func(id string) int {
		for i, deployment := range primaries {
			if deployment.ID == id {
				return i
			}
		}
		return -1
	}
	at := index(current.ID)
	if at < 0 {
		return nil
	}
	for steps := 0; steps <= len(primaries); steps++ {
		position := primaries[at]
		if position.Metadata.Reason == domain.DeploymentReasonRollback && position.Metadata.RollbackTo != nil {
			at = index(*position.Metadata.RollbackTo)
			if at < 0 {
				return nil
			}
			continue
		}
		if at+1 < len(primaries) && primaries[at+1].ReleaseID == position.ReleaseID {
			at++
			continue
		}
		break
	}
	position := primaries[at]
	for _, deployment := range primaries[at+1:] {
		if deployment.ReleaseID != position.ReleaseID {
			return deployment
		}
	}
	return nil
}

// serve deploys releaseID to every primary origin of the project, on the
// condition that what serves now is still current.
func (s *LiveConfigService) serve(ctx context.Context, projectID, releaseID string, message *string, current *domain.Deployment) (*domain.Deployment, error) {
	input := DeployInput{
		ProjectID: projectID,
		ReleaseID: releaseID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
		Message:   message,
	}
	if current != nil {
		input.ExpectedDeploymentID = &current.ID
	}
	out, err := s.deployments.Deploy(ctx, input)
	if err != nil {
		if errors.Is(err, domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{})) {
			return nil, domain.ErrLoginConfigConflict("")
		}
		if domain.IsDeploymentNoPrimaryOrigin(err) {
			// Nowhere to serve it yet: the first primary origin added
			// serves it. What served the origins removed stays the record.
			return current, nil
		}
		return nil, err
	}
	return out.Deployment, nil
}

// Seed makes a new project's default login config live: the default user
// schema, the default sign-in and sign-up flow, the recommended password
// policy and the sign-up protection. It is what a project serves before
// anyone changes anything, so an app can sign users up and in right away.
func (s *LiveConfigService) Seed(ctx context.Context, projectID string) (err error) {
	ctx, end := startSpan(ctx, "LiveConfigService.Seed")
	defer end(&err)

	bundle, err := DefaultLoginConfig(s.builtinBase, projectID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to assemble the default login config")
	}
	message := "default login config"
	_, err = s.Apply(ctx, ApplyLoginConfigInput{ProjectID: projectID, Bundle: bundle, Message: &message})
	return err
}

// DefaultLoginConfig is the login config a new project starts with, as a
// bundle: the documents the project already stores, so the build reuses
// them.
func DefaultLoginConfig(builtinBase, projectID string) (BuildReleaseInput, error) {
	flows, err := flow_definitions.DefaultLoginFlowDefinitions(builtinBase, projectID)
	if err != nil {
		return BuildReleaseInput{}, fmt.Errorf("default login flows: %w", err)
	}
	bundle := BuildReleaseInput{
		ProjectID: projectID,
		Schemas:   []BuildSchema{{URL: schemas.DefaultHumanUserSchemaURL(builtinBase)}},
	}
	for i, flow := range flows {
		purposes := make(map[string]string, len(flow.Purposes))
		for purpose, entryStep := range flow.Purposes {
			purposes[purpose.String()] = entryStep
		}
		bundle.FlowDefinitions = append(bundle.FlowDefinitions, BuildFlowDefinition{
			Index: i,
			Request: FlowDefinitionRequest{
				Name:          flow.Name,
				SchemaVersion: "1.0.0",
				UserSchema:    flow.UserSchema,
				Purposes:      purposes,
				Audience:      flow.Audience,
				Steps:         flow.Steps,
			},
		})
	}
	for i, doc := range [][]byte{configdefaults.DefaultPasswordPolicy(), configdefaults.DefaultUserCreatePolicy()} {
		var policy struct {
			Name   string         `json:"policy"`
			Config map[string]any `json:"config"`
		}
		if err := json.Unmarshal(doc, &policy); err != nil {
			return BuildReleaseInput{}, fmt.Errorf("default policy: %w", err)
		}
		bundle.Policies = append(bundle.Policies, BuildPolicy{Index: i, Name: policy.Name, Config: policy.Config})
	}
	return bundle, nil
}

// checkAuthorizationChange refuses a change that drops a type or relation of
// the live authorization model while stored relations use it
// (on-ramp.md §5). A new model that does not compile is left to the build,
// which reports it with its positions. An undo is not checked: relations a
// model no longer declares are inert, and the model it restores is the one
// that wrote them.
func (s *LiveConfigService) checkAuthorizationChange(ctx context.Context, input ApplyLoginConfigInput, live LiveConfig, removed map[ResourceKey]bool) error {
	key := ResourceKey{Kind: domain.ReleasePointerKindAuthorization, Handle: domain.ReleaseAuthorizationHandle}
	if input.Bundle.Authorization == nil && !removed[key] {
		return nil
	}
	stmts := s.deployments.v2Pool.Statements()
	current, err := compiledReleaseModel(ctx, stmts, live.Release)
	if err != nil || current == nil {
		return err
	}
	var next *appmodel.Model
	if input.Bundle.Authorization != nil {
		next, err = appmodel.Compile(input.Bundle.Authorization.Model)
		if err != nil {
			return nil
		}
	}
	return authorizationModelChange(ctx, stmts, input.ProjectID, current, next)
}

// emitModelUpdated writes authz.model.updated when the version now live
// pins another authorization model than the one it replaced.
func (s *LiveConfigService) emitModelUpdated(ctx context.Context, before, after *domain.Release) error {
	if after == nil {
		return nil
	}
	previous, next := authorizationPin(before), authorizationPin(after)
	if previous == next {
		return nil
	}
	entityID := next
	if entityID == "" {
		entityID = previous
	}
	err := audit.Emit(ctx, s.deployments.v2Pool.Statements(), audit.EmitSpec{
		Type:       domain.EventTypeAuthzModelUpdated,
		Category:   domain.EventCategoryAuthz,
		ProjectID:  after.ProjectID,
		EntityType: domain.EventEntityAuthorizationModel,
		EntityID:   entityID,
		Payload:    domain.AuthzModelUpdatedPayload{LoginConfigVersion: after.ID, ModelID: next},
	})
	return mapStorageError(err)
}

// authorizationPin is the authorization model revision release pins, or "".
func authorizationPin(release *domain.Release) string {
	if release == nil {
		return ""
	}
	for _, pointer := range release.Pointers {
		if pointer.Kind == domain.ReleasePointerKindAuthorization {
			return pointer.RevisionID
		}
	}
	return ""
}

// compiledReleaseModel is the model release pins, compiled; nil when none.
func compiledReleaseModel(ctx context.Context, stmts AllStatements, release *domain.Release) (*appmodel.Model, error) {
	var cache authorizationModelCache
	model, _, err := cache.releaseModel(ctx, stmts, release)
	return model, err
}
