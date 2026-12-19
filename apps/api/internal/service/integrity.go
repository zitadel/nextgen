package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// maxIntegrityApplyAttempts bounds how often an apply retries as a whole
// after losing a unique constraint to a concurrent writer.
const maxIntegrityApplyAttempts = 3

// errIntegrityDryRun rolls a dry run's transaction back.
var errIntegrityDryRun = errors.New("integrity: dry run")

// ErrIntegrityNoPrimaryOrigin reports a save to a project with no primary
// origin: nothing could serve it, so no configuration goes live. Nothing was
// written; a single resource is then saved as a revision only.
var ErrIntegrityNoPrimaryOrigin = errors.New("integrity: the project has no primary origin")

// IntegrityApplyInput is a save to a project's live configuration.
type IntegrityApplyInput struct {
	// Bundle holds the resources to save. Everything else that is live is
	// kept as it is.
	Bundle BuildReleaseInput
	// ExpectedVersion makes the write conditional on the live version.
	ExpectedVersion *string
	// DryRun checks the change and writes nothing.
	DryRun bool
	// Strict refuses the change on a warning too.
	Strict bool
	// FromFiles marks a save of configuration files, what `zitadel apply`
	// sends. It is refused when it would overwrite a resource that was
	// changed through the API or the console since the files last saved it,
	// and what it saves is what the next one compares with.
	FromFiles bool
	// Force lets a save of configuration files overwrite those changes.
	Force bool
	// Message, GitSHA and GitDirty are recorded with the save: what it
	// does, and the commit its files were sent from.
	Message  *string
	GitSHA   *string
	GitDirty bool
}

// IntegrityApplyOutput is what is live after a save.
type IntegrityApplyOutput struct {
	// Version names the live configuration, opaque to clients.
	Version string
	Content domain.ReleaseContent
	// Changed reports that the save replaced what the project serves: a
	// resource, the origins or the variable values. A save of what is live
	// already keeps Version.
	Changed bool
	// Changes lists each resource the save added or changed.
	Changes []domain.ConfigurationChange
	// Origins are the primary origins that serve the configuration, sorted.
	Origins []string
	// Warnings lists what the live configuration breaks that did not refuse
	// the save: a resource the save left unfit, and the requirements of the
	// authentication policy.
	Warnings []domain.IntegrityFailure
	// NewConnections names the slugs of the connections the save created, as
	// opposed to revised.
	NewConnections []string
}

// IntegrityService saves a project's configuration: a save becomes the live
// version, or nothing is written.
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

