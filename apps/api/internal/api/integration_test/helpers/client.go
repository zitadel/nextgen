//go:build postgres_integration || sqlite_integration

package helpers

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/require"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

type FakeSecuritySource struct {
	Token  string
	Scopes []string

	SessionToken string
	// OmitCSRF stops the client sending X-Zitadel-CSRF with the session
	// cookie, for tests of the server refusing a write without it.
	OmitCSRF bool
	// SameOrigin sends what a browser adds on a page of the server's own host.
	SameOrigin bool
}

func (f FakeSecuritySource) OAuth2(ctx context.Context, operationName api.OperationName) (api.OAuth2, error) {
	// Skip empty oauth2 only when a session cookie is set; both empty still
	// sends Bearer so oauth2-only 401 tests reach the server.
	if f.Token == "" && f.SessionToken != "" {
		return api.OAuth2{}, ogenerrors.ErrSkipClientSecurity
	}
	return api.OAuth2{
		Token:  f.Token,
		Scopes: f.Scopes,
	}, nil
}

// SessionCookie provides the session cookie. With an empty
// SessionToken the scheme is skipped and the generated client fails fast with
// "security requirement is not satisfied" instead of sending the request —
// to exercise the server's missing-credential path, send a raw HTTP request
// (see TestGetMyUser/missing_session_cookie).
func (f FakeSecuritySource) SessionCookie(ctx context.Context, operationName api.OperationName) (api.SessionCookie, error) {
	if f.SessionToken == "" {
		return api.SessionCookie{}, ogenerrors.ErrSkipClientSecurity
	}
	return api.SessionCookie{
		APIKey: f.SessionToken,
	}, nil
}

var _ api.SecuritySource = (*FakeSecuritySource)(nil)

type ApiClient struct {
	*api.Client
	securitySource *FakeSecuritySource
	// project is the project whose secret the client sends, for a helper
	// that calls on whatever project its client is bound to.
	project api.ProjectID
}

// ProjectID is the project whose secret the client sends: the path a helper
// names when it calls on its client's own project. It fails the test when the
// client holds no project's secret, since every project operation names its
// project in the path.
func (c *ApiClient) ProjectID(t testing.TB) api.ProjectID {
	t.Helper()
	require.NotEmpty(t, c.project, "the client holds no project's secret, so name the project")
	return c.project
}

// NewApiClient is a client for the API on the server at origin, under its
// path prefix (ADR 077).
func NewApiClient(
	origin string,
) (*ApiClient, error) {
	securitySource := &FakeSecuritySource{}
	// The platform project's operations go to /platform (platformPaths).
	c, err := api.New(origin, securitySource,
		//egress:allow integration-test client talking to the server under test
		api.WithClient(platformPaths(&http.Client{Transport: browserTransport{source: securitySource}})))
	if err != nil {
		return nil, err
	}
	return &ApiClient{
		Client:         c,
		securitySource: securitySource,
	}, nil
}

// SetProjectToken sends token, the secret of project, and names project in
// the paths of the operations a helper calls on its client's own project.
func (c *ApiClient) SetProjectToken(project api.ProjectID, token string) {
	c.project = project
	c.SetToken(token)
}

func (c *ApiClient) SetToken(token string) {
	c.securitySource.Token = token
}
func (c *ApiClient) Token() string {
	return c.securitySource.Token
}
func (c *ApiClient) SetScopes(scopes []string) {
	c.securitySource.Scopes = scopes
}
func (c *ApiClient) SetSessionToken(token string) {
	c.securitySource.SessionToken = token
}

// SetOmitCSRF makes session-cookie writes go out without X-Zitadel-CSRF.
func (c *ApiClient) SetOmitCSRF(omit bool) {
	c.securitySource.OmitCSRF = omit
}

// SetSameOrigin makes requests go out as from a page on the server's own
// host, whatever Origin a call names, as when that host is a custom domain.
func (c *ApiClient) SetSameOrigin(sameOrigin bool) {
	c.securitySource.SameOrigin = sameOrigin
}

