package service_test

import (
	"fmt"
	"slices"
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
	shown := asks(t, doc, request, nil)
	w := answers(t, doc, request, shown.Digest, granted...)
	require.NotNil(t, w.put, "an answer of the step is remembered")
	return w.put
}

// answers runs an answer of a consent step that showed the client by
// shownDigest, and returns the world it ran in.
func answers(t *testing.T, doc domain.ApplicationClientDocument, request *domain.AuthRequest, shownDigest string, granted ...string) *flowAuthRequestWorld {
	t.Helper()
	w := newFlowAuthRequestWorld(t)
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
	w.client(doc)
	w.requests.issues("dep_1.the-code", nil)
	in := flowAuthRequestInput
	in.Scopes, in.Answered, in.ShownDigest = granted, true, shownDigest
	_, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)
	return w
}

// A client that changed while the step showed is answered, but the answer is
// not remembered: the person saw another client, and a later request of the
// changed one must not skip the step on their answer.
func TestFlowAuthRequests_AnAnswerForAClientThatChangedIsNotRemembered(t *testing.T) {
	t.Parallel()
	request := withoutSecretScopes(rememberingRequest("https://client.example.test/callback"))
	shown := asks(t, webClient, request, nil)
	require.NotEmpty(t, shown.Digest, "the step names the client it shows")

	w := answers(t, webClient, request, shown.Digest+"-before-the-change", "user.read")
	assert.Nil(t, w.put, "nothing is remembered for a client the person did not see")
	assert.Equal(t, 1, w.requests.calls, "the request is still answered")
}

// A flow sealed before it kept the client its step showed holds none: its
// answer is answered, but not remembered.
func TestFlowAuthRequests_AnAnswerThatNamesNoShownClientIsNotRemembered(t *testing.T) {
	t.Parallel()
	request := withoutSecretScopes(rememberingRequest("https://client.example.test/callback"))
	w := answers(t, webClient, request, "", "user.read")
	assert.Nil(t, w.put, "nothing is remembered without the client the step showed")
	assert.Equal(t, 1, w.requests.calls, "the request is still answered")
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
	assert.Equal(t, []string{"offline_access", "session.write", "user.read"}, consent.Scopes, "a scope that returns a credential is recorded with the rest")
	assert.Equal(t, []string{"project.read", "user.write"}, consent.Declined, "what the person left unticked is an answer too")
	assert.NotEmpty(t, consent.ClientDigest)
	assert.WithinDuration(t, before.Add(domain.ConsentTTL), consent.ExpiresAt, time.Minute)
}

// The remembered answer is recorded, with the scopes it grants and those it
// declines, so a person's consents to an app leave a trail.
func TestFlowAuthRequests_AnswerRecordsTheConsent(t *testing.T) {
	t.Parallel()
	request := rememberingRequest("https://client.example.test/callback")
	shown := asks(t, webClient, request, nil)
	w := answers(t, webClient, request, shown.Digest, "user.read", "offline_access")

	require.Len(t, w.events, 1)
	granted := w.events[0]
	assert.Equal(t, domain.EventTypeAuthConsentGranted, granted.EventType)
	assert.Equal(t, domain.EventCategoryAuth, granted.Category)
	assert.Equal(t, "proj_1", granted.ProjectID)
	assert.Equal(t, "client_1", granted.ClientID)
	assert.Equal(t, "user_1", *granted.UserID)
	assert.Equal(t, "sess_1", *granted.SessionID)
	assert.JSONEq(t, `{"scopes":["offline_access","user.read"],"declined":["project.read","session.write","user.write"]}`, string(granted.Payload))
}

// An answer that is not remembered records no consent.
func TestFlowAuthRequests_AnAnswerNotRememberedRecordsNoConsent(t *testing.T) {
	t.Parallel()
	request := rememberingRequest("https://client.example.test/callback")
	w := answers(t, webClient, request, "", "user.read")
	assert.Nil(t, w.put)
	assert.Empty(t, w.events)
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
	in.Scopes, in.Answered, in.ShownDigest = []string{"user.write"}, true, first.ClientDigest
	_, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)

	assert.Equal(t, []string{"project.read", "user.write"}, w.put.Scopes, "user.read was unticked; project.read was not offered")
	assert.Equal(t, []string{"offline_access", "session.write", "user.read"}, w.put.Declined)
}

