package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// clientAdmitDocumentHosts is the setting, and the rule named after it, that
// lists the hosts whose documents are admitted.
const clientAdmitDocumentHosts = "document_hosts"

// ClientAdmissionConfig is the config of an [domain.PolicyClientAdmission] policy
// that admits a client's document from hosts and from no other.
func ClientAdmissionConfig(hosts []string) map[string]any {
	return map[string]any{clientAdmitDocumentHosts: slices.Clone(hosts)}
}

// DeploymentPolicyResolver resolves the policy a deployment's release pins
// for a policy name, nil when it pins none. It is [PolicyResolver] for a
// caller that knows its deployment and not its request's release: the OAuth
// endpoints resolve a deployment from the issuer or from a code, where an
// API request resolves a release from its origin.
type DeploymentPolicyResolver interface {
	ResolveDeploymentPolicy(ctx context.Context, projectID, deploymentID, name string) (*policy.Instance, error)
}

// ClientAdmissionPolicy is the gate for [domain.PolicyClientAdmission]: whether the
// project's policy admits a client by its document. It is asked before the
// document is fetched, so a host the policy does not name is never
// contacted. Without a policy, or with one that sets nothing, every
// document is admitted.
type ClientAdmissionPolicy struct {
	engine   *policy.Engine
	resolver DeploymentPolicyResolver
	// current finds the project's newest primary deployment, for
	// CheckCurrent. Nil, such a caller is held to what its request resolved.
	current CurrentDeployment
	// platform is the platform project's policy, nil when it has none.
	platform *policy.Instance
}

// WithPlatformHosts holds the platform project's clients to the server's own
// oauth.client_document_hosts, whatever its release pins. No host admits a
// document from any.
func (p *ClientAdmissionPolicy) WithPlatformHosts(hosts []string) *ClientAdmissionPolicy {
	if len(hosts) > 0 {
		p.platform = &policy.Instance{Kind: policy.KindPolicy, Name: domain.PolicyClientAdmission, Config: ClientAdmissionConfig(hosts)}
	}
	return p
}

// CurrentDeployment finds the release a project serves now: its newest
// primary deployment. [RuntimeResolver] is one.
type CurrentDeployment interface {
	ResolvePrimary(ctx context.Context, projectID string) (*RuntimeResolution, error)
}

// NewClientAdmissionPolicy builds the gate. It fails when the catalog has no
// template for [domain.PolicyClientAdmission], or the template does not list
// [domain.OperationClientAdmit], so a renamed template or operation stops the server
// at startup instead of failing every sign-in.
func NewClientAdmissionPolicy(engine *policy.Engine, resolver DeploymentPolicyResolver, current CurrentDeployment) (*ClientAdmissionPolicy, error) {
	template, err := engine.Template(domain.PolicyClientAdmission)
	if err != nil {
		return nil, fmt.Errorf("client admission policy: %w", err)
	}
	if _, ok := template.Operations[domain.OperationClientAdmit]; !ok {
		return nil, fmt.Errorf("client admission policy: the template does not list operation %q", domain.OperationClientAdmit)
	}
	return &ClientAdmissionPolicy{engine: engine, resolver: resolver, current: current}, nil
}

// Check evaluates the policy of deploymentID's release for the client that
// presents clientID as the URL of its document. A client ID that is no such
// URL is [domain.ErrClientDocumentInvalid], and a client the policy does
// not admit [domain.ErrClientDocumentNotAdmitted]. Like the other gates, it
// fails closed when the policy cannot be read.
func (p *ClientAdmissionPolicy) Check(ctx context.Context, projectID, deploymentID, clientID string) error {
	target, err := domain.ParseClientDocumentID(clientID)
	if err != nil {
		return domain.ErrClientDocumentInvalid(err.Error())
	}
	return p.check(ctx, projectID, deploymentID, target.Host)
}

// CheckCurrent is [ClientAdmissionPolicy.Check] for a caller that cannot
// vouch for a deployment: the client is held to the policy the project
// serves now. The token endpoint asks so for a code, whose deployment is
// the caller's word until the code is redeemed.
func (p *ClientAdmissionPolicy) CheckCurrent(ctx context.Context, projectID, clientID string) error {
	target, err := domain.ParseClientDocumentID(clientID)
	if err != nil {
		return domain.ErrClientDocumentInvalid(err.Error())
	}
	if p.current != nil {
		resolution, err := p.current.ResolvePrimary(ctx, projectID)
		if err != nil {
			if de, ok := errors.AsType[domain.Error](err); ok {
				return de
			}
			return domain.ErrInternal(err).WithMessage("failed to resolve the project's current deployment")
		}
		ctx = WithRuntimeResolution(ctx, resolution)
	}
	return p.check(ctx, projectID, "", target.Host)
}

// check evaluates the policy for a document host, spelled as the client ID
// spells it. With no deployment named, the policy is the one of the release
// the context resolved.
func (p *ClientAdmissionPolicy) check(ctx context.Context, projectID, deploymentID, host string) error {
	inst, err := p.resolver.ResolveDeploymentPolicy(ctx, projectID, deploymentID, domain.PolicyClientAdmission)
	if err != nil {
		// A deployment the project does not have, or a revoked release, is
		// the caller's answer, as for a declared client.
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return domain.ErrUnavailable().WithParent(err)
		}
		return domain.ErrInternal(err).WithMessage("failed to resolve the client admission policy")
	}
	if projectID == domain.PlatformProjectID {
		inst = p.platform
	}
	bound, err := p.engine.Bind(ctx, domain.PolicyClientAdmission, inst)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to bind the client admission policy")
	}
	// The context is the host as the client ID spells it, which
	// ParseClientDocumentID admits only in lower case: the host, and its
	// port when the URL names one.
	listed, err := bound.Active(clientAdmitDocumentHosts)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read the client admission policy")
	}
	// A host longer than a list entry may be is in no list, and longer than
	// the rule's cost estimate assumes of any string.
	if listed && int64(len(host)) > p.maxHostLength() {
		return domain.ErrClientDocumentNotAdmitted()
	}
	decision, err := bound.Evaluate(ctx, map[string]any{"document_host": host})
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to evaluate the client admission policy")
	}
	if !decision.Allow {
		return domain.ErrClientDocumentNotAdmitted()
	}
	return nil
}

// maxHostLength is how long an entry of the hosts list may be.
func (p *ClientAdmissionPolicy) maxHostLength() int64 {
	template, err := p.engine.Template(domain.PolicyClientAdmission)
	if err != nil {
		return 0
	}
	if bound := template.Config[clientAdmitDocumentHosts].MaxLength; bound != nil {
		return *bound
	}
	return 0
}
