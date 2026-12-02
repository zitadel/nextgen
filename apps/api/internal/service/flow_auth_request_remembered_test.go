package service_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
)

// The clients of these tests: one on the web, whose answer goes to an https
// host, and one on the person's device, which holds no secret and returns to
// a loopback address (ADR 082, amendment of 2026-12-02).
var (
	webClient      = domain.ApplicationClientDocument{Type: "public"}
	loopbackClient = domain.ApplicationClientDocument{Type: "public"}
)

const loopbackRedirect = "http://127.0.0.1:4000/callback"

// rememberingRequest asks for two reads, a change, a scope that returns a
// credential, and to stay connected.
func rememberingRequest(redirect string) *domain.AuthRequest {
	request := storedFlowAuthRequest()
	request.RedirectURI = redirect
	request.Scopes = []string{"user.read", "project.read", "user.write", "session.write", "offline_access"}
	return request
}

// remembers runs an answer of the consent step that granted granted, and
// returns the consent it stored: what the next request is checked against.
func remembers(t *testing.T, doc domain.ApplicationClientDocument, request *domain.AuthRequest, granted ...string) *domain.Consent {
	t.Helper()
	w := newFlowAuthRequestWorld(t)
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
	w.client(doc)
	w.requests.issues("dep_1.the-code", nil)
	in := flowAuthRequestInput
	in.Scopes, in.Answered = granted, true
	_, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)
	require.NotNil(t, w.put, "an answer of the step is remembered")
	return w.put
}

// asks runs Consent for request with remembered stored.
func asks(t *testing.T, doc domain.ApplicationClientDocument, request *domain.AuthRequest, remembered *domain.Consent) *flowengine.Consent {
	t.Helper()
	w := newFlowAuthRequestWorld(t)
	w.remembered = remembered
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
	w.client(doc)
	consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
	require.NoError(t, err)
	require.NotNil(t, consent)
	return consent
}

func TestFlowAuthRequests_AnswerRemembersTheConsent(t *testing.T) {
	t.Parallel()
	before := time.Now()
	consent := remembers(t, webClient, rememberingRequest("https://client.example.test/callback"), "user.read", "session.write", "offline_access")

	assert.Equal(t, "proj_1", consent.ProjectID)
	assert.Equal(t, "user_1", consent.UserID)
	assert.Equal(t, "client_1", consent.ClientID)
	assert.Equal(t, "https://api.example.test/api/v1", consent.Resource)
	assert.Equal(t, "sess_1", consent.SessionID)
	assert.Equal(t, []string{"offline_access", "user.read"}, consent.Scopes, "a scope that returns a credential is never remembered")
	assert.Equal(t, []string{"project.read", "user.write"}, consent.Declined, "what the person left unticked is an answer too")
	assert.NotEmpty(t, consent.ClientDigest)
	assert.WithinDuration(t, before.Add(domain.ConsentTTL), consent.ExpiresAt, time.Minute)
}

// An answer changes the answers to the scopes the step offered, and keeps
// the others.
func TestFlowAuthRequests_AnswerKeepsWhatTheStepDidNotOffer(t *testing.T) {
	t.Parallel()
	request := rememberingRequest(loopbackRedirect)
	first := remembers(t, loopbackClient, request, "user.read", "project.read")

	w := newFlowAuthRequestWorld(t)
	w.remembered = first
	narrower := rememberingRequest(loopbackRedirect)
	narrower.Scopes = []string{"user.read", "user.write"}
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(narrower, nil)
	w.client(loopbackClient)
	w.requests.issues("dep_1.the-code", nil)
	in := flowAuthRequestInput
	in.Scopes, in.Answered = []string{"user.write"}, true
	_, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)

	assert.Equal(t, []string{"project.read", "user.write"}, w.put.Scopes, "user.read was unticked; project.read was not offered")
	assert.Equal(t, []string{"offline_access", "user.read"}, w.put.Declined)
}

// A client on the web whose person answered for every scope it asks skips
// the step, and is issued what was granted: no declined scope, and no scope
// that returns a credential.
func TestFlowAuthRequests_RememberedConsentSkipsTheStepForAWebClient(t *testing.T) {
	t.Parallel()
	request := rememberingRequest("https://client.example.test/callback")
	remembered := remembers(t, webClient, request, "user.read", "offline_access")

	consent := asks(t, webClient, request, remembered)
	assert.True(t, consent.Remembered)
	assert.Equal(t, []string{"user.read", "offline_access"}, consent.Granted)

	// A confidential client proves itself with its secret wherever it
	// returns to.
	confidential := domain.ApplicationClientDocument{Type: "confidential"}
	request = rememberingRequest(loopbackRedirect)
	remembered = remembers(t, confidential, request, "user.read")
	assert.True(t, asks(t, confidential, request, remembered).Remembered)
}

