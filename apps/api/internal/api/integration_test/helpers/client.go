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

	// Project fills the {project_id} of a path the call left empty, as an
	// SDK fills it with the project its secret belongs to.
	Project string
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
}

// NewApiClient is a client for the API on the server at origin, under its
// path prefix (ADR 077).
func NewApiClient(
	origin string,
) (*ApiClient, error) {
	securitySource := &FakeSecuritySource{}
	// NewClient, not New: New refuses a path with an empty ID before it is
	// sent, and browserTransport fills an empty {project_id} from SetProject.
	c, err := api.NewClient(api.BaseURL(origin), securitySource,
		//egress:allow integration-test client talking to the server under test
		api.WithClient(&http.Client{Transport: browserTransport{source: securitySource}}))
	if err != nil {
		return nil, err
	}
	return &ApiClient{
		Client:         c,
		securitySource: securitySource,
	}, nil
}

func (c *ApiClient) SetToken(token string) {
	c.securitySource.Token = token
}

// SetProject names the project a call that leaves {project_id} empty goes to.
func (c *ApiClient) SetProject(projectID string) {
	c.securitySource.Project = projectID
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

// browserTransport sends what a browser adds to a request. The session's
// X-Zitadel-CSRF token on unsafe requests, as the Console does (ADR 053 §5),
// so session tests exercise the same contract as the browser; only when the
// request actually carries the session cookie, as a Bearer caller needs no
// token. And the flow cookie a context of WithFlowCookie carries.
type browserTransport struct {
	source *FakeSecuritySource
}

func (c browserTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if c.source.Project != "" && strings.Contains(req.URL.Path, "/projects//") {
		req = req.Clone(req.Context())
		req.URL.Path = strings.Replace(req.URL.Path, "/projects//", "/projects/"+c.source.Project+"/", 1)
		if req.URL.RawPath != "" {
			req.URL.RawPath = strings.Replace(req.URL.RawPath, "/projects//", "/projects/"+c.source.Project+"/", 1)
		}
	}
	// A call for the platform goes to its /platform path, as the console
	// and the CLI send it: the platform is not a project path.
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
	client.SetProject(project.ID)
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
	client.SetProject(project.ID)
}

func (h *Harness) SetPreviewSecretOnApiClient(t testing.TB, client *ApiClient, project *domain.Project) {
	t.Helper()

	token := project.PreviewToken()
	secret, err := h.EnsureTokenService(t).GenerateJWE(t.Context(), token)
	require.NoError(t, err)

	client.SetToken(secret)
	client.SetProject(project.ID)
}
