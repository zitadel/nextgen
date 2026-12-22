package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api"
	gen "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/oidc/v3/pkg/op"
	"go.uber.org/mock/gomock"
)

// fakeFlowSvc lets handler tests exercise cookie + HTTP plumbing without
// booting a real state machine.
type fakeFlowSvc struct {
	def        *domain.FlowDefinition
	resolveErr error

	startResult  flowengine.StepResult
	startErr     error
	submitResult flowengine.StepResult
	submitErr    error
	getResult    flowengine.StepResult
	getErr       error
	admitResult  *service.AdmittedAuthRequest
	admitErr     error
	// resolveDefs answers Resolve by purpose when set, else def does.
	resolveDefs map[domain.FlowDefinitionPurpose]*domain.FlowDefinition

	gotAdmit    service.AdmitAuthRequestInput
	gotResolves []service.ResolveFlowRequest
	// resolve, when set, answers Resolve.
	resolve     func(service.ResolveFlowRequest) (*domain.FlowDefinition, error)
	gotStartReq service.StartFlowRequest
	// The session the request's events name while Start runs.
	gotStartSession *string
	gotSubmitReq    service.SubmitFlowRequest
	gotGetReq       service.GetFlowStepRequest
}

func (f *fakeFlowSvc) Resolve(_ context.Context, req service.ResolveFlowRequest) (*domain.FlowDefinition, error) {
	f.gotResolves = append(f.gotResolves, req)
	if f.resolve != nil {
		return f.resolve(req)
	}
	if f.resolveDefs != nil {
		if def, ok := f.resolveDefs[req.Purpose]; ok {
			return def, nil
		}
		return nil, domain.ErrFlowDefinitionNotFound()
	}
	return f.def, f.resolveErr
}

func (f *fakeFlowSvc) AdmitAuthRequest(_ context.Context, in service.AdmitAuthRequestInput) (*service.AdmittedAuthRequest, error) {
	f.gotAdmit = in
	return f.admitResult, f.admitErr
}

func (f *fakeFlowSvc) Start(ctx context.Context, req service.StartFlowRequest) (flowengine.StepResult, error) {
	f.gotStartReq = req
	if slot, ok := audit.ActorSlotFromContext(ctx); ok {
		f.gotStartSession = slot.SessionID
	}
	return f.startResult, f.startErr
}

func (f *fakeFlowSvc) Submit(_ context.Context, req service.SubmitFlowRequest) (flowengine.StepResult, error) {
	f.gotSubmitReq = req
	return f.submitResult, f.submitErr
}

func (f *fakeFlowSvc) GetStep(_ context.Context, req service.GetFlowStepRequest) (flowengine.StepResult, error) {
	f.gotGetReq = req
	return f.getResult, f.getErr
}

var _ service.FlowService = (*fakeFlowSvc)(nil)

// stubAuthAttempt only exists to satisfy the handler dependency; flow
// handlers never call it directly.
type stubAuthAttempt struct{}

func (stubAuthAttempt) Create(context.Context, service.CreateAuthAttemptInput) (*domain.AuthAttempt, error) {
	return nil, errors.New("stub auth attempt")
}
func (stubAuthAttempt) GetByID(context.Context, string, string) (*domain.AuthAttempt, error) {
	return nil, errors.New("stub auth attempt")
}
func (stubAuthAttempt) CheckRequirements(context.Context, *domain.AuthAttempt, bool) error {
	return errors.New("stub auth attempt")
}
func (stubAuthAttempt) ListCompletingMethods(context.Context, *domain.AuthAttempt) ([]domain.AuthCheckType, error) {
	return nil, errors.New("stub auth attempt")
}
func (stubAuthAttempt) IssueChallenge(context.Context, service.IssueChallengeInput) (*domain.AuthAttempt, error) {
	return nil, errors.New("stub auth attempt")
}
func (stubAuthAttempt) IssueSSOState(context.Context, service.IssueSSOStateInput) (*domain.SSOState, error) {
	return nil, errors.New("stub auth attempt")
}
func (stubAuthAttempt) ConsumeSSOState(context.Context, string, string, string) (*domain.SSOCallbackCheck, error) {
	return nil, errors.New("stub auth attempt")
}
func (stubAuthAttempt) SetSSOCallbackResult(context.Context, string, *domain.SSOCallbackCheck, *domain.SSOCallbackResult, domain.EventType) error {
	return errors.New("stub auth attempt")
}
func (stubAuthAttempt) VerifyProof(context.Context, service.VerifyProofInput) (*domain.AuthAttempt, error) {
	return nil, errors.New("stub auth attempt")
}
func (stubAuthAttempt) Handoff(context.Context, service.HandoffInput) (*domain.AuthAttempt, error) {
	return nil, errors.New("stub auth attempt")
}

func (stubAuthAttempt) BeginPasskeyEnrollment(context.Context, service.BeginPasskeyEnrollmentInput) (*service.BeginPasskeyEnrollmentOutput, error) {
	return nil, errors.New("stub auth attempt")
}

func (stubAuthAttempt) FinishPasskeyEnrollment(context.Context, service.FinishPasskeyEnrollmentInput) (*service.FinishPasskeyEnrollmentOutput, error) {
	return nil, errors.New("stub auth attempt")
}

var _ service.AuthAttemptService = stubAuthAttempt{}

// fixedKey is a deterministic crypter key for tests.
var fixedKey = [32]byte{
	0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
	0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
	0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17,
	0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f,
}

// fixedKeyID is a stored encryption key id in the shape the dialects mint; a
// presented flow cookie naming any other kid is refused before the key lookup.
const fixedKeyID = "enc_key_01JAAAAAAAAAAAAAAAAAAAAAAA"

type testServer struct {
	srv      *httptest.Server
	crypter  crypto.Crypter
	fake     *fakeFlowSvc
	projects *mocks.MockProjectService
	tokens   *mocks.MockTokenService
}

// newTestServer serves the handler bare. Secure on a cookie follows the
// effective request host, which only WithRequestHostMiddleware injects, so
// a test that asserts the http loopback shape passes it as middleware.
func newTestServer(t *testing.T, middleware ...func(http.Handler) http.Handler) *testServer {
	t.Helper()
	return newTestServerSealing(t, nil, middleware...)
}

// newTestServerSealing lets a test make sealing a new cookie fail with
// sealErr while opening the presented one still works.
func newTestServerSealing(t *testing.T, sealErr error, middleware ...func(http.Handler) http.Handler) *testServer {
	t.Helper()
	return newTestServerKeys(t, nil, sealErr, middleware...)
}

