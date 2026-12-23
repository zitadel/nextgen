package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/service"
)

// WithSignInService wires the sign-in an application's own server makes. A
// handler without it answers the operations as not implemented.
func (h *Handler) WithSignInService(s service.SignInService) *Handler {
	h.signInService = s
	return h
}

// CreateSignIn starts a sign-in from a login the application draws itself.
func (h Handler) CreateSignIn(ctx context.Context, req *api.CreateSignInRequest, params api.CreateSignInParams) (api.CreateSignInRes, error) {
	ctx, origin, err := h.beginAppSignIn(ctx, params.ProjectID, req.Origin, req.Client, false)
	if err != nil {
		return nil, err
	}
	result, err := h.signInService.Start(ctx, service.SignInInput{
		ProjectID: string(params.ProjectID),
		Origin:    origin,
		Can:       signInCan(req.Can),
		Proof:     service.SignInProof{Identifier: req.Identifier.Or(""), Password: req.Password.Or("")},
	})
	if err != nil {
		return nil, err
	}
	return h.signInToAPI(ctx, string(params.ProjectID), origin, result)
}

// VerifySignIn takes the next step of a sign-in in progress.
func (h Handler) VerifySignIn(ctx context.Context, req *api.VerifySignInRequest, params api.VerifySignInParams) (api.VerifySignInRes, error) {
	ctx, origin, err := h.beginAppSignIn(ctx, params.ProjectID, req.Origin, req.Client, true)
	if err != nil {
		return nil, err
	}
	redirect, err := signInRedirect(req.Redirect, origin)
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
	result, err := h.signInService.Verify(ctx, string(params.AttemptID), service.SignInInput{
		ProjectID:  string(params.ProjectID),
		Origin:     origin,
		Proof:      proof,
		Redirect:   redirect,
		Attributes: attributes,
	})
	if err != nil {
		return nil, userAttributesRequestInvalid(err)
	}
	return h.signInToAPI(ctx, string(params.ProjectID), origin, result)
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

// CreateSignUp creates an account from a sign-up page the application draws
// itself and signs its owner in.
func (h Handler) CreateSignUp(ctx context.Context, req *api.CreateSignUpRequest, params api.CreateSignUpParams) (api.CreateSignUpRes, error) {
	ctx, origin, err := h.beginAppSignIn(ctx, params.ProjectID, req.Origin, req.Client, req.AttemptID.Set)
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
		ProjectID:  string(params.ProjectID),
		Origin:     origin,
		Can:        signInCan(req.Can),
		Schema:     req.Schema.Or(""),
		AttemptID:  string(req.AttemptID.Or("")),
		Attributes: attributes,
		Password:   req.Password.Or(""),
		Captcha:    req.Captcha.Or(""),
		ClientIP:   req.Client.Value.IP.Or(""),
	})
	if err != nil {
		return nil, userAttributesRequestInvalid(err)
	}
	return h.signInToAPI(ctx, string(params.ProjectID), origin, result)
}

// beginAppSignIn holds the call to the secret's project and the login page's
// origin to the project's, and names the visitor, not the application's server,
// as the client of the request's event. It puts the release that serves the
// origin on the context, except for a sign-in that continues: the service puts
// the one there that it started on.
func (h Handler) beginAppSignIn(ctx context.Context, projectID api.ProjectID, rawOrigin api.AppOrigin, client api.OptSignInClient, continues bool) (context.Context, string, error) {
	scopeCtx, ok := GetScopeContext(ctx)
	if !ok {
		return ctx, "", domain.ErrAuthUnauthorized(nil)
	}
	if err := holdSecretToPathProject(scopeCtx, projectID); err != nil {
		return ctx, "", err
	}
	if h.signInService == nil {
		return ctx, "", domain.ErrNotImplemented()
	}
	origin, err := domain.NormalizeOrigin(string(rawOrigin))
	if err != nil {
		return ctx, "", err
	}
	audit.BindClient(ctx, client.Value.IP.Or(""), client.Value.UserAgent.Or(""), origin)
	if !continues {
		ctx, err = h.resolveRuntime(ctx, string(projectID), origin)
		return ctx, origin, err
	}
	project, err := h.admitOrigin(ctx, string(projectID), origin)
	if err != nil {
		return ctx, "", err
	}
	if project != nil {
		ctx = withResolvedProject(ctx, project)
	}
	return ctx, origin, nil
}

func (h Handler) signInToAPI(ctx context.Context, projectID, origin string, result *service.SignInResult) (*api.SignInResponse, error) {
	out := &api.SignInResponse{
		AttemptID: api.AttemptID(result.ID),
		State:     api.SignInResponseStateInProgress,
		Actions:   make([]api.SignInAction, len(result.Actions)),
		ExpiresAt: result.ExpiresAt,
	}
	for i, action := range result.Actions {
		shown, err := signInActionToAPI(origin, action)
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
	if result.Session == nil {
		return out, nil
	}
	encrypter, err := h.keyService.GetProjectCrypter(ctx, projectID, domain.EncryptionKeyPurposeToken)
	if err != nil {
		return nil, err
	}
	token, err := result.Session.Token(encrypter)
	if err != nil {
		return nil, err
	}
	out.State = api.SignInResponseStateDone
	out.Session = api.NewOptSessionResponse(*sessionToAPI(result.Session))
	out.SessionToken = api.NewOptString(token)
	return out, nil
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
		connection := api.SignInConnection{Slug: action.Connection.ID, Name: action.Connection.Name}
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
	return out, nil
}

func signInFieldToAPI(field domain.FlowField) api.SignInField {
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
	// The same rules as on a flow's field, under the names of this answer.
	if rules := toFlowFieldValidation(field.Validation); rules != nil {
		validation := api.SignInFieldValidation{MinLength: rules.MinLength, MaxLength: rules.MaxLength, Enum: rules.Enum, Const: rules.Const}
		if rules.Format.Set {
			validation.Format = api.NewOptSignInFieldValidationFormat(api.SignInFieldValidationFormat(rules.Format.Value))
		}
		out.Validation = api.NewOptSignInFieldValidation(validation)
	}
	return out
}

func signInErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrSignInRefused(nil).Code,
		domain.ErrSignInMethodNotAllowed().Code,
		domain.ErrSignInActionNotSupported(nil).Code,
		domain.ErrSignInProviderCancelled().Code,
		domain.ErrSignInProviderFailed(nil).Code,
		domain.ErrSignInNoAccount(nil).Code,
		domain.ErrSignInProviderDataRejected().Code,
		domain.ErrSignUpClosed().Code,
		domain.ErrSignUpCaptchaRefused(nil).Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrSignUpCaptchaNotConfigured().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
