package service_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// flowAuthRequestWorld is the engine's view of one stored authorization
// request.
type flowAuthRequestWorld struct {
	stmts    *servicemocks.MockAllStatements
	requests *codeIssuer
	clients  *servicemocks.MockApplicationService
	sut      *service.FlowAuthRequests
}

var flowAuthRequestInput = flowengine.AuthRequestInput{
	ProjectID: "proj_1",
	RequestID: "authreq_1",
	UserID:    "user_1",
	SessionID: "sess_1",
}

func storedFlowAuthRequest() *domain.AuthRequest {
	return &domain.AuthRequest{
		ProjectID:    "proj_1",
		ID:           "authreq_1",
		ClientID:     "client_1",
		RedirectURI:  "https://client.example.test:8443/callback?keep=1",
		State:        "state & more",
		Scopes:       []string{"user.read", "project.read"},
		Resource:     "https://api.example.test/api/v1",
		Issuer:       "https://login.example.test/oauth",
		DeploymentID: "dep_1",
	}
}

func newFlowAuthRequestWorld(t *testing.T) *flowAuthRequestWorld {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	w := &flowAuthRequestWorld{
		stmts:    servicemocks.NewMockAllStatements(ctrl),
		requests: &codeIssuer{t: t},
		clients:  servicemocks.NewMockApplicationService(ctrl),
	}
	pool.EXPECT().Statements().Return(w.stmts).AnyTimes()
	w.sut = service.NewFlowAuthRequests(w.requests, w.clients, service.NewPool(pool))
	return w
}

// codeIssuer issues want for the request under test, once, when a test
// expects it to.
type codeIssuer struct {
	t      *testing.T
	expect bool
	code   string
	err    error
	calls  int
}

func (c *codeIssuer) IssueCode(_ context.Context, projectID, authRequestID, userID, sessionID string) (string, error) {
	c.calls++
	require.True(c.t, c.expect && c.calls == 1, "a code issued that the test did not expect")
	assert.Equal(c.t, []string{"proj_1", "authreq_1", "user_1", "sess_1"}, []string{projectID, authRequestID, userID, sessionID})
	return c.code, c.err
}

func (c *codeIssuer) issues(code string, err error) {
	c.expect, c.code, c.err = true, code, err
}

func (w *flowAuthRequestWorld) stored() {
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(storedFlowAuthRequest(), nil)
}

func (w *flowAuthRequestWorld) client(doc domain.ApplicationClientDocument) {
	w.clients.EXPECT().ServedClientOf(gomock.Any(), "proj_1", "dep_1", "client_1").Return(&service.ServedApplicationClient{
		Application: &domain.Application{Document: []byte(`{"slug":"reports","name":"Acme Reports","clients":[]}`)},
		Document:    doc,
	}, nil)
}

func TestFlowAuthRequests_Consent(t *testing.T) {
	t.Parallel()

	t.Run("a first-party client needs none", func(t *testing.T) {
		t.Parallel()
		w := newFlowAuthRequestWorld(t)
		w.stored()
		w.client(domain.ApplicationClientDocument{IsFirstParty: true})
		consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
		require.NoError(t, err)
		assert.Nil(t, consent)
	})

	t.Run("any other client is asked for, with what the request asks", func(t *testing.T) {
		t.Parallel()
		w := newFlowAuthRequestWorld(t)
		w.stored()
		w.client(domain.ApplicationClientDocument{})
		consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
		require.NoError(t, err)
		assert.Equal(t, &flowengine.Consent{
			Client: flowengine.ConsentClient{
				ID:           "client_1",
				Name:         "Acme Reports",
				RedirectHost: "client.example.test:8443",
			},
			Resource: "https://api.example.test/api/v1",
			Scopes:   []string{"user.read", "project.read"},
		}, consent)
	})

	t.Run("a client's own name stands in for its application's", func(t *testing.T) {
		t.Parallel()
		w := newFlowAuthRequestWorld(t)
		w.stored()
		w.client(domain.ApplicationClientDocument{Name: "Reports for iOS"})
		consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
		require.NoError(t, err)
		assert.Equal(t, "Reports for iOS", consent.Client.Name)
	})

	for name, tc := range map[string]struct {
		lookup error
		want   error
	}{
		"the client is gone":               {lookup: domain.ErrApplicationClientNotFound(), want: domain.ErrFlowAuthRequestInvalid()},
		"the release that held it revoked": {lookup: domain.ErrReleaseRevoked(), want: domain.ErrFlowAuthRequestInvalid()},
		"the lookup fails":                 {lookup: domain.ErrUnavailable(), want: domain.ErrUnavailable()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newFlowAuthRequestWorld(t)
			w.stored()
			w.clients.EXPECT().ServedClientOf(gomock.Any(), "proj_1", "dep_1", "client_1").Return(nil, tc.lookup)
			consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
			require.ErrorIs(t, err, tc.want)
			assert.Nil(t, consent)
		})
	}
}

