package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-faster/jx"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto/pow"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/service"
)

// WithSignInService wires the sign-in of a login page. A handler without it
// answers the operations as not implemented.
func (h *Handler) WithSignInService(s service.SignInService) *Handler {
	h.signInService = s
	return h
}

// CreateSignIn starts a sign-in from a login page.
func (h Handler) CreateSignIn(ctx context.Context, req *api.CreateSignInRequest, params api.CreateSignInParams) (api.CreateSignInRes, error) {
	ctx, page, err := h.signInPage(ctx, params.ProjectID, "", params.Origin, signInFromServer{
		origin: req.Origin, client: req.Client, binding: req.AuthRequestBinding, session: req.SessionToken,
	})
	if err != nil {
		return nil, err
	}
	in := service.SignInInput{
		ProjectID:   string(params.ProjectID),
		SignInPage:  page,
		Can:         signInCan(req.Can),
		AuthRequest: signInAuthRequest(ctx, page, req.AuthRequestID, req.AuthRequestBinding),
		Proof:       service.SignInProof{Identifier: req.Identifier.Or(""), Password: req.Password.Or("")},
	}
	token, continues := req.SessionToken.Get()
	if page.InBrowser {
		// Its session answers an application as it is. To continue it, the page
		// has to ask: a person who opens a login page wants to sign in.
		if continues = req.ContinueSession.Or(false); continues || in.AuthRequest != nil {
			token = BrowserSessionCookie(ctx)
		}
	} else if req.ContinueSession.Set {
		return nil, domain.ErrRequestInvalid().WithMessage("continue_session is for a browser; with the project secret, send session_token")
	}
	if seconds, ok := req.MaxAge.Get(); ok {
		if in.AuthRequest != nil || !continues {
			return nil, domain.ErrRequestInvalid().WithMessage("max_age is for a session that continues, and an auth_request_id carries its own")
		}
		in.MaxAge = new(time.Duration(seconds) * time.Second)
	}
	// A dead session answers no application, but the person can still sign in.
	// Continuing one is what the page asked for, so that fails.
	if in.Session, err = h.signInSession(ctx, in.ProjectID, token, continues && in.AuthRequest == nil); err != nil {
		return nil, err
	}
	result, err := h.signInService.Start(ctx, in)
	if err != nil {
		return nil, err
	}
	return h.signInToAPI(ctx, in.ProjectID, page, signInStarts, result)
}

// VerifySignIn takes the next step of a sign-in in progress.
func (h Handler) VerifySignIn(ctx context.Context, req *api.VerifySignInRequest, params api.VerifySignInParams) (api.VerifySignInRes, error) {
	ctx, page, err := h.signInPage(ctx, params.ProjectID, params.AttemptID, params.Origin, signInFromServer{origin: req.Origin, client: req.Client})
	if err != nil {
		return nil, err
	}
	redirect, err := signInRedirect(req.Redirect, page.Origin)
	if err != nil {
		return nil, err
	}
	var attributes map[string]any
	if entered, ok := req.Attributes.Get(); ok {
		converted, err := convertUsingJson[map[string]any](entered)
		if err != nil {
			return nil, err
		}
		attributes = *converted
	}
	proof := service.SignInProof{Identifier: req.Identifier.Or(""), Password: req.Password.Or("")}
	if passkey, ok := req.Passkey.Get(); ok {
		if proof.Passkey, err = json.Marshal(passkey); err != nil {
			return nil, domain.ErrRequestInvalid().WithParent(err)
		}
	}
	in := service.SignInInput{
		ProjectID:  string(params.ProjectID),
		SignInPage: page,
		Proof:      proof,
		Redirect:   redirect,
		Attributes: attributes,
		Consent:    signInConsent(req.Consent),
		Skip:       req.Skip.Or(false),
	}
	result, err := h.signInService.Verify(ctx, string(params.AttemptID), in)
	if err != nil {
		return nil, userAttributesRequestInvalid(err)
	}
	if !in.AsksOnly() {
		return h.signInToAPI(ctx, in.ProjectID, page, signInGoesOn, result)
	}
	if page.InBrowser {
		// The page was loaded again and looks as the release that serves it now
		// says. The rules stay the ones the sign-in started with.
		if ctx, err = h.resolveRuntime(ctx, in.ProjectID, page.Origin); err != nil {
			return nil, err
		}
	}
	return h.signInToAPI(ctx, in.ProjectID, page, signInResumes, result)
}

