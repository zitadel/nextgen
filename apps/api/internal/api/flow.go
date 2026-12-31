package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-faster/jx"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto/pow"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func (h *Handler) CreateFlow(ctx context.Context, req *api.CreateFlowRequest, params api.CreateFlowParams) (api.CreateFlowRes, error) {
	purpose, err := domain.FlowDefinitionPurposeString(string(req.Purpose))
	if err != nil {
		return nil, domain.ErrFlowInvalidPurpose().WithMessage(fmt.Sprintf("unknown purpose %q", req.Purpose))
	}

	origin := ""
	if o, ok := params.Origin.Get(); ok {
		origin = o.String()
	}
	ctx, err = h.resolveRuntime(ctx, string(params.ProjectID), origin)
	if err != nil {
		return nil, err
	}
	// Bound once the project serves the request: one it refuses, for its
	// origin or for want of a deployment, is no event of the project.
	audit.BindPublicRequest(ctx, string(params.ProjectID), "", "")

	// An authorization request already carries the client's registered
	// redirect URI, so a caller cannot replace it.
	if req.RedirectURI.IsSet() && req.AuthRequestID.IsSet() {
		return nil, domain.ErrRequestInvalid().WithMessage("redirect_uri cannot be sent with auth_request_id")
	}
	startReq := service.StartFlowRequest{}
	if hint, ok := req.Hint.Get(); ok {
		startReq.LoginHint = hint.LoginName.Or("")
	}
	if id, ok := req.AuthRequestID.Get(); ok {
		// The request is answered only from the browser that started it, on
		// the origin it was sent to: the service compares both.
		admit := service.AdmitAuthRequestInput{
			ProjectID: string(params.ProjectID),
			ID:        id,
			Binding:   authRequestBinding(ctx, id),
		}
		if o, ok := params.Origin.Get(); ok && o.Scheme != "" && o.Host != "" {
			admit.Origin = o.Scheme + "://" + o.Host
		}
		if startReq.AuthRequest, err = h.flowService.AdmitAuthRequest(ctx, admit); err != nil {
			return nil, normalizeFlowError(err)
		}
		// The client's hint is about this sign-in; the page's is not.
		if startReq.AuthRequest.LoginHint != "" {
			startReq.LoginHint = startReq.AuthRequest.LoginHint
		}
		// The session the browser is signed in to may answer the request
		// without a sign-in. A cookie that proves no session of this project
		// is no session: the person signs in.
		if raw := BrowserSessionCookie(ctx); raw != "" {
			token, err := h.tokenService.IntrospectToken(ctx, raw)
			switch {
			case err == nil:
				if domain.ValidateSessionToken(token) == nil && token.ProjectID == string(params.ProjectID) && token.UserID != "" {
					startReq.BrowserSession = &service.BrowserSession{ID: *token.SessionID, UserID: token.UserID}
					// A session the authentication policy denies leaves an
					// event; without this it would not name the session.
					audit.BindPublicRequest(ctx, string(params.ProjectID), "", *token.SessionID)
				}
			case !isRejectedToken(err):
				return nil, introspectionFailure(err)
			}
		}
	}

	resolveReq := service.ResolveFlowRequest{
		ProjectID: string(params.ProjectID),
		Purpose:   purpose,
		Hint:      buildResolveHint(req.Hint),
	}
	// The person signs in to the request's application, whichever the page
	// hints (ADR 081 §8.6). A client of no application hints none.
	if startReq.AuthRequest != nil {
		resolveReq.Hint.AppID = nil
		if id := startReq.AuthRequest.Client.ApplicationID; id != "" {
			resolveReq.Hint.AppID = &id
		}
	}
	if name, ok := req.FlowDefinitionName.Get(); ok {
		resolveReq.Name = &name
	}
	if v, ok := req.SchemaVersion.Get(); ok {
		resolveReq.SchemaVersion = &v
	}
	var def *domain.FlowDefinition
	// prompt=create starts at registration, whatever the page's purpose
	// (ADR 081 §8.5): in the definition the page names, else in the one the
	// audience picks. A project that has no registration there signs the
	// person in as the page asked.
	if startReq.AuthRequest != nil && slices.Contains(startReq.AuthRequest.Prompt, domain.AuthRequestPromptCreate) {
		register := resolveReq
		register.Purpose = domain.FlowDefinitionPurposeRegister
		def, err = h.flowService.Resolve(ctx, register)
		if register.Name != nil && (errors.Is(err, domain.ErrFlowDefinitionNotFound()) || errors.Is(err, domain.ErrFlowDefinitionPurposeMismatch())) {
			register.Name = nil
			def, err = h.flowService.Resolve(ctx, register)
		}
		switch {
		case err == nil:
			purpose = register.Purpose
		case errors.Is(err, domain.ErrFlowDefinitionNotFound()), errors.Is(err, domain.ErrFlowDefinitionPurposeMismatch()):
			def = nil
		default:
			return nil, err
		}
	}
	if def == nil {
		def, err = h.flowService.Resolve(ctx, resolveReq)
		// A request that forbids a page gets its answer at its redirect URI
		// even when no flow can start for it (ADR 081 §8): Start refuses it
		// without a definition.
		noFlow := errors.Is(err, domain.ErrFlowDefinitionNotFound()) || errors.Is(err, domain.ErrFlowDefinitionPurposeMismatch())
		if noFlow && startReq.AuthRequest != nil && slices.Contains(startReq.AuthRequest.Prompt, domain.AuthRequestPromptNone) {
			def, err = nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	startReq.Definition = def
	startReq.Purpose = purpose
	if rawRedirectURI, ok := req.RedirectURI.Get(); ok {
		// The page a finished sign-in sends the browser to is caller input,
		// so it must be a page on the origin that sent this request, as an
		// sso return_target is. Unlike return_target, a request without an
		// Origin header is refused rather than held to the server's own host:
		// only the page that starts the sign-in may say where it ends.
		requestOrigin := ""
		if o, ok := params.Origin.Get(); ok && o.Scheme != "" && o.Host != "" {
			requestOrigin = o.Scheme + "://" + o.Host
		}
		if requestOrigin == "" {
			return nil, domain.ErrRequestInvalid().WithMessage("redirect_uri needs a request origin")
		}
		target := rawRedirectURI
		// A path is a page on the request origin. "//host" names a host, not
		// a path, so it stays as written and ParseRedirectTarget refuses it.
		if strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//") {
			target = requestOrigin + target
		}
		redirectURI, err := httputil.ParseRedirectTarget(target)
		if err != nil {
			return nil, domain.ErrRequestInvalid().WithMessage(fmt.Sprintf("redirect_uri %q is %v", rawRedirectURI, err))
		}
		if !strings.EqualFold(redirectURI.Scheme+"://"+redirectURI.Host, requestOrigin) {
			return nil, domain.ErrRequestInvalid().WithMessage(fmt.Sprintf("redirect_uri %q is not on the request origin %q", rawRedirectURI, requestOrigin))
		}
		s := redirectURI.String()
		startReq.RedirectURI = &s
	}
	sessionID, err := h.provenSessionID(ctx, string(params.ProjectID),
		req.SessionID.Or(""), string(req.SessionToken.Or("")),
		domain.ErrRequestInvalid)
	if err != nil {
		return nil, err
	}
	startReq.SessionID = sessionID
	if ua, ok := middleware.UserAgentFromContext(ctx); ok {
		startReq.UserAgent = ua
	}

	result, err := h.flowService.Start(ctx, startReq)
	if err != nil {
		return nil, normalizeFlowError(err)
	}
	if result.State != nil {
		bindFlowRequest(ctx, result.State)
	}

	// A flow that ends as it starts, an authorization request answered
	// without a sign-in, leaves no state behind to continue.
	if result.Step != nil && result.Step.Complete != nil {
		return &api.FlowResponseHeaders{
			CacheControl: api.NewOptString(sessionStateCacheControl),
			Response:     h.buildFlowResponse(ctx, result, true),
		}, nil
	}
	cookieValue, err := h.sealState(ctx, result.State)
	if err != nil {
		return nil, err
	}

	resp := h.buildFlowResponse(ctx, result, false)
	// Only the response that starts the flow carries the hint: a page that
	// comes back to the flow, after a refused or failed sign-in, offers the
	// usual choice instead of sending the person to the provider again.
	if startReq.AuthRequest != nil && result.Step != nil {
		if id := ssoHintFor(startReq.AuthRequest.IDPHint, result.Step.SSOProviders); id != "" {
			resp.Step.SSOHint = api.NewOptString(id)
		}
	}
	return &api.FlowResponseHeaders{
		SetCookie:    startFlowSetCookies(ctx, result.State.ID, cookieValue),
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     resp,
	}, nil
}

// bindFlowRequest stamps a flow request with what its sealed state names: the
// project, the flow, the session and the chain. It runs before the handler
// writes anything, so every event of the request carries them.
func bindFlowRequest(ctx context.Context, state *flowengine.State) {
	audit.BindPublicRequest(ctx, state.ProjectID, state.ID, state.SessionID)
	audit.JoinCorrelation(ctx, state.CorrelationID)
}

func (h *Handler) SubmitFlowStep(ctx context.Context, req *api.FlowSubmitRequest, params api.SubmitFlowStepParams) (api.SubmitFlowStepRes, error) {
	state, err := h.openState(ctx, FlowCookie(ctx, params.FlowID))
	if err != nil {
		return nil, normalizeFlowError(err)
	}
	bindFlowRequest(ctx, state)
	if state.ID != params.FlowID || state.ProjectID != string(params.ProjectID) {
		return nil, domain.ErrFlowNotFound()
	}
	// Admit Origin before reading the sealed release: a project that refuses
	// the Origin should answer 403 without a release lookup (and without 409
	// when that release has since been revoked). Sealing still pins which
	// release serves the attempt after admission.
	// Any origin the request carries is held to the project's, an opaque one
	// (`null`) included; only the passkey params need it to have a host. With
	// none, the server's own host stands in for those params only: a caller
	// with no Origin, such as a native app, is not a browser on that host.
	// A forwarded host the server cannot vouch for is held to the project's
	// origins as an Origin is: past a load balancer any caller sends one.
	originStr := ""
	project, err := h.flowProject(ctx, state.ProjectID)
	if err != nil {
		return nil, err
	}
	if origin, ok := params.Origin.Get(); ok {
		originStr = origin.String()
		if originStr != "" {
			if err := h.admitOrigin(ctx, project, originStr); err != nil {
				return nil, err
			}
		}
	} else if host, vouched, ok := claimedOriginFromContext(ctx); ok {
		if !vouched {
			if err := h.admitOrigin(ctx, project, host); err != nil {
				return nil, err
			}
		}
		originStr = host
	}
	ctx, err = h.withSealedRuntime(ctx, state.ProjectID, state.DeploymentID, state.ReleaseID)
	if err != nil {
		return nil, err
	}
	if project != nil {
		// The project rides along, so the submit does not read it again (its
		// password hashing method, for one).
		ctx = withResolvedProject(ctx, project)
	}

	submitReq := service.SubmitFlowRequest{
		State:  state,
		Action: req.Action,
	}
	if fields, ok := req.Fields.Get(); ok {
		decoded, err := decodeFlowFields(fields)
		if err != nil {
			// Safe client message; Parent keeps a log-safe wrapper that still Unwraps
			// to the json.Unmarshal cause for diagnostics (ADR 030). Field name goes
			// in structured details — never parser text or payload fragments.
			domErr := domain.ErrRequestInvalid().WithMessage(err.Error()).WithParent(err)
			if decodeErr, ok := err.(*flowFieldDecodeError); ok {
				domErr = domErr.WithDetails(domain.RequestInvalidFieldDetails{Field: decodeErr.field})
			}
			return nil, domErr
		}
		submitReq.Fields = decoded
	}
	if proofs, ok := req.GateProofs.Get(); ok {
		submitReq.GateProofs = proofs
	}
	if id, ok := req.SSOProviderID.Get(); ok {
		submitReq.SSOProviderID = &id
	}
	if cr, ok := req.ChallengeResponse.Get(); ok {
		var proof []byte
		if p, ok := cr.Proof.Get(); ok {
			b, err := json.Marshal(p)
			if err != nil {
				return nil, domain.ErrRequestInvalid().WithMessage("invalid challenge_response proof")
			}
			proof = b
		}
		submitReq.ChallengeResponse = &flowengine.ChallengeResponse{
			ChallengeID: cr.ChallengeID.Value,
			Method:      cr.Method.Value,
			Proof:       proof,
		}
	}
	// Origin also drives WebAuthn RP params and SSO return-target binding.
	requestOrigin := ""
	if originStr != "" {
		if originURL, err := url.Parse(originStr); err == nil {
			if rp := passkeyRPFromOrigin(project, *originURL); rp != nil {
				requestOrigin = originURL.Scheme + "://" + originURL.Host
				submitReq.PasskeyRP = rp
			}
		}
	}
	// An external sign-in is bound to the request origin: the provider sends
	// the browser back to its callback route, and the page the browser then
	// returns to must be on it. For a browser the origin header is not
	// writable, so a page on one origin cannot aim the return at another.
	// A non-browser client chooses both values, and until projects declare
	// their origins the guards that hold then are the provider's registered
	// redirect URI and the Strict flow cookie.
	// Only the action selects the branch: a provider id on another action
	// goes through to the engine, which refuses it as an invalid action.
	//
	// Any other action may carry a return_target as well: the engine sends
	// the user to the provider they last left for when the action needs their
	// sign-in there to be recent. The client sends the page it is on with
	// such an action whether or not the engine will use it, so a target that
	// fails a check there is dropped, and the action goes on without a trip
	// to the provider. Only an sso submission is refused.
	rawTarget, hasTarget := req.ReturnTarget.Get()
	isSSO := req.Action == domain.FlowActionSSO
	if isSSO && requestOrigin == "" {
		return nil, domain.ErrRequestInvalid().WithMessage("an sso submission needs a request origin")
	}
	if isSSO && !hasTarget {
		return nil, domain.ErrRequestInvalid().WithMessage("return_target is required for action sso")
	}
	if hasTarget {
		// Parsed here, not by the generated decoder: a request-URI parse
		// leaves a fragment in the path, and a hash-routed page needs it
		// back as a fragment. ParseRedirectTarget is the one place that
		// decides whether a caller-supplied URL is safe to send a browser to.
		returnTarget, err := httputil.ParseRedirectTarget(rawTarget)
		if err != nil && isSSO {
			return nil, domain.ErrRequestInvalid().WithMessage(fmt.Sprintf("return_target %q is %v", rawTarget, err))
		}
		// The target is a page on the origin that sent this request. The
		// scheme and host are always set once it parses, so a relative target
		// never gets this far.
		onOrigin := err == nil && strings.EqualFold(returnTarget.Scheme+"://"+returnTarget.Host, requestOrigin)
		if !onOrigin && isSSO {
			return nil, domain.ErrRequestInvalid().WithMessage(fmt.Sprintf("return_target %q is not on the request origin %q", rawTarget, requestOrigin))
		}
		// The engine refuses a missing provider or one the step does not
		// offer, so the URI is never issued for a slug outside the flow.
		slug, _ := req.SSOProviderID.Get()
		if !isSSO {
			slug = state.SSOProviderID
		}
		if onOrigin && slug != "" {
			submitReq.SSOReturn = &domain.FlowSSOReturn{
				RedirectURI:  requestOrigin + IDPCallbackPath(slug),
				ReturnTarget: returnTarget.String(),
			}
		}
	}

	result, err := h.flowService.Submit(ctx, submitReq)
	if err != nil {
		return nil, normalizeFlowError(err)
	}

	terminal := result.Step != nil && result.Step.Complete != nil
	flowResp := h.buildFlowResponse(ctx, result, terminal)

	cookieValue, err := h.sealState(ctx, result.State)
	if err != nil {
		return nil, err
	}

	// Validation error: state machine keeps the user on the step with Error set.
	if result.Step != nil && result.Step.Error != nil {
		logFlowStepFailure(ctx, state.ProjectID, result.Step)
		return &api.SubmitFlowStepBadRequestHeaders{
			SetCookie:    continueFlowSetCookies(ctx, state.ID, result.State.ID, cookieValue, false),
			CacheControl: api.NewOptString(sessionStateCacheControl),
			Response:     api.NewFlowResponseSubmitFlowStepBadRequest(flowResp),
		}, nil
	}

	// The flow cookie stays first: the generated client reads only the first
	// Set-Cookie line. The redirect step adds the binding cookie the callback
	// checks.
	cookies := continueFlowSetCookies(ctx, state.ID, result.State.ID, cookieValue, terminal)
	if result.SSOBindingNonce != "" {
		cookies = append(cookies, ssoBindingSetCookie(ctx, result.SSOBindingNonce))
	}
	return &api.FlowResponseHeaders{
		SetCookie:    cookies,
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     flowResp,
	}, nil
}

func (h *Handler) GetFlowStep(ctx context.Context, params api.GetFlowStepParams) (api.GetFlowStepRes, error) {
	state, err := h.openState(ctx, FlowCookie(ctx, params.FlowID))
	if err != nil {
		return mapFlowGetError(ctx, err)
	}
	bindFlowRequest(ctx, state)
	// A flow is its project's: on another project's path it is not found.
	if state.ID != params.FlowID || state.ProjectID != string(params.ProjectID) {
		return mapFlowGetError(ctx, domain.ErrFlowNotFound())
	}
	if _, err := h.flowProject(ctx, state.ProjectID); err != nil {
		return mapFlowGetError(ctx, err)
	}
	ctx, err = h.withSealedRuntime(ctx, state.ProjectID, state.DeploymentID, state.ReleaseID)
	if err != nil {
		return mapFlowGetError(ctx, err)
	}

	result, err := h.flowService.GetStep(ctx, service.GetFlowStepRequest{State: state})
	if err != nil {
		return mapFlowGetError(ctx, err)
	}
	// A render can complete the flow (a parked SSO identity resolved into a
	// sign-in), and then it carries the handoff token. Without one, the flow
	// was already complete before this request.
	terminal := result.Step != nil && result.Step.Complete != nil
	if terminal && result.HandoffToken == "" {
		return mapFlowGetError(ctx, domain.ErrFlowCompleted())
	}

	// Only a render that resolved a parked SSO identity is re-sealed: the
	// cookie carries no version, so a reload re-sealing it could land after a
	// submit and roll it back. A terminal render only clears the cookie, so a
	// failing seal cannot cost the client its committed handoff.
	var setCookie []string
	switch {
	case terminal:
		setCookie = continueFlowSetCookies(ctx, state.ID, result.State.ID, "", true)
	case result.Reseal:
		cookieValue, err := h.sealState(ctx, result.State)
		if err != nil {
			return nil, err
		}
		setCookie = continueFlowSetCookies(ctx, state.ID, result.State.ID, cookieValue, false)
	}
	// A render can end on an error key too: a parked ceremony failure, or a
	// provider the engine could not route.
	if result.Step != nil && result.Step.Error != nil {
		logFlowStepFailure(ctx, state.ProjectID, result.Step)
	}
	return &api.FlowResponseHeaders{
		SetCookie:    setCookie,
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     h.buildFlowResponse(ctx, result, terminal),
	}, nil
}

// flowProject reads the project of a flow. A flow's cookie outlives a deleted
// project, whose flows are gone with it. When the runtime resolver is unwired
// (unit tests) it reads none and returns nil, the same soft-skip as
// resolveRuntime. Production always wires WithRuntimeResolver.
func (h *Handler) flowProject(ctx context.Context, projectID string) (*domain.Project, error) {
	if h.runtime == nil {
		return nil, nil
	}
	project, err := h.projectService.Get(ctx, projectID, service.ProjectQueryOptions{})
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrFlowNotFound()
	}
	if err != nil {
		return nil, domain.ErrInternal(err)
	}
	return project, nil
}

