package api

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/ogen-go/ogen/ogenerrors"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// CellPerson is who a request to the control plane signs in, for the hop
// that forwards it to a cell: a person's bearer (an access token
// or a personal access token, with its scopes as a ceiling) or their session
// cookie. A bearer wins over a cookie, as in the API. Anything that is not a
// person answers ok=false and the control plane serves the request itself;
// a failure to decide is an error, never a "no".
func (s SecurityHandler) CellPerson(r *http.Request) (cell.Person, bool, error) {
	ctx := r.Context()
	if authz := r.Header.Get("Authorization"); authz != "" {
		// A request with any Authorization is judged by it alone, never by a
		// cookie beside it: the control plane let it skip the origin test.
		bearer, ok := strings.CutPrefix(authz, "Bearer ")
		if !ok {
			return cell.Person{}, false, nil
		}
		authed, err := s.HandleOAuth2(ctx, "", api.OAuth2{Token: strings.TrimSpace(bearer)})
		if err != nil {
			return cell.Person{}, false, cellPersonBearerFailure(err)
		}
		sc, ok := GetScopeContext(authed)
		if !ok || sc.PrincipalType != domain.AuthzPrincipalTypeUser || sc.PrincipalID == "" || sc.ProjectID == "" {
			return cell.Person{}, false, nil
		}
		return cell.Person{User: sc.PrincipalID, Home: sc.ProjectID, Ceiling: sc.Ceiling, Limited: sc.Limited}, true, nil
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return cell.Person{}, false, nil
	}
	// A state-changing request with the cookie carries the CSRF token, as
	// the API asks of it (ADR 053 §5); the control plane checked the origin.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(CSRFHeader)), []byte(CSRFToken(c.Value))) != 1 {
			return cell.Person{}, false, nil
		}
	}
	token, err := s.tokenService.IntrospectToken(ctx, c.Value)
	if err != nil {
		if isRejectedToken(err) {
			// The session is gone: sign in again (401), not "forbidden".
			return cell.Person{}, false, cell.ErrUnauthenticated
		}
		return cell.Person{}, false, introspectionFailure(err)
	}
	if domain.ValidateSessionToken(token) != nil || token.UserID == "" || token.ProjectID == "" {
		return cell.Person{}, false, nil
	}
	return cell.Person{User: token.UserID, Home: token.ProjectID}, true, nil
}

// cellPersonBearerFailure is what a bearer the API refused means for a
// request the control plane would forward, by the rule the API answers the
// same refusal with (errorHandler): a good credential refused for what it
// may do (a missing scope, a failed CSRF check) is no person to forward, so
// 403; a bearer that is not one the API takes here is the same; every other
// refusal is a missing, expired or revoked credential, so the caller signs in
// again (401) instead of being told it is forbidden. A server fault is the
// server's (5xx).
func cellPersonBearerFailure(err error) error {
	if errors.Is(err, ogenerrors.ErrSkipServerSecurity) {
		return nil
	}
	if errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied) {
		return cell.ErrUnauthenticated
	}
	e, ok := errors.AsType[domain.Error](err)
	if !ok || domain.IsServerFault(e) {
		return err
	}
	if e.Code == scopeInsufficientCode || e.Code == csrfInvalidCode {
		return nil
	}
	return cell.ErrUnauthenticated
}
