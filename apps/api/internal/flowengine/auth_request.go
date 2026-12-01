package flowengine

import (
	"context"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
)

// AuthRequestService answers the authorization request a flow was started
// for (ADR 081 §9, §11).
type AuthRequestService interface {
	// Consent returns what the person must agree to before the request is
	// answered, or nil when the request needs no consent.
	Consent(ctx context.Context, in AuthRequestInput) (*Consent, error)
	// Answer gives the request its authorization code, for the person the
	// flow signed in and the session the flow runs in, and returns where the
	// browser goes next: the client's registered redirect URI with the code,
	// the request's state and the issuer (RFC 9207). The session is the one
	// the handoff's exchange signs the person in to, so the code buys a token
	// only once the browser made that exchange.
	Answer(ctx context.Context, in AuthRequestInput) (redirectURI string, err error)
	// Deny ends the request without a code, and returns the client's
	// registered redirect URI with the refusal (`error=access_denied`), the
	// request's state and the issuer.
	Deny(ctx context.Context, in AuthRequestInput) (redirectURI string, err error)
}

// AuthRequestInput names the request, the person the flow signed in and the
// session the flow runs in.
type AuthRequestInput struct {
	ProjectID string
	RequestID string
	UserID    string
	SessionID string
}

// Consent is what a client asks a person to let it do.
type Consent struct {
	Client ConsentClient
	// Resource is the API the client asks a token for, by its identifier.
	// Empty when the request names none.
	Resource string
	// Scopes are the scopes the request asks for, as the token will carry
	// them.
	Scopes []string
}

// ConsentClient is the client that asks.
type ConsentClient struct {
	ID string
	// Name is the name of the client's application.
	Name string
	// RedirectHost is the host the answer goes to: what tells one client
	// from another that took its name.
	RedirectHost string
	// DocumentHost is the host that serves the client's metadata document,
	// the one party that vouches for its name. Empty for a client the
	// project registered or declared.
	DocumentHost string
	// Loopback is whether the answer goes to a loopback address and the
	// client holds no secret: any program on the person's device can then
	// present the client and receive the answer (ADR 082 §9).
	Loopback bool
}

// ConsentProgress is where a flow stands with the consent step.
type ConsentProgress string

const (
	// ConsentShown: the step is on screen, and the next submission answers
	// it.
	ConsentShown ConsentProgress = "shown"
	// ConsentGiven: the person accepted.
	ConsentGiven ConsentProgress = "given"
	// ConsentDenied: the person refused, and the request is over.
	ConsentDenied ConsentProgress = "denied"
)

// The consent step's two actions.
const (
	ConsentActionAccept = "accept"
	ConsentActionDeny   = "deny"
)

// StepConsent is the consent step's payload.
type StepConsent struct {
	Client   ConsentClient
	Resource string
	Scopes   []ConsentScope
}

// ConsentScope is one line of the consent step.
type ConsentScope struct {
	Name    string
	TextKey string
}

func (r *Runtime) authRequestInput(state *State) AuthRequestInput {
	return AuthRequestInput{
		ProjectID: state.ProjectID,
		RequestID: *state.AuthRequestID,
		UserID:    state.CollectedData.UserID,
		SessionID: state.SessionID,
	}
}

// askConsent returns the consent step when the flow's authorization request
// needs the person's consent and this flow does not have it. The engine
// inserts the step; no definition holds it, so no edit of one removes it
// (ADR 081 §11).
//
// It asks only a person who has proven who they are: for an attempt that is
// not complete it returns nil, and the handoff that follows fails closed.
func (r *Runtime) askConsent(ctx context.Context, state *State) (*Step, error) {
	if state.AuthRequestID == nil || state.Consent == ConsentGiven {
		return nil, nil
	}
	if r.authRequests == nil {
		return nil, fmt.Errorf("%w: an authorization request cannot be answered here", domain.ErrFlowIntegrity())
	}
	completed, err := r.authAttempts.Completed(ctx, state.ProjectID, state.AuthAttemptID)
	if err != nil {
		return nil, err
	}
	if !completed {
		return nil, nil
	}
	consent, err := r.authRequests.Consent(ctx, r.authRequestInput(state))
	if err != nil {
		return nil, fmt.Errorf("flow state machine: consent: %w", err)
	}
	if consent == nil {
		return nil, nil
	}
	return consentStep(consent, state.CurrentPurpose), nil
}

// consentStep renders the step. Both actions are submits that collect
// nothing: the step has no fields.
func consentStep(consent *Consent, purpose domain.FlowDefinitionPurpose) *Step {
	name := domain.FlowStepNameConsent
	scopes := make([]ConsentScope, 0, len(consent.Scopes))
	for _, scope := range consent.Scopes {
		scopes = append(scopes, ConsentScope{Name: scope, TextKey: name + ".scope." + scope})
	}
	return &Step{
		Name:    name,
		Texts:   StepTexts{TitleKey: name + ".title", DescriptionKey: name + ".description"},
		Purpose: purpose,
		Actions: []StepAction{
			{Name: ConsentActionAccept, Kind: domain.FlowActionKindSubmit, TextKey: name + ".action." + ConsentActionAccept, Primary: true},
			{Name: ConsentActionDeny, Kind: domain.FlowActionKindSubmit, TextKey: name + ".action." + ConsentActionDeny},
		},
		Consent: &StepConsent{Client: consent.Client, Resource: consent.Resource, Scopes: scopes},
	}
}

// processConsent takes the person's answer to the consent step. The flow
// stands on its terminal step while the step shows, so accepting completes
// it, and denying ends it in the client's redirect without signing anyone
// in.
func (r *Runtime) processConsent(pc *processCtx) (StepResult, error) {
	if pc.currentStep.Complete == nil {
		return StepResult{}, fmt.Errorf("%w: consent shown on step %q, which does not complete the flow", domain.ErrFlowIntegrity(), pc.currentStep.Name)
	}
	switch pc.in.Action {
	case ConsentActionAccept:
		pc.state.Consent = ConsentGiven
		return r.completeFlow(pc, *pc.currentStep.Complete)
	case ConsentActionDeny:
		return r.denyAuthRequest(pc)
	default:
		return StepResult{}, fmt.Errorf("%w: %q on step %q", domain.ErrFlowInvalidAction(), pc.in.Action, domain.FlowStepNameConsent)
	}
}

// denyAuthRequest ends the flow's authorization request with the person's
// refusal. No handoff is minted: the person signed in to let a client in,
// and said no.
func (r *Runtime) denyAuthRequest(pc *processCtx) (StepResult, error) {
	if r.authRequests == nil || pc.state.AuthRequestID == nil {
		return StepResult{}, fmt.Errorf("%w: no authorization request to refuse", domain.ErrFlowIntegrity())
	}
	uri, err := r.authRequests.Deny(pc.ctx, r.authRequestInput(pc.state))
	if err != nil {
		return StepResult{}, fmt.Errorf("flow state machine: deny authorization request: %w", err)
	}
	rendered, err := r.renderStep(pc.ctx, pc.def, pc.state)
	if err != nil {
		return StepResult{}, err
	}
	redirectTo(pc.state, rendered, uri)
	pc.state.Consent = ConsentDenied
	pc.state.IssuedAt = r.now()
	return StepResult{State: pc.state, Step: rendered}, nil
}

// redirectTo turns a terminal step into the redirect to uri. The response's
// redirect_uri is read from the state.
func redirectTo(state *State, rendered *Step, uri string) {
	redirect := domain.FlowStepCompleteRedirect
	rendered.Complete = &redirect
	rendered.RedirectURL = &uri
	state.RedirectURI = &uri
}