// newTestServerKeys lets a test make the key lookup for opening a presented
// cookie fail with openErr, and sealing a new one fail with sealErr.
func newTestServerKeys(t *testing.T, openErr, sealErr error, middleware ...func(http.Handler) http.Handler) *testServer {
	t.Helper()

	crypter := op.NewAES256GCMCrypto(fixedKey, fixedKeyID)

	mock := gomock.NewController(t)
	tokenService := mocks.NewMockTokenService(mock)
	keyService := mocks.NewMockKeyService(mock)
	if openErr != nil {
		keyService.EXPECT().GetCrypter(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, openErr).AnyTimes()
	} else {
		keyService.EXPECT().GetCrypter(gomock.Any(), gomock.Any(), gomock.Any()).Return(crypter, nil).AnyTimes()
	}
	if sealErr != nil {
		keyService.EXPECT().GetProjectCrypter(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, sealErr).AnyTimes()
	} else {
		keyService.EXPECT().GetProjectCrypter(gomock.Any(), gomock.Any(), gomock.Any()).Return(crypter, nil).AnyTimes()
	}

	fake := &fakeFlowSvc{}
	// The release service is a mock rather than nil so a test that reaches a
	// release endpoint fails on an unexpected call instead of panicking on a
	// nil interface.
	releaseService := mocks.NewMockReleaseService(mock)
	// The project service is read only when a submit carries an Origin, so
	// a test that sends one sets its expectation.
	projects := mocks.NewMockProjectService(mock)
	handler := api.NewHandler(fake, stubAuthAttempt{}, nil, projects, nil, nil, nil, nil, nil, releaseService, nil, nil, nil, nil, tokenService, keyService, nil, nil, nil, nil, "")
	oas, err := gen.NewServer(
		handler,
		api.NewSecurityHandler(tokenService),
		gen.WithErrorHandler(api.OgenErrorHandler(0)),
	)
	require.NoError(t, err)
	h := api.WithFlowCookies(api.WithBrowserSessionCookie(oas))
	for _, mw := range middleware {
		h = mw(h)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &testServer{srv: srv, crypter: crypter, fake: fake, projects: projects, tokens: tokenService}
}

// sealCookie matches what the handler emits, so tests can skip CreateFlow.
func (ts *testServer) sealCookie(t *testing.T, state *flowengine.State) string {
	t.Helper()
	payload, err := json.Marshal(state)
	require.NoError(t, err)
	value, err := ts.crypter.Encrypt(string(payload))
	require.NoError(t, err)
	return value
}

func doRequest(t *testing.T, method, url string, body any, cookieValue string) (*http.Response, []byte) {
	t.Helper()
	return doRequestWithOrigin(t, method, url, body, cookieValue, "")
}

func doRequestWithOrigin(t *testing.T, method, url string, body any, cookieValue, origin string) (*http.Response, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookieValue != "" {
		// The cookie of the flow the path names, as the server set it.
		_, rest, _ := strings.Cut(url, "/flows/")
		flowID, _, _ := strings.Cut(rest, "/")
		req.AddCookie(&http.Cookie{Name: api.FlowCookieName(flowID), Value: cookieValue})
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func TestCreateFlow_ReturnsCookieAndFlowID(t *testing.T) {
	ts := newTestServer(t)
	ts.fake.def = &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_1", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}
	ts.fake.startResult = flowengine.StepResult{
		State: &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()},
		Step:  &flowengine.Step{Name: "identify"},
	}

	resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", map[string]any{
		"purpose": "login",
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if !strings.HasPrefix(resp.Header.Get("Set-Cookie"), "_zflow_") {
		t.Errorf("expected Set-Cookie header, got %q", resp.Header.Get("Set-Cookie"))
	}
	var fr gen.FlowResponse
	if err := json.Unmarshal(body, &fr); err != nil {
		t.Fatalf("unmarshal: %v (body=%s)", err, body)
	}
	if fr.ID != "flow_1" {
		t.Errorf("id = %q, want flow_1", fr.ID)
	}
	if b, ok := fr.Branding.Get(); !ok || b.Layout.Value != gen.BrandingLayoutCentered || b.LiquidTemplate.IsSet() {
		t.Errorf("expected branding with centered layout and no liquid_template, got %+v", fr.Branding)
	}
}

// Each flow has a cookie of its own, and a browser holds at most three:
// starting a flow deletes the oldest flow cookies the request carried beyond
// that. Cookies of other names do not count.
func TestCreateFlow_ExpiresTheOldestFlowCookies(t *testing.T) {
	tests := []struct {
		name        string
		held        []string
		wantDeleted []string
	}{
		{name: "none_held"},
		{name: "under_the_limit", held: []string{"flow_a", "flow_b"}},
		{name: "at_the_limit", held: []string{"flow_a", "flow_b", "flow_c"}, wantDeleted: []string{"flow_a"}},
		{name: "over_the_limit", held: []string{"flow_a", "flow_b", "flow_c", "flow_d", "flow_e"}, wantDeleted: []string{"flow_a", "flow_b", "flow_c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			ts.fake.def = &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_1", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}
			ts.fake.startResult = flowengine.StepResult{
				State: &flowengine.State{ID: "flow_new", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()},
				Step:  &flowengine.Step{Name: "identify"},
			}
			req, err := http.NewRequest(http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", strings.NewReader(`{"purpose":"login"}`))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(&http.Cookie{Name: "_zflow", Value: "not-a-flow-cookie"})
			for _, flowID := range tt.held {
				req.AddCookie(&http.Cookie{Name: api.FlowCookieName(flowID), Value: "sealed"})
			}

			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			require.Equal(t, http.StatusCreated, resp.StatusCode)
			setCookies := resp.Header.Values("Set-Cookie")
			require.Len(t, setCookies, 1+len(tt.wantDeleted), setCookies)
			own, err := http.ParseSetCookie(setCookies[0])
			require.NoError(t, err)
			require.Equal(t, api.FlowCookieName("flow_new"), own.Name)
			require.Equal(t, 600, own.MaxAge)
			for i, flowID := range tt.wantDeleted {
				deleted, err := http.ParseSetCookie(setCookies[1+i])
				require.NoError(t, err)
				require.Equal(t, api.FlowCookieName(flowID), deleted.Name)
				require.Equal(t, -1, deleted.MaxAge, setCookies[1+i])
			}
		})
	}
}

// TestCreateFlow_StoresARedirectURIOnTheRequestOrigin proves the caller's
// redirect_uri reaches the engine as the terminal redirect when it is a page
// on the origin that sent the request, written as a URL or as a path.
func TestCreateFlow_StoresARedirectURIOnTheRequestOrigin(t *testing.T) {
	tests := []struct {
		name        string
		redirectURI string
		want        string
	}{
		{
			name:        "an absolute URL on the request origin",
			redirectURI: "https://app.test/dashboard?tab=1",
			want:        "https://app.test/dashboard?tab=1",
		},
		{
			name:        "a path, resolved against the request origin",
			redirectURI: "/dashboard",
			want:        "https://app.test/dashboard",
		},
		{
			name:        "a host in another case",
			redirectURI: "https://APP.test/dashboard",
			want:        "https://APP.test/dashboard",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			ts.fake.def = &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_1", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}
			ts.fake.startResult = flowengine.StepResult{
				State: &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()},
				Step:  &flowengine.Step{Name: "identify"},
			}

			resp, body := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", map[string]any{
				"purpose":      "login",
				"redirect_uri": tt.redirectURI,
			}, "", "https://app.test")
			require.Equal(t, http.StatusCreated, resp.StatusCode, string(body))
			require.NotNil(t, ts.fake.gotStartReq.RedirectURI)
			require.Equal(t, tt.want, *ts.fake.gotStartReq.RedirectURI)
		})
	}
}

