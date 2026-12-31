package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-faster/jx"
	"github.com/muhlemmer/gu"
	"github.com/ogen-go/ogen/ogenerrors"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/oidc/v3/pkg/op"
	"go.zitadel.com/zitadel/v5/ogenx"
)

const (
	// sessionCookieName is the session cookie's canonical name, the one the
	// sessionCookie security scheme names (ADR 083). The `__Host-` prefix makes
	// a browser refuse it from anywhere but this host over a secure response,
	// so no sibling host can plant a session cookie the server reads.
	sessionCookieName = "__Host-zitadel_session"
	// loopbackSessionCookieName is the name over plain http to a loopback host,
	// where the cookie has no Secure for Safari (see cookieSecureFromContext),
	// and so cannot carry the prefix.
	loopbackSessionCookieName = "zitadel_session"
)

// SignedIn reports whether r carries the cookie of a live session of a person
// of the project, for a page the server renders itself. An error is a failure
// to find out, never a refused session.
func SignedIn(tokens service.TokenService) func(r *http.Request, projectID string) (bool, error) {
	return func(r *http.Request, projectID string) (bool, error) {
		cookie, err := r.Cookie(sessionCookieNameFor(cookieSecure(httputil.DirectOrigin(r))))
		if err != nil || cookie.Value == "" {
			return false, nil
		}
		token, status, err := introspectSessionCookie(r.Context(), tokens, cookie.Value)
		if err != nil {
			if err = introspectionFailure(err); errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied) {
				return false, nil
			}
			return false, err
		}
		if domain.ValidateSessionToken(token) != nil || token.UserID == "" {
			return false, nil
		}
		ctx := context.WithValue(r.Context(), sessionTokenKey{}, token)
		if status != nil {
			ctx = context.WithValue(ctx, sessionTokenStatusKey{}, *status)
		}
		// Every error of this check is a refused session. A cookie without a
		// status, from before tokens were recorded, signs in again.
		_, _, checked, err := verifyMySessionFromContext(ctx, projectID)
		return checked && err == nil, nil
	}
}

// sessionCookieNameFor is the name a session cookie is set under, by whether
// it is Secure, as ssoBindingCookieName decides the SSO binding's.
func sessionCookieNameFor(secure bool) string {
	if secure {
		return sessionCookieName
	}
	return loopbackSessionCookieName
}

// CreateSession creates an anonymous session in the credential's own project.
// A project_id naming any other project is refused before anything is written:
// a project secret must not mint sessions, tokens or audit events in another
// tenant's project.
// CreateSession takes a project secret, which the security handler holds to
// the path's project; the path is checked here too.
func (h Handler) CreateSession(ctx context.Context, req *api.CreateSessionRequest, params api.CreateSessionParams) (api.CreateSessionRes, error) {
	scopeCtx, ok := GetScopeContext(ctx)
	if !ok {
		return nil, domain.ErrAuthUnauthorized(nil)
	}
	if err := holdSecretToPathProject(scopeCtx, params.ProjectID); err != nil {
		return nil, err
	}

	input := service.CreateSessionInput{
		ProjectID: scopeCtx.ProjectID,
		UserAgent: userAgentToDomain(req.UserAgent),
	}

	session, err := h.sessionService.Create(ctx, input)
	if err != nil {
		return nil, err
	}

	tokenCrypter, err := h.keyService.GetProjectCrypter(ctx, scopeCtx.ProjectID, domain.EncryptionKeyPurposeToken)
	if err != nil {
		return nil, err
	}

	return sessionWithTokenToAPI(ctx, session, tokenCrypter)
}

