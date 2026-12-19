package service

import (
	"context"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// LiveConfiguration is what a project's primary origins serve. Deployment and
// Release are both nil when nothing was applied to it.
type LiveConfiguration struct {
	Deployment *domain.Deployment
	Release    *domain.Release
	// Origins are the deployment's origins the project still has as primary
	// origins, sorted. One removed since the save is refused at the gate, so
	// it serves nothing although the deployment named it.
	Origins []string
}

// ConfigurationService reads what a project serves. [IntegrityService]
// writes it.
type ConfigurationService struct {
	v2Pool *DB
}

// NewConfigurationService reads through the deployment service's database.
func NewConfigurationService(deployments *DeploymentService) *ConfigurationService {
	service := &ConfigurationService{}
	if deployments != nil {
		service.v2Pool = deployments.v2Pool
	}
	return service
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
