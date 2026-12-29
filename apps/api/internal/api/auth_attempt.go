package api

import (
	"context"
	"encoding/base64"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CreateAuthAttempt takes a project secret, which the security handler holds
// to the path's project. The path is checked here too, so the attempt can never
// land in another project than the URL names.
func (h Handler) CreateAuthAttempt(ctx context.Context, req *api.CreateAuthAttemptRequest, params api.CreateAuthAttemptParams) (api.CreateAuthAttemptRes, error) {
	scopeCtx, ok := GetScopeContext(ctx)
	if !ok {
		return nil, domain.ErrAuthUnauthorized(nil)
	}
	if err := holdSecretToPathProject(scopeCtx, params.ProjectID); err != nil {
		return nil, err
	}

	// The caller may send the console's Origin. The attempt follows the newest
	// primary deployment, not that host, and keeps the seal for later checks.
	ctx, err := h.resolvePrimaryRuntime(ctx, scopeCtx.ProjectID)
	if err != nil {
		return nil, err
	}
	input := service.CreateAuthAttemptInput{
		ProjectID: scopeCtx.ProjectID,
	}
	sessionID, err := h.provenSessionID(ctx, input.ProjectID,
		string(req.GetSessionID().Or("")), string(req.GetSessionToken().Or("")),
		domain.ErrAuthAttemptInvalidRequest)
	if err != nil {
		return nil, err
	}
	input.SessionID = sessionID
	// TODO: handle challenge nonce in the future

	attempt, err := h.authAttemptService.Create(ctx, input)
	if err != nil {
		return nil, err
	}
	// An attempt for a session starts with the checks of that session.
	if err := h.authAttemptService.CheckRequirements(ctx, attempt, false); err != nil {
		return nil, err
	}
	methods, err := h.authAttemptService.ListCompletingMethods(ctx, attempt)
	if err != nil {
		return nil, err
	}
	return authAttemptToAPI(attempt, methods), nil
}

func (h Handler) GetAuthAttempt(ctx context.Context, params api.GetAuthAttemptParams) (api.GetAuthAttemptRes, error) {
	scopeCtx, _ := GetScopeContext(ctx)
	if err := holdSecretToPathProject(scopeCtx, params.ProjectID); err != nil {
		return nil, err
	}
	attempt, err := h.visibleAuthAttempt(ctx, scopeCtx.ProjectID, string(params.AttemptID))
	if err != nil {
		return nil, err
	}
	if err := h.authAttemptService.CheckRequirements(ctx, attempt, false); err != nil {
		return nil, err
	}
	methods, err := h.authAttemptService.ListCompletingMethods(ctx, attempt)
	if err != nil {
		return nil, err
	}
	return authAttemptToAPI(attempt, methods), nil
}

// visibleAuthAttempt reads an attempt the attempt API may act on.
func (h Handler) visibleAuthAttempt(ctx context.Context, projectID, attemptID string) (*domain.AuthAttempt, error) {
	attempt, err := h.authAttemptService.GetByID(ctx, projectID, attemptID)
	if err != nil {
		return nil, err
	}
	if attempt.Internal || attempt.SignIn != nil {
		// The attempt of a server-orchestrated ceremony or of a sign-in call is
		// a state carrier, not an attempt-surface resource: it stays invisible
		// here. The sign-in calls hold it to its browser and hand it off
		// themselves (ADR 104 §2).
		return nil, domain.ErrAuthAttemptNotFound()
	}
	return attempt, nil
}

func (h Handler) CreateAuthAttemptChallenge(ctx context.Context, req *api.IssueChallengeRequest, params api.CreateAuthAttemptChallengeParams) (api.CreateAuthAttemptChallengeRes, error) {
	scopeCtx, _ := GetScopeContext(ctx)
	if err := holdSecretToPathProject(scopeCtx, params.ProjectID); err != nil {
		return nil, err
	}

	challenge, err := challengeRequestToChallenge(req)
	if err != nil {
		return nil, err
	}
	if _, err := h.visibleAuthAttempt(ctx, scopeCtx.ProjectID, string(params.AttemptID)); err != nil {
		return nil, err
	}

	attempt, err := h.authAttemptService.IssueChallenge(ctx, service.IssueChallengeInput{
		ProjectID: scopeCtx.ProjectID,
		AttemptID: string(params.AttemptID),
		Challenge: challenge,
	})
	if err != nil {
		return nil, err
	}

	check, ok := attempt.ChallengeByType(challenge.ChallengeCheckType())
	if !ok {
		return nil, domain.ErrInternal(nil).WithMessage("challenge not found after issue")
	}
	return challengeToAPI(check), nil
}

func (h Handler) VerifyAuthAttemptChallenge(ctx context.Context, req *api.VerifyChallengeRequest, params api.VerifyAuthAttemptChallengeParams) (api.VerifyAuthAttemptChallengeRes, error) {
	scopeCtx, _ := GetScopeContext(ctx)
	if err := holdSecretToPathProject(scopeCtx, params.ProjectID); err != nil {
		return nil, err
	}

	proof, err := verifyRequestToProof(req)
	if err != nil {
		return nil, err
	}
	if _, err := h.visibleAuthAttempt(ctx, scopeCtx.ProjectID, string(params.AttemptID)); err != nil {
		return nil, err
	}
	attempt, err := h.authAttemptService.VerifyProof(ctx, service.VerifyProofInput{
		ProjectID:   scopeCtx.ProjectID,
		AttemptID:   string(params.AttemptID),
		ChallengeID: string(params.ChallengeID),
		Proof:       proof,
	})
	if err != nil {
		return nil, err
	}
	if err := h.authAttemptService.CheckRequirements(ctx, attempt, false); err != nil {
		return nil, err
	}
	methods, err := h.authAttemptService.ListCompletingMethods(ctx, attempt)
	if err != nil {
		return nil, err
	}
	return authAttemptToAPI(attempt, methods), nil
}

func (h Handler) CreateAuthAttemptHandoff(ctx context.Context, params api.CreateAuthAttemptHandoffParams) (api.CreateAuthAttemptHandoffRes, error) {
	scopeCtx, _ := GetScopeContext(ctx)
	if err := holdSecretToPathProject(scopeCtx, params.ProjectID); err != nil {
		return nil, err
	}
	input := service.HandoffInput{
		ProjectID: scopeCtx.ProjectID,
		AttemptID: string(params.AttemptID),
	}
	if key, ok := params.IdempotencyKey.Get(); ok {
		input.IdempotencyKey = new(key)
	}
	if _, err := h.visibleAuthAttempt(ctx, input.ProjectID, input.AttemptID); err != nil {
		return nil, err
	}
	attempt, err := h.authAttemptService.Handoff(ctx, input)
	if err != nil {
		return nil, err
	}
	return &api.HandoffResponse{
		HandoffToken: attempt.HandoffToken.Plain(),
		ExpiresAt:    attempt.HandoffToken.ExpiresAt(attempt.HandedOffAt),
	}, nil
}

// challengeRequestToChallenge maps the API oneOf challenge to the service Challenge discriminated union.
func challengeRequestToChallenge(req *api.IssueChallengeRequest) (service.Challenge, error) {
	checkType, err := challengeMethodToCheckType(req.GetMethod())
	if err != nil {
		return nil, err
	}
	switch checkType {
	case domain.AuthCheckTypeUser:
		return service.UserChallenge{}, nil
	case domain.AuthCheckTypePassword:
		return service.PasswordChallenge{}, err
	case domain.AuthCheckTypePasskey:
		opts, ok := req.GetPasskeyOptions().Get()
		if !ok {
			return nil, domain.ErrAuthAttemptInvalidRequest().WithMessage("passkey options missing")
		}
		userVerification, _ := opts.GetUserVerification().Get()
		return service.PasskeyChallenge{
			UserVerification: string(userVerification),
			RPID:             opts.GetRpID().Value,
			RPOrigins:        opts.GetRpOrigins(),
		}, nil
	default:
		return nil, domain.ErrAuthAttemptInvalidRequest()
	}
}

// verifyRequestToProof maps the API oneOf proof to the service Proof discriminated union.
func verifyRequestToProof(req *api.VerifyChallengeRequest) (service.Proof, error) {
	switch req.GetOneOf().Type {
	case api.IdentifierProofVerifyChallengeRequestSum:
		p := req.GetOneOf().IdentifierProof
		// No attribute name: the direct API resolves the login name against the
		// project's designated identifiers rather than a property the caller
		// picks (ADR 058 §5).
		return service.UserProof{
			LoginName: p.GetLoginName(),
		}, nil
	case api.PasswordProofVerifyChallengeRequestSum:
		p := req.GetOneOf().PasswordProof
		return service.PasswordProof{
			Password: p.GetPassword(),
		}, nil
	case api.PasskeyProofVerifyChallengeRequestSum:
		p := req.GetOneOf().PasskeyProof
		pk := p.GetPasskey()
		raw, err := pk.GetAssertion().MarshalJSON()
		if err != nil {
			return nil, domain.ErrAuthAttemptInvalidProof()
		}
		return service.PasskeyProof{
			AssertionResponse: raw,
		}, nil
	default:
		return nil, domain.ErrAuthAttemptInvalidRequest()
	}
}

var methodChecks = map[api.ChallengeMethod]domain.AuthCheckType{
	api.ChallengeMethodIdentifier: domain.AuthCheckTypeUser,
	api.ChallengeMethodPassword:   domain.AuthCheckTypePassword,
	api.ChallengeMethodPasskey:    domain.AuthCheckTypePasskey,
}

func challengeMethodToCheckType(method api.ChallengeMethod) (domain.AuthCheckType, error) {
	check, ok := methodChecks[method]
	if !ok {
		return domain.AuthCheckTypeUnspecified, domain.ErrAuthAttemptInvalidRequest()
	}
	return check, nil
}

func challengeToAPI(challenge domain.AuthChallenge) *api.ChallengeResponse {
	return &api.ChallengeResponse{
		ChallengeID: api.ChallengeID(challenge.GetID()),
		Method:      checkTypeToChallengeMethod(challenge.Type()),
		State:       api.ChallengeResponseStatePending,
		CreatedAt:   challenge.GetLastChallengedAt(),
		ExpiresAt:   api.OptNilDateTime{},
		Payload:     challengePayloadToAPI(challenge),
	}
}

func challengePayloadToAPI(check domain.AuthChallenge) api.OptChallengeResponsePayload {
	switch challenge := check.(type) {
	case *domain.AuthChallengePasskey:
		return api.NewOptChallengeResponsePayload(api.ChallengeResponsePayload{
			Type: api.PasskeyChallengePayloadChallengeResponsePayload,
			PasskeyChallengePayload: api.PasskeyChallengePayload{
				PublicKey: api.PasskeyChallengePayloadPublicKey{
					Challenge:          challenge.Challenge,
					AllowedCredentials: allowedCredentialsToAPI(challenge.AllowedCredentialIDs),
					UserVerification:   userVerificationToAPI(challenge.UserVerification),
					RpID: api.OptString{
						Value: challenge.RPID,
						Set:   true,
					},
				},
			},
		})
	case *domain.AuthChallengePasskeyRegistration:
		// A pending enrollment renders in the passkey payload shape with the
		// fields both ceremonies share (challenge, rp id). The full creation
		// options are not modeled here: the payload union discriminates by
		// method and `passkey` is taken by the assertion shape: the sign-in
		// calls and the management begin endpoint carry the real options.
		return api.NewOptChallengeResponsePayload(api.ChallengeResponsePayload{
			Type: api.PasskeyChallengePayloadChallengeResponsePayload,
			PasskeyChallengePayload: api.PasskeyChallengePayload{
				PublicKey: api.PasskeyChallengePayloadPublicKey{
					Challenge: challenge.Challenge,
					RpID: api.OptString{
						Value: challenge.RPID,
						Set:   true,
					},
				},
			},
		})
	}
	return api.OptChallengeResponsePayload{}
}

// allowedCredentialsToAPI maps the challenge's allowed credential IDs into the WebAuthn
// allowCredentials list the browser needs for an identified login. The IDs are base64url
// encoded, matching the encoding the browser expects for PublicKeyCredentialDescriptor.id.
// A discoverable (usernameless) login has no allowed credentials and yields nil.
func allowedCredentialsToAPI(ids [][]byte) []api.PasskeyChallengePayloadPublicKeyAllowedCredentialsItem {
	if len(ids) == 0 {
		return nil
	}
	out := make([]api.PasskeyChallengePayloadPublicKeyAllowedCredentialsItem, 0, len(ids))
	for _, id := range ids {
		out = append(out, api.PasskeyChallengePayloadPublicKeyAllowedCredentialsItem{
			ID:   base64.RawURLEncoding.EncodeToString(id),
			Type: api.PasskeyChallengePayloadPublicKeyAllowedCredentialsItemTypePublicKey,
		})
	}
	return out
}

// userVerificationToAPI maps the challenge's WebAuthn user verification requirement into the
// response. An empty requirement (none set when issuing) yields an unset optional.
func userVerificationToAPI(uv string) api.OptPasskeyChallengePayloadPublicKeyUserVerification {
	if uv == "" {
		return api.OptPasskeyChallengePayloadPublicKeyUserVerification{}
	}
	return api.OptPasskeyChallengePayloadPublicKeyUserVerification{
		Value: api.PasskeyChallengePayloadPublicKeyUserVerification(uv),
		Set:   true,
	}
}

// authAttemptToAPI renders the attempt with completingMethods as its
// required_factors, which only an attempt in progress lists: one that expired
// after the methods were listed lists none.
func authAttemptToAPI(attempt *domain.AuthAttempt, completingMethods []domain.AuthCheckType) *api.AuthAttemptResponse {
	factors, challenges := checksToAPI(attempt.Checks)
	state := authAttemptStateToAPI(attempt)
	if state != api.AuthAttemptResponseStateInProgress {
		completingMethods = nil
	}
	resp := &api.AuthAttemptResponse{
		AttemptID:        api.AttemptID(attempt.ID),
		ProjectID:        api.ProjectID(attempt.ProjectID),
		State:            state,
		UserID:           api.OptNilUserID{},
		RequiredFactors:  requiredFactorsToAPI(completingMethods),
		CompletedFactors: factors,
		Challenges:       challenges,
		CreatedAt:        attempt.CreatedAt,
	}
	if attempt.SessionID != nil {
		resp.SessionID = api.NewOptNilSessionID(api.SessionID(*attempt.SessionID))
	}
	if !attempt.ExpiresAt().IsZero() {
		resp.ExpiresAt = api.NewOptDateTime(attempt.ExpiresAt())
	}
	return resp
}

func authAttemptStateToAPI(attempt *domain.AuthAttempt) api.AuthAttemptResponseState {
	if attempt.IsExpired() {
		return api.AuthAttemptResponseStateExpired
	}
	if attempt.IsCompleted() {
		return api.AuthAttemptResponseStateCompleted
	}
	return api.AuthAttemptResponseStateInProgress
}

func authAttemptErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrAuthAttemptNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrAuthAttemptInvalidRequest().Code,
		domain.ErrAuthAttemptInvalidProof().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrAuthAttemptInvalidState().Code,
		domain.ErrAuthAttemptAlreadyCompleted().Code,
		domain.ErrAuthAttemptNotCompleted().Code,
		domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code,
		domain.ErrAuthAttemptStaleChallenge().Code,
		domain.ErrAuthAttemptAlreadyHandedOff().Code,
		domain.ErrAuthAttemptProofRejected(nil).Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

// holdSecretToPathProject refuses a runtime call whose path names another
// project than the calling secret's. The security handler already refuses it
// (auth.project_mismatch); this keeps the handler from acting on its own
// project for a URL that names another.
func holdSecretToPathProject(scopeCtx ScopeContext, pathProject api.ProjectID) error {
	if string(pathProject) != scopeCtx.ProjectID {
		return domain.ErrProjectMismatch()
	}
	return nil
}
