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
	// documents are the client documents the directory can read.
	documents clientDocuments
	// remembered is the person's stored consent, nil for none, and put the
	// last consent stored.
	remembered *domain.Consent
	put        *domain.Consent
	// held is how many refresh grants the client holds for the person, and
	// ended the clients whose grants ended.
	held  int64
	ended []string
	// events are the events written, in order.
	events []*domain.Event
	sut    *service.FlowAuthRequests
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
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statementer.EXPECT().Statements().Return(w.stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).AnyTimes()
	w.stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		w.events = append(w.events, ev)
		return nil
	}).AnyTimes()
	w.stmts.EXPECT().GetConsent(gomock.Any(), "proj_1", "user_1", gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _, clientID, resource string) (*domain.Consent, error) {
			if w.remembered == nil || w.remembered.ClientID != clientID || w.remembered.Resource != resource {
				return nil, database.NewNoRowFoundError(nil)
			}
			return w.remembered, nil
		}).AnyTimes()
	w.stmts.EXPECT().PutConsent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, consent *domain.Consent) error {
		stored := *consent
		w.put = &stored
		return nil
	}).AnyTimes()
	w.stmts.EXPECT().EndClientGrants(gomock.Any(), "proj_1", "user_1", gomock.Any()).DoAndReturn(
		func(_ context.Context, _, _, clientID string) (int64, error) {
			w.ended = append(w.ended, clientID)
			return w.held, nil
		}).AnyTimes()
	// The directory the server builds, over the mocked applications and a
	// reader of client documents the test fills.
	w.documents = clientDocuments{}
	directory := service.NewClientDirectory(w.clients, w.documents, admitsClientDocuments(true), clientPolicy(admitsEveryClient), "https://login.example.test")
	w.sut = service.NewFlowAuthRequests(w.requests, directory, service.NewPool(pool), secretScopes)
	return w
}

// secretScopes holds back session.write, as the platform's API does the
// scopes of its operations that answer with a credential.
func secretScopes(string) ([]string, error) { return []string{"session.write"}, nil }

// clientDocuments is a reader of client documents over a fixed set: the
// document a client ID names, or the error reading it fails with.
type clientDocuments map[string]any

func (c clientDocuments) Get(_ context.Context, clientID string) (domain.ApplicationClientDocument, error) {
	switch got := c[clientID].(type) {
	case domain.ApplicationClientDocument:
		return got, nil
	case error:
		return domain.ApplicationClientDocument{}, got
	}
	return domain.ApplicationClientDocument{}, domain.ErrClientDocumentInvalid("the document's host answered 404, not 200")
}

// admitsClientDocuments is a [service.ClientDocumentAdmission] with one
// answer for every project.
type admitsClientDocuments bool

func (a admitsClientDocuments) AdmitsClientDocuments(context.Context, string) (bool, error) {
	return bool(a), nil
}

// codeIssuer issues want for the request under test, once, when a test
// expects it to.
type codeIssuer struct {
	t      *testing.T
	expect bool
	code   string
	err    error
	calls  int
	scopes []string
}

