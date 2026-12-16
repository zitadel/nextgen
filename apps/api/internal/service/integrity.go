package service

import (
	"context"
	"errors"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// maxIntegrityApplyAttempts bounds how often an apply retries as a whole
// after losing a unique constraint to a concurrent writer.
const maxIntegrityApplyAttempts = 3

// errIntegrityDryRun rolls a dry run's transaction back.
var errIntegrityDryRun = errors.New("integrity: dry run")

// IntegrityApplyInput is a change to a project in the validate_on_save mode.
type IntegrityApplyInput struct {
	// Bundle holds the resources to save. Everything else that is live is
	// kept as it is.
	Bundle BuildReleaseInput
	// ExpectedVersion makes the write conditional on the live version.
	ExpectedVersion *string
	// DryRun validates the change and writes nothing.
	DryRun bool
}

// IntegrityApplyOutput is what is live after an apply.
type IntegrityApplyOutput struct {
	// Version names the live configuration, opaque to clients.
	Version string
	Content domain.ReleaseContent
}

// IntegrityService saves configuration for projects whose integrity mode is
// validate_on_save: a save becomes the live version, or nothing is written.
//
// A hidden release and primary deployment per save are scaffolding.
type IntegrityService struct {
	v2Pool      *DB
	releases    *releaseService
	deployments *DeploymentService
}

// NewIntegrityService takes the release service NewReleaseService returned.
func NewIntegrityService(v2Pool *DB, releases ReleaseService, deployments *DeploymentService) *IntegrityService {
	concrete, _ := releases.(*releaseService)
	return &IntegrityService{v2Pool: v2Pool, releases: concrete, deployments: deployments}
}

// Mode reads the project's integrity mode.
func (s *IntegrityService) Mode(ctx context.Context, projectID string) (_ domain.IntegrityMode, err error) {
	ctx, end := startSpan(ctx, "IntegrityService.Mode")
	defer end(&err)
	return projectIntegrityMode(ctx, s.v2Pool.Statements(), projectID)
}

// Apply checks the bundle against everything else that is live and, when it
// holds, makes the result live, in one transaction. A refused change answers
// domain.ErrIntegrityWouldBreak and a stale ExpectedVersion
// domain.ErrIntegrityVersionConflict.
func (s *IntegrityService) Apply(ctx context.Context, input IntegrityApplyInput) (_ *IntegrityApplyOutput, err error) {
	ctx, end := startSpan(ctx, "IntegrityService.Apply")
	defer end(&err)

	if s.releases == nil {
		return nil, domain.ErrInternal(errors.New("integrity: no release service"))
	}
	for attempt := 1; ; attempt++ {
		output, err := s.apply(ctx, input)
		if _, lost := errors.AsType[*database.UniqueError](err); lost && attempt < maxIntegrityApplyAttempts {
			continue
		}
		if err != nil {
			return nil, integrityError(err)
		}
		return output, nil
	}
}

// apply is one attempt of Apply.
func (s *IntegrityService) apply(ctx context.Context, input IntegrityApplyInput) (*IntegrityApplyOutput, error) {
	projectID := input.Bundle.ProjectID
	var output *IntegrityApplyOutput
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		output = nil
		stmts := tx.Statements()
		// The release build and the deployment each open a transaction of
		// their own; bound to this one they join it.
		bound := NewPool(joinedPool{tx})
		releases := *s.releases
		releases.v2Pool = bound
		deployments := *s.deployments
		deployments.v2Pool = bound

		// Saves of one project run one at a time.
		if err := stmts.LockProject(ctx, projectID); err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		current, err := newestPrimary(ctx, stmts, projectID)
		if err != nil {
			return err
		}
		if err := domain.CheckExpectedDeployment(current, input.ExpectedVersion); err != nil {
			return err
		}
		bundle := input.Bundle
		if current != nil {
			live, err := liveContent(ctx, &releases, stmts, projectID, current.ReleaseID)
			if err != nil {
				return err
			}
			bundle = withLiveContent(bundle, live)
		}
		built, err := releases.Build(ctx, bundle)
		if err != nil {
			return err
		}
		deployed, err := deployments.Create(ctx, CreateDeploymentInput{
			ProjectID:             projectID,
			ReleaseID:             built.Release.ID,
			OriginKind:            domain.DeploymentOriginKindPrimary,
			CurrentPrimaryOrigins: true,
			Reason:                domain.DeploymentReasonDeploy,
			ExpectedDeploymentID:  input.ExpectedVersion,
		})
		if err != nil {
			return err
		}
		content, err := liveContent(ctx, &releases, stmts, projectID, built.Release.ID)
		if err != nil {
			return err
		}
		output = &IntegrityApplyOutput{Version: deployed.Deployment.ID, Content: content}
		if input.DryRun {
			if current != nil {
				output.Version = current.ID
			} else {
				output.Version = ""
			}
			return errIntegrityDryRun
		}
		return nil
	})
	if errors.Is(err, errIntegrityDryRun) {
		return output, nil
	}
	if err != nil {
		return nil, err
	}
	return output, nil
}

// liveContent reads every revision a release pins.
func liveContent(ctx context.Context, releases *releaseService, stmts AllStatements, projectID, releaseID string) (domain.ReleaseContent, error) {
	release, err := getRelease(ctx, stmts, projectID, releaseID)
	if err != nil {
		return domain.ReleaseContent{}, err
	}
	pointers := make([]CreateReleasePointer, len(release.Pointers))
	for i, pointer := range release.Pointers {
		pointers[i] = CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID}
	}
	return releases.loadContent(ctx, projectID, pointers)
}

// liveFlowIndex keeps the bundle indexes of live flows apart from the saved ones.
const liveFlowIndex = 1000

// withLiveContent completes a bundle with everything live it does not
// replace. Live flows become bundle entries, so each is checked again and
// reports its own failure; every other live revision is carried as it is.
func withLiveContent(bundle BuildReleaseInput, live domain.ReleaseContent) BuildReleaseInput {
	saved := bundleFlowNames(bundle.FlowDefinitions)
	flows := append([]BuildFlowDefinition(nil), bundle.FlowDefinitions...)
	for i, flow := range live.FlowDefinitions {
		if saved[flow.Name] {
			continue
		}
		purposes := make(map[string]string, len(flow.Purposes))
		for purpose, step := range flow.Purposes {
			purposes[purpose.String()] = step
		}
		flows = append(flows, BuildFlowDefinition{
			Index: liveFlowIndex + i,
			Request: FlowDefinitionRequest{
				ProjectID:     flow.ProjectID,
				Name:          flow.Name,
				SchemaVersion: flow.SchemaVersion,
				UserSchema:    flow.UserSchema,
				Purposes:      purposes,
				Audience:      flow.Audience,
				Steps:         flow.Steps,
			},
		})
	}
	bundle.FlowDefinitions = flows
	bundle.Carried = live
	return bundle
}

// integrityError turns what the build and the deployment answer into the
// mode's own errors, so no release or deployment code reaches the client.
func integrityError(err error) error {
	if refusal, ok := IntegrityRefusal(err); ok {
		return refusal
	}
	de, ok := errors.AsType[domain.Error](err)
	if !ok {
		return domain.ErrInternal(err).WithMessage("failed to save the configuration")
	}
	if domain.IsServerFault(err) {
		return de
	}
	if de.Code == domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code {
		current := ""
		if details, ok := de.Details.(domain.DeploymentConflictDetails); ok && details.Deployment != nil {
			current = details.Deployment.ID
		}
		return domain.ErrIntegrityVersionConflict(current)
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