// admitOrigin refuses a request Origin the project does not admit. Without a
// project, which only unit tests have (see flowProject), it admits any.
func (h *Handler) admitOrigin(ctx context.Context, project *domain.Project, origin string) error {
	if project == nil {
		return nil
	}
	_, err := h.runtime.Gate(ctx, project, origin)
	return err
}

func (h *Handler) openState(ctx context.Context, raw string) (*flowengine.State, error) {
	if raw == "" {
		return nil, domain.ErrFlowCookieInvalid()
	}

	header, err := domain.DecodeStoredKeyJWEHeader(raw)
	if err != nil {
		return nil, domain.ErrFlowCookieInvalid()
	}

	decrypter, err := h.keyService.GetCrypter(ctx, header.KeyID, header.EncryptionAlgorithm)
	if err != nil {
		var domainError domain.Error
		if errors.As(err, &domainError) && !domain.IsServerFault(domainError) {
			return nil, domain.ErrFlowCookieInvalid()
		}
		return nil, err
	}

	payload, err := decrypter.Decrypt(raw)
	if err != nil {
		return nil, domain.ErrFlowCookieInvalid()
	}
	var state flowengine.State
	if err := json.Unmarshal([]byte(payload), &state); err != nil {
		return nil, domain.ErrFlowCookieInvalid()
	}
	if time.Since(state.IssuedAt) > flowCookieMaxAgeSeconds*time.Second {
		return nil, domain.ErrFlowCookieExpired()
	}
	return &state, nil
}

