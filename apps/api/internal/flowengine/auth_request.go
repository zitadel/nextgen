package flowengine

import (
	"context"
	"fmt"
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// AuthRequestService answers the authorization request a flow was started
// for (ADR 081 §9, §11).
type AuthRequestService interface {
	// Consent returns what the person must agree to before the request is
	// answered, or nil when the request needs no consent. A consent the
	// person already gave for every scope asked is [Consent.Remembered].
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
	// Refuse returns the client's registered redirect URI with the refusal, the
	// request's state and the issuer, for a request that cannot be answered
	// without a page. The request stays open.
	Refuse(ctx context.Context, in AuthRequestInput, refusal string) (redirectURI string, err error)
}

// The errors a request that says `prompt=none` is refused with (OpenID
// Connect Core §3.1.2.6).
const (
	// RefusalLoginRequired: the browser holds no session that may answer the
	// request.
	RefusalLoginRequired = "login_required"
	// RefusalConsentRequired: the session may answer it, but the client needs
	// the person's consent first.
	RefusalConsentRequired = "consent_required"
)

// AuthRequestInput names the request, the person the flow signed in and the
// session the flow runs in.
type AuthRequestInput struct {
	ProjectID string
	RequestID string
	UserID    string
	SessionID string
	// Scopes are the scopes the person granted on the consent step, or the
	// ones a remembered consent grants, which the code is issued for in
	// place of the requested ones. Nil when no consent was asked: the
	// request keeps the scopes it asked for.
	Scopes []string
	// Answered is whether the person answered the consent step in this
	// flow, which the answer remembers (ADR 082, amendment of 2026-12-02).
	Answered bool
	// ShownDigest is the client the step showed, by its digest: the answer
	// is remembered only for that client.
	ShownDigest string
}

// Consent is what a client asks a person to let it do.
type Consent struct {
	Client ConsentClient
	// Resource is the API the client asks a token for, by its identifier.
	// Empty when the request names none.
	Resource string
	// ResourceName is the name a customer's API gives itself, empty for the
	// server's own API.
	ResourceName string
	// Descriptions are what a customer's API says each of its scopes lets
	// the client do, by scope.
	Descriptions map[string]string
	// Scopes are the scopes the request asks for, as the token will carry
	// them.
	Scopes []string
	// Selected are the scopes the step starts ticked: the person's last
	// answer. Nil starts it as with nothing remembered, reading and staying
	// connected ticked.
	Selected []string
	// Remembered is whether the person already answered for every scope
	// asked, for a client whose identity is assured: the step is skipped
	// and the code is issued for Granted.
	Remembered bool
	Granted    []string
	// Digest is the client as the step shows it: its name and metadata
	// document, hashed. The flow keeps it, and the answer is remembered
	// only for the client the person saw.
	Digest string
}

// RequestingClient is the OAuth client whose authorization request a flow
// answers, as a page shows who the person signs in to.
type RequestingClient struct {
	ID string
	// ApplicationID is the project's application the client belongs to.
	// Empty for a client that identifies itself by its metadata document.
	ApplicationID string `json:",omitempty"`
	// Name is the client's name, or its application's.
	Name string
	// RedirectHost is the host the answer goes to.
	RedirectHost string
	// DocumentHost is the host that serves the client's metadata document.
	// Empty for a client of an application.
	DocumentHost string `json:",omitempty"`
	// FirstParty is whether the client is the project's own (ADR 082 §3).
	FirstParty bool `json:",omitempty"`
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
	// ConsentRemembered: the person answered for every scope before, and
	// the step was skipped.
	ConsentRemembered ConsentProgress = "remembered"
)

// The consent step's two actions.
const (
	ConsentActionAccept = "accept"
	ConsentActionDeny   = "deny"
)

// StepConsent is the consent step's payload.
type StepConsent struct {
	Client       ConsentClient
	Resource     string
	ResourceName string
	Scopes       []ConsentScope
}

// ConsentScope is one line of the consent step.
type ConsentScope struct {
	Name    string
	TextKey string
	// Description is the API's own text for the scope, empty for the
	// server's scopes.
	Description string
	// Group is the group the step shows the scope in: `user` for
	// `user.read`. Empty for `offline_access`.
	Group string
	// Access is what the scope lets the client do with Resource.
	Access domain.ScopeAccess
	// Selected is whether the line starts ticked: reading and staying
	// connected do, changing and deleting take a deliberate tick.
	Selected bool
}

// ConsentFieldScopes is the field of an accept that names the scopes the
// person grants, as a list of scope names.
const ConsentFieldScopes = "scopes"

// AnswerWithoutSignIn implements [StateMachine]. It answers from the live
// session the request carries, or refuses a request that says `prompt=none`
// and cannot be answered so. Its step is the entry step turned into the
// redirect to the client, with no handoff, since the browser already holds
// the session, or the client gets no code. A live session whose client needs
// the person's consent is no answer unless the request forbids a page; one
// they already gave for every scope asked is.
func (r *Runtime) AnswerWithoutSignIn(ctx context.Context, in StartInput) (_ StepResult, answered bool, err error) {
	ref := in.AuthRequest
	// No flow can start, so no session may answer: a request that forbids a
	// page still gets its refusal at the client, which waits for one, often
	// in a frame nobody sees.
	if ref != nil && in.Definition == nil && (ref.LiveSession != nil || !ref.None) {
		return StepResult{}, false, fmt.Errorf("%w: an authorization request without a definition can only be refused", domain.ErrFlowIntegrity())
	}
	if ref == nil || (ref.LiveSession == nil && !ref.None) {
		return StepResult{}, false, nil
	}
	if r.authRequests == nil {
		return StepResult{}, false, fmt.Errorf("%w: an authorization request cannot be answered here", domain.ErrFlowIntegrity())
	}
	var state *State
	if in.Definition == nil {
		client := ref.Client
		state = &State{
			ProjectID:        ref.ProjectID,
			AuthRequestID:    &ref.ID,
			RequestingClient: &client,
			Purpose:          in.Purpose, CurrentPurpose: in.Purpose,
		}
	} else if state, err = newState(in, r.now()); err != nil {
		return StepResult{}, false, err
	}
	request := AuthRequestInput{ProjectID: state.ProjectID, RequestID: ref.ID}
	var uri string
	if ref.LiveSession != nil {
		request.UserID, request.SessionID = ref.LiveSession.UserID, ref.LiveSession.ID
		consent, err := r.authRequests.Consent(ctx, request)
		if err != nil {
			return StepResult{}, false, fmt.Errorf("flow state machine: consent: %w", err)
		}
		switch {
		// A consent the person already gave for every scope asked answers
		// like none, for the scopes they granted.
		case consent == nil || consent.Remembered:
			if consent != nil {
				// Not nil, even when empty: nil grants the request's scopes.
				request.Scopes = append(make([]string, 0, len(consent.Granted)), consent.Granted...)
			}
			if uri, err = r.authRequests.Answer(ctx, request); err != nil {
				return StepResult{}, false, fmt.Errorf("flow state machine: answer authorization request: %w", err)
			}
			state.SessionID = request.SessionID
			state.CollectedData.UserID = request.UserID
		case !ref.None:
			return StepResult{}, false, nil
		default:
			if uri, err = r.authRequests.Refuse(ctx, request, RefusalConsentRequired); err != nil {
				return StepResult{}, false, fmt.Errorf("flow state machine: refuse authorization request: %w", err)
			}
		}
	} else if uri, err = r.authRequests.Refuse(ctx, request, RefusalLoginRequired); err != nil {
		return StepResult{}, false, fmt.Errorf("flow state machine: refuse authorization request: %w", err)
	}
	step := &Step{Name: state.CurrentStep, Purpose: state.CurrentPurpose}
	redirectTo(state, step, uri)
	return StepResult{State: state, Step: step}, true, nil
}

func (r *Runtime) authRequestInput(state *State) AuthRequestInput {
	return AuthRequestInput{
		ProjectID: state.ProjectID,
		RequestID: *state.AuthRequestID,
		UserID:    state.CollectedData.UserID,
		SessionID: state.SessionID,
		Scopes:    state.ConsentScopes,
		Answered:  state.Consent == ConsentGiven,
		// The client the step showed: a client that changed while it showed
		// is answered, but not remembered.
		ShownDigest: state.ConsentDigest,
	}
}

// askConsent returns the consent step when the flow's authorization request
// needs the person's consent and this flow does not have it. The engine
// inserts the step; no definition holds it, so no edit of one removes it
// (ADR 081 §11).
//
// It asks only a person who has proven who they are: for an attempt that is
// not complete it returns nil, and the handoff that follows fails closed.
//
// A consent the person already gave for every scope asked skips the step,
// unless the step already shows: then it returns nil and records the
// remembered grant in state, which the answer issues the code for.
func (r *Runtime) askConsent(ctx context.Context, state *State) (*Step, error) {
	if state.AuthRequestID == nil || state.Consent == ConsentGiven || state.Consent == ConsentRemembered {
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
	if consent.Remembered && state.Consent != ConsentShown {
		state.Consent = ConsentRemembered
		// Not nil, even when empty: nil grants the request's scopes.
		state.ConsentScopes = append(make([]string, 0, len(consent.Granted)), consent.Granted...)
		return nil, nil
	}
	// A step shown again must show the client the flow holds: the state is
	// not sealed again on a reload, so a client that changed since would be
	// answered under the one the person saw first. The flow starts over and
	// shows the client as it is now.
	if state.Consent == ConsentShown && state.ConsentDigest != consent.Digest {
		return nil, domain.ErrFlowRestartRequired()
	}
	state.ConsentDigest = consent.Digest
	return consentStep(consent, state.CurrentPurpose), nil
}

// consentStep renders the step. Both actions are submits; accept names the
// scopes the person grants under [ConsentFieldScopes], which the step offers
// as its scopes rather than as fields.
func consentStep(consent *Consent, purpose domain.FlowDefinitionPurpose) *Step {
	name := domain.FlowStepNameConsent
	scopes := make([]ConsentScope, 0, len(consent.Scopes))
	for _, scope := range consent.Scopes {
		scopes = append(scopes, ConsentScope{
			Name:        scope,
			TextKey:     name + ".scope." + scope,
			Description: consent.Descriptions[scope],
			Group:       domain.ScopeGroup(scope),
			Access:      domain.ScopeAccessOf(scope),
			Selected:    selected(consent, scope),
		})
	}
	return &Step{
		Name:    name,
		Texts:   StepTexts{TitleKey: name + ".title", DescriptionKey: name + ".description"},
		Purpose: purpose,
		Actions: []StepAction{
			{Name: ConsentActionAccept, Kind: domain.FlowActionKindSubmit, TextKey: name + ".action." + ConsentActionAccept, Primary: true},
			{Name: ConsentActionDeny, Kind: domain.FlowActionKindSubmit, TextKey: name + ".action." + ConsentActionDeny},
		},
		Consent: &StepConsent{Client: consent.Client, Resource: consent.Resource, ResourceName: consent.ResourceName, Scopes: scopes},
	}
}

// selected is whether the step starts scope ticked: as the person last
// answered, or reading and staying connected when nothing is remembered.
func selected(consent *Consent, scope string) bool {
	if consent.Selected != nil {
		return slices.Contains(consent.Selected, scope)
	}
	return domain.ConsentPreselected(scope)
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
		granted, err := r.consentGrant(pc)
		if err != nil {
			return StepResult{}, err
		}
		pc.state.Consent = ConsentGiven
		pc.state.ConsentScopes = granted
		return r.completeFlow(pc, *pc.currentStep.Complete)
	case ConsentActionDeny:
		return r.denyAuthRequest(pc)
	default:
		return StepResult{}, fmt.Errorf("%w: %q on step %q", domain.ErrFlowInvalidAction(), pc.in.Action, domain.FlowStepNameConsent)
	}
}

// consentGrant reads the scopes an accept grants and checks them against the
// ones the request asks for now. An accept must name them when the request
// asks for an API scope ([domain.ConsentGrantUnnamed]): the person chose,
// and a screen that showed no choice grants nothing.
func (r *Runtime) consentGrant(pc *processCtx) ([]string, error) {
	if r.authRequests == nil || pc.state.AuthRequestID == nil {
		return nil, fmt.Errorf("%w: no authorization request to consent to", domain.ErrFlowIntegrity())
	}
	consent, err := r.authRequests.Consent(pc.ctx, r.authRequestInput(pc.state))
	if err != nil {
		return nil, fmt.Errorf("flow state machine: consent: %w", err)
	}
	raw, named := pc.in.Fields[ConsentFieldScopes]
	var chosen []string
	if named {
		names, ok := scopeNames(raw)
		if !ok {
			return nil, domain.ErrFlowConsentScopesInvalid()
		}
		// Not nil, even when empty: nil grants the request's scopes.
		chosen = append(make([]string, 0, len(names)), names...)
	}
	// The client became first-party since the step was shown: there is
	// nothing left to consent to, so an accept that names no scopes keeps
	// the request's. One that names some still grants only those, which the
	// code's issuing checks against the request: the person narrowed it.
	if consent == nil {
		return chosen, nil
	}
	if !named {
		return domain.ConsentGrantUnnamed(consent.Scopes)
	}
	return domain.ConsentGrant(consent.Scopes, chosen)
}

// scopeNames reads a list of scope names from a submitted field, as JSON
// decodes it.
func scopeNames(raw any) ([]string, bool) {
	switch list := raw.(type) {
	case []string:
		return list, true
	case []any:
		names := make([]string, 0, len(list))
		for _, item := range list {
			name, ok := item.(string)
			if !ok {
				return nil, false
			}
			names = append(names, name)
		}
		return names, true
	default:
		return nil, false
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