// Declining a scope the client was granted ends what the client holds for the
// person: its older refresh grants would keep the scope. It ends whatever
// became of the consent since, and an answer that takes nothing back ends
// nothing.
func TestFlowAuthRequests_DecliningAGrantedScopeEndsTheClientsGrants(t *testing.T) {
	t.Parallel()
	redirect := "https://client.example.test/callback"
	all := []string{"user.read", "project.read", "user.write", "session.write", "offline_access"}
	tests := []struct {
		name string
		// asked is what the client asks for now; everything when unset.
		asked []string
		// change is what became of the stored consent, and of the client the
		// step showed, since the person granted everything.
		change  func(stored *domain.Consent)
		shown   string
		granted []string
		held    int64
		ends    bool
		wantPut bool
	}{
		{name: "a scope unticked", granted: []string{"user.read", "session.write", "offline_access"}, held: 2, ends: true, wantPut: true},
		{name: "a scope asked about every time unticked", granted: []string{"user.read", "project.read", "user.write", "offline_access"}, held: 1, ends: true, wantPut: true},
		{name: "the client holds no grant", granted: []string{"user.read"}, ends: true, wantPut: true},
		{name: "the consent expired", change: func(c *domain.Consent) { c.ExpiresAt = time.Now().Add(-time.Hour) },
			granted: []string{"user.read"}, held: 1, ends: true, wantPut: true},
		{name: "the client changed since", change: func(c *domain.Consent) { c.ClientDigest = "before" },
			granted: []string{"user.read"}, held: 1, ends: true, wantPut: true},
		{name: "the client changed while the step showed", shown: "before", granted: []string{"user.read"}, held: 1, ends: true},
		{name: "the consent expired, and names a scope the client no longer asks", change: func(c *domain.Consent) { c.ExpiresAt = time.Now().Add(-time.Hour) },
			asked: []string{"user.read"}, granted: []string{"user.read"}, held: 1, ends: true, wantPut: true},
		{name: "the client changed since, and asks less", change: func(c *domain.Consent) { c.ClientDigest = "before" },
			asked: []string{"user.read"}, granted: []string{"user.read"}, held: 1, ends: true, wantPut: true},
		{name: "the client asks less", asked: []string{"user.read"}, granted: []string{"user.read"}, held: 1, wantPut: true},
		{name: "the client changed while the step showed, and asks less", shown: "before", asked: []string{"user.read"}, granted: []string{"user.read"}, held: 1},
		{name: "the same answer", granted: all, held: 1, wantPut: true},
		{name: "declined before", change: func(c *domain.Consent) { c.Scopes, c.Declined = []string{"user.read"}, all[1:] },
			granted: []string{"user.read"}, held: 1, wantPut: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stored := remembers(t, webClient, rememberingRequest(redirect), all...)
			shown := stored.ClientDigest
			if tt.shown != "" {
				shown = tt.shown
			}
			if tt.change != nil {
				tt.change(stored)
			}
			w := newFlowAuthRequestWorld(t)
			w.remembered, w.held = stored, tt.held
			request := rememberingRequest(redirect)
			if tt.asked != nil {
				request.Scopes = tt.asked
			}
			w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
			w.client(webClient)
			w.requests.issues("dep_1.the-code", nil)
			in := flowAuthRequestInput
			in.Scopes, in.Answered, in.ShownDigest = tt.granted, true, shown
			_, err := w.sut.Answer(t.Context(), in)
			require.NoError(t, err)

			assert.Equal(t, tt.wantPut, w.put != nil, "the answer is remembered")
			var revoked []*domain.Event
			for _, event := range w.events {
				if event.EventType == domain.EventTypeAuthTokenRevoked {
					revoked = append(revoked, event)
				}
			}
			if !tt.ends {
				assert.Empty(t, w.ended)
				assert.Empty(t, revoked)
				return
			}
			assert.Equal(t, []string{"client_1"}, w.ended)
			if tt.held == 0 {
				assert.Empty(t, revoked, "ending no grant is not recorded")
				return
			}
			require.Len(t, revoked, 1)
			assert.Equal(t, "client_1", revoked[0].ClientID)
			assert.Equal(t, "user_1", *revoked[0].UserID)
			assert.JSONEq(t, fmt.Sprintf(`{"reason":"scopes_declined","count":%d}`, tt.held), string(revoked[0].Payload))
		})
	}
}

