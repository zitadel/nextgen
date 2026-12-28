package service_test

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

const ssoCallbackState = "proj-1.random-part"

// ssoCallbackSlug is the connection ssoCallbackPending pins; a callback on any
// other connection's path is a mix-up.
const ssoCallbackSlug = "google"

func ssoCallbackPending() *domain.SSOStatePayload {
	return &domain.SSOStatePayload{
		ProviderSlug:         ssoCallbackSlug,
		ConnectionRevisionID: "connrev_1",
		RedirectURI:          "https://auth.example.com/__nextgen/idp/google/callback",
		OIDCNonce:            "the-nonce",
		ReturnTarget:         "https://app.example.com/login?flow=flow-1",
	}
}

// tripwireTransport fails the test on any request: no table case may reach
// the provider.
type tripwireTransport struct{ t *testing.T }

func (tr tripwireTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	tr.t.Errorf("unexpected request to the provider: %s %s", r.Method, r.URL)
	return nil, errors.New("unexpected request")
}

func TestFlowSSOCallback_Process(t *testing.T) {
	t.Parallel()

	revisionDoc := ssoConnectionDocument(false)
	tests := []struct {
		name          string
		in            service.FlowSSOCallbackInput
		consumeErr    error
		setResultErrs []error
		connections   func(m *servicemocks.MockIDPConnectionService)
		variables     func(m *servicemocks.MockVariableService)
		wantErr       error
		// wantResult is what must have been stored on the record; nil means
		// nothing was stored.
		wantResult *domain.SSOCallbackResult
		// wantEvent is the event the stored result was written with.
		wantEvent domain.EventType
	}{
		{
			name:    "a state without a project part is invalid and never looked up",
			in:      service.FlowSSOCallbackInput{State: "no-separator", Code: "the-code"},
			wantErr: domain.ErrSSOStateInvalid(),
		},
		{
			// The callback path names its project (ADR 104 §8); one that is
			// not the state's is refused before the state is consumed.
			name:    "a path naming another project than the state is invalid and never looked up",
			in:      service.FlowSSOCallbackInput{PathProjectID: "proj_us1_other", ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"},
			wantErr: domain.ErrSSOStateInvalid(),
		},
		{
			name:       "a consume failure passes through",
			in:         service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"},
			consumeErr: domain.ErrSSOStateInvalid(),
			wantErr:    domain.ErrSSOStateInvalid(),
		},
		{
			name:       "access_denied stores the cancelled key",
			in:         service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Error: "access_denied", ErrorDescription: "the provider's words"},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOCancelled},
			wantEvent:  domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			name:       "every other provider code stores the failed key",
			in:         service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Error: "temporarily_unavailable"},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			name:       "neither code nor error stores the failed key",
			in:         service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			// The mix-up attack (RFC 9700 §4.4): another connection's provider
			// sent the browser here. Its code must not reach the pinned
			// connection's token endpoint, so the revision is never loaded.
			// A code arrived, so the refusal is an exchange failure.
			name:       "a path naming another connection stores the failed key without a token request",
			in:         service.FlowSSOCallbackInput{ConnectionSlug: "other", State: ssoCallbackState, Code: "the-code"},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			// No code arrived, so the refusal is an authorization failure, and
			// the provider's error is not what the user sees: the answer is
			// not the pinned connection's.
			name:       "a provider error on another connection's path stores the failed key",
			in:         service.FlowSSOCallbackInput{ConnectionSlug: "other", State: ssoCallbackState, Error: "access_denied"},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			name:       "a path naming no connection stores the failed key",
			in:         service.FlowSSOCallbackInput{State: ssoCallbackState, Code: "the-code"},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			// RFC 9207: a provider registered with a wildcard redirect URI can
			// answer on the pinned connection's path, and its iss gives it
			// away. The revision is read for the issuer; nothing else is.
			name: "an iss that is not the connection's issuer stores the failed key without a token request",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code", Issuer: "https://evil.example.test"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
					Return(&domain.IDPConnection{Slug: ssoCallbackSlug, RevisionID: "connrev_1", Document: revisionDoc}, nil)
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			// The provider's error is not read: it is not the pinned
			// connection's answer, so the user sees the failure, not a
			// cancellation. No code arrived, so it is an authorization failure.
			name: "a provider error with a foreign iss stores the failed key",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Error: "access_denied", Issuer: "https://evil.example.test"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
					Return(&domain.IDPConnection{Slug: ssoCallbackSlug, RevisionID: "connrev_1", Document: revisionDoc}, nil)
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			name: "a provider error with the connection's iss is read as usual",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Error: "access_denied", Issuer: "https://accounts.example.test"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
					Return(&domain.IDPConnection{Slug: ssoCallbackSlug, RevisionID: "connrev_1", Document: revisionDoc}, nil)
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOCancelled},
			wantEvent:  domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			// No token request follows an error response, so the unchecked
			// iss costs nothing, and the person's answer is kept.
			name: "a provider error whose revision cannot be read for the iss check is read as usual",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Error: "access_denied", Issuer: "https://accounts.example.test"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").Return(nil, domain.ErrIDPConnectionNotFound())
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOCancelled},
			wantEvent:  domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			name: "a code whose revision cannot be read for the iss check stores the failed key",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code", Issuer: "https://accounts.example.test"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").Return(nil, domain.ErrIDPConnectionNotFound())
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			name: "a vanished revision stores the failed key",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").Return(nil, domain.ErrIDPConnectionNotFound())
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			name: "a missing client_secret variable stores the failed key without a token request",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
					Return(&domain.IDPConnection{Slug: "google", RevisionID: "connrev_1", Document: revisionDoc}, nil)
			},
			variables: func(m *servicemocks.MockVariableService) {
				set, err := domain.NewVariableSet("proj-1", nil)
				require.NoError(t, err)
				m.EXPECT().GetDeploymentVariables(gomock.Any(), "proj-1", "dep_1").Return(set, nil)
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			name: "a client_secret variable not marked secret stores the failed key without a token request",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
					Return(&domain.IDPConnection{Slug: "google", RevisionID: "connrev_1", Document: revisionDoc}, nil)
			},
			variables: func(m *servicemocks.MockVariableService) {
				set, err := domain.NewVariableSet("proj-1", []*domain.Variable{{Name: "GOOGLE_SECRET", Value: "plain", IsSecret: false}})
				require.NoError(t, err)
				m.EXPECT().GetDeploymentVariables(gomock.Any(), "proj-1", "dep_1").Return(set, nil)
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			name: "a literal client_secret stores the failed key without a token request",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				doc := bytes.Replace(revisionDoc, []byte(`"${{ GOOGLE_SECRET }}"`), []byte(`"pasted-secret"`), 1)
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
					Return(&domain.IDPConnection{Slug: "google", RevisionID: "connrev_1", Document: doc}, nil)
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			name: "an internal failure stores the failed key",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").Return(nil, domain.ErrInternal(errors.New("db down")))
			},
			wantResult: &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:  domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			name:          "a refused result write passes through",
			in:            service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Error: "access_denied"},
			setResultErrs: []error{domain.ErrSSOStateInvalid()},
			wantErr:       domain.ErrSSOStateInvalid(),
			wantResult:    &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOCancelled},
			wantEvent:     domain.EventTypeAuthSSOAuthorizationFailed,
		},
		{
			name: "a failed write of the failed key passes through",
			in:   service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"},
			connections: func(m *servicemocks.MockIDPConnectionService) {
				m.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").Return(nil, domain.ErrInternal(errors.New("db down")))
			},
			setResultErrs: []error{domain.ErrUnavailable()},
			wantErr:       domain.ErrUnavailable(),
			wantResult:    &domain.SSOCallbackResult{ErrorKey: flowengine.StepErrorSSOFailed},
			wantEvent:     domain.EventTypeAuthSSOExchangeFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			connections := servicemocks.NewMockIDPConnectionService(ctrl)
			if tt.connections != nil {
				tt.connections(connections)
			}
			variables := servicemocks.NewMockVariableService(ctrl)
			if tt.variables != nil {
				tt.variables(variables)
			}
			check := &domain.SSOCallbackCheck{Pending: ssoCallbackPending()}
			var created *domain.AuthAttempt
			if tt.variables != nil {
				check.AuthAttemptID = "attempt-1"
				created = &domain.AuthAttempt{ID: "attempt-1", DeploymentID: "dep_1"}
			}
			attempts := &fakeAuthAttempts{
				consumeCheck:  check,
				createAttempt: created,
				consumeErr:    tt.consumeErr,
				setResultErrs: tt.setResultErrs,
			}
			svc := service.NewFlowSSOCallback(connections, attempts, servicemocks.NewMockKeyService(ctrl), variables, &http.Client{Transport: tripwireTransport{t}})

			out, err := svc.Process(t.Context(), tt.in)

			assert.Equal(t, tt.wantResult, attempts.setResult)
			assert.Equal(t, tt.wantEvent, attempts.setResultEvent)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "https://app.example.com/login?flow=flow-1", out.ReturnTarget)
			assert.Same(t, attempts.consumeCheck, attempts.setResultCheck)
		})
	}
}