func (h Handler) ExchangeHandoff(ctx context.Context, req *api.ExchangeRequest, params api.ExchangeHandoffParams) (api.ExchangeHandoffRes, error) {
	scopeCtx, ok := GetScopeContext(ctx)
	if !ok {
		return nil, domain.ErrAuthUnauthorized(nil)
	}
	if err := holdSecretToPathProject(scopeCtx, params.ProjectID); err != nil {
		return nil, err
	}

	input, err := exchangeInputFromRequest(req, params)
	if err != nil {
		return nil, err
	}
	input.ProjectID = scopeCtx.ProjectID
	session, err := h.sessionService.Exchange(ctx, input)
	if err != nil {
		return nil, err
	}

	// Platform personal-team ensure (#527). The exchange is the one
	// credential-agnostic point every account passes through before any
	// authenticated call: a fresh registration exchanges its handoff token
	// immediately, so the team is normally in place before the first claim, and
	// users provisioned before this effect existed converge on their next
	// sign-in (the backfill).
	//
	// Best-effort, and that is a trade rather than an oversight. A failure here
	// must not cost the login, because a provisioning hiccup taking down
	// sign-in is far worse than the alternative it buys: the handoff is already
	// spent, so the caller keeps a valid session that briefly has no team, and
	// an immediate claim/complete answers claim.no_personal_team until the next
	// exchange retries. That 403 is the honest floor, and it clears itself.
	// Making the team a transactional postcondition of exchange would close the
	// window but couple the auth path to a provisioning write; provisioning at
	// claim instead is ruled out by ADR 046 §1, which says the claim
	// transaction only writes the grant and never creates a team or membership.
	if h.personalTeams != nil && session.UserID != nil {
		if err := h.personalTeams.EnsurePersonalTeam(ctx, session.ProjectID, *session.UserID); err != nil {
			zlog.Warn(ctx, "personal team ensure failed on session exchange",
				slog.String("project_id", session.ProjectID),
				slog.String("user_id", *session.UserID),
				slog.Any("error", err))
		}
	}

	tokenCrypter, err := h.keyService.GetProjectCrypter(ctx, string(params.ProjectID), domain.EncryptionKeyPurposeToken)
	if err != nil {
		return nil, err
	}

	return sessionWithTokenToAPI(ctx, session, tokenCrypter)
}

func exchangeInputFromRequest(req *api.ExchangeRequest, params api.ExchangeHandoffParams) (service.ExchangeInput, error) {
	input := service.ExchangeInput{
		ProjectID:    string(params.ProjectID),
		HandoffToken: req.HandoffToken,
	}
	if key, ok := params.IdempotencyKey.Get(); ok {
		input.IdempotencyKey = new(key)
	}
	if ttl, ok := req.TTL.Get(); ok {
		input.TTL = new(time.Duration(ttl))
	}
	return input, nil
}

// GetSession reads a session for whoever holds session#reader on it (ADR 094
// §3): its own user, an admin of its project, or an operator.
func (h Handler) GetSession(ctx context.Context, params api.GetSessionParams) (api.GetSessionRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.SessionID), sessionAccess, opRead)
	if err != nil {
		return nil, err
	}
	input := service.GetSessionInput{
		ProjectID:        projectID,
		SessionID:        string(params.SessionID),
		WithUserIdentity: true,
	}

	session, err := h.sessionService.Get(ctx, input)
	if err != nil {
		return nil, err
	}
	return sessionToAPI(session), nil
}

// holdSessionToProject holds the cookie's session to the project the caller
// names in project_id, on the operations that act on that session or its user
// (/sessions/me, /users/me): a session of any other project is refused with
// sess.project_mismatch. Callers run it before they look anything up, so the
// refusal does not depend on the session's state: a live session of another
// project on the same server is not one of the caller's users. The refusal
// carries no Set-Cookie, so that session keeps its cookie.
func holdSessionToProject(token *domain.Token, projectID string) error {
	if projectID != "" && token.ProjectID != projectID {
		return domain.ErrSessionProjectMismatch()
	}
	return nil
}