// TestCreateFlow_RejectsARedirectURIOffTheRequestOrigin proves a createFlow
// caller cannot choose to send the browser anywhere but the origin that sent
// the request once the sign-in finishes. The parser's full corpus is covered
// on its own in internal/httputil; here it is enough to prove the handler
// wires it and adds the origin rule.
func TestCreateFlow_RejectsARedirectURIOffTheRequestOrigin(t *testing.T) {
	tests := []struct {
		name          string
		origin        string
		redirectURI   string
		authRequestID string
	}{
		{
			name:        "another site",
			origin:      "https://app.test",
			redirectURI: "https://evil.example/login",
		},
		{
			name:        "the request origin on another scheme",
			origin:      "https://app.test",
			redirectURI: "http://app.test/dashboard",
		},
		{
			name:        "a protocol-relative URL naming another host",
			origin:      "https://app.test",
			redirectURI: "//evil.example/login",
		},
		{
			// A proxy re-basing the redirect onto its own host reads
			// //evil.example as the host once the origin is stripped.
			name:        "a path starting with two slashes",
			origin:      "https://app.test",
			redirectURI: "https://app.test//evil.example/login",
		},
		{
			name:        "a backslash a browser reads as a slash",
			origin:      "https://app.test",
			redirectURI: `/\evil.example`,
		},
		{
			name:        "userinfo hiding the real host",
			origin:      "https://app.test",
			redirectURI: "https://app.test@evil.example/login",
		},
		{
			name:        "a non-http(s) scheme",
			origin:      "https://app.test",
			redirectURI: "javascript:alert(1)",
		},
		{
			name:        "a redirect_uri longer than the 2048 maxLength",
			origin:      "https://app.test",
			redirectURI: "https://app.test/" + strings.Repeat("a", 2100),
		},
		{
			// Without an Origin there is no origin to hold the target to.
			name:        "a request without an origin",
			redirectURI: "https://app.test/dashboard",
		},
		{
			// The authorization request carries the client's registered
			// redirect URI, which a caller must not replace.
			name:          "a redirect_uri sent with auth_request_id",
			origin:        "https://app.test",
			redirectURI:   "https://app.test/dashboard",
			authRequestID: "authreq_1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			ts.fake.def = &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_1", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}

			body := map[string]any{
				"purpose":      "login",
				"redirect_uri": tt.redirectURI,
			}
			if tt.authRequestID != "" {
				body["auth_request_id"] = tt.authRequestID
			}
			resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", body, "", tt.origin)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(respBody))
			require.Contains(t, string(respBody), "redirect_uri")
			require.Nil(t, ts.fake.gotStartReq.RedirectURI, "no flow is started")
			require.Empty(t, ts.fake.gotAdmit.ID, "no authorization request is read")
		})
	}
}

// The session cookie the browser holds is the session that may answer an
// authorization request (ADR 081 §8): one that proves a signed-in session of
// the project is handed to the flow, any other is no session. A flow that
// ends as it starts answers with the redirect and sets no flow cookie.
func TestCreateFlow_HandsTheBrowsersSessionToTheRequest(t *testing.T) {
	login := &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_login", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}
	sessionToken := func(projectID, userID string) *domain.Token {
		return &domain.Token{ProjectID: projectID, UserID: userID, Type: domain.TokenTypeSessionToken, SessionID: new("sess_live")}
	}
	tests := []struct {
		name        string
		cookie      string
		token       *domain.Token
		tokenErr    error
		wantSession *service.BrowserSession
	}{
		{name: "no cookie"},
		{name: "a signed-in session", cookie: "sealed", token: sessionToken("proj_1", "user_alice"), wantSession: &service.BrowserSession{ID: "sess_live", UserID: "user_alice"}},
		{name: "a session nobody signed in to", cookie: "sealed", token: sessionToken("proj_1", "")},
		{name: "another project's session", cookie: "sealed", token: sessionToken("proj_2", "user_alice")},
		{name: "a token that is no session's", cookie: "sealed", token: &domain.Token{ProjectID: "proj_1", UserID: "user_alice", Type: domain.TokenTypeOIDCAccessToken}},
		{name: "a cookie that is no token", cookie: "garbage", tokenErr: domain.ErrInvalidToken()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withCookie := func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tt.cookie != "" {
						r.AddCookie(&http.Cookie{Name: "__Host-zitadel_session", Value: tt.cookie})
					}
					next.ServeHTTP(w, r.WithContext(audit.WithActorSlot(r.Context())))
				})
			}
			ts := newTestServer(t, withCookie)
			if tt.cookie != "" {
				ts.tokens.EXPECT().IntrospectToken(gomock.Any(), tt.cookie).Return(tt.token, tt.tokenErr)
			}
			ts.fake.def = login
			ts.fake.admitResult = &service.AdmittedAuthRequest{AuthRequest: &domain.AuthRequest{ID: "authreq_1"}}
			answer := "https://client.example.test/callback?code=c&state=s&iss=i"
			redirect := domain.FlowStepCompleteRedirect
			ts.fake.startResult = flowengine.StepResult{
				State: &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_live", IssuedAt: time.Now(), RedirectURI: &answer},
				Step:  &flowengine.Step{Name: "identify", Complete: &redirect, RedirectURL: &answer},
			}

			resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", map[string]any{
				"purpose": "login", "auth_request_id": "authreq_1",
			}, "", "https://app.test")

			require.Equal(t, http.StatusCreated, resp.StatusCode, string(respBody))
			assert.Equal(t, tt.wantSession, ts.fake.gotStartReq.BrowserSession)
			if tt.wantSession == nil {
				assert.Nil(t, ts.fake.gotStartSession)
			} else if assert.NotNil(t, ts.fake.gotStartSession, "a denial of the session names it") {
				assert.Equal(t, tt.wantSession.ID, *ts.fake.gotStartSession)
			}
			assert.Empty(t, resp.Header.Values("Set-Cookie"), "nothing is left to continue")
			var fr gen.FlowResponse
			require.NoError(t, json.Unmarshal(respBody, &fr))
			assert.Equal(t, answer, fr.RedirectURI.Value.String())
			assert.False(t, fr.HandoffToken.IsSet())
		})
	}
}

// A client's idp_hint, or ChatGPT's target_flow, names the provider the
// login page starts without a click (Claude's and ChatGPT's connector
// sign-up): by the provider's id, else by its catalog template when exactly
// one provider has it. Only a flow for an authorization request carries it.
func TestCreateFlow_NamesTheProviderTheRequestAsksFor(t *testing.T) {
	login := &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_login", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}
	google := domain.FlowSSOProvider{ID: "google", Name: "Google", Template: "google"}
	claude := domain.FlowSSOProvider{ID: "acme-claude", Name: "Claude", Template: "claude"}
	tests := []struct {
		name      string
		request   *domain.AuthRequest
		providers []domain.FlowSSOProvider
		want      string
	}{
		{name: "the provider whose template the hint names", request: &domain.AuthRequest{ID: "authreq_1", IDPHint: "claude"}, providers: []domain.FlowSSOProvider{google, claude}, want: "acme-claude"},
		{name: "the provider whose id the hint names", request: &domain.AuthRequest{ID: "authreq_1", IDPHint: "acme-claude"}, providers: []domain.FlowSSOProvider{google, claude}, want: "acme-claude"},
		{name: "an id wins over another provider's template", request: &domain.AuthRequest{ID: "authreq_1", IDPHint: "google"}, providers: []domain.FlowSSOProvider{{ID: "work", Template: "google"}, google}, want: "google"},
		{name: "two providers of the template leave the choice", request: &domain.AuthRequest{ID: "authreq_1", IDPHint: "claude"}, providers: []domain.FlowSSOProvider{claude, {ID: "other-claude", Template: "claude"}}},
		{name: "a provider the step does not offer", request: &domain.AuthRequest{ID: "authreq_1", IDPHint: "chatgpt"}, providers: []domain.FlowSSOProvider{google, claude}},
		{name: "a request without a hint", request: &domain.AuthRequest{ID: "authreq_1"}, providers: []domain.FlowSSOProvider{google, claude}},
		{name: "no request", providers: []domain.FlowSSOProvider{google, claude}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			ts.fake.def = login
			if tt.request != nil {
				ts.fake.admitResult = &service.AdmittedAuthRequest{AuthRequest: tt.request}
			}
			ts.fake.startResult = flowengine.StepResult{
				State: &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()},
				Step:  &flowengine.Step{Name: "identify", SSOProviders: tt.providers},
			}
			body := map[string]any{"purpose": "login"}
			if tt.request != nil {
				body["auth_request_id"] = tt.request.ID
			}

			resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", body, "", "https://app.test")

			require.Equal(t, http.StatusCreated, resp.StatusCode, string(respBody))
			var got struct {
				Step map[string]any `json:"step"`
			}
			require.NoError(t, json.Unmarshal(respBody, &got))
			if tt.want == "" {
				assert.NotContains(t, got.Step, "sso_hint")
				return
			}
			assert.Equal(t, tt.want, got.Step["sso_hint"])
		})
	}
}

