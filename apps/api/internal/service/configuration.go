package service

import (
	"context"
	"errors"
	"slices"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ApplyConfigurationInput is the bundle to make live on a project's primary
// origins.
type ApplyConfigurationInput struct {
	Bundle BuildReleaseInput
	// Expected makes the apply conditional on what the project serves.
	Expected domain.ExpectedRevision
	// DryRun runs the whole apply and writes nothing.
	DryRun bool
}

// ApplyConfigurationOutput is what an apply made live, or on a dry run what
// it would make live.
type ApplyConfigurationOutput struct {
	// Revision is the content hash of the release the primary origins serve
	// after the apply. A release's hash covers the IDs of its revisions, so
	// it is nil on a dry run that would write a release the project does not
	// hold: the apply gives those revisions other IDs.
	Revision *string
	// Previous is the content hash they served before it, nil for none.
	Previous *string
	// Changed reports that the apply replaced what the primary origins
	// serve: another release, other origins or other variable values, or the
	// same from a committed tree where the live apply named none or a dirty
	// one.
	Changed bool
	DryRun  bool
	Changes []domain.ConfigurationChange
	// Origins are the primary origins that serve the bundle, sorted.
	Origins []string
	// ReleaseID and DeploymentID name the release that holds the bundle and
	// the deployment that serves it. Both are empty on a dry run, which
	// writes neither.
	ReleaseID    string
	DeploymentID string
}

// LiveConfiguration is what a project's primary origins serve. Deployment and
// Release are both nil when nothing was applied to it.
type LiveConfiguration struct {
	Deployment *domain.Deployment
	Release    *domain.Release
	// Origins are the deployment's origins the project still has as primary
	// origins, sorted. One removed since the apply is refused at the gate, so
	// it serves nothing although the deployment named it.
	Origins []string
}

// ConfigurationService makes a bundle live in one step and reads what is
// live. A release and a deployment are still what it writes: it builds the
// one and deploys it to the primary origins in a single transaction, so a
// caller sees either the whole bundle served or nothing changed.
type ConfigurationService struct {
	v2Pool      *DB
	releases    *releaseService
	deployments *DeploymentService
}

// NewConfigurationService wires the apply from the services that build a
// release and deploy one. releases is the service [NewReleaseService] made.
func NewConfigurationService(releases ReleaseService, deployments *DeploymentService) *ConfigurationService {
	concrete, _ := releases.(*releaseService)
	service := &ConfigurationService{releases: concrete, deployments: deployments}
	if deployments != nil {
		service.v2Pool = deployments.v2Pool
	}
	return service
}

// errDryRun ends a dry run's transaction, so that nothing it wrote stays.
var errDryRun = errors.New("configuration: dry run")

// Apply builds the bundle's release and deploys it to the project's primary
// origins, in one transaction under the project lock. Applies of one project
// therefore run one at a time, and Expected is checked against what the
// project serves when this one's turn comes.
func (s *ConfigurationService) Apply(ctx context.Context, input ApplyConfigurationInput) (_ *ApplyConfigurationOutput, err error) {
	ctx, end := startSpan(ctx, "ConfigurationService.Apply")
	defer end(&err)

	if s.releases == nil || s.deployments == nil {
		return nil, domain.ErrInternal(nil).WithMessage("the configuration service has no release or deployment service")
	}
	prepared, err := s.releases.prepareBundle(ctx, input.Bundle)
	if err != nil {
		return nil, err
	}
	actor, _ := audit.ActorFromContext(ctx)
	metadata := domain.DeploymentMetadata{
		Reason:         domain.DeploymentReasonDeploy,
		Message:        input.Bundle.Message,
		DeployedBy:     actor.ActorID,
		DeployedByType: actor.ActorType,
		GitSHA:         input.Bundle.GitSHA,
		GitDirty:       input.Bundle.GitDirty,
	}

	for attempt := 1; ; attempt++ {
		output, err := s.apply(ctx, input, prepared, metadata)
		if err == nil && input.DryRun {
			err = s.forgetUnwrittenRevision(ctx, input.Bundle.ProjectID, output)
		}
		if err == nil {
			return output, nil
		}
		// buildRelease writes releases outside the project lock, so one of the
		// same content can land between the lookup here and the insert.
		if _, lost := errors.AsType[*database.UniqueError](err); lost && attempt < maxDeployAttempts {
			continue
		}
		if bundleErr, ok := errors.AsType[*BundleValidationError](err); ok {
			return nil, bundleErr
		}
		if _, ok := errors.AsType[*database.ForeignKeyError](err); ok {
			return nil, domain.ErrProjectNotFound().WithParent(err)
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to apply the configuration")
	}
}

func (s *ConfigurationService) apply(
	ctx context.Context,
	input ApplyConfigurationInput,
	prepared *preparedBundle,
	metadata domain.DeploymentMetadata,
) (*ApplyConfigurationOutput, error) {
	projectID := input.Bundle.ProjectID
	var output *ApplyConfigurationOutput
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		output = nil
		stmts := tx.Statements()
		if err := stmts.LockProject(ctx, projectID); err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		previous, err := liveRelease(ctx, stmts, projectID)
		if err != nil {
			return err
		}
		var previousRevision *string
		var previousPointers []domain.ReleasePointer
		if previous != nil {
			previousRevision = &previous.ContentHash
			previousPointers = previous.Pointers
		}
		if err := domain.CheckExpectedRevision(previousRevision, input.Expected); err != nil {
			return err
		}

		entity, err := s.releases.buildOn(ctx, stmts, input.Bundle, prepared)
		if err != nil {
			return err
		}
		built, err := finalizeReleaseOn(ctx, stmts, entity)
		if err != nil {
			return err
		}
		release := built.Release
		deployed, _, err := s.deployments.createOn(ctx, stmts, CreateDeploymentInput{
			ProjectID:             projectID,
			ReleaseID:             release.ID,
			OriginKind:            domain.DeploymentOriginKindPrimary,
			CurrentPrimaryOrigins: true,
			Reason:                metadata.Reason,
			Message:               metadata.Message,
		}, metadata)
		if err != nil {
			return err
		}
		output = &ApplyConfigurationOutput{
			Revision: &release.ContentHash,
			Previous: previousRevision,
			Changed:  deployed.Created,
			DryRun:   input.DryRun,
			Changes:  domain.DiffConfiguration(previousPointers, release.Pointers),
			Origins:  deployed.Deployment.Origins(),
		}
		if input.DryRun {
			return errDryRun
		}
		output.ReleaseID = release.ID
		output.DeploymentID = deployed.Deployment.ID
		return nil
	})
	if errors.Is(err, errDryRun) && output != nil {
		return output, nil
	}
	if err != nil {
		return nil, err
	}
	return output, nil
}