// mySession reads the session the request's cookie names and checks that the
// cookie is still its current token. A missing cookie and a superseded or
// expired token come back as the auth.unauthorized verdict; the session
// service's own errors, sess.not_found included, come back as they are, for
// each caller to answer in its own way. With projectID, a session of another
// project is refused before it is looked up (holdSessionToProject).
func (h Handler) mySession(ctx context.Context, projectID string, withUserIdentity bool) (*domain.Session, error) {
	sessionToken, ok := sessionTokenFromContext(ctx)
	if !ok {
		return nil, invalidSessionCredential(domain.ErrSessionTokenInvalid())
	}
	if err := holdSessionToProject(sessionToken, projectID); err != nil {
		return nil, err
	}
	if status, hasStatus := sessionTokenStatusFromContext(ctx); hasStatus {
		if !status.Exists {
			return nil, domain.ErrSessionNotFound()
		}
		if status.CurrentTokenID != sessionToken.TokenID || time.Now().After(status.ExpiresAt) {
			return nil, invalidSessionCredential(domain.ErrSessionTokenInvalid())
		}
	}
	session, err := h.sessionService.Get(ctx, service.GetSessionInput{
		ProjectID:        sessionToken.ProjectID,
		SessionID:        gu.Value(sessionToken.SessionID),
		WithUserIdentity: withUserIdentity,
	})
	if err != nil {
		return nil, err
	}
	if err := validateSessionToken(session, sessionToken); err != nil {
		return nil, invalidSessionCredential(err)
	}
	return session, nil
}

// GetMySession reads the cookie's session, held to project_id when the caller
// names one (mySession).
func (h Handler) GetMySession(ctx context.Context, params api.GetMySessionParams) (api.GetMySessionRes, error) {
	session, err := h.mySession(ctx, string(params.ProjectID), true)
	if err != nil {
		return nil, err
	}
	return &api.SessionResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     *sessionToAPI(session),
	}, nil
}

// verifyMySessionFromContext checks the session cookie against the live
// session status already joined during HandleSessionCookie when available,
// avoiding an extra GetSessionByID multi-table join on CSRF and logout calls.
// Returns checked=false when the security handler did not attach joined status
// (e.g. legacy unrevocable tokens or mocked token services).
func verifyMySessionFromContext(ctx context.Context, projectID string) (sessProjectID, sessionID string, checked bool, err error) {
	sessionToken, ok := sessionTokenFromContext(ctx)
	if !ok {
		return "", "", true, invalidSessionCredential(domain.ErrSessionTokenInvalid())
	}
	if err := holdSessionToProject(sessionToken, projectID); err != nil {
		return "", "", true, err
	}
	status, hasStatus := sessionTokenStatusFromContext(ctx)
	if !hasStatus {
		return "", "", false, nil
	}
	if !status.Exists {
		return "", "", true, domain.ErrSessionNotFound()
	}
	if status.CurrentTokenID != sessionToken.TokenID || time.Now().After(status.ExpiresAt) {
		return "", "", true, invalidSessionCredential(domain.ErrSessionTokenInvalid())
	}
	return sessionToken.ProjectID, gu.Value(sessionToken.SessionID), true, nil
}

// GetMySessionCsrfToken hands the cookie's session its CSRF token (ADR 053 §5).
// The session is held to project_id and read and checked the way GetMySession
// does, so a session of another project, or a revoked or superseded cookie,
// gets no token.
func (h Handler) GetMySessionCsrfToken(ctx context.Context, params api.GetMySessionCsrfTokenParams) (api.GetMySessionCsrfTokenRes, error) {
	cookie, hasCookie := sessionCookieFromContext(ctx)
	if !hasCookie {
		return nil, invalidSessionCredential(domain.ErrSessionTokenInvalid())
	}
	if _, _, checked, err := verifyMySessionFromContext(ctx, string(params.ProjectID)); checked {
		if err != nil {
			if errors.Is(err, domain.ErrSessionNotFound()) {
				return nil, invalidSessionCredential(err)
			}
			return nil, err
		}
	} else if _, err := h.mySession(ctx, string(params.ProjectID), false); err != nil {
		if errors.Is(err, domain.ErrSessionNotFound()) {
			return nil, invalidSessionCredential(err)
		}
		return nil, err
	}
	return &api.CsrfTokenResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     api.CsrfTokenResponse{CsrfToken: CSRFToken(cookie)},
	}, nil
}

