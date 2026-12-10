package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
)

// VouchFlowRequest is an application's server confirming who is signed in to
// it, on a flow the browser holds (docs/design/api/on-ramp.md §2).
type VouchFlowRequest struct {
	State *flowengine.State
	// ClientID and ClientSecret are the HTTP Basic credentials the request
	// carried: a confidential client of the flow's project.
	ClientID     string
	ClientSecret string
	User         flowengine.VouchedUser
}

// clientAuthenticator authenticates a client of a project. [ClientDirectory]
// is one.
type clientAuthenticator interface {
	AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*ServedApplicationClient, error)
}

// Vouch authenticates the client, checks that its application lets it vouch,
// and hands the vouch to the engine, which ends the flow as signed in.
func (s *flowService) Vouch(ctx context.Context, req VouchFlowRequest) (res flowengine.StepResult, outcome flowengine.VouchOutcome, err error) {
	ctx, end := startSpan(ctx, "FlowService.Vouch")
	defer end(&err)
	defer func() { metrics.RecordFlowTransition(ctx, metrics.FlowSubmit, flowResult(res, err)) }()

	if req.State == nil {
		return flowengine.StepResult{}, flowengine.VouchOutcome{}, fmt.Errorf("flow service: vouch without state")
	}
	authenticator, ok := s.clients.(clientAuthenticator)
	if !ok {
		return flowengine.StepResult{}, flowengine.VouchOutcome{}, domain.ErrInternal(nil).WithMessage("flow service: no client authenticator for vouching")
	}
	if req.ClientID == "" || req.ClientSecret == "" {
		return flowengine.StepResult{}, flowengine.VouchOutcome{}, domain.ErrVouchClientUnauthorized()
	}
	served, err := authenticator.AuthenticateClient(ctx, req.State.ProjectID, req.State.DeploymentID, req.ClientID, req.ClientSecret)
	if err != nil {
		if domain.IsServerFault(err) {
			return flowengine.StepResult{}, flowengine.VouchOutcome{}, err
		}
		if errors.Is(err, domain.ErrApplicationClientNotFound()) {
			// No client of the flow's project: the flow is not the caller's
			// to vouch for, and answers as one that does not exist.
			return flowengine.StepResult{}, flowengine.VouchOutcome{}, domain.ErrFlowNotFound().WithParent(err)
		}
		return flowengine.StepResult{}, flowengine.VouchOutcome{}, domain.ErrVouchClientUnauthorized().WithParent(err)
	}
	application, err := domain.ParseApplicationDocument(served.Application.Document)
	if err != nil {
		return flowengine.StepResult{}, flowengine.VouchOutcome{}, domain.ErrInternal(err).WithMessage("failed to parse the vouching application")
	}
	if !application.VouchingClient(served.Document.Slug) {
		return flowengine.StepResult{}, flowengine.VouchOutcome{}, domain.ErrVouchNotAllowed()
	}
	schemaURL := req.State.UserSchemaURL
	if application.Vouch.Schema != "" {
		schema, err := resolveUserSchema(ctx, s.v2Pool.Statements(), s.builtinBases, req.State.ProjectID, application.Vouch.Schema)
		if errors.Is(err, errUserSchemaNotPinned) {
			// A login config applied now refuses such a schema; one applied
			// before that rule is the application's mistake, not a fault.
			return flowengine.StepResult{}, flowengine.VouchOutcome{}, domain.ErrVouchNotAllowed().
				WithMessage("This application's vouch.schema names a user schema the login config does not pin.").
				WithParent(err)
		}
		if err != nil {
			return flowengine.StepResult{}, flowengine.VouchOutcome{}, err
		}
		schemaURL = schema.URL
	}
	in := flowengine.VouchInput{
		ApplicationSlug: application.Slug,
		ClientID:        req.ClientID,
		Create:          application.Vouch.Creates(),
		UserSchemaURL:   schemaURL,
		User:            req.User,
	}
	defs := flowDefinitions{pool: s.v2Pool, projectID: req.State.ProjectID}
	res, outcome, err = s.stateMachine.Vouch(ctx, defs, req.State, in)
	if derr, ok := errors.AsType[domain.Error](err); ok && domain.IsUserInvalid(err) && derr.Parent == nil {
		// The claims did not make a user of the schema: the cause names it,
		// the values never reach the log.
		derr.Parent = errors.New("vouch: user schema " + schemaURL)
		return res, outcome, derr
	}
	return res, outcome, err
}