// The step never starts a scope that deletes ticked for a client on the
// person's device. An allow that leaves it so grants the client no deleting,
// and what the client holds from before must not either.
func TestFlowAuthRequests_AllowingWhatTheStepTicksCanEndGrants(t *testing.T) {
	t.Parallel()
	request := rememberingRequest("http://127.0.0.1:4000/callback")
	request.Scopes = []string{"user.read", "user.delete"}
	stored := remembers(t, webClient, request, request.Scopes...)
	consent := asks(t, webClient, request, stored)
	require.Equal(t, []string{"user.read"}, consent.Selected)

	w := newFlowAuthRequestWorld(t)
	w.remembered, w.held = stored, 1
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
	w.client(webClient)
	w.requests.issues("dep_1.the-code", nil)
	in := flowAuthRequestInput
	in.Scopes, in.Answered, in.ShownDigest = consent.Selected, true, consent.Digest
	_, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)
	assert.Equal(t, []string{"client_1"}, w.ended)
	assert.Equal(t, []string{"user.delete"}, w.put.Declined)
}

// A scope that returns a credential is recorded as granted, and still shows
// the step each time, unticked.
func TestFlowAuthRequests_ARecordedSecretScopeIsAskedAboutAgain(t *testing.T) {
	t.Parallel()
	request := rememberingRequest("https://client.example.test/callback")
	stored := remembers(t, webClient, request, request.Scopes...)
	require.Contains(t, stored.Scopes, "session.write")

	consent := asks(t, webClient, request, stored)
	assert.False(t, consent.Remembered)
	assert.Equal(t, []string{"user.read", "project.read", "user.write", "offline_access"}, consent.Selected)
}

// withoutSecretScopes is request without the scope that returns a
// credential, which always shows the step.
func withoutSecretScopes(request *domain.AuthRequest) *domain.AuthRequest {
	request.Scopes = slices.DeleteFunc(request.Scopes, func(scope string) bool { return scope == "session.write" })
	return request
}

// A client on the web whose person answered for every scope it asks skips
// the step, and is issued what was granted: no declined scope.
func TestFlowAuthRequests_RememberedConsentSkipsTheStepForAWebClient(t *testing.T) {
	t.Parallel()
	request := withoutSecretScopes(rememberingRequest("https://client.example.test/callback"))
	remembered := remembers(t, webClient, request, "user.read", "offline_access")

	consent := asks(t, webClient, request, remembered)
	assert.True(t, consent.Remembered)
	assert.Equal(t, []string{"user.read", "offline_access"}, consent.Granted)

	// A confidential client proves itself with its secret wherever it
	// returns to.
	confidential := domain.ApplicationClientDocument{Type: "confidential"}
	request = withoutSecretScopes(rememberingRequest(loopbackRedirect))
	remembered = remembers(t, confidential, request, "user.read")
	assert.True(t, asks(t, confidential, request, remembered).Remembered)
}