// Apply checks the bundle against everything else that is live and, when it
// holds, makes the result live, in one transaction. It refuses a change only
// for what is wrong with the resources it saves; what the change breaks in
// other resources comes back as a warning, unless input.Strict refuses it
// too. A refused change answers domain.ErrIntegrityWouldBreak, an overwrite
// of a change made outside configuration files
// domain.ErrIntegrityWouldOverwrite and a stale ExpectedVersion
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
		if errors.Is(err, ErrIntegrityNoPrimaryOrigin) {
			return nil, err
		}
		if own, ok := ownDocumentError(err, input.FromFiles); ok {
			return nil, own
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
		project, err := stmts.LockAndGetProject(ctx, projectID)
		if err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		if _, err := domain.PrimaryOrigins(project.Origins); err != nil {
			return ErrIntegrityNoPrimaryOrigin
		}
		current, err := newestPrimary(ctx, stmts, projectID)
		if err != nil {
			return err
		}
		if err := domain.CheckExpectedDeployment(current, input.ExpectedVersion); err != nil {
			return err
		}
		bundle := input.Bundle
		bundle.Lenient = true
		bundle.Message, bundle.GitSHA, bundle.GitDirty = input.Message, input.GitSHA, input.GitDirty
		var live domain.ReleaseContent
		if current != nil {
			live, err = liveContent(ctx, &releases, stmts, projectID, current.ReleaseID)
			if err != nil {
				return err
			}
			bundle.Carried = live
		}
		built, err := releases.Build(ctx, bundle)
		if err != nil {
			return err
		}
		refused, warnings := integrityFindings(built.Findings, built.Bundled)
		if input.Strict {
			refused, warnings = append(refused, warnings...), nil
		}
		if len(refused) > 0 {
			return domain.ErrIntegrityWouldBreak(refused)
		}
		var applied []domain.ReleasePointer
		if input.FromFiles {
			applied, err = stmts.GetProjectAppliedRevisions(ctx, projectID)
			if err != nil {
				return err
			}
			if overwritten := integrityOverwrites(built.Bundled, live, applied); len(overwritten) > 0 && !input.Force {
				return domain.ErrIntegrityWouldOverwrite(overwritten)
			}
		}
		deployed, err := deployments.Create(ctx, CreateDeploymentInput{
			ProjectID:             projectID,
			ReleaseID:             built.Release.ID,
			OriginKind:            domain.DeploymentOriginKindPrimary,
			CurrentPrimaryOrigins: true,
			Reason:                domain.DeploymentReasonDeploy,
			Message:               input.Message,
			GitSHA:                input.GitSHA,
			GitDirty:              input.GitDirty,
			ExpectedDeploymentID:  input.ExpectedVersion,
		})
		if err != nil {
			return err
		}
		content, err := liveContent(ctx, &releases, stmts, projectID, built.Release.ID)
		if err != nil {
			return err
		}
		before, err := live.Pointers()
		if err != nil {
			return err
		}
		after, err := content.Pointers()
		if err != nil {
			return err
		}
		origins := deployed.Deployment.Origins()
		slices.Sort(origins)
		output = &IntegrityApplyOutput{
			Version:  deployed.Deployment.ID,
			Content:  content,
			Changed:  deployed.Created,
			Changes:  domain.DiffConfiguration(before, after),
			Origins:  origins,
			Warnings: warnings,
			// The connections the save created, as opposed to revised.
			NewConnections: built.NewConnections,
		}
		if input.DryRun {
			if current != nil {
				output.Version = current.ID
			} else {
				output.Version = ""
			}
			return errIntegrityDryRun
		}
		if input.FromFiles {
			return stmts.SetProjectAppliedRevisions(ctx, projectID, withApplied(applied, built.Bundled))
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

// pointerKey names a resource of a configuration.
type pointerKey struct {
	kind   domain.ReleasePointerKind
	handle string
}

func revisionsOf(pointers []domain.ReleasePointer) map[pointerKey]string {
	out := make(map[pointerKey]string, len(pointers))
	for _, pointer := range pointers {
		out[pointerKey{pointer.Kind, pointer.Handle}] = pointer.RevisionID
	}
	return out
}

// integrityOverwrites names each saved resource that the save would change
// although it was changed outside configuration files: its live revision is
// not the one configuration files last saved, or they never saved it.
func integrityOverwrites(saved []domain.ReleasePointer, live domain.ReleaseContent, applied []domain.ReleasePointer) []domain.IntegrityFailure {
	livePointers, err := live.Pointers()
	if err != nil {
		return nil
	}
	liveRevisions := revisionsOf(livePointers)
	appliedRevisions := revisionsOf(applied)
	var out []domain.IntegrityFailure
	for _, pointer := range saved {
		key := pointerKey{pointer.Kind, pointer.Handle}
		current, isLive := liveRevisions[key]
		if !isLive || current == pointer.RevisionID || appliedRevisions[key] == current {
			continue
		}
		out = append(out, domain.IntegrityFailure{
			Resource: pointer.Kind.String() + "/" + pointer.Handle,
			Rule:     domain.IntegrityRuleChangedOutsideApply,
			Message:  "changed through the API or the console since your files last saved it; the save would overwrite that change",
		})
	}
	return out
}

// withApplied records the revisions a save of configuration files made live
// over the ones earlier saves of files made.
func withApplied(applied, saved []domain.ReleasePointer) []domain.ReleasePointer {
	savedRevisions := revisionsOf(saved)
	out := make([]domain.ReleasePointer, 0, len(applied)+len(saved))
	for _, pointer := range applied {
		if _, replaced := savedRevisions[pointerKey{pointer.Kind, pointer.Handle}]; !replaced {
			out = append(out, pointer)
		}
	}
	return append(out, saved...)
}

// integrityFindings splits what the release rules found into what refuses a
// save and what only warns. A save is refused for what is wrong with a
// resource it saves: its document, or a link it makes to another resource.
// What it leaves wrong with a resource it does not save, and the
// authentication policy's requirements, are warnings.
func integrityFindings(findings []domain.ReleaseFinding, saved []domain.ReleasePointer) (refused, warned []domain.IntegrityFailure) {
	savedRevisions := revisionsOf(saved)
	seen := make(map[domain.IntegrityFailure]bool)
	for _, finding := range findings {
		_, isSaved := savedRevisions[pointerKey{finding.Kind, finding.Handle}]
		for _, failure := range integrityFailures(finding.Kind.String()+"/"+finding.Handle, finding.Err) {
			if seen[failure] {
				continue
			}
			seen[failure] = true
			if isSaved && failure.Rule != domain.IntegrityRuleSecondFactorMissing {
				refused = append(refused, failure)
			} else {
				warned = append(warned, failure)
			}
		}
	}
	return refused, warned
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

// ownDocumentError answers a single save whose own document is invalid with
// that document's error, as the save of that one resource always did: a
// branding that names no colour stays brnd.invalid. A broken link the rules
// name, such as a flow collecting a field its schema lacks, is refused like
// any other, with the failure it names. ok is false for a save of files,
// which can hold many resources, and for an error that is not about the
// saved document.
func ownDocumentError(err error, fromFiles bool) (_ domain.Error, ok bool) {
	bundleErr, isBundle := errors.AsType[*BundleValidationError](err)
	if fromFiles || !isBundle || len(bundleErr.Resources) != 1 {
		return domain.Error{}, false
	}
	own := bundleErr.Resources[0].Err
	if strings.HasPrefix(own.Code, domain.PrefixRelease.ErrorCodePrefix("")) {
		return domain.Error{}, false
	}
	for _, failure := range integrityFailures("", own) {
		if failure.Rule != domain.IntegrityRuleInvalid {
			return domain.Error{}, false
		}
	}
	return own, true
}

// integrityError turns what the build and the deployment answer into a
// save's own errors, so no release or deployment code reaches the client.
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