// answered parses the redirect and checks what every answer carries: the
// registered URI with its own query, the client's state, and the issuer.
func answered(t *testing.T, redirect string) url.Values {
	t.Helper()
	target, err := url.Parse(redirect)
	require.NoError(t, err)
	assert.Equal(t, "https://client.example.test:8443/callback", target.Scheme+"://"+target.Host+target.Path)
	query := target.Query()
	assert.Equal(t, "1", query.Get("keep"))
	assert.Equal(t, "state & more", query.Get("state"))
	assert.Equal(t, "https://login.example.test/oauth", query.Get("iss"))
	return query
}

func TestFlowAuthRequests_Answer(t *testing.T) {
	t.Parallel()
	w := newFlowAuthRequestWorld(t)
	w.stored()
	w.requests.issues("dep_1.the-code", nil)

	redirect, err := w.sut.Answer(t.Context(), flowAuthRequestInput)
	require.NoError(t, err)
	query := answered(t, redirect)
	assert.Equal(t, "dep_1.the-code", query.Get("code"))
	assert.False(t, query.Has("error"))
}

// A refusal spends the request like an answer does, and hands nobody the
// code that spent it.
func TestFlowAuthRequests_Deny(t *testing.T) {
	t.Parallel()
	w := newFlowAuthRequestWorld(t)
	w.stored()
	w.requests.issues("dep_1.the-code", nil)

	redirect, err := w.sut.Deny(t.Context(), flowAuthRequestInput)
	require.NoError(t, err)
	query := answered(t, redirect)
	assert.Equal(t, "access_denied", query.Get("error"))
	assert.False(t, query.Has("code"))
	assert.NotContains(t, redirect, "the-code")
}

// A request that expired, was answered by another flow, or never existed
// ends the flow the same way, whichever call finds out.
func TestFlowAuthRequests_RequestThatCannotBeAnswered(t *testing.T) {
	t.Parallel()
	calls := map[string]func(*service.FlowAuthRequests, *testing.T) error{
		"consent": func(sut *service.FlowAuthRequests, t *testing.T) error {
			_, err := sut.Consent(t.Context(), flowAuthRequestInput)
			return err
		},
		"answer": func(sut *service.FlowAuthRequests, t *testing.T) error {
			_, err := sut.Answer(t.Context(), flowAuthRequestInput)
			return err
		},
		"deny": func(sut *service.FlowAuthRequests, t *testing.T) error {
			_, err := sut.Deny(t.Context(), flowAuthRequestInput)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name+" of an unknown request", func(t *testing.T) {
			t.Parallel()
			w := newFlowAuthRequestWorld(t)
			w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(nil, database.NewNoRowFoundError(nil))
			require.ErrorIs(t, call(w.sut, t), domain.ErrFlowAuthRequestInvalid())
		})
		t.Run(name+" when the read fails", func(t *testing.T) {
			t.Parallel()
			w := newFlowAuthRequestWorld(t)
			w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(nil, errors.New("boom"))
			err := call(w.sut, t)
			require.ErrorIs(t, err, domain.ErrInternal(nil))
			require.NotErrorIs(t, err, domain.ErrFlowAuthRequestInvalid())
		})
		if name == "consent" {
			continue
		}
		t.Run(name+" of a request with a code already", func(t *testing.T) {
			t.Parallel()
			w := newFlowAuthRequestWorld(t)
			w.stored()
			w.requests.issues("", domain.ErrAuthCodeNotIssued())
			require.ErrorIs(t, call(w.sut, t), domain.ErrFlowAuthRequestInvalid())
		})
	}
}