// signInAuthRequest is the application's request the page was opened for. The
// cookie shows that it was sent to this browser.
func signInAuthRequest(ctx context.Context, page service.SignInPage, id, binding api.OptString) *service.SignInAuthRequest {
	if !id.Set {
		return nil
	}
	if page.InBrowser {
		binding.Value = authRequestBinding(ctx, id.Value)
	}
	return &service.SignInAuthRequest{ID: id.Value, Binding: binding.Value}
}

func signInConsent(req api.OptVerifySignInRequestConsent) *service.SignInConsent {
	consent, ok := req.Get()
	if !ok {
		return nil
	}
	return &service.SignInConsent{Accept: consent.Decision == api.VerifySignInRequestConsentDecisionAccept, Scopes: consent.Scopes}
}

// signInSession is the session of the project that raw is the token of, nil
// without one. A token that proves none is an error only when the session is
// required.
func (h Handler) signInSession(ctx context.Context, projectID, raw string, required bool) (*service.BrowserSession, error) {
	if raw == "" && !required {
		return nil, nil
	}
	token, err := h.tokenService.IntrospectToken(ctx, raw)
	if err != nil && !isRejectedToken(err) {
		return nil, introspectionFailure(err)
	}
	if err != nil || domain.ValidateSessionToken(token) != nil || token.ProjectID != projectID || token.UserID == "" {
		if required {
			return nil, domain.ErrRequestInvalid().WithMessage("there is no live session to continue")
		}
		return nil, nil
	}
	audit.BindPublicRequest(ctx, projectID, *token.SessionID)
	return &service.BrowserSession{ID: *token.SessionID, UserID: token.UserID}, nil
}

// signInCan is what the login page has a screen for, nil when it did not say.
func signInCan(can api.SignInCan) []domain.SignInActionType {
	if can == nil {
		return nil
	}
	actions := make([]domain.SignInActionType, len(can))
	for i, action := range can {
		actions[i] = domain.SignInActionType(action)
	}
	return actions
}

// signInRedirect checks where the person comes back to: a page on the origin
// the sign-in runs on, so nobody can be sent elsewhere with it.
func signInRedirect(req api.OptVerifySignInRequestRedirect, origin string) (*service.SignInRedirect, error) {
	redirect, ok := req.Get()
	if !ok {
		return nil, nil
	}
	returnTo, err := httputil.ParseRedirectTarget(redirect.ReturnTo)
	if err != nil {
		return nil, domain.ErrRequestInvalid().WithMessage(fmt.Sprintf("return_to %q is %v", redirect.ReturnTo, err))
	}
	if !strings.EqualFold(returnTo.Scheme+"://"+returnTo.Host, origin) {
		return nil, domain.ErrRequestInvalid().WithMessage(fmt.Sprintf("return_to %q is not on the origin %q", redirect.ReturnTo, origin))
	}
	return &service.SignInRedirect{
		Connection:  redirect.Connection,
		RedirectURI: origin + IDPCallbackPath(redirect.Connection),
		ReturnTo:    returnTo.String(),
	}, nil
}

// CreateSignUp creates an account from a sign-up page and signs its owner in.
func (h Handler) CreateSignUp(ctx context.Context, req *api.CreateSignUpRequest, params api.CreateSignUpParams) (api.CreateSignUpRes, error) {
	attemptID := req.AttemptID.Or("")
	ctx, page, err := h.signInPage(ctx, params.ProjectID, attemptID, params.Origin, signInFromServer{
		origin: req.Origin, client: req.Client, binding: req.AuthRequestBinding,
	})
	if err != nil {
		return nil, err
	}
	var attributes map[string]any
	if entered, ok := req.Attributes.Get(); ok {
		converted, err := convertUsingJson[map[string]any](entered)
		if err != nil {
			return nil, err
		}
		attributes = *converted
	}
	result, err := h.signInService.SignUp(ctx, service.SignUpInput{
		ProjectID:   string(params.ProjectID),
		SignInPage:  page,
		Can:         signInCan(req.Can),
		AuthRequest: signInAuthRequest(ctx, page, req.AuthRequestID, req.AuthRequestBinding),
		Schema:      req.Schema.Or(""),
		AttemptID:   string(attemptID),
		Attributes:  attributes,
		Password:    req.Password.Or(""),
		Captcha:     req.Captcha.Or(""),
	})
	if err != nil {
		return nil, userAttributesRequestInvalid(err)
	}
	stage := signInGoesOn
	if attemptID == "" {
		stage = signInStarts
	}
	return h.signInToAPI(ctx, string(params.ProjectID), page, stage, result)
}

