package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"
	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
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
}

// NewLiveConfigService builds the service over the release and deployment
// services it drives.
func NewLiveConfigService(releases ReleaseService, deployments *DeploymentService, builtinBase string) *LiveConfigService {
	return &LiveConfigService{releases: releases, deployments: deployments, builtinBase: builtinBase}
}

// LiveConfig is what serves a project now: the release the newest primary
// deployment serves, and that deployment. Both are nil for a project whose
// login config was never applied.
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
		return LiveConfig{}, nil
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
	pointers := make(map[ResourceKey]domain.ReleasePointer)
	var order []ResourceKey
	if live.Release != nil {
		for _, pointer := range live.Release.Pointers {
			key := ResourceKey{Kind: pointer.Kind, Handle: pointer.Handle}
			pointers[key] = pointer
			order = append(order, key)
		}
	}
	for _, key := range input.Remove {
		if _, ok := pointers[key]; !ok {
			return nil, domain.ErrLoginConfigInvalid(fmt.Sprintf("remove: the live login config has no %s %q", key.Kind, key.Handle))
		}
		delete(pointers, key)
	}

	// What changes: the resources the bundle carries, each stored as a
	// revision (an unchanged one reuses the revision it matches) and checked
	// as a build checks it.
	if !domain.BundleEmpty(bundleShapeInput(input.Bundle)) {
		input.Bundle.ProjectID = input.ProjectID
		built, err := s.releases.Build(ctx, input.Bundle)
		if err != nil {
			return nil, err
		}
		for _, pointer := range built.Release.Pointers {
			key := ResourceKey{Kind: pointer.Kind, Handle: pointer.Handle}
			if _, ok := pointers[key]; !ok {
				order = append(order, key)
			}
			pointers[key] = pointer
		}
	}
	if len(pointers) == 0 {
		return nil, domain.ErrLoginConfigInvalid("the login config would hold nothing: send at least one resource")
	}

	create := CreateReleaseInput{ProjectID: input.ProjectID, Message: input.Message}
	for _, key := range order {
		pointer, ok := pointers[key]
		if !ok {
			continue
		}
		delete(pointers, key) // a key appended twice pins once
		create.Pointers = append(create.Pointers, CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID})
	}
	// The whole config is checked here, as one: a flow and the schema it
	// names, the identity providers a step offers, and so on.
	release, err := s.releases.Create(ctx, create)
	if err != nil {
		return nil, err
	}
	if live.Release != nil && live.Release.ID == release.Release.ID {
		// The config applied is the one live. Serve it on the origins the
		// project lists now, which an origin added since may have changed.
		deployment, err := s.serve(ctx, input.ProjectID, release.Release.ID, input.Message, live.Deployment)
		if err != nil {
			return nil, err
		}
		return &ApplyLoginConfigOutput{Live: LiveConfig{Release: release.Release, Deployment: deployment}}, nil
	}
	deployment, err := s.serve(ctx, input.ProjectID, release.Release.ID, input.Message, live.Deployment)
	if err != nil {
		return nil, err
	}
	return &ApplyLoginConfigOutput{Live: LiveConfig{Release: release.Release, Deployment: deployment}, Changed: true}, nil
}

// Serve makes the live login config live again on the origins the project
// lists now, after an origin was added or removed. A project with nothing
// live is left alone.
func (s *LiveConfigService) Serve(ctx context.Context, projectID string) (err error) {
	ctx, end := startSpan(ctx, "LiveConfigService.Serve")
	defer end(&err)

	live, err := s.Live(ctx, projectID)
	if err != nil || live.Release == nil {
		return err
	}
	_, err = s.serve(ctx, projectID, live.Release.ID, nil, live.Deployment)
	return err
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
	if live.Release == nil {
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
	return LiveConfig{Release: release, Deployment: out.Deployment}, nil
}

// undoHistory is how many deployments back an undo looks.
const undoHistory = 100

// undoTarget is the primary deployment an undo from current goes back to, in
// history newest first. An undo stands for the deployment it went back to,
// so a second undo continues from there. A deployment that served the same
// release again, as an origin change does, is no change of its own.
func undoTarget(history []*domain.Deployment, current *domain.Deployment) *domain.Deployment {
	byID := make(map[string]*domain.Deployment, len(history))
	at := -1
	for i, deployment := range history {
		byID[deployment.ID] = deployment
		if deployment.ID == current.ID {
			at = i
		}
	}
	position := current
	for seen := 0; position.Metadata.Reason == domain.DeploymentReasonRollback && position.Metadata.RollbackTo != nil && seen < len(history); seen++ {
		earlier, ok := byID[*position.Metadata.RollbackTo]
		if !ok {
			return nil
		}
		position = earlier
	}
	for i, deployment := range history {
		if deployment.ID == position.ID {
			at = i
		}
	}
	if at < 0 {
		return nil
	}
	for _, deployment := range history[at+1:] {
		if deployment.OriginKind == domain.DeploymentOriginKindPrimary && deployment.ReleaseID != position.ReleaseID {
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