func (h *Handler) sealState(ctx context.Context, state *flowengine.State) (string, error) {
	payload, err := json.Marshal(state)
	if err != nil {
		return "", fmt.Errorf("marshal flow state: %w", err)
	}
	cookieCrypter, err := h.keyService.GetProjectCrypter(ctx, state.ProjectID, domain.EncryptionKeyPurposeCookie)
	if err != nil {
		return "", err
	}
	return cookieCrypter.Encrypt(string(payload))
}

// buildFlowResponse assembles the wire response for a flow step. Branding is
// the revision the request's release pins (ADR 040).
func (h *Handler) buildFlowResponse(ctx context.Context, result flowengine.StepResult, terminal bool) api.FlowResponse {
	resp := api.FlowResponse{
		ID:        result.State.ID,
		SessionID: result.State.SessionID,
		Step:      toFlowStep(result.Step),
		Branding:  api.NewOptBranding(h.resolveBranding(ctx, result.State.ProjectID)),
	}
	if terminal && result.State.RedirectURI != nil {
		if u, err := parseURI(*result.State.RedirectURI); err == nil {
			resp.RedirectURI = api.NewOptURI(u)
		}
	}
	if terminal && result.HandoffToken != "" {
		resp.HandoffToken = api.NewOptString(result.HandoffToken)
		resp.HandoffTokenExpiresAt = api.NewOptDateTime(result.HandoffTokenExpiresAt)
	}
	if c := result.State.RequestingClient; c != nil {
		client := api.FlowClient{ClientID: c.ID, Name: c.Name, RedirectHost: c.RedirectHost, FirstParty: c.FirstParty}
		if c.ApplicationID != "" {
			client.ApplicationID = api.NewOptString(c.ApplicationID)
		}
		if c.DocumentHost != "" {
			client.DocumentHost = api.NewOptString(c.DocumentHost)
		}
		resp.Client = api.NewOptFlowClient(client)
	}
	return resp
}