// signInFromServer is what only an application's server says in the body. Of a
// browser, its headers and cookies say it (ADR 104 §1).
type signInFromServer struct {
	origin           api.OptAppOrigin
	client           api.OptSignInClient
	binding, session api.OptString
}

// signInPage is the login page a call is about. The project secret makes the
// caller the application's server; a call without a credential comes from the
// page itself, in the visitor's browser. The page has to run on one of the
// project's origins either way.
//
// A new sign-in has no attemptID, and the release that serves the origin goes
// on the context. For one that continues, the service puts the one there that it
// started on.
func (h Handler) signInPage(ctx context.Context, projectID api.ProjectID, attemptID api.AttemptID, header api.OptString, said signInFromServer) (context.Context, service.SignInPage, error) {
	page, err := signInCaller(ctx, projectID, header.Or(""), said)
	if err != nil {
		return ctx, page, err
	}
	if h.signInService == nil {
		return ctx, page, domain.ErrNotImplemented()
	}
	if attemptID == "" {
		if ctx, err = h.resolveRuntime(ctx, string(projectID), page.Origin); err != nil {
			return ctx, page, err
		}
	} else {
		project, err := h.admitOrigin(ctx, string(projectID), page.Origin)
		if err != nil {
			return ctx, page, err
		}
		if project != nil {
			ctx = withResolvedProject(ctx, project)
		}
	}
	if !page.InBrowser {
		return ctx, page, nil
	}
	audit.BindPublicRequest(ctx, string(projectID), "")
	if attemptID != "" {
		return ctx, page, h.holdBrowserToSignIn(ctx, string(projectID), string(attemptID), cookieSecure(page.Origin))
	}
	return ctx, page, nil
}

// signInCaller tells the two callers apart and answers where the page runs and
// what device the visitor holds. The origin is not checked yet.
func signInCaller(ctx context.Context, projectID api.ProjectID, header string, said signInFromServer) (service.SignInPage, error) {
	if scopeCtx, ok := GetScopeContext(ctx); ok {
		if err := holdSecretToPathProject(scopeCtx, projectID); err != nil {
			return service.SignInPage{}, err
		}
		if !said.origin.Set {
			return service.SignInPage{}, domain.ErrRequestInvalid().WithMessage("origin is required with the project secret: the origin your login page runs on")
		}
		origin, err := domain.NormalizeOrigin(string(said.origin.Value))
		if err != nil {
			return service.SignInPage{}, err
		}
		page := service.SignInPage{Origin: origin}
		ip, userAgent := said.client.Value.IP.Or(""), said.client.Value.UserAgent.Or("")
		// The events name the visitor, not the application's server.
		audit.BindClient(ctx, ip, userAgent, origin)
		if ip != "" || userAgent != "" {
			page.UserAgent = &domain.UserAgent{IP: ip}
		}
		if userAgent != "" {
			page.UserAgent.Info = map[string]any{"user_agent": userAgent}
		}
		return page, nil
	}
	if said != (signInFromServer{}) {
		return service.SignInPage{}, domain.ErrRequestInvalid().
			WithMessage("origin, client, auth_request_binding and session_token need the project secret; a browser leaves them out")
	}
	if header == "" {
		return service.SignInPage{}, domain.ErrAuthUnauthorized(nil).
			WithMessage("Send the project secret, or call from the login page in the browser, which sends its Origin.")
	}
	origin, err := domain.NormalizeOrigin(header)
	if err != nil {
		return service.SignInPage{}, domain.ErrProjectOriginNotAllowed(map[string]string{"origin": header})
	}
	page := service.SignInPage{Origin: origin, InBrowser: true}
	page.UserAgent, _ = middleware.UserAgentFromContext(ctx)
	return page, nil
}

// signInStage is what a call means to the page that made it.
type signInStage int

const (
	// signInStarts is the first call of a sign-in.
	signInStarts signInStage = iota
	// signInResumes is a page that was loaded again, or that the person came
	// back to from a provider. It shows nothing yet.
	signInResumes
	// signInGoesOn is a page the person did something on.
	signInGoesOn
)