// browserTransport sends what a browser adds to a request. The session's
// X-Zitadel-CSRF token on unsafe requests, as the Console does (ADR 053 §5),
// so session tests exercise the same contract as the browser; only when the
// request actually carries the session cookie, as a Bearer caller needs no
// token. And the flow cookie a context of WithFlowCookie carries.
type browserTransport struct {
	source *FakeSecuritySource
}

func (c browserTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// A call for a harness's platform project goes to its /platform path, as
	// the console and the CLI send it: the platform is not a project path.
	if use, ok := PlatformPath(req.URL.EscapedPath()); ok {
		req = req.Clone(req.Context())
		req.URL.Path, req.URL.RawPath = use, ""
		if unescaped, err := url.PathUnescape(use); err == nil && unescaped != use {
			req.URL.Path, req.URL.RawPath = unescaped, use
		}
	}
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
	default:
		if cookie, err := req.Cookie("__Host-zitadel_session"); err == nil && !c.source.OmitCSRF &&
			req.Header.Get(internalapi.CSRFHeader) == "" {
			req = req.Clone(req.Context())
			req.Header.Set(internalapi.CSRFHeader, internalapi.CSRFToken(cookie.Value))
		}
	}
	if c.source.SameOrigin {
		req = req.Clone(req.Context())
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if sealed, ok := req.Context().Value(flowCookieKey{}).(string); ok {
		req = req.Clone(req.Context())
		req.AddCookie(&http.Cookie{Name: internalapi.FlowCookieName(flowIDInPath(req.URL.Path)), Value: sealed})
	}
	//egress:allow integration-test client talking to the server under test
	return http.DefaultTransport.RoundTrip(req)
}

type flowCookieKey struct{}

// WithFlowCookie makes the generated client send sealed as the cookie of the
// flow its request names in the path, as a browser sends the cookie the
// server set for that flow. The cookie is named after the flow, so no
// parameter of the client carries it.
func WithFlowCookie(ctx context.Context, sealed string) context.Context {
	return context.WithValue(ctx, flowCookieKey{}, sealed)
}

// flowIDInPath is the {flow_id} of a path under /flows/{flow_id}.
func flowIDInPath(path string) string {
	_, rest, _ := strings.Cut(path, "/flows/")
	flowID, _, _ := strings.Cut(rest, "/")
	return flowID
}

// ProjectSecret mints the project's bearer, for tests that send a raw request
// instead of going through the generated client.
func (h *Harness) ProjectSecret(t testing.TB, project *domain.Project) string {
	t.Helper()

	secret, err := h.EnsureTokenService(t).GenerateJWE(t.Context(), project.Token())
	require.NoError(t, err)

	return secret
}

func (h *Harness) SetProjectSecretOnApiClient(t testing.TB, client *ApiClient, project *domain.Project) {
	t.Helper()

	client.SetToken(h.ProjectSecret(t, project))
	client.project = api.ProjectID(project.ID)
}

// SetScopedTokenOnApiClient mints a bearer with exactly the given scopes.
// Production only mints project and preview secrets, so this is the only way
// for a test to hold a finer scope like session.read until ADR 036's
// credential planes mint such tokens for real.
func (h *Harness) SetScopedTokenOnApiClient(t testing.TB, client *ApiClient, project *domain.Project, scopes ...string) {
	t.Helper()

	tok := project.Token()
	tok.Scope = scopes
	secret, err := h.EnsureTokenService(t).GenerateJWE(t.Context(), tok)
	require.NoError(t, err)

	client.SetToken(secret)
	client.project = api.ProjectID(project.ID)
}

func (h *Harness) SetPreviewSecretOnApiClient(t testing.TB, client *ApiClient, project *domain.Project) {
	t.Helper()

	token := project.PreviewToken()
	secret, err := h.EnsureTokenService(t).GenerateJWE(t.Context(), token)
	require.NoError(t, err)

	client.SetToken(secret)
	client.project = api.ProjectID(project.ID)
}
