package service

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
)

// policyRevisionReader reads one revision of a policy.
type policyRevisionReader interface {
	GetPolicyRevision(ctx context.Context, projectID, revisionID string) (*domain.Policy, error)
}

// pinnedMFAEnabled reads mfa_enabled from the authentication policy the release
// that serves the request pins. A request with no release, or a release that
// pins no authentication policy, does not require MFA.
//
// @param ctx the request context, which carries the release that serves it.
// @param stmts reads the policy revision.
// @param projectID the project the release belongs to.
// @returns whether the release requires MFA.
// @throws domain.ErrInternal when the pinned policy cannot be read or parsed.
func pinnedMFAEnabled(ctx context.Context, stmts policyRevisionReader, projectID string) (bool, error) {
	resolution := RuntimeResolutionFromContext(ctx)
	if resolution == nil || resolution.Release == nil {
		return false, nil
	}
	pin, ok := resolution.Release.Pins(domain.ReleasePointerKindPolicy)[domain.PolicyAuthentication]
	if !ok {
		return false, nil
	}
	policy, err := stmts.GetPolicyRevision(ctx, projectID, pin.RevisionID)
	if err != nil {
		return false, domain.ErrInternal(err).WithMessage("failed to get the authentication policy")
	}
	return domain.PolicyMFAEnabled(policy)
}
