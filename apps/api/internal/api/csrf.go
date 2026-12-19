package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

// CSRFHeader carries the session-bound CSRF token on cookie-authenticated
// management writes (ADR 053 §5).
const CSRFHeader = "X-Zitadel-CSRF"

// csrfOriginGuard rejects unsafe cross-origin browser requests: it reads the
// browser-set Sec-Fetch-Site header, falling back to comparing Origin with
// Host. Requests carrying neither are non-browser clients and pass; those
// still need the token where one is required. WithCSRFRequest hands it the
// effective host (see effectiveHostRequest), not the raw one.
var csrfOriginGuard = http.NewCrossOriginProtection()

// csrfTokenExemptOperations are the state-changing requests the session
// cookie may authenticate without the X-Zitadel-CSRF token; every other one
// needs it (ADR 053 §5), so an operation that starts accepting the cookie is
// protected without being listed. These still get the origin check. The POST
// query operations, search and invitation lookup are reads. Sign-out
// (revokeMySession) needs the token like every other write: the session
// widgets read it through the app's SDK proxy, which forwards only the app's
// own cookie (ADR 073). Lookup is CSRF-on-writes only (ADR 086).
var csrfTokenExemptOperations = map[api.OperationName]bool{
	api.QueryUsersOperation:           true,
	api.QueryTeamsOperation:           true,
	api.QueryRoleAssignmentsOperation: true,
	api.QueryIdpsOperation:            true,
	api.QueryApplicationsOperation:    true,
	api.LookupInvitationOperation:     true,
	api.SearchOperation:               true,
	api.SearchProjectOperation:        true,
}

type csrfRequestKey struct{}

// csrfRequest is what the security handler needs from the HTTP request, which
// ogen does not hand it.
type csrfRequest struct {
	unsafe bool
	// read is a GET or HEAD: a cell may serve it with a stale answer of the
	// platform while the platform is down (ADR 103 §6).
	read      bool
	originErr error
	token     string
}

// WithCSRFRequest records the request's method, cross-origin verdict and
// CSRF header for HandleSessionCookie. It rejects nothing itself: whether a
// check applies depends on the operation and on the credential that
// authenticated it, which only the security handler knows.
func WithCSRFRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := csrfRequest{token: r.Header.Get(CSRFHeader), read: r.Method == http.MethodGet || r.Method == http.MethodHead}
		if !httputil.IsSafeMethod(r.Method) {
			req.unsafe = true
			req.originErr = csrfOriginGuard.Check(effectiveHostRequest(r))
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), csrfRequestKey{}, req)))
	})
}

// effectiveHostRequest returns r with Host set to the effective host that
// WithRequestHostMiddleware resolved (X-Forwarded-Host before Host), which is
// what the rest of the server treats as this request's own. The origin guard's
// fallback compares Origin with Host, so behind a proxy that rewrites Host
// (nginx's default) a client sending its real Origin would otherwise be
// refused. The fallback only runs without Sec-Fetch-Site, which every browser
// sends, and a cross-site browser request cannot set X-Forwarded-Host without
// a CORS preflight, so this widens nothing a forged request can reach. It
// reads the claimed host even when the server cannot vouch for it: a caller
// that chooses its own X-Forwarded-Host could as well choose its Origin.
func effectiveHostRequest(r *http.Request) *http.Request {
	origin, _, ok := claimedOriginFromContext(r.Context())
	if !ok {
		return r
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.Host == r.Host {
		return r
	}
	shallow := *r
	shallow.Host = u.Host
	return &shallow
}

// readOnlyRequest reports whether the request WithCSRFRequest recorded is a
// GET or HEAD. A request it did not record is taken for a write.
func readOnlyRequest(ctx context.Context) bool {
	req, ok := ctx.Value(csrfRequestKey{}).(csrfRequest)
	return ok && req.read
}

// CSRFRequestRecorded reports whether WithCSRFRequest ran for the request
// ctx belongs to. The server's wiring test uses it to pin that the middleware
// sits in front of the API, since checkSessionCSRF refuses every
// cookie-authenticated request without it.
func CSRFRequestRecorded(ctx context.Context) bool {
	_, ok := ctx.Value(csrfRequestKey{}).(csrfRequest)
	return ok
}

// CSRFToken derives the CSRF token for a session cookie value: an HMAC-SHA256
// keyed by the cookie over a fixed label. Only a holder of the HttpOnly
// cookie can compute or learn it — from GET /sessions/me/csrf, which a cross-site
// page cannot read — so it binds the header to the session without
// server-side state or keys.
func CSRFToken(sessionCookie string) string {
	mac := hmac.New(sha256.New, []byte(sessionCookie))
	mac.Write([]byte("zitadel-csrf-v1"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// checkSessionCSRF enforces ADR 053 §5 on a request the session cookie
// authenticates. Safe methods always pass; unsafe ones must be same-origin,
// and, unless exempt, must also carry the session's token.
//
// A request that did not pass through WithCSRFRequest is refused: without the
// recorded method and origin the check cannot tell a safe request from a
// forged one, and passing it would turn a wiring mistake into an open door.
func checkSessionCSRF(ctx context.Context, operationName api.OperationName, sessionCookie string) error {
	req, ok := ctx.Value(csrfRequestKey{}).(csrfRequest)
	if !ok {
		return domain.ErrInternal(errors.New("WithCSRFRequest is not wired")).
			WithMessage("CSRF request state missing")
	}
	if !req.unsafe {
		return nil
	}
	if req.originErr != nil {
		return domain.ErrAuthCSRFInvalid()
	}
	if csrfTokenExemptOperations[operationName] {
		return nil
	}
	want := CSRFToken(sessionCookie)
	if subtle.ConstantTimeCompare([]byte(req.token), []byte(want)) != 1 {
		return domain.ErrAuthCSRFInvalid()
	}
	return nil
}