func powChallengeToAPI(c *pow.PublicChallenge) api.PowChallenge {
	return api.PowChallenge{Protocol: c.Protocol, ChallengeID: c.ChallengeID, ProfileID: c.ProfileID, Salt: c.Salt, Nonce: c.Nonce, KeyPrefix: c.KeyPrefix, ExpiresAt: c.ExpiresAt}
}

func toFlowStep(step *flowengine.Step) api.FlowStep {
	if step == nil {
		return api.FlowStep{}
	}
	out := api.FlowStep{
		Name:    step.Name,
		Texts:   api.NewOptStepTexts(toStepTexts(step.Texts)),
		Purpose: api.NewOptFlowStepPurpose(api.FlowStepPurpose(step.Purpose.String())),
		Fields:  toFlowStepFields(step.Fields),
		Actions: toFlowStepActions(step.Actions),
		Gates:   api.FlowStepGates{},
	}
	if step.SignupRequired {
		out.Gates[domain.SignupGate] = api.RuntimeGate{Kind: api.RuntimeGateKindCaptcha, Provider: domain.SignupGateProvider}
	}
	if c := step.SignupChallenge; c != nil {
		out.Gates[domain.SignupGate] = api.RuntimeGate{Kind: api.RuntimeGateKindCaptcha, Provider: domain.SignupGateProvider, Challenge: api.NewOptPowChallenge(powChallengeToAPI(c))}
	}
	if len(step.SSOProviders) > 0 {
		out.SSOProviders = toFlowStepSSOProviders(step.SSOProviders)
	}
	if step.Notice != nil {
		out.Notice = api.NewOptNilString(*step.Notice)
	}
	if step.Error != nil {
		out.Error = api.NewOptNilString(*step.Error)
	}
	if step.Complete != nil {
		out.Complete = api.NewOptFlowStepComplete(toFlowStepComplete(*step.Complete))
	}
	if step.RedirectURL != nil {
		if u, err := parseURI(*step.RedirectURL); err == nil {
			out.RedirectURL = api.NewOptURI(u)
		}
	}
	if step.Challenge != nil {
		out.Challenge = api.NewOptFlowStepChallenge(toFlowStepChallenge(*step.Challenge))
	}
	if step.Identifier != nil {
		out.Identifier = api.NewOptFlowStepIdentifier(api.FlowStepIdentifier{
			Value:        step.Identifier.Value,
			Autocomplete: step.Identifier.Autocomplete,
		})
	}
	if step.Consent != nil {
		out.Consent = api.NewOptFlowStepConsent(toFlowStepConsent(*step.Consent))
	}
	return out
}