// signInToAPI is the answer to the page or to the server behind it.
func (h Handler) signInToAPI(ctx context.Context, projectID string, page service.SignInPage, stage signInStage, result *service.SignInResult) (*api.SignInResponseHeaders, error) {
	answer := &api.SignInResponseHeaders{CacheControl: api.NewOptString(sessionStateCacheControl)}
	out := &answer.Response
	*out = api.SignInResponse{
		State:   api.SignInResponseStateInProgress,
		Actions: make([]api.SignInAction, len(result.Actions)),
	}
	if result.Done() {
		out.State = api.SignInResponseStateDone
	}
	if result.ID != "" {
		out.AttemptID = api.NewOptAttemptID(api.AttemptID(result.ID))
		out.ExpiresAt = api.NewOptDateTime(result.ExpiresAt)
	}
	if result.RedirectTo != "" {
		out.RedirectTo = api.NewOptString(result.RedirectTo)
	}
	if client := result.RequestedBy; client != nil {
		out.RequestedBy = api.NewOptSignInRequester(signInRequesterToAPI(*client))
	}
	if start := result.StartWith; start != (service.SignInStart{}) {
		out.StartWith.Set = true
		if start.SignUp {
			out.StartWith.Value.SignUp = api.NewOptBool(true)
		}
		if start.Connection != "" {
			out.StartWith.Value.Connection = api.NewOptString(start.Connection)
		}
	}
	if result.Reason != "" {
		out.Reason = api.NewOptSignInResponseReason(api.SignInResponseReason(result.Reason))
	}
	if result.SignUpOpen != nil {
		out.SignUpOpen = api.NewOptBool(*result.SignUpOpen)
	}
	for i, action := range result.Actions {
		shown, err := signInActionToAPI(page.Origin, action)
		if err != nil {
			return nil, err
		}
		out.Actions[i] = shown
	}
	for _, field := range result.Fields {
		out.Fields = append(out.Fields, signInFieldToAPI(field))
	}
	if captcha := result.Captcha; captcha != nil {
		shown := api.SignInResponseCaptcha{Provider: api.SignInResponseCaptchaProvider(captcha.Provider)}
		if captcha.Challenge != nil {
			shown.Challenge = api.NewOptPowChallenge(powChallengeToAPI(captcha.Challenge))
		}
		out.Captcha = api.NewOptSignInResponseCaptcha(shown)
	}
	if page.InBrowser {
		return answer, h.answerBrowser(ctx, projectID, page, stage, result, answer)
	}
	if result.Session == nil {
		return answer, nil
	}
	encrypter, err := h.keyService.GetProjectCrypter(ctx, projectID, domain.EncryptionKeyPurposeToken)
	if err != nil {
		return nil, err
	}
	token, err := result.Session.Token(encrypter)
	if err != nil {
		return nil, err
	}
	out.Session = api.NewOptSessionResponse(*sessionToAPI(result.Session))
	out.SessionToken = api.NewOptString(token)
	return answer, nil
}

// answerBrowser adds what only the login page itself gets: its cookies, what its
// server exchanges for the session, and how the page looks.
func (h Handler) answerBrowser(ctx context.Context, projectID string, page service.SignInPage, stage signInStage, result *service.SignInResult, answer *api.SignInResponseHeaders) error {
	secure := cookieSecure(page.Origin)
	switch {
	case !result.Done() && stage == signInStarts:
		started, err := h.startSignInCookies(ctx, projectID, result.ID, secure)
		if err != nil {
			return err
		}
		answer.SetCookie = started
	case result.Done() && stage != signInStarts:
		answer.SetCookie = []string{signInCookie(signInCookiePrefix(secure)+result.ID, "", secure)}
	}
	if !result.Done() && stage != signInGoesOn {
		answer.Response.Branding = api.NewOptBranding(h.resolveBranding(ctx, projectID))
	}
	for i := range answer.Response.Actions {
		if cookie, ok := answer.Response.Actions[i].SetCookie.Get(); ok {
			answer.SetCookie = append(answer.SetCookie, cookie)
			answer.Response.Actions[i].SetCookie.Reset()
		}
	}
	if handoff := result.Handoff; handoff != nil {
		answer.Response.HandoffToken = api.NewOptString(handoff.Token)
		answer.Response.HandoffTokenExpiresAt = api.NewOptDateTime(handoff.ExpiresAt)
	}
	return nil
}