func (c *codeIssuer) IssueCode(_ context.Context, projectID, authRequestID, userID, sessionID string, scopes []string) (string, error) {
	c.calls++
	c.scopes = scopes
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

	// Any program on the person's device can present a first-party client
	// that holds no secret and returns there (RFC 8252 §8.6).
	t.Run("a first-party client on the person's device is asked for", func(t *testing.T) {
		t.Parallel()
		w := newFlowAuthRequestWorld(t)
		request := storedFlowAuthRequest()
		request.RedirectURI = "http://127.0.0.1:4000/callback"
		w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
		w.client(domain.ApplicationClientDocument{Type: "public", IsFirstParty: true})
		consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
		require.NoError(t, err)
		require.NotNil(t, consent)
		assert.True(t, consent.Client.Loopback)
		assert.Equal(t, request.Scopes, consent.Scopes)
	})

	t.Run("a first-party client without a secret that returns to the web needs none", func(t *testing.T) {
		t.Parallel()
		w := newFlowAuthRequestWorld(t)
		w.stored()
		w.client(domain.ApplicationClientDocument{Type: "public", IsFirstParty: true})
		consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
		require.NoError(t, err)
		assert.Nil(t, consent)
	})

	t.Run("a first-party client whose request says prompt=consent is asked for", func(t *testing.T) {
		t.Parallel()
		w := newFlowAuthRequestWorld(t)
		request := storedFlowAuthRequest()
		request.Prompt = []string{domain.AuthRequestPromptConsent}
		w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
		w.client(domain.ApplicationClientDocument{IsFirstParty: true})
		consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
		require.NoError(t, err)
		require.NotNil(t, consent)
		assert.Equal(t, "Acme Reports", consent.Client.Name)
		assert.Equal(t, request.Scopes, consent.Scopes)
	})

	// A credential that outlives the client's grant is the person's to give,
	// so its scope is asked for even of a first-party client (ADR 095 §5).
	t.Run("a first-party client is asked for the scope that creates a PAT", func(t *testing.T) {
		t.Parallel()
		w := newFlowAuthRequestWorld(t)
		stored := storedFlowAuthRequest()
		stored.Scopes = []string{"user.read", domain.ScopePersonalAccessTokenCreate}
		w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(stored, nil)
		w.client(domain.ApplicationClientDocument{IsFirstParty: true})
		consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
		require.NoError(t, err)
		require.NotNil(t, consent)
		assert.Equal(t, []string{"user.read", domain.ScopePersonalAccessTokenCreate}, consent.Scopes)
	})

	t.Run("any other client is asked for, with what the request asks", func(t *testing.T) {
		t.Parallel()
		w := newFlowAuthRequestWorld(t)
		w.stored()
		w.client(domain.ApplicationClientDocument{})
		consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
		require.NoError(t, err)
		require.NotNil(t, consent)
		assert.Len(t, consent.Digest, 64, "the step names the client it shows, by its digest")
		consent.Digest = ""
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

// A client nobody registered is known by its document alone, so the person
// is shown the one party that vouches for its name: the host that serves the
// document. When the answer goes to a loopback address, any program on the
// person's device could be the one asking.
func TestFlowAuthRequests_ConsentForAClientWithADocument(t *testing.T) {
	t.Parallel()
	const clientID = "https://client.example.test/oauth/client-metadata.json"
	stored := func(w *flowAuthRequestWorld, redirectURI string) {
		request := storedFlowAuthRequest()
		request.ClientID, request.RedirectURI = clientID, redirectURI
		w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
	}
	document := domain.ApplicationClientDocument{Name: "Example Code", Type: "public"}

	for name, tc := range map[string]struct {
		redirectURI string
		document    domain.ApplicationClientDocument
		want        flowengine.ConsentClient
	}{
		"hosted": {
			redirectURI: "https://client.example.test/callback", document: document,
			want: flowengine.ConsentClient{ID: clientID, Name: "Example Code", RedirectHost: "client.example.test", DocumentHost: "client.example.test"},
		},
		"on the person's device": {
			redirectURI: "http://127.0.0.1:51004/callback", document: document,
			want: flowengine.ConsentClient{ID: clientID, Name: "Example Code", RedirectHost: "127.0.0.1:51004", DocumentHost: "client.example.test", Loopback: true},
		},
		"on the person's device, by name": {
			redirectURI: "http://localhost:51004/callback", document: document,
			want: flowengine.ConsentClient{ID: clientID, Name: "Example Code", RedirectHost: "localhost:51004", DocumentHost: "client.example.test", Loopback: true},
		},
		// A document that names nobody is shown by the host that serves it.
		"without a name": {
			redirectURI: "https://client.example.test/callback", document: domain.ApplicationClientDocument{Type: "public"},
			want: flowengine.ConsentClient{ID: clientID, Name: "client.example.test", RedirectHost: "client.example.test", DocumentHost: "client.example.test"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newFlowAuthRequestWorld(t)
			stored(w, tc.redirectURI)
			w.documents[clientID] = tc.document
			consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
			require.NoError(t, err)
			require.NotNil(t, consent, "a client with a document is never the project's own")
			assert.Equal(t, tc.want, consent.Client)
		})
	}

	for name, tc := range map[string]struct {
		read error
		want error
	}{
		"the document is gone":                {read: domain.ErrClientDocumentInvalid("the document's host answered 404, not 200"), want: domain.ErrFlowAuthRequestInvalid()},
		"the document's host does not answer": {read: domain.ErrClientDocumentUnavailable("the document's host did not answer in time"), want: domain.ErrUnavailable()},
		"reading it fails":                    {read: domain.ErrInternal(errors.New("boom")), want: domain.ErrInternal(nil)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newFlowAuthRequestWorld(t)
			stored(w, "https://client.example.test/callback")
			w.documents[clientID] = tc.read
			consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
			require.ErrorIs(t, err, tc.want)
			assert.Nil(t, consent)
		})
	}
}

// A registered public client that returns to a loopback address is as easy
// to stand in for as one with a document; a client that holds a secret is
// not, wherever its answer goes.
func TestFlowAuthRequests_ConsentWarnsOfALoopbackAnswer(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		document domain.ApplicationClientDocument
		want     bool
	}{
		"a public client":       {document: domain.ApplicationClientDocument{Type: "public"}, want: true},
		"a confidential client": {document: domain.ApplicationClientDocument{Type: "confidential"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newFlowAuthRequestWorld(t)
			request := storedFlowAuthRequest()
			request.RedirectURI = "http://[::1]:4000/callback"
			w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
			w.client(tc.document)
			consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
			require.NoError(t, err)
			assert.Equal(t, tc.want, consent.Client.Loopback)
			assert.Empty(t, consent.Client.DocumentHost)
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

	in := flowAuthRequestInput
	in.Scopes = []string{"user.read"}
	redirect, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)
	query := answered(t, redirect)
	assert.Equal(t, "dep_1.the-code", query.Get("code"))
	assert.False(t, query.Has("error"))
	assert.Equal(t, []string{"user.read"}, w.requests.scopes, "the code is issued for the scopes the person granted")
	assert.Nil(t, w.put, "nothing to remember: the person answered no step in this flow")
}

// A denial expires the request, so no later flow answers it, and issues no
// code.
func TestFlowAuthRequests_Deny(t *testing.T) {
	t.Parallel()
	w := newFlowAuthRequestWorld(t)
	w.stored()
	w.stmts.EXPECT().ExpireAuthRequest(gomock.Any(), "proj_1", "authreq_1", gomock.Any()).Return(nil)

	in := flowAuthRequestInput
	in.Scopes = []string{"user.read"}
	redirect, err := w.sut.Deny(t.Context(), in)
	require.NoError(t, err)
	assert.Zero(t, w.requests.calls, "no code is issued")
	query := answered(t, redirect)
	assert.Equal(t, "access_denied", query.Get("error"))
	assert.False(t, query.Has("code"))

	require.Len(t, w.events, 1, "the refusal is recorded")
	refused := w.events[0]
	assert.Equal(t, domain.EventTypeAuthRequestRefused, refused.EventType)
	assert.Equal(t, "proj_1", refused.ProjectID)
	assert.Equal(t, "authreq_1", *refused.EntityID)
	assert.Equal(t, "client_1", refused.ClientID)
	assert.Equal(t, "user_1", *refused.UserID)
	assert.Equal(t, "sess_1", *refused.SessionID)
	assert.JSONEq(t, `{"error":"access_denied"}`, string(refused.Payload))
}

// A request that says prompt=none and cannot be answered without a page gets
// the refusal at its redirect URI, with its state and the issuer. No code is
// issued, and the request expires: no later flow answers it.
func TestFlowAuthRequests_Refuse(t *testing.T) {
	t.Parallel()
	w := newFlowAuthRequestWorld(t)
	w.stored()
	w.stmts.EXPECT().ExpireAuthRequest(gomock.Any(), "proj_1", "authreq_1", gomock.Any()).Return(nil)

	redirect, err := w.sut.Refuse(t.Context(), flowengine.AuthRequestInput{ProjectID: "proj_1", RequestID: "authreq_1"}, flowengine.RefusalLoginRequired)
	require.NoError(t, err)
	query := answered(t, redirect)
	assert.Equal(t, "login_required", query.Get("error"))
	assert.False(t, query.Has("code"))
	assert.Zero(t, w.requests.calls, "no code is issued")

	require.Len(t, w.events, 1, "the refusal is recorded")
	refused := w.events[0]
	assert.Equal(t, domain.EventTypeAuthRequestRefused, refused.EventType)
	assert.Equal(t, "client_1", refused.ClientID)
	assert.Nil(t, refused.UserID, "the flow resolved no user")
	assert.Nil(t, refused.SessionID)
	assert.JSONEq(t, `{"error":"login_required"}`, string(refused.Payload))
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
		"refuse": func(sut *service.FlowAuthRequests, t *testing.T) error {
			_, err := sut.Refuse(t.Context(), flowAuthRequestInput, flowengine.RefusalLoginRequired)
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
			// Another flow answered it: what it stores now are the scopes
			// that flow granted, so nothing is asked about them again.
			t.Run(name+" of a request with a code already", func(t *testing.T) {
				t.Parallel()
				w := newFlowAuthRequestWorld(t)
				answered := storedFlowAuthRequest()
				answered.CodeHash = domain.HashOf("the-code")
				answered.Scopes = []string{"user.read"}
				w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(answered, nil)
				require.ErrorIs(t, call(w.sut, t), domain.ErrFlowAuthRequestInvalid())
			})
			continue
		}
		t.Run(name+" of a request with a code already", func(t *testing.T) {
			t.Parallel()
			w := newFlowAuthRequestWorld(t)
			w.stored()
			w.requests.issues("", domain.ErrAuthCodeNotIssued())
			// The storage finds the code, or the expiry, as it spends it.
			w.stmts.EXPECT().ExpireAuthRequest(gomock.Any(), "proj_1", "authreq_1", gomock.Any()).Return(database.NewNoRowFoundError(nil)).AnyTimes()
			require.ErrorIs(t, call(w.sut, t), domain.ErrFlowAuthRequestInvalid())
		})
	}
}