// A flow for an authorization request starts as the request asks
// (ADR 081 §8.5): prompt=create at registration when the project has one,
// and pre-filled with the request's login_hint over the page's
// hint.login_name. A request the browser does not hold starts no flow.
func TestCreateFlow_StartsAsTheAuthorizationRequestAsks(t *testing.T) {
	login := &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_login", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}
	register := &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_register", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeRegister: "signup"}}
	tests := []struct {
		name          string
		pageHint      string
		request       *domain.AuthRequest
		defs          map[domain.FlowDefinitionPurpose]*domain.FlowDefinition
		wantDef       *domain.FlowDefinition
		wantPurpose   domain.FlowDefinitionPurpose
		wantLoginHint string
	}{
		{
			name:          "the page's hint without a request",
			pageHint:      "page@example.com",
			wantDef:       login,
			wantPurpose:   domain.FlowDefinitionPurposeLogin,
			wantLoginHint: "page@example.com",
		},
		{
			name:          "the page's hint for a request without one",
			pageHint:      "page@example.com",
			request:       &domain.AuthRequest{ID: "authreq_1"},
			wantDef:       login,
			wantPurpose:   domain.FlowDefinitionPurposeLogin,
			wantLoginHint: "page@example.com",
		},
		{
			name:          "the request's hint over the page's",
			pageHint:      "page@example.com",
			request:       &domain.AuthRequest{ID: "authreq_1", LoginHint: "client@example.com"},
			wantDef:       login,
			wantPurpose:   domain.FlowDefinitionPurposeLogin,
			wantLoginHint: "client@example.com",
		},
		{
			name:        "prompt=create at registration",
			request:     &domain.AuthRequest{ID: "authreq_1", Prompt: []string{domain.AuthRequestPromptCreate}},
			defs:        map[domain.FlowDefinitionPurpose]*domain.FlowDefinition{domain.FlowDefinitionPurposeLogin: login, domain.FlowDefinitionPurposeRegister: register},
			wantDef:     register,
			wantPurpose: domain.FlowDefinitionPurposeRegister,
		},
		{
			name:        "prompt=create without a registration signs in",
			request:     &domain.AuthRequest{ID: "authreq_1", Prompt: []string{domain.AuthRequestPromptCreate}},
			defs:        map[domain.FlowDefinitionPurpose]*domain.FlowDefinition{domain.FlowDefinitionPurposeLogin: login},
			wantDef:     login,
			wantPurpose: domain.FlowDefinitionPurposeLogin,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			ts.fake.def = login
			ts.fake.resolveDefs = tt.defs
			if tt.request != nil {
				ts.fake.admitResult = &service.AdmittedAuthRequest{AuthRequest: tt.request}
			}
			ts.fake.startResult = flowengine.StepResult{
				State: &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()},
				Step:  &flowengine.Step{Name: "identify"},
			}
			body := map[string]any{"purpose": "login"}
			if tt.pageHint != "" {
				body["hint"] = map[string]any{"login_name": tt.pageHint}
			}
			if tt.request != nil {
				body["auth_request_id"] = tt.request.ID
			}

			resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", body, "", "https://app.test")

			require.Equal(t, http.StatusCreated, resp.StatusCode, string(respBody))
			if tt.request != nil {
				assert.Equal(t, service.AdmitAuthRequestInput{ProjectID: "proj_1", ID: tt.request.ID, Origin: "https://app.test"}, ts.fake.gotAdmit)
			}
			assert.Same(t, ts.fake.admitResult, ts.fake.gotStartReq.AuthRequest)
			assert.Same(t, tt.wantDef, ts.fake.gotStartReq.Definition)
			assert.Equal(t, tt.wantPurpose, ts.fake.gotStartReq.Purpose)
			assert.Equal(t, tt.wantLoginHint, ts.fake.gotStartReq.LoginHint)
		})
	}

	t.Run("a request the browser does not hold", func(t *testing.T) {
		ts := newTestServer(t)
		ts.fake.def = login
		ts.fake.admitErr = domain.ErrFlowAuthRequestInvalid()

		resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", map[string]any{
			"purpose": "login", "auth_request_id": "authreq_1",
		}, "", "https://app.test")

		require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(respBody))
		assert.Contains(t, string(respBody), domain.ErrFlowAuthRequestInvalid().Code)
		assert.Empty(t, ts.fake.gotResolves, "no definition is resolved")
		assert.Nil(t, ts.fake.gotStartReq.Definition, "no flow is started")
	})
}

// A flow for an authorization request is the sign-in to the request's
// application (ADR 081 §8.6): that application, not the one the page hints,
// picks the definition by its audience, and every response names the client
// that asks. A client of no application picks none.
func TestCreateFlow_NamesTheClientThatAsks(t *testing.T) {
	login := &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_login", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}
	tests := []struct {
		name      string
		client    flowengine.RequestingClient
		wantAppID *string
		want      gen.FlowClient
	}{
		{
			name:      "a client of an application",
			client:    flowengine.RequestingClient{ID: "client_1", ApplicationID: "app_reports", Name: "Acme Reports", RedirectHost: "reports.acme.example", FirstParty: true},
			wantAppID: new("app_reports"),
			want:      gen.FlowClient{ClientID: "client_1", ApplicationID: gen.NewOptString("app_reports"), Name: "Acme Reports", RedirectHost: "reports.acme.example", FirstParty: true},
		},
		{
			name:   "a client that presents its metadata document",
			client: flowengine.RequestingClient{ID: "https://claude.ai/oauth/client.json", Name: "Claude", RedirectHost: "claude.ai", DocumentHost: "claude.ai"},
			want:   gen.FlowClient{ClientID: "https://claude.ai/oauth/client.json", Name: "Claude", RedirectHost: "claude.ai", DocumentHost: gen.NewOptString("claude.ai")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			ts.fake.def = login
			ts.fake.admitResult = &service.AdmittedAuthRequest{AuthRequest: &domain.AuthRequest{ID: "authreq_1"}, Client: tt.client}
			client := tt.client
			ts.fake.startResult = flowengine.StepResult{
				State: &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now(), RequestingClient: &client},
				Step:  &flowengine.Step{Name: "identify"},
			}

			resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", map[string]any{
				"purpose": "login", "auth_request_id": "authreq_1",
				"hint": map[string]any{"app_id": "app_the_page_hints"},
			}, "", "https://app.test")

			require.Equal(t, http.StatusCreated, resp.StatusCode, string(respBody))
			require.Len(t, ts.fake.gotResolves, 1)
			assert.Equal(t, tt.wantAppID, ts.fake.gotResolves[0].Hint.AppID)
			assert.Equal(t, tt.client, ts.fake.gotStartReq.AuthRequest.Client)
			var fr gen.FlowResponse
			require.NoError(t, json.Unmarshal(respBody, &fr))
			assert.Equal(t, gen.NewOptFlowClient(tt.want), fr.Client)
		})
	}

	t.Run("a flow of its own names no client", func(t *testing.T) {
		ts := newTestServer(t)
		ts.fake.def = login
		ts.fake.startResult = flowengine.StepResult{
			State: &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()},
			Step:  &flowengine.Step{Name: "identify"},
		}

		resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", map[string]any{
			"purpose": "login", "hint": map[string]any{"app_id": "app_the_page_hints"},
		}, "", "https://app.test")

		require.Equal(t, http.StatusCreated, resp.StatusCode, string(respBody))
		assert.Equal(t, new("app_the_page_hints"), ts.fake.gotResolves[0].Hint.AppID)
		var fr gen.FlowResponse
		require.NoError(t, json.Unmarshal(respBody, &fr))
		assert.False(t, fr.Client.IsSet())
	})
}