func toFlowStepConsent(c flowengine.StepConsent) api.FlowStepConsent {
	out := api.FlowStepConsent{
		Client: api.FlowStepConsentClient{
			ClientID:     c.Client.ID,
			Name:         c.Client.Name,
			RedirectHost: c.Client.RedirectHost,
		},
		Scopes: make([]api.FlowStepConsentScopesItem, 0, len(c.Scopes)),
	}
	if c.Client.DocumentHost != "" {
		out.Client.DocumentHost = api.NewOptString(c.Client.DocumentHost)
	}
	if c.Client.Loopback {
		out.Client.Loopback = api.NewOptBool(true)
	}
	if c.Resource != "" {
		out.Resource = api.NewOptString(c.Resource)
	}
	for _, scope := range c.Scopes {
		item := api.FlowStepConsentScopesItem{
			Name:     scope.Name,
			TextKey:  scope.TextKey,
			Access:   api.FlowStepConsentScopesItemAccess(scope.Access),
			Selected: scope.Selected,
		}
		if scope.Group != "" {
			item.Group = api.NewOptString(scope.Group)
		}
		out.Scopes = append(out.Scopes, item)
	}
	return out
}

// toFlowStepChallenge maps a pending domain ceremony into the API step's
// challenge object. Options carries the protocol options JSON (for passkey,
// PublicKeyCredentialRequestOptions) verbatim for the browser.
func toFlowStepChallenge(c flowengine.StepChallenge) api.FlowStepChallenge {
	out := api.FlowStepChallenge{}
	if c.Method != "" {
		switch c.Method {
		case flowengine.ChallengeMethodPasskeyRegister:
			out.Method = api.NewOptFlowStepChallengeMethod(api.FlowStepChallengeMethodPasskeyRegister)
		default:
			out.Method = api.NewOptFlowStepChallengeMethod(api.FlowStepChallengeMethodPasskey)
		}
	}
	if c.ChallengeID != "" {
		out.ChallengeID = api.NewOptString(c.ChallengeID)
	}
	if len(c.Options) > 0 {
		var opts api.FlowStepChallengeOptions
		if err := json.Unmarshal(c.Options, &opts); err == nil {
			out.Options = api.NewOptFlowStepChallengeOptions(opts)
		}
	}
	return out
}