// Any program on the person's device can present a client that holds no
// secret and returns to a loopback address, so it is asked each time, with
// the person's last answer ticked.
func TestFlowAuthRequests_RememberedConsentTicksTheStepForALoopbackClient(t *testing.T) {
	t.Parallel()
	request := rememberingRequest(loopbackRedirect)
	remembered := remembers(t, loopbackClient, request, "user.read", "user.write")

	consent := asks(t, loopbackClient, request, remembered)
	assert.False(t, consent.Remembered)
	assert.True(t, consent.Client.Loopback)
	assert.Equal(t, []string{"user.read", "user.write"}, consent.Selected, "project.read and offline_access were declined; session.write is never ticked")
}

// What asks the step again of a client that could skip it.
func TestFlowAuthRequests_RememberedConsentAsksAgain(t *testing.T) {
	t.Parallel()
	redirect := "https://client.example.test/callback"
	remembered := func(t *testing.T) *domain.Consent {
		return remembers(t, webClient, rememberingRequest(redirect), "user.read", "offline_access")
	}

	t.Run("a scope the person has not answered for, which starts unticked", func(t *testing.T) {
		t.Parallel()
		request := rememberingRequest(redirect)
		request.Scopes = append(request.Scopes, "team.read")
		consent := asks(t, webClient, request, remembered(t))
		assert.False(t, consent.Remembered)
		assert.Equal(t, []string{"user.read", "offline_access"}, consent.Selected)
	})

	t.Run("prompt=consent", func(t *testing.T) {
		t.Parallel()
		request := rememberingRequest(redirect)
		request.Prompt = "login consent"
		consent := asks(t, webClient, request, remembered(t))
		assert.False(t, consent.Remembered)
		assert.Equal(t, []string{"user.read", "offline_access"}, consent.Selected)
	})

	t.Run("a client that changed since the person answered", func(t *testing.T) {
		t.Parallel()
		changed := webClient
		changed.Name = "Another Name"
		consent := asks(t, changed, rememberingRequest(redirect), remembered(t))
		assert.False(t, consent.Remembered)
	})

	t.Run("a consent older than its lifetime, which counts for nothing", func(t *testing.T) {
		t.Parallel()
		expired := remembered(t)
		expired.ExpiresAt = time.Now().Add(-time.Minute)
		consent := asks(t, webClient, rememberingRequest(redirect), expired)
		assert.False(t, consent.Remembered)
		assert.Nil(t, consent.Selected, "the step starts as with nothing remembered")
	})

	t.Run("an answer that granted none of the API scopes asked", func(t *testing.T) {
		t.Parallel()
		request := rememberingRequest(redirect)
		request.Scopes = []string{"project.read", "offline_access"}
		consent := asks(t, webClient, request, remembered(t))
		assert.False(t, consent.Remembered, "granting nothing is what deny is for")
		assert.Nil(t, consent.Selected, "the step starts as with nothing remembered, so an allow can grant")
	})

	t.Run("another API", func(t *testing.T) {
		t.Parallel()
		request := rememberingRequest(redirect)
		request.Resource = "https://api.example.test/mcp"
		consent := asks(t, webClient, request, remembered(t))
		assert.False(t, consent.Remembered)
		assert.Nil(t, consent.Selected)
	})
}

// A scope granted only on the consent step shows the step however much else
// the person answered for: a skip would leave it out, and a first-party
// client, which asks for it the same way, cannot ask with prompt=consent.
func TestFlowAuthRequests_AScopeGrantedOnlyOnTheStepShowsIt(t *testing.T) {
	t.Parallel()
	confidential := domain.ApplicationClientDocument{Type: "confidential"}
	request := rememberingRequest("https://client.example.test/callback")
	request.Scopes = []string{"user.read", domain.ScopePersonalAccessTokenCreate}
	remembered := remembers(t, confidential, request, "user.read", domain.ScopePersonalAccessTokenCreate)
	assert.Equal(t, []string{"user.read"}, remembered.Scopes, "never remembered")
	assert.Empty(t, remembered.Declined)

	consent := asks(t, confidential, request, remembered)
	assert.False(t, consent.Remembered)
	assert.Equal(t, []string{"user.read"}, consent.Selected, "and never ticked")
}