// A deployment whose people cannot reach revoking a consent skips no step: a
// remembered answer only ticks it, for a client that could otherwise skip.
func TestFlowAuthRequests_WithoutConsentSkipARememberedConsentTicksTheStep(t *testing.T) {
	t.Parallel()
	request := withoutSecretScopes(rememberingRequest("https://client.example.test/callback"))
	remembered := remembers(t, webClient, request, "user.read", "offline_access")

	w := newFlowAuthRequestWorld(t)
	w.sut = w.sut.WithoutConsentSkip()
	w.remembered = remembered
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
	w.client(webClient)
	consent, err := w.sut.Consent(t.Context(), flowAuthRequestInput)
	require.NoError(t, err)
	require.NotNil(t, consent, "the step is shown")
	assert.False(t, consent.Remembered)
	assert.Equal(t, []string{"user.read", "offline_access"}, consent.Selected, "with the person's last answer ticked")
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
		request.Prompt = []string{domain.AuthRequestPromptLogin, domain.AuthRequestPromptConsent}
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
	assert.Equal(t, []string{domain.ScopePersonalAccessTokenCreate, "user.read"}, remembered.Scopes, "the consent says what was granted")
	assert.Empty(t, remembered.Declined)

	consent := asks(t, confidential, request, remembered)
	assert.False(t, consent.Remembered)
	assert.Equal(t, []string{"user.read"}, consent.Selected, "and never ticked")
}

// A client whose document changed is another client to the person: the
// answers given to the one it was neither tick its step nor carry over into
// what the person answers it now.
func TestFlowAuthRequests_AChangedClientInheritsNoAnswer(t *testing.T) {
	t.Parallel()
	redirect := "https://client.example.test/callback"
	request := rememberingRequest(redirect)
	request.Scopes = []string{"user.read", "team.write", "user.delete"}
	before := remembers(t, webClient, request, "user.read", "team.write", "user.delete")

	changed := webClient
	changed.RedirectURIs = []string{redirect, "https://elsewhere.example.test/callback"}
	consent := asks(t, changed, request, before)
	assert.False(t, consent.Remembered)
	assert.Nil(t, consent.Selected, "the step starts as with nothing remembered")

	w := newFlowAuthRequestWorld(t)
	w.remembered = before
	narrower := rememberingRequest(redirect)
	narrower.Scopes = []string{"user.read"}
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(narrower, nil)
	w.client(changed)
	w.requests.issues("dep_1.the-code", nil)
	in := flowAuthRequestInput
	in.Scopes, in.Answered, in.ShownDigest = []string{"user.read"}, true, consent.Digest
	_, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)
	require.NotNil(t, w.put, "the answer for the client the step showed is remembered")
	assert.Equal(t, []string{"user.read"}, w.put.Scopes, "team.write and user.delete were the old client's")
	assert.NotEqual(t, before.ClientDigest, w.put.ClientDigest)
}

// Only a redirect that cannot answer on the person's device assures a client
// that holds no secret: an https URL on a loopback host, or on a host a
// browser resolves to the device, is asked each time.
func TestFlowAuthRequests_AnHTTPSAnswerOnTheDeviceIsNotAssured(t *testing.T) {
	t.Parallel()
	for _, redirect := range []string{
		"https://localhost:8443/cb",
		"https://localhost./cb",
		"https://app.localhost/cb",
		"https://127.0.0.1./cb",
		"https://127.1/cb",
		"https://2130706433/cb",
		"https://0x7f.1/cb",
		"https://0.0.0.0/cb",
		"https://[::1]:8443/cb",
	} {
		t.Run(redirect, func(t *testing.T) {
			t.Parallel()
			request := rememberingRequest(redirect)
			remembered := remembers(t, webClient, request, "user.read")
			consent := asks(t, webClient, request, remembered)
			assert.False(t, consent.Remembered, "any program on the device could be the one asking")
			assert.True(t, consent.Client.Loopback)
		})
	}
	// A DNS name and a canonical public address do assure it.
	for _, redirect := range []string{"https://agent.example.cafe/cb", "https://203.0.113.7/cb"} {
		request := withoutSecretScopes(rememberingRequest(redirect))
		remembered := remembers(t, webClient, request, "user.read")
		assert.True(t, asks(t, webClient, request, remembered).Remembered, redirect)
	}
}