// QuerySessions lists a project's sessions to its admins (ADR 094 §3): each
// records the IP and user agent its user signed in from, so a viewer or an
// editor is refused. A person lists their own sessions with listMySessions.
func (h Handler) QuerySessions(ctx context.Context, req *api.QuerySessionsRequest, params api.QuerySessionsParams) (api.QuerySessionsRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), sessionAccess, opAdminRead); err != nil {
		return nil, err
	}
	listed, err := h.sessionService.List(ctx, mapQuerySessionsToService(string(params.ProjectID), req))
	if err != nil {
		return nil, err
	}
	resp := sessionsToAPI(listed.Sessions)
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
}

// ListMySessions lists the sessions of the person the request is made for,
// newest first: the project's list held to their own user, in the project
// they signed in to (ADR 094 §6). The filter is the session's user_id, so no
// Check is asked, and another user's session is never in it.
func (h Handler) ListMySessions(ctx context.Context, params api.ListMySessionsParams) (api.ListMySessionsRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	listed, err := h.sessionService.List(ctx, service.ListSessionInput{
		ProjectID: self.ProjectID(),
		Limit:     int(params.Limit.Value),
		PageToken: string(params.PageToken.Value),
		Filters:   []service.Filter{{Field: sessionUserFilter, Operation: string(api.FilterOperationEquals), Value: self.UserID()}},
	})
	if err != nil {
		return nil, err
	}
	resp := sessionsToAPI(listed.Sessions)
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return &api.QuerySessionsResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     *resp,
	}, nil
}

// sessionUserFilter is the session list's filter field for the session's user.
const sessionUserFilter = string(api.SessionFilterFieldUserID)

func mapQuerySessionsToService(projectID string, req *api.QuerySessionsRequest) service.ListSessionInput {
	input := service.ListSessionInput{
		ProjectID: projectID,
		Limit:     int(req.Limit.Or(0)), // if not defined, set to default value in the service layer
		PageToken: string(req.PageToken.Or("")),
	}
	if sorting, ok := req.Sorting.Get(); ok {
		input.Sorting = sortingToService(sorting.Field, sorting.Direction)
	}
	for _, filter := range req.Filter {
		input.Filters = append(input.Filters, filterToService(filter.Field, filter.Operation, filter.Value))
	}
	return input
}

// RevokeSession ends a session for whoever holds session#revoker on it (ADR
// 094 §3): its own user, an admin of its project, or an operator.
func (h Handler) RevokeSession(ctx context.Context, params api.RevokeSessionParams) (api.RevokeSessionRes, error) {
	sessionID := string(params.SessionID)
	projectID, err := h.requireResourceAccess(ctx, sessionID, sessionAccess, opDelete)
	if err != nil {
		if errors.Is(err, errResourceGone) {
			return &api.RevokeSessionNoContent{}, nil
		}
		return nil, err
	}
	input := service.DeleteSessionInput{
		ProjectID: projectID,
		SessionID: sessionID,
	}

	err = h.sessionService.Delete(ctx, input)
	if err != nil {
		return nil, err
	}
	// The cookie is cleared only when it names the revoked session (the same
	// session RevokeMySession would sign out). A token, a secret or the cookie
	// of another session is unrelated to the revoked session, so the caller's
	// cookie stays as it is.
	return &api.RevokeSessionNoContent{SetCookie: ownSessionCookieCleared(ctx, sessionID)}, nil
}

// ownSessionCookieCleared returns the cleared session cookie when the request
// was authenticated by the session cookie and that session is revoked, and
// nothing otherwise.
func ownSessionCookieCleared(ctx context.Context, revokedSessionID string) api.OptString {
	if _, cookie := sessionCookieFromContext(ctx); !cookie {
		return api.OptString{}
	}
	token, ok := sessionTokenFromContext(ctx)
	if !ok || gu.Value(token.SessionID) != revokedSessionID {
		return api.OptString{}
	}
	return api.NewOptString(deleteSessionCookie(ctx))
}

