package api

import (
	"context"
	"encoding/json"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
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
	ctx, origin, err := h.beginAppSignIn(ctx, params.ProjectID, req.Origin, req.Client)
	if err != nil {
		return nil, err
	}
	result, err := h.signInService.Start(ctx, service.SignInInput{
		ProjectID: string(params.ProjectID),
		Origin:    origin,
		Proof:     service.SignInProof{Identifier: req.Identifier.Or(""), Password: req.Password.Or("")},
	})
	if err != nil {
		return nil, err
	}
	return h.signInToAPI(ctx, string(params.ProjectID), result)
}

// VerifySignIn applies the next proof to a sign-in in progress.
func (h Handler) VerifySignIn(ctx context.Context, req *api.VerifySignInRequest, params api.VerifySignInParams) (api.VerifySignInRes, error) {
	ctx, origin, err := h.beginAppSignIn(ctx, params.ProjectID, req.Origin, req.Client)
	if err != nil {
		return nil, err
	}
	proof := service.SignInProof{Identifier: req.Identifier.Or(""), Password: req.Password.Or("")}
	if passkey, ok := req.Passkey.Get(); ok {
		if proof.Passkey, err = json.Marshal(passkey); err != nil {
			return nil, domain.ErrRequestInvalid().WithParent(err)
		}
	}
	result, err := h.signInService.Verify(ctx, string(params.AttemptID), service.SignInInput{
		ProjectID: string(params.ProjectID),
		Origin:    origin,
		Proof:     proof,
	})
	if err != nil {
		return nil, err
	}
	return h.signInToAPI(ctx, string(params.ProjectID), result)
}

// CreateSignUp creates an account from a sign-up page the application draws
// itself and signs its owner in.
func (h Handler) CreateSignUp(ctx context.Context, req *api.CreateSignUpRequest, params api.CreateSignUpParams) (api.CreateSignUpRes, error) {
	ctx, origin, err := h.beginAppSignIn(ctx, params.ProjectID, req.Origin, req.Client)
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
	return h.signInToAPI(ctx, string(params.ProjectID), result)
}

// beginAppSignIn holds the call to the secret's project, puts the release that
// serves the login page's origin on the context, and names the visitor, not
// the application's server, as the client of the request's event.
func (h Handler) beginAppSignIn(ctx context.Context, projectID api.ProjectID, rawOrigin api.AppOrigin, client api.OptSignInClient) (context.Context, string, error) {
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
	ctx, err = h.resolveRuntime(ctx, string(projectID), origin)
	return ctx, origin, err
}

func (h Handler) signInToAPI(ctx context.Context, projectID string, result *service.SignInResult) (*api.SignInResponse, error) {
	out := &api.SignInResponse{
		AttemptID: api.AttemptID(result.ID),
		State:     api.SignInResponseStateInProgress,
		Allowed:   signInMethodsToAPI(result.Allowed),
		Missing:   signInMethodsToAPI(result.Missing),
		ExpiresAt: result.ExpiresAt,
	}
	if passkey := result.Passkey; passkey != nil {
		var options api.SignInResponsePasskeyOptions
		if err := json.Unmarshal(passkey.Options, &options); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the passkey options")
		}
		out.Passkey = api.NewOptSignInResponsePasskey(api.SignInResponsePasskey{
			Action:  api.SignInResponsePasskeyAction(passkey.Action),
			Options: options,
		})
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

func signInMethodsToAPI(methods []string) []api.SignInMethod {
	out := make([]api.SignInMethod, len(methods))
	for i, method := range methods {
		out[i] = api.SignInMethod(method)
	}
	return out
}

func signInErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrSignInRefused(nil).Code,
		domain.ErrSignInMethodNotAllowed().Code,
		domain.ErrSignUpClosed().Code,
		domain.ErrSignUpCaptchaRefused(nil).Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrSignUpCaptchaNotConfigured().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