// A ceremony failure is stored as the generic key and handed back with its
// cause for the handler's line; nothing is logged here.
func TestFlowSSOCallback_Process_ReturnsTheFailure(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	ctx := zlog.WithLoggingContext(t.Context(), slog.New(slog.NewTextHandler(&logs, nil)))
	ctrl := gomock.NewController(t)
	connections := servicemocks.NewMockIDPConnectionService(ctrl)
	// A literal client_secret fails before any request.
	doc := bytes.Replace(ssoConnectionDocument(false), []byte(`"${{ GOOGLE_SECRET }}"`), []byte(`"pasted-secret"`), 1)
	connections.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
		Return(&domain.IDPConnection{Slug: "google", RevisionID: "connrev_1", Document: doc}, nil)
	attempts := &fakeAuthAttempts{consumeCheck: &domain.SSOCallbackCheck{Pending: ssoCallbackPending()}}
	svc := service.NewFlowSSOCallback(connections, attempts, servicemocks.NewMockKeyService(ctrl), servicemocks.NewMockVariableService(ctrl), &http.Client{Transport: tripwireTransport{t}})

	out, err := svc.Process(ctx, service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"})
	require.NoError(t, err)
	require.NotNil(t, out.Failure)
	assert.Equal(t, flowengine.StepErrorSSOFailed, out.Failure.Key)
	assert.ErrorContains(t, out.Failure.Cause, "the step refused the submission with "+flowengine.StepErrorSSOFailed)
	assert.ErrorContains(t, errors.Unwrap(out.Failure.Cause), "client_secret is not a variable reference")
	assert.Equal(t, "proj-1", out.ProjectID)
	assert.Equal(t, ssoCallbackSlug, out.Slug)
	assert.Empty(t, logs.String())
}

// When storing the failure's key fails too, the failure still comes back
// beside the store's error, so the handler can log the ceremony's cause.
func TestFlowSSOCallback_Process_ReturnsTheFailureWhenStoringItFails(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	connections := servicemocks.NewMockIDPConnectionService(ctrl)
	doc := bytes.Replace(ssoConnectionDocument(false), []byte(`"${{ GOOGLE_SECRET }}"`), []byte(`"pasted-secret"`), 1)
	connections.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
		Return(&domain.IDPConnection{Slug: "google", RevisionID: "connrev_1", Document: doc}, nil)
	storeErr := errors.New("store down")
	attempts := &fakeAuthAttempts{consumeCheck: &domain.SSOCallbackCheck{Pending: ssoCallbackPending()}, setResultErrs: []error{storeErr}}
	svc := service.NewFlowSSOCallback(connections, attempts, servicemocks.NewMockKeyService(ctrl), servicemocks.NewMockVariableService(ctrl), &http.Client{Transport: tripwireTransport{t}})

	out, err := svc.Process(t.Context(), service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code"})
	require.ErrorIs(t, err, storeErr)
	require.NotNil(t, out.Failure)
	assert.ErrorContains(t, errors.Unwrap(out.Failure.Cause), "client_secret is not a variable reference")
	assert.Equal(t, "proj-1", out.ProjectID)
	assert.Empty(t, out.ReturnTarget, "nothing to redirect to: the key was not stored")
}

// The request is attributed to the project only once a record is consumed:
// until then, the project comes from the state's prefix alone.
func TestFlowSSOCallback_Process_BindsTheProjectAfterConsume(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		consumeErr  error
		wantProject string
	}{
		{name: "consumed", wantProject: "proj-1"},
		{name: "not consumed", consumeErr: domain.ErrSSOStateInvalid()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := audit.WithActorSlot(t.Context())
			ctrl := gomock.NewController(t)
			attempts := &fakeAuthAttempts{
				consumeCheck: &domain.SSOCallbackCheck{Pending: ssoCallbackPending()},
				consumeErr:   tt.consumeErr,
			}
			svc := service.NewFlowSSOCallback(servicemocks.NewMockIDPConnectionService(ctrl), attempts, servicemocks.NewMockKeyService(ctrl), servicemocks.NewMockVariableService(ctrl), &http.Client{Transport: tripwireTransport{t}})

			_, _ = svc.Process(ctx, service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Error: "access_denied"})

			slot, ok := audit.ActorSlotFromContext(ctx)
			require.True(t, ok)
			assert.Equal(t, tt.wantProject, slot.ProjectID)
		})
	}
}