// A first-party client is asked only for a scope granted on the step alone,
// which is never remembered: its answer stores nothing.
func TestFlowAuthRequests_AFirstPartyAnswerIsNotRemembered(t *testing.T) {
	t.Parallel()
	w := newFlowAuthRequestWorld(t)
	request := rememberingRequest("https://client.example.test/callback")
	request.Scopes = []string{"user.read", domain.ScopePersonalAccessTokenCreate}
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
	w.client(domain.ApplicationClientDocument{Type: "confidential", IsFirstParty: true})
	w.requests.issues("dep_1.the-code", nil)
	in := flowAuthRequestInput
	in.Scopes, in.Answered = []string{"user.read", domain.ScopePersonalAccessTokenCreate}, true
	_, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)
	assert.Nil(t, w.put)
}

// A first-party client on the person's device is asked as any other client
// there: its answer is remembered and ticks its next step, which still shows.
func TestFlowAuthRequests_AFirstPartyClientOnTheDeviceIsAskedEachTime(t *testing.T) {
	t.Parallel()
	client := domain.ApplicationClientDocument{Type: "public", IsFirstParty: true}
	request := withoutSecretScopes(rememberingRequest(loopbackRedirect))
	remembered := remembers(t, client, request, "user.read", "offline_access")

	consent := asks(t, client, request, remembered)
	assert.False(t, consent.Remembered)
	assert.Equal(t, []string{"user.read", "offline_access"}, consent.Selected)
}

func TestFlowAuthRequests_AFirstPartyClientOnTheDeviceLosesWithdrawnGrants(t *testing.T) {
	t.Parallel()
	client := domain.ApplicationClientDocument{Type: "public", IsFirstParty: true}
	request := withoutSecretScopes(rememberingRequest(loopbackRedirect))
	stored := remembers(t, client, request, "user.read", "user.write", "offline_access")

	w := newFlowAuthRequestWorld(t)
	w.remembered, w.held = stored, 1
	w.stmts.EXPECT().GetAuthRequest(gomock.Any(), "proj_1", "authreq_1").Return(request, nil)
	w.client(client)
	w.requests.issues("dep_1.the-code", nil)
	in := flowAuthRequestInput
	in.Scopes, in.Answered, in.ShownDigest = []string{"user.read"}, true, stored.ClientDigest
	_, err := w.sut.Answer(t.Context(), in)
	require.NoError(t, err)
	require.NotNil(t, w.put)
	assert.Equal(t, []string{"client_1"}, w.ended)
	assert.Equal(t, domain.EventTypeAuthTokenRevoked, w.events[len(w.events)-1].EventType)
}

// A request that names a scope a consent never remembers shows the step, to
// a client that could skip it otherwise, ticked as the person answered: a
// skip never leaves out a scope the request named.
func TestFlowAuthRequests_ANeverRememberedScopeShowsTheStep(t *testing.T) {
	t.Parallel()
	request := rememberingRequest("https://client.example.test/callback")
	remembered := remembers(t, webClient, request, "user.read", "session.write", "offline_access")

	consent := asks(t, webClient, request, remembered)
	assert.False(t, consent.Remembered)
	assert.Equal(t, []string{"user.read", "offline_access"}, consent.Selected, "session.write is never ticked")
}

// A client whose identity is not assured starts with no scope that deletes
// ticked, whatever the person granted it before; an assured client's step
// shows them as answered.
func TestFlowAuthRequests_ADeleteScopeStartsUntickedForAClientOnTheDevice(t *testing.T) {
	t.Parallel()
	request := rememberingRequest(loopbackRedirect)
	request.Scopes = []string{"user.read", "user.write", "user.delete", "offline_access"}
	remembered := remembers(t, loopbackClient, request, "user.read", "user.write", "user.delete", "offline_access")
	assert.Equal(t, []string{"user.read", "user.write", "offline_access"}, asks(t, loopbackClient, request, remembered).Selected)

	web := rememberingRequest("https://client.example.test/callback")
	web.Scopes = append(slices.Clone(request.Scopes), "team.read")
	remembered = remembers(t, webClient, web, "user.read", "user.write", "user.delete", "offline_access")
	web.Prompt = []string{domain.AuthRequestPromptConsent}
	assert.Equal(t, []string{"user.read", "user.write", "user.delete", "offline_access"}, asks(t, webClient, web, remembered).Selected)
}