// RevokeMySession deletes the cookie's session and clears the cookie. With
// project_id, a session of another project is neither deleted nor cleared
// (mySession): signing out of one app must not end a session the browser holds
// for another.
func (h Handler) RevokeMySession(ctx context.Context, params api.RevokeMySessionParams) (api.RevokeMySessionRes, error) {
	sessProjectID, sessionID, checked, err := verifyMySessionFromContext(ctx, string(params.ProjectID))
	if !checked {
		var session *domain.Session
		session, err = h.mySession(ctx, string(params.ProjectID), false)
		if err == nil {
			sessProjectID = session.ProjectID
			sessionID = session.ID
		}
	}
	if err != nil {
		if errors.Is(err, domain.ErrSessionNotFound()) {
			// The session is already gone; logout is idempotent. Clear the cookie
			// and return 204 rather than surfacing a 404 for an absent session.
			return &api.RevokeMySessionNoContent{SetCookie: deleteSessionCookie(ctx)}, nil
		}
		return nil, err
	}

	err = h.sessionService.Delete(ctx, service.DeleteSessionInput{
		ProjectID: sessProjectID,
		SessionID: sessionID,
	})
	if err != nil {
		return nil, err
	}
	return &api.RevokeMySessionNoContent{
		SetCookie: deleteSessionCookie(ctx),
	}, nil
}

// invalidSessionCredential normalizes a cookie that decrypted successfully but
// no longer names the current live session token (expired or rotated) to the
// same public verdict as a missing or undecryptable cookie. Self-session
// endpoints must not expose token lifecycle details, and their OpenAPI 401
// contract promises auth.unauthorized rather than the internal
// sess.token_invalid diagnostic.
func invalidSessionCredential(err error) domain.Error {
	return domain.ErrAuthUnauthorized(err).WithMessage(sessionUnauthorizedMessage)
}

func validateSessionToken(session *domain.Session, token *domain.Token) error {
	if session.TokenID != token.TokenID {
		return domain.ErrSessionTokenInvalid()
	}
	if time.Now().After(session.ExpiresAt) {
		return domain.ErrSessionTokenInvalid()
	}
	return nil
}

func userAgentToDomain(agent api.OptCreateSessionRequestUserAgent) *domain.UserAgent {
	userAgent, ok := agent.Get()
	if !ok {
		return nil
	}
	info := make(map[string]any)
	for key, value := range userAgent.AdditionalProps {
		info[key] = value.String()
	}
	return &domain.UserAgent{
		ID:   userAgent.GetFingerprint().Value,
		IP:   userAgent.GetIP().Value,
		Info: info,
	}
}

func sessionWithTokenToAPI(ctx context.Context, session *domain.Session, encrypter op.Encrypter) (*api.SessionWithTokenResponseHeaders, error) {
	token, err := session.Token(encrypter)
	if err != nil {
		return nil, err
	}
	return &api.SessionWithTokenResponseHeaders{
		SetCookie: setSessionCookie(ctx, token, session.ExpiresAt),
		Response: api.SessionWithTokenResponse{
			Session:      *sessionToAPI(session),
			SessionToken: token,
		},
	}, nil
}

func sessionToAPI(session *domain.Session) *api.SessionResponse {
	factors := make([]api.CompletedFactor, len(session.Factors))
	for i, factor := range session.Factors {
		factors[i] = factorToAPI(factor)
	}
	resp := &api.SessionResponse{
		SessionID:       api.SessionID(session.ID),
		ProjectID:       api.ProjectID(session.ProjectID),
		State:           sessionStateToAPI(session.State()),
		Factors:         factors,
		AssuranceLevels: nil,                                 // TODO: ?!
		Metadata:        api.OptNilSessionResponseMetadata{}, // TODO: ?!
		UserAgent:       userAgentToAPI(session.UserAgent),
		CreatedAt:       session.CreatedAt,
		ExpiresAt:       session.ExpiresAt,
	}
	if session.UserID != nil {
		resp.UserID = api.NewOptNilUserID(api.UserID(*session.UserID))
	}
	if session.User != nil {
		resp.User = api.NewOptUserRef(userRefToAPI(*session.User))
	}
	return resp
}