// ssoCallbackProvider is a fake provider for the full exchange: /keys serves
// the signing key, /token checks the secret and answers a signed id_token.
func ssoCallbackProvider(t *testing.T) (doc []byte, issuer string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/keys":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
				{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"},
			}})
		case "/token":
			user, pass, ok := r.BasicAuth()
			assert.True(t, ok, "the exchange must authenticate")
			assert.Equal(t, "client-1", user)
			assert.Equal(t, "secret-1", pass)
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "the-code", r.PostForm.Get("code"))

			now := time.Now()
			payload, err := json.Marshal(map[string]any{
				"iss": srv.URL, "aud": "client-1", "sub": "user-1",
				"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": "the-nonce",
				"auth_time": 1767225600,
			})
			require.NoError(t, err)
			signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
			require.NoError(t, err)
			jws, err := signer.Sign(payload)
			require.NoError(t, err)
			token, err := jws.CompactSerialize()
			require.NoError(t, err)
			_, _ = fmt.Fprintf(w, `{"access_token":"the-access-token","token_type":"bearer","id_token":%q}`, token)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)

	return []byte(`{
		"slug": "google",
		"protocol": "oidc",
		"display_name": "Google",
		"oidc": {
			"issuer": "` + srv.URL + `",
			"client_id": "client-1",
			"client_secret": "${{ GOOGLE_SECRET }}",
			"scopes": ["openid"],
			"id_token_mapping": true,
			"pkce_enabled": false,
			"authorization_endpoint": "` + srv.URL + `/authorize",
			"token_endpoint": "` + srv.URL + `/token",
			"userinfo_endpoint": "` + srv.URL + `/userinfo",
			"jwks_uri": "` + srv.URL + `/keys"
		}
	}`), srv.URL
}