func TestSubmitFlowStep_PathIDMismatchReturns404(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_real", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_wrong/submit", map[string]any{
		"action": "submit",
	}, cookieVal)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestSubmitFlowStep_TamperedCookieReturns401(t *testing.T) {
	ts := newTestServer(t)
	resp, _ := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
	}, "garbage")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

// A flow cookie whose JWE header names a key no stored key could be is refused
// as an invalid cookie before the key lookup. The key store here fails every
// lookup the way Postgres does for a kid with a NUL byte, so a header that
// reached it would answer 500 instead of 401.
func TestSubmitFlowStep_MalformedCookieHeaderReturns401(t *testing.T) {
	ts := newTestServerKeys(t, domain.ErrInternal(errors.New("invalid byte sequence (SQLSTATE 22021)")), nil)

	for _, header := range []string{
		`{"alg":"A256GCMKW","enc":"A256GCM","kid":"a\u0000b"}`,
		`{"alg":"A256GCMKW","enc":"A256GCM","kid":"key-1"}`,
		`{"alg":"dir","enc":"A256GCM","kid":"` + fixedKeyID + `"}`,
	} {
		cookie := base64.RawURLEncoding.EncodeToString([]byte(header)) + ".key.iv.ciphertext.tag"
		resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
			"action": "submit",
		}, cookie)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("header %s: status = %d, body = %s", header, resp.StatusCode, body)
		}
	}
}

// A key store that cannot answer says nothing about the presented cookie, so
// opening it keeps the status of the fault instead of refusing the cookie: the
// browser keeps its flow and retries once the store is back.
func TestFlowStep_KeyStoreUnavailableKeepsItsStatus(t *testing.T) {
	ts := newTestServerKeys(t, domain.ErrUnavailable().WithParent(errors.New("retry budget spent")), nil)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/projects/proj_1/flows/flow_1", nil},
		{http.MethodPost, "/projects/proj_1/flows/flow_1/submit", map[string]any{"action": "submit"}},
	} {
		resp, body := doRequest(t, tc.method, ts.srv.URL+tc.path, tc.body, cookieVal)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("%s %s: status = %d, want 503, body = %s", tc.method, tc.path, resp.StatusCode, body)
		}
		if got := resp.Header.Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("%s %s: expected no Set-Cookie, got %q", tc.method, tc.path, got)
		}
	}
}

func TestSubmitFlowStep_StaleCookieReturns401(t *testing.T) {
	ts := newTestServer(t)

	stale := time.Now().Add(-1 * time.Hour)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: stale}
	cookieVal := ts.sealCookie(t, state)

	resp, _ := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
	}, cookieVal)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 for stale cookie", resp.StatusCode)
	}
}

func TestSubmitFlowStep_HappyPath_RotatesCookie(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	advanced := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	ts.fake.submitResult = flowengine.StepResult{State: advanced, Step: &flowengine.Step{Name: "password"}}

	resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
		"fields": map[string]any{"identifier": "alice@example.com"},
	}, cookieVal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Set-Cookie"); !strings.HasPrefix(got, api.FlowCookieName("flow_1")+"=") {
		t.Errorf("expected rotated Set-Cookie, got %q", got)
	}
	if got := ts.fake.gotSubmitReq.Fields["identifier"]; got != "alice@example.com" {
		t.Errorf("decoded identifier = %v, want alice@example.com", got)
	}
}

// A browser holding the cookies of two flows submits to one of them: the
// flow the path names gets its own state, not the other's.
func TestSubmitFlowStep_OpensTheCookieOfThePathsFlow(t *testing.T) {
	ts := newTestServer(t)
	first := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	second := &flowengine.State{ID: "flow_2", ProjectID: "proj_1", SessionID: "sess_2", IssuedAt: time.Now()}
	ts.fake.submitResult = flowengine.StepResult{State: second, Step: &flowengine.Step{Name: "password"}}
	req, err := http.NewRequest(http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_2/submit", strings.NewReader(`{"action":"submit"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: api.FlowCookieName("flow_1"), Value: ts.sealCookie(t, first)})
	req.AddCookie(&http.Cookie{Name: api.FlowCookieName("flow_2"), Value: ts.sealCookie(t, second)})

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "sess_2", ts.fake.gotSubmitReq.State.SessionID)
	require.Len(t, resp.Header.Values("Set-Cookie"), 1)
	require.True(t, strings.HasPrefix(resp.Header.Get("Set-Cookie"), api.FlowCookieName("flow_2")+"="))
}

// A pivot or a pop answers with another flow id: the cookie moves with it,
// and the one under the id the request named is deleted.
func TestSubmitFlowStep_MovesTheCookieWithThePivot(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	pivoted := &flowengine.State{ID: "flow_2", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	ts.fake.submitResult = flowengine.StepResult{State: pivoted, Step: &flowengine.Step{Name: "recover"}}

	resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
	}, ts.sealCookie(t, state))

	require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
	setCookies := resp.Header.Values("Set-Cookie")
	require.Len(t, setCookies, 2, setCookies)
	moved, err := http.ParseSetCookie(setCookies[0])
	require.NoError(t, err)
	require.Equal(t, api.FlowCookieName("flow_2"), moved.Name)
	require.NotEmpty(t, moved.Value)
	deleted, err := http.ParseSetCookie(setCookies[1])
	require.NoError(t, err)
	require.Equal(t, api.FlowCookieName("flow_1"), deleted.Name)
	require.Equal(t, -1, deleted.MaxAge)
}

func TestSubmitFlowStep_TerminalClearsCookie(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	complete := domain.FlowStepCompleteShow
	terminal := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	ts.fake.submitResult = flowengine.StepResult{State: terminal, Step: &flowengine.Step{Name: "done", Complete: &complete}}

	resp, _ := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
	}, cookieVal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	got := resp.Header.Get("Set-Cookie")
	if !strings.Contains(got, "Max-Age=0") {
		t.Errorf("expected Max-Age=0 on terminal, got %q", got)
	}
}

func TestSubmitFlowStep_TerminalSurfacesHandoffToken(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	complete := domain.FlowStepCompleteShow
	expiresAt := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	ts.fake.submitResult = flowengine.StepResult{
		State:                 &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()},
		Step:                  &flowengine.Step{Name: "done", Complete: &complete},
		HandoffToken:          "ht_abc",
		HandoffTokenExpiresAt: expiresAt,
	}

	resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
	}, cookieVal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var fr gen.FlowResponse
	if err := json.Unmarshal(body, &fr); err != nil {
		t.Fatalf("unmarshal: %v (body=%s)", err, body)
	}
	if got, ok := fr.HandoffToken.Get(); !ok || got != "ht_abc" {
		t.Errorf("handoff_token = %v (set=%t), want ht_abc", got, ok)
	}
	if got, ok := fr.HandoffTokenExpiresAt.Get(); !ok || !got.Equal(expiresAt) {
		t.Errorf("handoff_token_expires_at = %v (set=%t), want %v", got, ok, expiresAt)
	}
}