func userAgentToAPI(agent *domain.UserAgent) api.OptNilSessionResponseUserAgent {
	if agent == nil {
		return api.OptNilSessionResponseUserAgent{}
	}
	info := make(map[string]jx.Raw)
	for key, value := range agent.Info {
		switch key {
		case "fingerprint", "ip":
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			raw = []byte("null")
		}
		info[key] = jx.Raw(raw)
	}
	return api.NewOptNilSessionResponseUserAgent(api.SessionResponseUserAgent{
		Fingerprint:     api.NewOptString(agent.ID),
		IP:              api.NewOptString(agent.IP),
		AdditionalProps: info,
	})
}

func sessionStateToAPI(state domain.SessionState) api.SessionResponseState {
	switch state {
	case domain.SessionStateActive:
		return api.SessionResponseStateActive
	case domain.SessionStateExpired:
		return api.SessionResponseStateExpired
	default:
		// Building, and the zero value: no verified factor yet.
		return api.SessionResponseStateBuilding
	}
}

func sessionsToAPI(sessions []*domain.Session) *api.QuerySessionsResponse {
	response := &api.QuerySessionsResponse{
		Sessions: make([]api.SessionResponse, len(sessions)),
	}
	for i, session := range sessions {
		response.Sessions[i] = *sessionToAPI(session)
	}
	return response
}

func setSessionCookie(ctx context.Context, token string, expiresAt time.Time) string {
	maxAge := max(int(time.Until(expiresAt).Seconds()), 0)
	return sessionCookie(ctx, token, maxAge)
}

func deleteSessionCookie(ctx context.Context) string {
	return sessionCookie(ctx, "", 0)
}

func sessionCookie(ctx context.Context, token string, maxAge int) string {
	// Secure follows the request scheme so Safari can keep the cookie on
	// http://localhost (see cookieSecureFromContext), and the name with it.
	secure := cookieSecureFromContext(ctx)
	c := &http.Cookie{
		Name:     sessionCookieNameFor(secure),
		Value:    token,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
	}
	// http.Cookie treats MaxAge=0 as "omit Max-Age"; we always emit an
	// explicit max-age, and map non-positive values to delete (Max-Age=0).
	if maxAge <= 0 {
		c.MaxAge = -1
	} else {
		c.MaxAge = maxAge
	}
	return c.String()
}

func sessionErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrSessionNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrSessionExchangeConflict().Code,
		domain.ErrSessionInvalidHandoffToken().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrSessionTokenInvalid().Code:
		return errorResponseWithStatusCode(http.StatusUnauthorized, err)
	case domain.ErrSessionPermissionDenied().Code,
		domain.ErrSessionProjectMismatch().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrSessionInvalidTTL().Code:
		apiErr := &api.ErrorDetailsStatusCode{
			StatusCode: http.StatusBadRequest,
		}

		details, ok := err.Details.(domain.SessionInvalidTTLDetails)
		if !ok {
			apiErr.Response = domainErrorDetails(err)
			return apiErr
		}

		encoder := jx.GetEncoder()
		defer jx.PutEncoder(encoder)

		encoder.ObjStart()
		encoder.Field("ttl", ogenx.ISODuration(details.TTL).Encode)
		encoder.Field("max_ttl", ogenx.ISODuration(details.MaxTTL).Encode)
		encoder.ObjEnd()

		apiErr.Response = api.ErrorDetails{
			Code:    api.ErrorCode(err.Code),
			Message: err.Message,
			Details: api.OptErrorDetailsDetails{
				Set: true,
				Value: api.ErrorDetailsDetails{
					"details": jx.Raw(encoder.Bytes()),
				},
			},
		}
		return apiErr
	default:
		return internalErrorResponse(err)

	}
}