func TestFlowSSOCallback_Process_StoresTheIdentity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		setResultErrs []error
		// sendIssuer sends the connection's issuer as the RFC 9207 iss.
		sendIssuer bool
		wantErr    error
		// wantErrorKey is the key stored last; "" means the identity was.
		wantErrorKey string
		// wantEvent is the event the last write was made with.
		wantEvent domain.EventType
	}{
		{
			name:      "the identity is stored",
			wantEvent: domain.EventTypeAuthSSOExchangeSucceeded,
		},
		{
			name:       "an iss that is the connection's issuer is accepted",
			sendIssuer: true,
			wantEvent:  domain.EventTypeAuthSSOExchangeSucceeded,
		},
		{
			name:          "a failed identity write stores the failed key",
			setResultErrs: []error{domain.ErrUnavailable()},
			wantErrorKey:  flowengine.StepErrorSSOFailed,
			wantEvent:     domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			name:          "a failed write of the failed key passes through",
			setResultErrs: []error{domain.ErrUnavailable(), domain.ErrUnavailable()},
			wantErr:       domain.ErrUnavailable(),
			wantErrorKey:  flowengine.StepErrorSSOFailed,
			wantEvent:     domain.EventTypeAuthSSOExchangeFailed,
		},
		{
			name:          "a refused identity write passes through without a second write",
			setResultErrs: []error{domain.ErrSSOStateInvalid()},
			wantErr:       domain.ErrSSOStateInvalid(),
			wantEvent:     domain.EventTypeAuthSSOExchangeSucceeded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			doc, issuer := ssoCallbackProvider(t)
			connections := servicemocks.NewMockIDPConnectionService(ctrl)
			connections.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
				Return(&domain.IDPConnection{Slug: ssoCallbackSlug, RevisionID: "connrev_1", Document: doc}, nil)
			const keyID = "key-1"
			ciphertext, err := testCrypter(keyID).Encrypt(`"secret-1"`)
			require.NoError(t, err)
			set, err := domain.NewVariableSet("proj-1", []*domain.Variable{{
				Name: "GOOGLE_SECRET", Value: ciphertext, IsSecret: true,
			}})
			require.NoError(t, err)
			variables := servicemocks.NewMockVariableService(ctrl)
			variables.EXPECT().GetDeploymentVariables(gomock.Any(), "proj-1", "dep_1").Return(set, nil)
			keys := servicemocks.NewMockKeyService(ctrl)
			keys.EXPECT().GetCrypter(gomock.Any(), keyID, jose.A256GCM).Return(testCrypter(keyID), nil)
			attempts := &fakeAuthAttempts{
				consumeCheck:  &domain.SSOCallbackCheck{AuthAttemptID: "attempt-1", Pending: ssoCallbackPending()},
				createAttempt: &domain.AuthAttempt{ID: "attempt-1", DeploymentID: "dep_1"},
				setResultErrs: tt.setResultErrs,
			}
			svc := service.NewFlowSSOCallback(connections, attempts, keys, variables, &http.Client{})

			in := service.FlowSSOCallbackInput{ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code", BindingNonce: "bind-1"}
			if tt.sendIssuer {
				in.Issuer = issuer
			}
			out, err := svc.Process(t.Context(), in)

			assert.Equal(t, ssoCallbackState, attempts.consumeState)
			assert.Equal(t, "bind-1", attempts.consumeNonce)
			require.NotNil(t, attempts.setResult)
			assert.Equal(t, tt.wantErrorKey, attempts.setResult.ErrorKey)
			assert.Equal(t, tt.wantEvent, attempts.setResultEvent)
			if tt.wantErrorKey == "" {
				assert.Equal(t, "user-1", attempts.setResult.Subject)
				assert.Equal(t, "connrev_1", attempts.setResult.ConnectionRevisionID)
				assert.Equal(t, time.Unix(1767225600, 0).UTC(), attempts.setResult.AuthTime)
			}
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "https://app.example.com/login?flow=flow-1", out.ReturnTarget)
		})
	}
}