func TestSubmitFlowStep_SSO_BindsTheBrowserAndResealsTheFlowCookie(t *testing.T) {
	tests := []struct {
		name       string
		origin     string
		middleware []func(http.Handler) http.Handler
		// returnTarget defaults to the login page on the bare origin.
		returnTarget string
		// storedTarget defaults to returnTarget.
		storedTarget string
		wantCookie   string
	}{
		{
			name:       "https origin gets the __Host- cookie",
			origin:     "https://login.example.com",
			wantCookie: "__Host-_zsso=nonce-1; Path=/; Max-Age=900; HttpOnly; Secure; SameSite=Lax",
		},
		{
			// A hash-routed page lives in its fragment; the callback must
			// bring the browser back to the route, not to a percent-encoded
			// path.
			name:         "return_target keeps its fragment",
			origin:       "https://login.example.com",
			returnTarget: "https://login.example.com/app#/sign-in?flow=flow_1",
			wantCookie:   "__Host-_zsso=nonce-1; Path=/; Max-Age=900; HttpOnly; Secure; SameSite=Lax",
		},
		{
			// A stray percent sign is stored as an escape, and an encoded slash
			// next to a character Go re-encodes stays encoded.
			name:         "return_target is stored as the browser reads it",
			origin:       "https://login.example.com",
			returnTarget: "https://login.example.com/50%off/a%2Fb|c?flow=flow_1#100%",
			storedTarget: "https://login.example.com/50%25off/a%2Fb%7Cc?flow=flow_1#100%25",
			wantCookie:   "__Host-_zsso=nonce-1; Path=/; Max-Age=900; HttpOnly; Secure; SameSite=Lax",
		},
		{
			// Browsers send a bare origin; a trailing slash from another
			// client must not end up in redirect_uri.
			name:       "origin with a trailing slash is normalised",
			origin:     "https://login.example.com/",
			wantCookie: "__Host-_zsso=nonce-1; Path=/; Max-Age=900; HttpOnly; Secure; SameSite=Lax",
		},
		{
			// The test server listens on http loopback, which the middleware
			// turns into the effective host Secure follows.
			name:       "http loopback host drops the prefix and Secure",
			origin:     "http://localhost:3000",
			middleware: []func(http.Handler) http.Handler{api.WithRequestHostMiddleware},
			wantCookie: "_zsso=nonce-1; Path=/; Max-Age=900; HttpOnly; SameSite=Lax",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t, tt.middleware...)
			state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
			ts.fake.submitResult = flowengine.StepResult{
				State:           state,
				Step:            &flowengine.Step{Name: "sso-redirect", RedirectURL: new("https://accounts.example.test/authorize?state=s")},
				SSOBindingNonce: "nonce-1",
			}

			bareOrigin := strings.TrimSuffix(tt.origin, "/")
			returnTarget := tt.returnTarget
			if returnTarget == "" {
				returnTarget = bareOrigin + "/login?flow=flow_1"
			}
			storedTarget := tt.storedTarget
			if storedTarget == "" {
				storedTarget = returnTarget
			}
			resp, body := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
				"action":          "sso",
				"sso_provider_id": "google",
				"return_target":   returnTarget,
			}, ts.sealCookie(t, state), tt.origin)
			require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
			// Two lines, the flow cookie first: the generated client reads only the
			// first Set-Cookie line, so the order is part of the contract.
			setCookies := resp.Header.Values("Set-Cookie")
			require.Len(t, setCookies, 2, setCookies)
			zflow, err := http.ParseSetCookie(setCookies[0])
			require.NoError(t, err)
			require.Equal(t, api.FlowCookieName("flow_1"), zflow.Name)
			require.NotEmpty(t, zflow.Value)
			require.Equal(t, 600, zflow.MaxAge, "the redirect response re-seals the flow cookie")
			require.Equal(t, tt.wantCookie, setCookies[1])

			require.Equal(t, "google", *ts.fake.gotSubmitReq.SSOProviderID)
			require.Equal(t, &domain.FlowSSOReturn{
				RedirectURI:  bareOrigin + "/__nextgen/idp/google/callback",
				ReturnTarget: storedTarget,
			}, ts.fake.gotSubmitReq.SSOReturn)
			var out struct {
				Step struct {
					Name        string `json:"name"`
					RedirectURL string `json:"redirect_url"`
				} `json:"step"`
			}
			require.NoError(t, json.Unmarshal(body, &out))
			require.Equal(t, "sso-redirect", out.Step.Name)
			require.Equal(t, "https://accounts.example.test/authorize?state=s", out.Step.RedirectURL)
		})
	}
}

// A provider id on another action is not an sso submission: it passes
// through without the origin and return target checks, and the engine
// refuses it as an invalid action.
func TestSubmitFlowStep_SSO_ProviderIDAloneDoesNotSelectTheBranch(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	ts.fake.submitErr = domain.ErrFlowInvalidAction()

	resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action":          "submit",
		"sso_provider_id": "google",
	}, ts.sealCookie(t, state))
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(body))
	require.Equal(t, "submit", ts.fake.gotSubmitReq.Action, "the submission reaches the engine")
	require.Equal(t, "google", *ts.fake.gotSubmitReq.SSOProviderID)
	require.Nil(t, ts.fake.gotSubmitReq.SSOReturn)
	require.Contains(t, string(body), "flow.invalid_action")
}

// Another action may carry a return_target: the engine uses it when the action
// sends the user to the provider they last left for. It is held to the request
// origin like the one of an sso submission, and the callback route is the one
// of that provider. A flow that made no trip to a provider passes none on.
func TestSubmitFlowStep_ReturnTargetOnAnotherAction(t *testing.T) {
	const origin = "https://login.example.com"
	tests := []struct {
		name         string
		provider     string
		returnTarget string
		wantStatus   int
		wantReturn   *domain.FlowSSOReturn
	}{
		{
			name:         "a flow that left for a provider",
			provider:     "google",
			returnTarget: origin + "/login?flow=flow_1",
			wantStatus:   http.StatusOK,
			wantReturn: &domain.FlowSSOReturn{
				RedirectURI:  origin + "/__nextgen/idp/google/callback",
				ReturnTarget: origin + "/login?flow=flow_1",
			},
		},
		{
			name:         "a flow that left for none",
			returnTarget: origin + "/login?flow=flow_1",
			wantStatus:   http.StatusOK,
		},
		{
			name:         "a return_target on another origin",
			provider:     "google",
			returnTarget: "https://evil.example.com/login",
			wantStatus:   http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now(), SSOProviderID: tt.provider}
			ts.fake.submitResult = flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "passkey"}}

			resp, body := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
				"action":        "passkey_register",
				"return_target": tt.returnTarget,
			}, ts.sealCookie(t, state), origin)
			require.Equal(t, tt.wantStatus, resp.StatusCode, string(body))
			if tt.wantStatus != http.StatusOK {
				require.Empty(t, ts.fake.gotSubmitReq.Action, "the submission does not reach the engine")
				return
			}
			require.Equal(t, tt.wantReturn, ts.fake.gotSubmitReq.SSOReturn)
		})
	}
}