// passkeyRPFromOrigin derives the WebAuthn relying-party id (the project's
// passkey domain or the origin's host, see [domain.Project.PasskeyRPID]) and
// the allowed origin from the browser Origin header. Returns nil when the
// origin has no host.
func passkeyRPFromOrigin(project *domain.Project, origin url.URL) *flowengine.PasskeyRP {
	if origin.Hostname() == "" {
		return nil
	}
	return &flowengine.PasskeyRP{
		RPID:    project.PasskeyRPID(origin.Hostname()),
		Origins: []string{origin.String()},
	}
}

func toStepTexts(t flowengine.StepTexts) api.StepTexts {
	out := api.StepTexts{}
	if t.TitleKey != "" {
		out.TitleKey = api.NewOptString(t.TitleKey)
	}
	if t.DescriptionKey != "" {
		out.DescriptionKey = api.NewOptNilString(t.DescriptionKey)
	}
	return out
}

func toFlowStepFields(fields []domain.FlowField) []api.Field {
	out := make([]api.Field, len(fields))
	for i, f := range fields {
		out[i] = toFlowField(f)
	}
	return out
}

func toFlowField(f domain.FlowField) api.Field {
	out := api.Field{
		Name:     f.Name,
		Type:     api.FieldType(f.Type),
		TextKey:  f.TextKey,
		Required: api.NewOptBool(f.Required),
	}
	if f.Autocomplete != "" {
		out.Autocomplete = api.NewOptString(f.Autocomplete)
	}
	if f.Value != nil {
		out.Value = jx.Raw(jsonQuoted(*f.Value))
	}
	if f.ReadOnly {
		out.ReadOnly = api.NewOptBool(true)
	}
	if v := toFlowFieldValidation(f.Validation); v != nil {
		out.Validation = api.NewOptFieldValidation(*v)
	}
	return out
}

// flowFieldValidationFormats maps the resolver's pass-through format
// strings (sourced from the user meta-schema's `format` enum) to the
// generated OpenAPI enum. Strings not in this map are dropped at the
// mapper rather than violating the regenerated enum.
var flowFieldValidationFormats = map[string]api.FieldValidationFormat{
	"email":     api.FieldValidationFormatEmail,
	"date-time": api.FieldValidationFormatDateTime,
	"uuid":      api.FieldValidationFormatUUID,
	"uri":       api.FieldValidationFormatURI,
}

func toFlowFieldValidation(v *domain.FlowFieldValidation) *api.FieldValidation {
	if v == nil {
		return nil
	}
	out := api.FieldValidation{}
	if format, ok := flowFieldValidationFormats[v.Format]; ok {
		out.Format = api.NewOptFieldValidationFormat(format)
	}
	if v.MinLength > 0 {
		out.MinLength = api.NewOptInt(v.MinLength)
	}
	if v.MaxLength > 0 {
		out.MaxLength = api.NewOptInt(v.MaxLength)
	}
	if len(v.Enum) > 0 {
		out.Enum = v.Enum
	}
	if v.Const != nil {
		if raw, err := json.Marshal(v.Const); err == nil {
			out.Const = jx.Raw(raw)
		}
	}
	if !out.Format.Set && !out.MinLength.Set && !out.MaxLength.Set && len(out.Enum) == 0 && len(out.Const) == 0 {
		return nil
	}
	return &out
}

func toFlowStepActions(actions []flowengine.StepAction) []api.FlowStepAction {
	out := make([]api.FlowStepAction, len(actions))
	for i, a := range actions {
		out[i] = api.FlowStepAction{
			Name:    a.Name,
			Kind:    api.FlowStepActionKind(a.Kind.String()),
			TextKey: api.NewOptString(a.TextKey),
			Primary: api.NewOptBool(a.Primary),
		}
	}
	return out
}

// ssoHintFor is the id of the provider among a step's that an authorization
// request's hint names: the one whose id is the hint, else the one whose
// catalog template is, so `idp_hint=claude` finds a Claude connection under
// any slug. Two providers of that template leave the choice to the person,
// and so does a hint the step offers no provider for.
func ssoHintFor(hint string, providers []domain.FlowSSOProvider) string {
	if hint == "" {
		return ""
	}
	byTemplate := ""
	for _, p := range providers {
		if p.ID == hint {
			return p.ID
		}
		if p.Template == hint {
			if byTemplate != "" {
				return ""
			}
			byTemplate = p.ID
		}
	}
	return byTemplate
}