func signInActionToAPI(origin string, action service.SignInAction) (api.SignInAction, error) {
	out := api.SignInAction{Type: api.SignInActionType(action.Type)}
	if len(action.Options) > 0 {
		out.Options.Set = true
		if err := json.Unmarshal(action.Options, &out.Options.Value); err != nil {
			return out, domain.ErrInternal(err).WithMessage("failed to read the passkey options")
		}
	}
	if action.Identifier != nil {
		out.Identifier = api.NewOptSignInField(signInFieldToAPI(*action.Identifier))
	}
	if length := action.PasswordLength; length != nil {
		out.PasswordLength = api.NewOptSignInActionPasswordLength(api.SignInActionPasswordLength{Min: length.Min, Max: length.Max})
	}
	if action.Connection != nil {
		connection := api.SignInConnection{Slug: action.Connection.Slug, Name: action.Connection.Name}
		if action.Connection.Template != "" {
			connection.Template = api.NewOptString(action.Connection.Template)
		}
		out.Connection = api.NewOptSignInConnection(connection)
	}
	if action.URL != "" {
		out.URL = api.NewOptString(action.URL)
		// The cookie goes to a browser on the login page's origin, whatever
		// connection this call came over.
		out.SetCookie = api.NewOptString(ssoBindingCookie(action.BindingNonce, cookieSecure(origin)))
	}
	if consent := action.Consent; consent != nil {
		if consent.Resource != "" {
			out.Resource = api.NewOptString(consent.Resource)
		}
		for _, scope := range consent.Scopes {
			shown := api.SignInScope{Name: scope.Name, Access: api.SignInScopeAccess(scope.Access), Selected: scope.Selected}
			if scope.Group != "" {
				shown.Group = api.NewOptString(scope.Group)
			}
			out.Scopes = append(out.Scopes, shown)
		}
	}
	return out, nil
}

func signInRequesterToAPI(client service.RequestingClient) api.SignInRequester {
	out := api.SignInRequester{
		ClientID:     client.ID,
		Name:         client.Name,
		RedirectHost: client.RedirectHost,
		FirstParty:   client.FirstParty,
	}
	if client.ApplicationID != "" {
		out.ApplicationID = api.NewOptString(client.ApplicationID)
	}
	if client.DocumentHost != "" {
		out.DocumentHost = api.NewOptString(client.DocumentHost)
	}
	if client.Loopback {
		out.Loopback = api.NewOptBool(true)
	}
	return out
}

func signInFieldToAPI(field domain.SignInField) api.SignInField {
	out := api.SignInField{Name: field.Name, Type: api.SignInFieldType(field.Type), Required: field.Required}
	if field.Autocomplete != "" {
		out.Autocomplete = api.NewOptString(field.Autocomplete)
	}
	if field.Value != nil {
		out.Value = api.NewOptString(*field.Value)
	}
	if field.ReadOnly {
		out.ReadOnly = api.NewOptBool(true)
	}
	if rules := signInFieldValidationToAPI(field.Validation); rules != nil {
		out.Validation = api.NewOptSignInFieldValidation(*rules)
	}
	return out
}

// signInFieldFormats are the formats the answer can name. A user schema can
// hold one that is not among them, which the page then does not check.
var signInFieldFormats = map[string]api.SignInFieldValidationFormat{
	"email":     api.SignInFieldValidationFormatEmail,
	"date-time": api.SignInFieldValidationFormatDateTime,
	"uuid":      api.SignInFieldValidationFormatUUID,
	"uri":       api.SignInFieldValidationFormatURI,
}

// signInFieldValidationToAPI is nil when no rule is left to say.
func signInFieldValidationToAPI(v *domain.SignInFieldValidation) *api.SignInFieldValidation {
	if v == nil {
		return nil
	}
	out := api.SignInFieldValidation{}
	if format, ok := signInFieldFormats[v.Format]; ok {
		out.Format = api.NewOptSignInFieldValidationFormat(format)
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

func powChallengeToAPI(c *pow.PublicChallenge) api.PowChallenge {
	return api.PowChallenge{Protocol: c.Protocol, ChallengeID: c.ChallengeID, ProfileID: c.ProfileID, Salt: c.Salt, Nonce: c.Nonce, KeyPrefix: c.KeyPrefix, ExpiresAt: c.ExpiresAt}
}

func signInErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrSignInRefused(nil).Code,
		domain.ErrSignInMethodNotAllowed().Code,
		domain.ErrSignInActionNotSupported(nil).Code,
		domain.ErrSignInProviderCancelled().Code,
		domain.ErrSignInProviderFailed(nil).Code,
		domain.ErrSignInProviderAccountMismatch().Code,
		domain.ErrSignInNoAccount(nil).Code,
		domain.ErrSignInProviderDataRejected().Code,
		domain.ErrSignUpClosed().Code,
		domain.ErrSignUpCaptchaRefused(nil).Code,
		domain.ErrSignUpProofInvalid().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrSignInRequestInvalid().Code,
		domain.ErrSignInConsentScopesInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrSignUpRateLimited().Code:
		return errorResponseWithStatusCode(http.StatusTooManyRequests, err)
	case domain.ErrSignUpCaptchaNotConfigured().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