// A handed-off attempt cannot start another sign-in. Only a client that
// kept the flow cookie past the terminal response reaches this, so the
// browser never sees it; the status is the same conflict the attempt
// endpoints answer with.
func TestSubmitFlowStep_SSO_HandedOffAttemptIsAConflict(t *testing.T) {
	const origin = "https://login.example.com"
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	ts.fake.submitErr = domain.ErrAuthAttemptAlreadyHandedOff()

	resp, body := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action":          "sso",
		"sso_provider_id": "google",
		"return_target":   origin + "/login",
	}, ts.sealCookie(t, state), origin)
	require.Equal(t, http.StatusConflict, resp.StatusCode, string(body))
	require.Contains(t, string(body), "att.already_handed_off")
}

// The length limit is the generated validation's: the request is refused
// before the handler reads the project.
func TestSubmitFlowStep_SSO_RejectsAnOverlongReturnTarget(t *testing.T) {
	const origin = "https://login.example.com"
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}

	resp, body := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action":          "sso",
		"sso_provider_id": "google",
		"return_target":   origin + "/login?pad=" + strings.Repeat("x", 2048),
	}, ts.sealCookie(t, state), origin)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(body))
	require.Contains(t, string(body), "return_target")
	require.Empty(t, ts.fake.gotSubmitReq.Action, "no sign-in is started")
}

func TestSubmitFlowStep_SSO_RejectsAnUnboundReturn(t *testing.T) {
	const origin = "https://login.example.com"
	tests := []struct {
		name     string
		noOrigin bool
		body     map[string]any
	}{
		{
			name: "return_target on another origin",
			body: map[string]any{"action": "sso", "sso_provider_id": "google", "return_target": "https://evil.example.com/login"},
		},
		{
			// The request origin sits in the userinfo part; the host is foreign.
			name: "return_target with the origin as userinfo",
			body: map[string]any{"action": "sso", "sso_provider_id": "google", "return_target": "https://login.example.com@evil.example.com/login"},
		},
		{
			// The host is the origin, but no page URL carries userinfo.
			name: "return_target with userinfo on the origin host",
			body: map[string]any{"action": "sso", "sso_provider_id": "google", "return_target": "https://evil.example.com@login.example.com/login"},
		},
		{
			// On the origin, but a proxy re-basing the callback's Location
			// onto its own host reads //evil.example as the host. Every other
			// way of writing it is covered by httputil.ParseRedirectTarget.
			name: "return_target path starting with two slashes",
			body: map[string]any{"action": "sso", "sso_provider_id": "google", "return_target": origin + "//evil.example/login?flow=flow_1"},
		},
		{
			name: "return_target missing",
			body: map[string]any{"action": "sso", "sso_provider_id": "google"},
		},
		{
			name: "return_target relative",
			body: map[string]any{"action": "sso", "sso_provider_id": "google", "return_target": "/login?flow=flow_1"},
		},
		{
			name:     "no request origin",
			noOrigin: true,
			body:     map[string]any{"action": "sso", "sso_provider_id": "google", "return_target": origin + "/login"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
			requestOrigin := origin
			if tt.noOrigin {
				requestOrigin = ""
			}

			resp, body := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", tt.body, ts.sealCookie(t, state), requestOrigin)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(body))
			require.Empty(t, ts.fake.gotSubmitReq.Action, "no sign-in is started")
		})
	}
}

// TestSubmitFlowStep_UnknownPropertiesReturnError covers #1103: a submit body
// keying its values under an unrecognised top-level property (e.g. "data"
// instead of "fields") used to be silently accepted with the fields ignored,
// so the resulting empty submission came back as a 200 with a misleading
// "value missing" step error instead of a request error.
func TestSubmitFlowStep_UnknownPropertiesReturnError(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
		"data":   map[string]any{"identifier": "alice@example.com"},
	}, cookieVal)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d (body = %s)", resp.StatusCode, http.StatusBadRequest, body)
	}
}

func TestGetFlowStep_ReturnsCurrentStep(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{
		ID:          "flow_1",
		ProjectID:   "proj_1",
		SessionID:   "sess_1",
		IssuedAt:    time.Now(),
		CurrentStep: "identify",
	}
	cookieVal := ts.sealCookie(t, state)
	ts.fake.getResult = flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "identify"}}

	resp, body := doRequest(t, http.MethodGet, ts.srv.URL+"/projects/proj_1/flows/flow_1", nil, cookieVal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var fr gen.FlowResponse
	if err := json.Unmarshal(body, &fr); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if fr.Step.Name != "identify" {
		t.Errorf("step name = %q, want identify", fr.Step.Name)
	}
}

func TestGetFlowStep_TerminalReturns410(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	complete := domain.FlowStepCompleteShow
	ts.fake.getResult = flowengine.StepResult{
		State: state,
		Step:  &flowengine.Step{Name: "done", Complete: &complete},
	}

	resp, _ := doRequest(t, http.MethodGet, ts.srv.URL+"/projects/proj_1/flows/flow_1", nil, cookieVal)
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("status = %d, want 410", resp.StatusCode)
	}
}

// A reload racing a submit must not roll the cookie back to the step before
// the submit.
func TestGetFlowStep_PlainRenderLeavesCookie(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)
	ts.fake.getResult = flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "identify"}}

	resp, body := doRequest(t, http.MethodGet, ts.srv.URL+"/projects/proj_1/flows/flow_1", nil, cookieVal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("expected no Set-Cookie, got %q", got)
	}
}

func TestGetFlowStep_SSOResolvedRenderResealsCookie(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)
	ts.fake.getResult = flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "identify"}, Reseal: true}

	resp, body := doRequest(t, http.MethodGet, ts.srv.URL+"/projects/proj_1/flows/flow_1", nil, cookieVal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	got := resp.Header.Get("Set-Cookie")
	if !strings.HasPrefix(got, api.FlowCookieName("flow_1")+"=") || strings.Contains(got, "Max-Age=0") {
		t.Errorf("expected a re-sealed flow cookie, got %q", got)
	}
}

// A render that resolved a parked SSO identity into a sign-in lands on the
// terminal step with a handoff token: that is a 200 with the terminal cookie,
// not the 410 a flow completed before this request gets.
func TestGetFlowStep_ResolvedHandoffReturns200WithTerminalCookie(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	complete := domain.FlowStepCompleteShow
	ts.fake.getResult = flowengine.StepResult{
		State:                 state,
		Step:                  &flowengine.Step{Name: "done", Complete: &complete},
		HandoffToken:          "ht_abc",
		HandoffTokenExpiresAt: time.Now().Add(time.Minute),
	}

	resp, body := doRequest(t, http.MethodGet, ts.srv.URL+"/projects/proj_1/flows/flow_1", nil, cookieVal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Set-Cookie"); !strings.Contains(got, "Max-Age=0") {
		t.Errorf("expected the terminal cookie, got %q", got)
	}
	// The handoff token is a single-use credential: never stored.
	if got := resp.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", got)
	}
	var fr gen.FlowResponse
	if err := json.Unmarshal(body, &fr); err != nil {
		t.Fatalf("unmarshal: %v (body=%s)", err, body)
	}
	if got, ok := fr.HandoffToken.Get(); !ok || got != "ht_abc" {
		t.Errorf("handoff_token = %v (set=%t), want ht_abc", got, ok)
	}
}