func toFlowStepSSOProviders(providers []domain.FlowSSOProvider) []api.SSOProvider {
	out := make([]api.SSOProvider, len(providers))
	for i, p := range providers {
		out[i] = api.SSOProvider{ID: p.ID, Name: p.Name}
		if p.Template != "" {
			out[i].Template = api.NewOptString(p.Template)
		}
	}
	return out
}

func toFlowStepComplete(c domain.FlowStepComplete) api.FlowStepComplete {
	switch c {
	case domain.FlowStepCompleteRedirect:
		return api.FlowStepCompleteRedirect
	case domain.FlowStepCompleteShow:
		return api.FlowStepCompleteShow
	}
	return api.FlowStepCompleteShow
}

// flowFieldDecodeError is a log-safe wrapper around a Fields value decode failure.
// By the time decodeFlowFields runs, ogen has already syntax-validated the JSON;
// failures here are typically values encoding/json cannot represent as Go any
// (for example numbers outside float64). Error() names only the field for clients;
// Unwrap preserves the json.Unmarshal cause for errors.Is/As. LogValue omits the
// cause string (it can embed payload fragments / PII).
type flowFieldDecodeError struct {
	field string
	err   error
}

func (e *flowFieldDecodeError) Error() string {
	return fmt.Sprintf("invalid value for field %q", e.field)
}

func (e *flowFieldDecodeError) Unwrap() error {
	return e.err
}

func (e *flowFieldDecodeError) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("kind", "field_value"),
		slog.String("field", e.field),
	)
}

func decodeFlowFields(raw map[string]jx.Raw) (map[string]any, error) {
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		var decoded any
		if err := json.Unmarshal(v, &decoded); err != nil {
			return nil, &flowFieldDecodeError{field: k, err: err}
		}
		out[k] = decoded
	}
	return out, nil
}

func jsonQuoted(s string) []byte {
	b, _ := json.Marshal(s)
	return b
}

var (
	codeFlowCookieInvalid     = domain.ErrFlowCookieInvalid().Code
	codeFlowCookieExpired     = domain.ErrFlowCookieExpired().Code
	codeFlowNotFound          = domain.ErrFlowNotFound().Code
	codeFlowCompleted         = domain.ErrFlowCompleted().Code
	codeFlowInvalidAction     = domain.ErrFlowInvalidAction().Code
	codeFlowConsentScopes     = domain.ErrFlowConsentScopesInvalid().Code
	codeFlowSessionConflict   = domain.ErrFlowSessionConflict().Code
	codeFlowUnsupported       = domain.ErrFlowUnsupported().Code
	codeFlowInvalidPurpose    = domain.ErrFlowInvalidPurpose().Code
	codeFlowRestartRequired   = domain.ErrFlowRestartRequired().Code
	codeFlowSSOSchemaMismatch = domain.ErrFlowSSOUserSchemaMismatch().Code
)

func flowErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrFlowProofInvalid().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrFlowRateLimited().Code:
		return errorResponseWithStatusCode(http.StatusTooManyRequests, err)
	case codeFlowCookieInvalid, codeFlowCookieExpired:
		return errorResponseWithStatusCode(http.StatusUnauthorized, err)
	case codeFlowNotFound:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case codeFlowCompleted:
		return errorResponseWithStatusCode(http.StatusGone, err)
	case codeFlowSessionConflict, codeFlowRestartRequired, codeFlowSSOSchemaMismatch:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case codeFlowInvalidAction, codeFlowConsentScopes, codeFlowUnsupported, codeFlowInvalidPurpose, domain.ErrFlowAuthRequestInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	default:
		return internalErrorResponse(err)
	}
}

// isCookieOrIDError matches any sentinel that means "this caller isn't
// holding a valid flow handle for this path" — either the cookie was
// missing/tampered/expired, or its embedded id doesn't match the path.
func isCookieOrIDError(err error) bool {
	return errors.Is(err, domain.ErrFlowCookieInvalid()) ||
		errors.Is(err, domain.ErrFlowCookieExpired()) ||
		errors.Is(err, domain.ErrFlowNotFound())
}

// normalizeFlowError answers a wrapped flow sentinel with the sentinel, so the
// response carries its fixed public Message rather than a wrapped err.Error()
// chain (ADR 030), and keeps err as its parent, so the log line still has the
// cause and where it was raised. Non-flow errors pass through untouched.
//
// Status selection is not done here: errorResponse already routes flow-prefixed
// codes to flowErrorResponse, which is the single place that maps a flow code
// to its HTTP status.
func normalizeFlowError(err error) error {
	var domErr domain.Error
	if !errors.As(err, &domErr) || !strings.HasPrefix(domErr.Code, domain.PrefixFlow.ErrorCodePrefix("")) {
		return err
	}

	for _, sentinel := range []domain.Error{
		domain.ErrFlowCookieInvalid(),
		domain.ErrFlowCookieExpired(),
		domain.ErrFlowNotFound(),
		domain.ErrFlowCompleted(),
		domain.ErrFlowInvalidAction(),
		domain.ErrFlowConsentScopesInvalid(),
		domain.ErrFlowSessionConflict(),
		domain.ErrFlowUnsupported(),
		domain.ErrFlowInvalidPurpose(),
		domain.ErrFlowRestartRequired(),
		domain.ErrFlowSSOUserSchemaMismatch(),
		domain.ErrFlowAuthRequestInvalid(),
	} {
		if errors.Is(err, sentinel) {
			if domErr.Code == sentinel.Code {
				// err is the sentinel: only its message is replaced.
				return domErr.WithMessage(sentinel.Message).WithDetails(sentinel.Details)
			}
			return sentinel.WithParent(err)
		}
	}
	return domErr
}