func TestFlowSSOCallback_FrozenSecret(t *testing.T) {
	t.Parallel()
	const keyID = "key-1"
	ciphertext, err := testCrypter(keyID).Encrypt(`"secret-1"`)
	require.NoError(t, err)
	set, err := domain.NewVariableSet("proj-1", []*domain.Variable{{
		Name: "GOOGLE_SECRET", Value: ciphertext, IsSecret: true,
	}})
	require.NoError(t, err)

	ctrl := gomock.NewController(t)
	doc, _ := ssoCallbackProvider(t)
	connections := servicemocks.NewMockIDPConnectionService(ctrl)
	connections.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
		Return(&domain.IDPConnection{Slug: ssoCallbackSlug, RevisionID: "connrev_1", Document: doc}, nil)
	variables := servicemocks.NewMockVariableService(ctrl)
	variables.EXPECT().GetDeploymentVariables(gomock.Any(), "proj-1", "dep_1").Return(set, nil)
	keys := servicemocks.NewMockKeyService(ctrl)
	keys.EXPECT().GetCrypter(gomock.Any(), keyID, jose.A256GCM).Return(testCrypter(keyID), nil)
	attempts := &fakeAuthAttempts{
		consumeCheck:  &domain.SSOCallbackCheck{AuthAttemptID: "attempt-1", Pending: ssoCallbackPending()},
		createAttempt: &domain.AuthAttempt{ID: "attempt-1", DeploymentID: "dep_1"},
	}
	svc := service.NewFlowSSOCallback(connections, attempts, keys, variables, &http.Client{})

	out, err := svc.Process(t.Context(), service.FlowSSOCallbackInput{
		ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code", BindingNonce: "bind-1",
	})
	require.NoError(t, err)
	assert.Equal(t, "https://app.example.com/login?flow=flow-1", out.ReturnTarget)
	require.NotNil(t, attempts.setResult)
	assert.Equal(t, "user-1", attempts.setResult.Subject)
	assert.Equal(t, "attempt-1", attempts.getByIDAttemptID)
}

func TestFlowSSOCallback_SealedDeploymentWithoutVariablesFailsTheStep(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	connections := servicemocks.NewMockIDPConnectionService(ctrl)
	connections.EXPECT().GetRevision(gomock.Any(), "proj-1", "connrev_1").
		Return(&domain.IDPConnection{Slug: ssoCallbackSlug, RevisionID: "connrev_1", Document: ssoConnectionDocument(false)}, nil)
	variables := servicemocks.NewMockVariableService(ctrl)
	variables.EXPECT().GetDeploymentVariables(gomock.Any(), "proj-1", "dep_1").
		Return(nil, errors.New("deployment has no frozen variables"))
	attempts := &fakeAuthAttempts{
		consumeCheck:  &domain.SSOCallbackCheck{AuthAttemptID: "attempt-1", Pending: ssoCallbackPending()},
		createAttempt: &domain.AuthAttempt{ID: "attempt-1", DeploymentID: "dep_1"},
	}
	svc := service.NewFlowSSOCallback(connections, attempts, servicemocks.NewMockKeyService(ctrl), variables, &http.Client{Transport: tripwireTransport{t}})

	out, err := svc.Process(t.Context(), service.FlowSSOCallbackInput{
		ConnectionSlug: ssoCallbackSlug, State: ssoCallbackState, Code: "the-code", BindingNonce: "bind-1",
	})
	require.NoError(t, err)
	assert.Equal(t, flowengine.StepErrorSSOFailed, attempts.setResult.ErrorKey)
	assert.Equal(t, "https://app.example.com/login?flow=flow-1", out.ReturnTarget)
}