// forgetUnwrittenRevision drops a dry run's revision unless the project holds
// the release it names. A release the dry run built and rolled back pinned
// revisions that no longer exist, and its hash covered their IDs.
func (s *ConfigurationService) forgetUnwrittenRevision(ctx context.Context, projectID string, output *ApplyConfigurationOutput) error {
	if output.Revision == nil {
		return nil
	}
	held, err := s.releases.getByContentHash(ctx, projectID, *output.Revision)
	if err != nil {
		return err
	}
	if held == nil {
		output.Revision = nil
	}
	return nil
}

// liveRelease is the release the project's newest primary deployment serves,
// nil when it has none.
func liveRelease(ctx context.Context, stmts AllStatements, projectID string) (*domain.Release, error) {
	current, err := newestPrimary(ctx, stmts, projectID)
	if err != nil || current == nil {
		return nil, err
	}
	release, err := stmts.GetReleaseByID(ctx, projectID, current.ReleaseID)
	if err != nil {
		if isNoRowFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return release, nil
}

// Get reads what the project's primary origins serve.
func (s *ConfigurationService) Get(ctx context.Context, projectID string) (_ *LiveConfiguration, err error) {
	ctx, end := startSpan(ctx, "ConfigurationService.Get")
	defer end(&err)

	if s.v2Pool == nil {
		return nil, domain.ErrInternal(nil).WithMessage("the configuration service has no database")
	}
	project, deployment, release, err := s.v2Pool.Statements().GetPrimaryRuntime(ctx, projectID)
	if err != nil {
		if isNoRowFound(err) {
			return nil, domain.ErrProjectNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to read the live configuration")
	}
	if deployment == nil || release == nil {
		return &LiveConfiguration{}, nil
	}
	return &LiveConfiguration{Deployment: deployment, Release: release, Origins: stillServed(project, deployment)}, nil
}

// stillServed is the deployment's origins that are still primary origins of
// the project, sorted.
func stillServed(project *domain.Project, deployment *domain.Deployment) []string {
	held := make(map[string]bool)
	if project != nil {
		for _, origin := range project.Origins {
			if origin.Kind == domain.OriginKindPrimary {
				held[origin.Pattern] = true
			}
		}
	}
	served := []string{}
	for _, origin := range deployment.Origins() {
		if held[origin] {
			served = append(served, origin)
		}
	}
	slices.Sort(served)
	return served
}