// The handoff is already committed and single use, and the terminal cookie
// only clears: a failing seal must not cost the client its handoff token.
func TestGetFlowStep_ResolvedHandoffSurvivesSealFailure(t *testing.T) {
	ts := newTestServerSealing(t, domain.ErrInternal(errors.New("key service down")))
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)

	complete := domain.FlowStepCompleteShow
	ts.fake.getResult = flowengine.StepResult{
		State:                 state,
		Step:                  &flowengine.Step{Name: "done", Complete: &complete},
		HandoffToken:          "ht_abc",
		HandoffTokenExpiresAt: time.Now().Add(time.Minute),
	}

	resp, body := doRequest(t, http.MethodGet, ts.srv.URL+"/projects/proj_1/flows/flow_1", nil, cookieVal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Set-Cookie"); !strings.Contains(got, "Max-Age=0") {
		t.Errorf("expected the terminal cookie, got %q", got)
	}
	var fr gen.FlowResponse
	if err := json.Unmarshal(body, &fr); err != nil {
		t.Fatalf("unmarshal: %v (body=%s)", err, body)
	}
	if got, ok := fr.HandoffToken.Get(); !ok || got != "ht_abc" {
		t.Errorf("handoff_token = %v (set=%t), want ht_abc", got, ok)
	}
}

func TestGetFlowStep_RestartRequiredReturns409(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)
	ts.fake.getErr = domain.ErrFlowRestartRequired()

	resp, body := doRequest(t, http.MethodGet, ts.srv.URL+"/projects/proj_1/flows/flow_1", nil, cookieVal)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body = %s)", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "flow.restart_required") {
		t.Errorf("expected the restart code, got %s", body)
	}
}

// A submit on an attempt another request already handed off is a conflict,
// as on the attempt endpoints, not an internal error.
func TestSubmitFlowStep_HandedOffAttemptReturns409(t *testing.T) {
	ts := newTestServer(t)
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)
	ts.fake.submitErr = domain.ErrAuthAttemptAlreadyHandedOff()

	resp, body := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
		"fields": map[string]any{"identifier": "alice@example.com"},
	}, cookieVal)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body = %s)", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "att.already_handed_off") {
		t.Errorf("expected the handed-off code, got %s", body)
	}
}

// A submit the engine answers with an error key logs one API error line
// naming the step and the key, with the key's cause, at the 400 it answers.
func TestSubmitFlowStep_StepErrorLogsOnce(t *testing.T) {
	var logs bytes.Buffer
	ts := newTestServer(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := zlog.WithLoggingContext(r.Context(), slog.New(slog.NewJSONHandler(&logs, nil)))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	state := &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()}
	cookieVal := ts.sealCookie(t, state)
	failure := domain.FlowStepFailed(flowengine.StepErrorInvalidCredentials, domain.ErrAuthAttemptProofRejected(nil))
	ts.fake.submitResult = flowengine.StepResult{State: state, Step: &flowengine.Step{Name: "password", Error: &failure.Key, Failure: failure}}

	resp, _ := doRequest(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows/flow_1/submit", map[string]any{
		"action": "submit",
		"fields": map[string]any{"x-auth-methods#password": "wrong"},
	}, cookieVal)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)

	var record map[string]any
	require.NoError(t, json.Unmarshal(logs.Bytes(), &record), "one line: %q", logs.String())
	require.Equal(t, "api error", record["msg"])
	require.Equal(t, "INFO", record["level"])
	require.Equal(t, "password", record["step"])
	require.Equal(t, flowengine.StepErrorInvalidCredentials, record["step_error"])
	require.Equal(t, "proj_1", record["project_id"])
	require.Equal(t, domain.ErrAuthAttemptProofRejected(nil).Code, record["error"].(map[string]any)["code"])
}

// A request that forbids a page gets its answer at its redirect URI even when
// no flow can start for it (ADR 081 §8): the client may be waiting in a frame
// nobody sees. The handler hands it to Start without a definition, which
// refuses it. Any other request gets the error.
func TestCreateFlow_RefusesPromptNoneThatNoFlowCanAnswer(t *testing.T) {
	for name, prompt := range map[string][]string{"prompt=none": {domain.AuthRequestPromptNone}, "a request that allows a page": nil} {
		t.Run(name, func(t *testing.T) {
			ts := newTestServer(t)
			ts.fake.resolveDefs = map[domain.FlowDefinitionPurpose]*domain.FlowDefinition{}
			ts.fake.admitResult = &service.AdmittedAuthRequest{AuthRequest: &domain.AuthRequest{ID: "authreq_1", Prompt: prompt}}
			refusal := "https://client.example.test/callback?error=login_required"
			redirect := domain.FlowStepCompleteRedirect
			ts.fake.startResult = flowengine.StepResult{
				State: &flowengine.State{ProjectID: "proj_1", RedirectURI: &refusal},
				Step:  &flowengine.Step{Complete: &redirect, RedirectURL: &refusal},
			}

			resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", map[string]any{
				"purpose": "login", "auth_request_id": "authreq_1",
			}, "", "https://app.test")

			if prompt == nil {
				require.Equal(t, http.StatusNotFound, resp.StatusCode, string(respBody))
				assert.Nil(t, ts.fake.gotStartReq.AuthRequest, "nothing starts")
				return
			}
			require.Equal(t, http.StatusCreated, resp.StatusCode, string(respBody))
			assert.Nil(t, ts.fake.gotStartReq.Definition)
			assert.Same(t, ts.fake.admitResult, ts.fake.gotStartReq.AuthRequest)
			assert.Empty(t, resp.Header.Values("Set-Cookie"), "no flow started")
		})
	}
}

// prompt=create starts at registration in the definition the page names, else
// in the one the audience picks: the page may name its sign-in alone.
func TestCreateFlow_RegistersOutsideTheNamedDefinition(t *testing.T) {
	login := &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_login", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"}}
	register := &domain.FlowDefinition{ProjectID: "proj_1", ID: "def_register", Purposes: map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeRegister: "profile"}}
	ts := newTestServer(t)
	ts.fake.resolve = func(req service.ResolveFlowRequest) (*domain.FlowDefinition, error) {
		switch {
		case req.Name != nil && req.Purpose == domain.FlowDefinitionPurposeRegister:
			return nil, domain.ErrFlowDefinitionPurposeMismatch()
		case req.Name != nil:
			return login, nil
		case req.Purpose == domain.FlowDefinitionPurposeRegister:
			return register, nil
		}
		return nil, domain.ErrFlowDefinitionNotFound()
	}
	ts.fake.admitResult = &service.AdmittedAuthRequest{AuthRequest: &domain.AuthRequest{ID: "authreq_1", Prompt: []string{domain.AuthRequestPromptCreate}}}
	ts.fake.startResult = flowengine.StepResult{
		State: &flowengine.State{ID: "flow_1", ProjectID: "proj_1", SessionID: "sess_1", IssuedAt: time.Now()},
		Step:  &flowengine.Step{Name: "profile"},
	}

	resp, respBody := doRequestWithOrigin(t, http.MethodPost, ts.srv.URL+"/projects/proj_1/flows", map[string]any{
		"purpose": "login", "auth_request_id": "authreq_1", "flow_definition_name": "sign-in",
	}, "", "https://app.test")

	require.Equal(t, http.StatusCreated, resp.StatusCode, string(respBody))
	assert.Same(t, register, ts.fake.gotStartReq.Definition)
	assert.Equal(t, domain.FlowDefinitionPurposeRegister, ts.fake.gotStartReq.Purpose)
}

func (stubAuthAttempt) BeginMyPasskeyEnrollment(context.Context, service.BeginMyPasskeyEnrollmentInput) (*service.BeginPasskeyEnrollmentOutput, error) {
	return nil, errors.New("stub auth attempt")
}

func (stubAuthAttempt) FinishMyPasskeyEnrollment(context.Context, service.FinishMyPasskeyEnrollmentInput) (*service.FinishPasskeyEnrollmentOutput, error) {
	return nil, errors.New("stub auth attempt")
}