// logFlowStepFailure writes the API error line for a step answered with an
// error key (ADR 030): the key's cause, with the step, the key and the
// project. The step answers 400 on a submit and 200 on a render, and the key
// is the user's to act on, so a server fault behind it, such as a provider
// the engine could not reach, is a Warn rather than an Error; so is an SSO
// setup that cannot work.
func logFlowStepFailure(ctx context.Context, projectID string, step *flowengine.Step) {
	failure := step.Failure
	if failure == nil {
		failure = domain.FlowStepFailed(*step.Error, nil)
	}
	level := slog.LevelInfo
	if domain.IsServerFault(failure.Cause) || ssoMisconfigured(failure.Cause) {
		level = slog.LevelWarn
	}
	errlog.LogLevel(ctx, level, failure.Cause,
		slog.String("step", step.Name),
		slog.String("step_error", failure.Key),
		slog.String("project_id", projectID),
	)
}

// ssoMisconfigured reports a cause the operator should see at Warn: the SSO
// setup, not the user, produced it. A parked identity the flow cannot go on
// with, a unique value held by a user of another schema, or a provider
// identity the user schema refuses.
func ssoMisconfigured(err error) bool {
	return errors.Is(err, domain.ErrSSOParkedIdentityUnusable) ||
		errors.Is(err, domain.ErrSSOOwnerOtherSchema) ||
		domain.IsUserInvalid(err)
}

// mapFlowGetError answers the typed render refusals, chosen from the
// normalized error, with the sentinel's fixed message in the body and err
// itself on the line; every other error goes to the sink, normalized.
func mapFlowGetError(ctx context.Context, err error) (api.GetFlowStepRes, error) {
	normalized := normalizeFlowError(err)
	var res api.GetFlowStepRes
	switch {
	case isCookieOrIDError(normalized):
		notFound := api.GetFlowStepNotFound(domainErrorDetails(domain.ErrFlowNotFound()))
		res = &notFound
	case errors.Is(normalized, domain.ErrFlowCompleted()):
		gone := api.GetFlowStepGone(domainErrorDetails(domain.ErrFlowCompleted()))
		res = &gone
	case errors.Is(normalized, domain.ErrFlowRestartRequired()):
		conflict := api.GetFlowStepConflict(domainErrorDetails(domain.ErrFlowRestartRequired()))
		res = &conflict
	case errors.Is(normalized, domain.ErrFlowSSOUserSchemaMismatch()):
		conflict := api.GetFlowStepConflict(domainErrorDetails(domain.ErrFlowSSOUserSchemaMismatch()))
		res = &conflict
	case errors.Is(normalized, domain.ErrReleaseRevoked()):
		conflict := api.GetFlowStepConflict(domainErrorDetails(domain.ErrReleaseRevoked()))
		res = &conflict
	default:
		return nil, normalized // the sink logs it
	}
	if ssoMisconfigured(err) {
		errlog.LogLevel(ctx, slog.LevelWarn, err)
	} else {
		errlog.Log(ctx, err)
	}
	return res, nil
}

func buildResolveHint(opt api.OptFlowHint) flowengine.EntryHint {
	h, ok := opt.Get()
	if !ok {
		return flowengine.EntryHint{}
	}
	out := flowengine.EntryHint{}
	if v, ok := h.AppID.Get(); ok {
		out.AppID = &v
	}
	if v, ok := h.TeamID.Get(); ok {
		out.TeamID = &v
	}
	if v, ok := h.UserSchemaID.Get(); ok {
		out.UserSchemaID = &v
	}
	return out
}

var (
	codeFlowDefinitionNotFound        = domain.ErrFlowDefinitionNotFound().Code
	codeFlowDefinitionPurposeMismatch = domain.ErrFlowDefinitionPurposeMismatch().Code
	codeFlowDefinitionInvalid         = domain.ErrFlowDefinitionInvalid(nil, nil).Code
	codeFlowDefinitionRevisionTaken   = domain.ErrFlowDefinitionRevisionConflict().Code
	codeMissingFlowDefinitionID       = domain.ErrMissingFlowDefinitionID().Code
	codeMissingProjectID              = domain.ErrMissingProjectID().Code
	codeFlowDefinitionDenied          = domain.ErrFlowDefinitionPermissionDenied().Code
)

func flowDefinitionErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case codeFlowDefinitionNotFound:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case codeFlowDefinitionPurposeMismatch,
		codeMissingFlowDefinitionID,
		codeMissingProjectID:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case codeFlowDefinitionInvalid:
		return errorResponseWithDetails(err, http.StatusBadRequest)
	case codeFlowDefinitionRevisionTaken:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case codeFlowDefinitionDenied:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	default:
		return internalErrorResponse(err)
	}
}

func errorResponseWithDetails(err domain.Error, statusCode int) *api.ErrorDetailsStatusCode {
	errResp := errorResponseWithStatusCode(statusCode, err)
	if err.Details == nil {
		return errResp
	}
	if details, ok := err.Details.(string); ok {
		b, marshalErr := json.Marshal(details)
		if marshalErr == nil {
			errResp.Response.Details = api.OptErrorDetailsDetails{
				Value: api.ErrorDetailsDetails{
					"details": b,
				},
				Set: true,
			}
		}
	}
	return errResp
}

func parseURI(s string) (url.URL, error) {
	u, err := url.Parse(s)
	if err != nil {
		return url.URL{}, err
	}
	return *u, nil
}
