//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	iapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	api "go.zitadel.com/zitadel/v5/api"
)

// These tests connect a business customer's own OIDC provider to its team
// through setTeamConnection, then sign its people in through it end to end:
// the flow offers the team's connection, the submit redirects to a mock
// provider on a local listener, the real callback route exchanges the code,
// and the next render creates or finds the user.

// teamOktaSecret is a canary: it must reach the mock provider's token
// endpoint, and no response, event or log.
const teamOktaSecret = "canary-team-okta-9c41"

const teamOktaClientID = "okta-client-1"

// mockOkta is a customer's OIDC provider: discovery, keys, token and
// userinfo. Each sign-in's subject, email and verification are set by the
// test before the callback.
type mockOkta struct {
	srv *httptest.Server
	key *rsa.PrivateKey

	subject       string
	email         string
	emailVerified bool

	nonce       string
	challenge   string
	redirectURI string
	tokenCalls  int
}

func newMockOkta(t *testing.T) *mockOkta {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	m := &mockOkta{key: key, emailVerified: true}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		issuer := m.srv.URL
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                issuer,
				"authorization_endpoint":                issuer + "/authorize",
				"token_endpoint":                        issuer + "/token",
				"userinfo_endpoint":                     issuer + "/userinfo",
				"jwks_uri":                              issuer + "/keys",
				"response_types_supported":              []string{"code"},
				"subject_types_supported":               []string{"public"},
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/keys":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
				{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"},
			}})
		case "/token":
			m.tokenCalls++
			user, pass, ok := r.BasicAuth()
			assert.True(t, ok, "the exchange must authenticate")
			assert.Equal(t, teamOktaClientID, user)
			assert.Equal(t, teamOktaSecret, pass, "the secret is the one setTeamConnection stored")
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "okta-code", r.PostForm.Get("code"))
			assert.Equal(t, m.redirectURI, r.PostForm.Get("redirect_uri"))
			assert.Equal(t, m.challenge, oidc.NewSHACodeChallenge(r.PostForm.Get("code_verifier")))

			now := time.Now()
			payload, err := json.Marshal(map[string]any{
				"iss": issuer, "aud": teamOktaClientID, "sub": m.subject,
				"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": m.nonce,
			})
			require.NoError(t, err)
			signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
			require.NoError(t, err)
			jws, err := signer.Sign(payload)
			require.NoError(t, err)
			token, err := jws.CompactSerialize()
			require.NoError(t, err)
			_, _ = fmt.Fprintf(w, `{"access_token":"okta-access-token","token_type":"bearer","id_token":%q}`, token)
		case "/userinfo":
			assert.Contains(t, r.Header.Get("Authorization"), "okta-access-token")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub": m.subject, "email": m.email, "email_verified": m.emailVerified,
			})
		default:
			t.Errorf("unexpected provider request %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(m.srv.Close)
	return m
}

// teamSSOFixture is a project whose login flow offers team connections, a
// customer team, and that customer's mock Okta.
type teamSSOFixture struct {
	idpFixture
	team *domain.Team
	okta *mockOkta
}

const teamSSOLoginOrigin = "https://login.example.test"

func newTeamSSOFixture(t *testing.T) *teamSSOFixture {
	t.Helper()
	return newTeamSSOFixtureWithSchema(t, func(idpFixture) string { return defaultSchemaURL() })
}

// newTeamSSOFixtureWithSchema is newTeamSSOFixture whose login flow runs on
// the user schema schema returns for the new project.
func newTeamSSOFixtureWithSchema(t *testing.T, schema func(idpFixture) string) *teamSSOFixture {
	t.Helper()
	f := newIdpFixture(t)
	defResp, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		ProjectID:      f.projectID(),
		FlowDefinition: teamSSOLoginFlowDefinition(schema(f)),
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, helpers.MustMarshal(t, defResp))
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: f.project.ID,
		Name:      "Acme " + helpers.RandString(6),
	})
	require.NoError(t, err)
	admitLoginOrigin(t, f.project.ID)
	deployPrimary(t, f.project.ID)
	return &teamSSOFixture{idpFixture: f, team: team, okta: newMockOkta(t)}
}

// teamSSOLoginFlowDefinition offers team connections on its first step, as
// the zitadel-team-sso skill tells an agent to.
func teamSSOLoginFlowDefinition(userSchema string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "team-sso-login",
		UserSchema: userSchema,
		Purposes:   api.FlowDefinitionPurposes{"login": "identifier"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:            "identifier",
				Fields:          []string{"email"},
				TeamConnections: api.NewOptBool(true),
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit":              api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					"sso_authenticated":   api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					"user_already_exists": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("identifier")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}

func (f *teamSSOFixture) teamID() api.TeamID { return api.TeamID(f.team.ID) }

func (f *teamSSOFixture) slug() string { return domain.TeamConnectionSlug(f.team.ID) }

func (f *teamSSOFixture) oktaRequest(domains ...string) *api.SetTeamConnectionRequest {
	return &api.SetTeamConnectionRequest{
		Template:     api.NewOptSetTeamConnectionRequestTemplate(api.SetTeamConnectionRequestTemplateOkta),
		DisplayName:  api.NewOptString("Acme"),
		Issuer:       f.okta.srv.URL,
		ClientID:     teamOktaClientID,
		ClientSecret: api.NewOptString(teamOktaSecret),
		Domains:      domains,
	}
}

func (f *teamSSOFixture) set(t *testing.T, req *api.SetTeamConnectionRequest) api.SetTeamConnectionRes {
	t.Helper()
	resp, err := f.client.SetTeamConnection(t.Context(), req, api.SetTeamConnectionParams{TeamID: f.teamID()})
	require.NoError(t, err)
	return resp
}

func (f *teamSSOFixture) connect(t *testing.T, domains ...string) *api.TeamConnection {
	t.Helper()
	resp := f.set(t, f.oktaRequest(domains...))
	require.IsType(t, &api.TeamConnection{}, resp, helpers.MustMarshal(t, resp))
	return resp.(*api.TeamConnection)
}

// startFlow starts a login flow with the page's hints.
func (f *teamSSOFixture) startFlow(t *testing.T, hint api.FlowHint) (ssoFlow, *api.FlowResponse) {
	t.Helper()
	resp, err := f.client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		ProjectID: f.projectID(),
		Purpose:   api.CreateFlowRequestPurposeLogin,
		Hint:      api.NewOptFlowHint(hint),
	}, api.CreateFlowParams{})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	created := resp.(*api.FlowResponseHeaders)
	zflow := mustExtractZflow(t, created.SetCookie)
	return ssoFlow{
		id:        created.Response.ID,
		zflow:     zflow,
		attemptID: openFlowState(t, f.project.ID, zflow).AuthAttemptID,
	}, &created.Response
}

func (f *teamSSOFixture) getStep(t *testing.T, flow ssoFlow) api.GetFlowStepRes {
	t.Helper()
	resp, err := f.client.GetFlowStep(helpers.WithFlowCookie(t.Context(), flow.zflow), api.GetFlowStepParams{FlowID: flow.id})
	require.NoError(t, err)
	return resp
}

// submitSSO picks provider on the flow's step and returns the response.
func (f *teamSSOFixture) submitSSO(t *testing.T, flow ssoFlow, provider string) *http.Response {
	t.Helper()
	submission := api.FlowSubmitRequest{
		Action:        "sso",
		SSOProviderID: api.NewOptString(provider),
		ReturnTarget:  api.NewOptString(teamSSOLoginOrigin + "/login?flow=" + flow.id),
	}
	body, err := submission.MarshalJSON()
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		harness.APIBaseURL(t)+"/flows/"+flow.id+"/submit", strings.NewReader(string(body)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", teamSSOLoginOrigin)
	req.AddCookie(&http.Cookie{Name: iapi.FlowCookieName(flow.id), Value: flow.zflow})
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// signInAtOkta submits the team's connection, plays the person signing in
// at the provider, and follows the provider's redirect back to the callback.
func (f *teamSSOFixture) signInAtOkta(t *testing.T, flow ssoFlow, subject, email string) {
	t.Helper()
	resp := f.submitSSO(t, flow, f.slug())
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(respBody))
	var ok api.FlowResponse
	require.NoError(t, ok.UnmarshalJSON(respBody), string(respBody))
	require.True(t, ok.Step.RedirectURL.IsSet(), string(respBody))
	redirect := ok.Step.RedirectURL.Value
	assert.Equal(t, f.okta.srv.URL+"/authorize", redirect.Scheme+"://"+redirect.Host+redirect.Path,
		"the browser goes to the customer's provider, found through its discovery document")

	var binding *http.Cookie
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "__Host-_zsso" {
			binding = cookie
		}
	}
	require.NotNil(t, binding, "the submit binds the browser")

	query := redirect.Query()
	assert.Equal(t, teamOktaClientID, query.Get("client_id"))
	f.okta.nonce = query.Get("nonce")
	f.okta.challenge = query.Get("code_challenge")
	f.okta.redirectURI = query.Get("redirect_uri")
	require.Equal(t, teamSSOLoginOrigin+iapi.IDPCallbackPath(f.slug()), f.okta.redirectURI)
	f.okta.subject, f.okta.email = subject, email

	callbackURL, err := url.Parse(f.okta.redirectURI)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		harness.EnsureTestServer(t).URL+callbackURL.Path+"?state="+url.QueryEscape(query.Get("state"))+"&code=okta-code", nil)
	require.NoError(t, err)
	req.AddCookie(binding)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	back, err := client.Do(req)
	require.NoError(t, err)
	defer back.Body.Close()
	backBody, err := io.ReadAll(back.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusSeeOther, back.StatusCode, string(backBody))
	assert.Equal(t, teamSSOLoginOrigin+"/login?flow="+flow.id, back.Header.Get("Location"))
}

func (f *teamSSOFixture) linkFor(t *testing.T, connectionID, subject string) (*domain.IDPIdentityLink, error) {
	t.Helper()
	return harness.EnsureServiceDB(t).Statements().GetIDPIdentityLink(t.Context(), database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), f.project.ID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldConnectionID), connectionID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldSubject), subject),
	))
}

func (f *teamSSOFixture) userByEmail(t *testing.T, email string) (*domain.User, error) {
	t.Helper()
	return harness.EnsureUserFixture(t).GetByAttributes(t.Context(), f.project.ID, []domain.Attribute{{Key: "email", Value: email}})
}

func stepProviderIDs(providers []api.SSOProvider) []string {
	ids := make([]string, 0, len(providers))
	for _, p := range providers {
		ids = append(ids, p.ID)
	}
	return ids
}

// The lane's story: an agent connects the customer's Okta to the customer's
// team with one call, and the customer's people sign in through it.
func TestTeamConnectionSignsTheTeamsPeopleIn(t *testing.T) {
	f := newTeamSSOFixture(t)
	connection := f.connect(t, "Acme.example", "acme.example")

	assert.Equal(t, f.team.ID, connection.TeamID)
	assert.Equal(t, f.slug(), connection.Slug)
	assert.Equal(t, []string{"acme.example"}, connection.Domains, "domains are lowercased and deduplicated")
	assert.True(t, connection.Enabled, "a connection is on unless the call says otherwise")
	assert.True(t, connection.ClientSecretSet)
	assert.Equal(t, "okta", connection.Template)
	assert.Equal(t, []string{"openid", "profile", "email"}, connection.Scopes)
	assert.ElementsMatch(t, []string{
		teamSSOLoginOrigin + iapi.IDPCallbackPath(f.slug()),
		primaryOriginForTests + iapi.IDPCallbackPath(f.slug()),
	}, connection.RedirectUris, "one redirect URI per primary origin, to register at the provider")
	assert.NotContains(t, helpers.MustMarshal(t, connection), teamOktaSecret, "the secret is write-only")

	// No release and no login config change: the email's domain reaches
	// the connection on the next sign-in.
	flow, started := f.startFlow(t, api.FlowHint{LoginName: api.NewOptString("alice@acme.example")})
	require.Equal(t, "identifier", started.Step.Name)
	require.Equal(t, []api.SSOProvider{{ID: f.slug(), Name: "Acme", Template: "okta"}}, started.Step.SSOProviders)

	f.signInAtOkta(t, flow, "okta-sub-alice", "alice@acme.example")
	assert.Equal(t, 1, f.okta.tokenCalls)

	requireAuthenticated(t, f.getStep(t, flow))
	user, err := f.userByEmail(t, "alice@acme.example")
	require.NoError(t, err, "a person new to the project gets an account")
	require.NotNil(t, user.LifecycleOwnerTeamID, "the team owns the account it created")
	assert.Equal(t, f.team.ID, *user.LifecycleOwnerTeamID)
	membership, err := harness.EnsureServiceDB(t).Statements().GetTeamMembership(t.Context(), f.project.ID, f.team.ID, user.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.MembershipStatusActive, membership.Status)
	link, err := f.linkFor(t, connection.IdpID, "okta-sub-alice")
	require.NoError(t, err)
	assert.Equal(t, user.ID, link.UserID)

	// Alice comes back: her subject finds the account the link holds.
	again, _ := f.startFlow(t, api.FlowHint{LoginName: api.NewOptString("alice@acme.example")})
	f.signInAtOkta(t, again, "okta-sub-alice", "alice@acme.example")
	requireAuthenticated(t, f.getStep(t, again))
	userFactor, ok := domain.CheckAs[*domain.AuthFactorUser](f.attemptOf(t, again), domain.AuthCheckTypeUser)
	require.True(t, ok)
	assert.Equal(t, user.ID, userFactor.UserID)

	assert.NotContains(t, harness.ServerLog(), teamOktaSecret, "the secret reaches no log")
}

func (f *teamSSOFixture) attemptOf(t *testing.T, flow ssoFlow) *domain.AuthAttempt {
	t.Helper()
	attempt, err := harness.EnsureServiceDB(t).Statements().GetAuthAttemptByID(t.Context(), f.project.ID, flow.attemptID)
	require.NoError(t, err)
	return attempt
}

// A page that knows the customer hints the team, and its connection is
// offered whatever email is typed; it still creates no account outside the
// team's domains.
func TestTeamConnectionByHintCreatesNoOneOutsideItsDomains(t *testing.T) {
	f := newTeamSSOFixture(t)
	f.connect(t, "acme.example")

	_, noHint := f.startFlow(t, api.FlowHint{LoginName: api.NewOptString("bob@elsewhere.example")})
	assert.Empty(t, noHint.Step.SSOProviders, "another domain is not offered the team's connection")

	flow, started := f.startFlow(t, api.FlowHint{TeamID: api.NewOptString(f.team.ID)})
	require.Equal(t, []string{f.slug()}, stepProviderIDs(started.Step.SSOProviders))

	f.signInAtOkta(t, flow, "okta-sub-bob", "bob@elsewhere.example")
	resp := f.getStep(t, flow)
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	step := resp.(*api.FlowResponseHeaders).Response.Step
	assert.Equal(t, "identifier", step.Name)
	assert.Equal(t, flowengine.StepErrorSSOCreationDisabled, step.Error.Value)
	_, err := f.userByEmail(t, "bob@elsewhere.example")
	assert.ErrorIs(t, err, new(database.NoRowFoundError), "no account for an email outside the team's domains")
}

// The provider not vouching for the email is no proof the person holds the
// domain's address.
func TestTeamConnectionCreatesNoOneWithAnUnverifiedEmail(t *testing.T) {
	f := newTeamSSOFixture(t)
	f.connect(t, "acme.example")
	f.okta.emailVerified = false

	flow, _ := f.startFlow(t, api.FlowHint{LoginName: api.NewOptString("carol@acme.example")})
	f.signInAtOkta(t, flow, "okta-sub-carol", "carol@acme.example")
	resp := f.getStep(t, flow)
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	assert.Equal(t, flowengine.StepErrorSSOCreationDisabled, resp.(*api.FlowResponseHeaders).Response.Step.Error.Value)
	_, err := f.userByEmail(t, "carol@acme.example")
	assert.ErrorIs(t, err, new(database.NoRowFoundError))
}

// An account that has the email already, made another way, is not taken
// over by the match: the flow binds it only as far as asking the person to
// prove it, and links nothing.
func TestTeamConnectionNeverTakesOverAnExistingAccount(t *testing.T) {
	f := newTeamSSOFixture(t)
	connection := f.connect(t, "acme.example")
	existing := "user_" + helpers.RandString(8)
	createAttemptUser(t, f.project, f.team, defaultSchemaURL(), existing, map[string]string{"email": "dave@acme.example"})

	flow, _ := f.startFlow(t, api.FlowHint{LoginName: api.NewOptString("dave@acme.example")})
	f.signInAtOkta(t, flow, "okta-sub-attacker", "dave@acme.example")
	resp := f.getStep(t, flow)
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	got := resp.(*api.FlowResponseHeaders).Response
	assert.Equal(t, "identifier", got.Step.Name, "user_already_exists asks for another proof")
	assert.False(t, got.HandoffToken.Set, "the provider's word alone signs no one in to an existing account")
	_, err := f.linkFor(t, connection.IdpID, "okta-sub-attacker")
	assert.ErrorIs(t, err, new(database.NoRowFoundError), "nothing links the provider's subject to the account")
}

// With an email unique per team, the account a team admin made before the
// person's first sign-in holds the email in the team's scope, the scope the
// connection would create in: the sign-in asks for that account's proof, as
// for a project-unique email, rather than failing to create a second one.
func TestTeamConnectionFindsTheTeamsExistingAccountWithATeamUniqueEmail(t *testing.T) {
	var schemaURL string
	f := newTeamSSOFixtureWithSchema(t, func(f idpFixture) string {
		schemaURL = harness.CreateUserSchema(t, f.project, `{
			"title": "TeamUniqueEmailUser",
			"metaSchema": "https://test.example.schemas.com/schemas/user-schema.json",
			"$id": "https://team-unique-email.example.com/schemas/user.json",
			"kind": "user-schema",
			"objectType": "team-unique-email-user",
			"type": "object",
			"x-identifier": "handle",
			"x-auth-methods": {"password": {"enabled": true}},
			"required": ["email"],
			"properties": {
				"handle": {"type": "string", "x-unique": "project"},
				"email":  {"type": "string", "format": "email", "x-unique": "team"}
			}
		}`)
		return schemaURL
	})
	connection := f.connect(t, "acme.example")
	email, err := domain.NewCreateAttribute("email", "gina@acme.example", domain.AttributeUniquenessTeam)
	require.NoError(t, err)
	existing := "user_" + helpers.RandString(8)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:            f.project.ID,
		SchemaURL:            schemaURL,
		ID:                   existing,
		LifecycleOwnerTeamID: &f.team.ID,
		Attributes:           domain.CreateAttributes{*email},
	}))

	flow, _ := f.startFlow(t, api.FlowHint{LoginName: api.NewOptString("gina@acme.example")})
	f.signInAtOkta(t, flow, "okta-sub-gina", "gina@acme.example")
	resp := f.getStep(t, flow)
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	got := resp.(*api.FlowResponseHeaders).Response
	assert.Equal(t, "identifier", got.Step.Name, "user_already_exists asks for the account's proof")
	assert.False(t, got.HandoffToken.Set)
	userFactor, ok := domain.CheckAs[*domain.AuthFactorUser](f.attemptOf(t, flow), domain.AuthCheckTypeUser)
	require.True(t, ok)
	assert.Equal(t, existing, userFactor.UserID, "the team's account is the one asked for")
	_, err = f.linkFor(t, connection.IdpID, "okta-sub-gina")
	assert.ErrorIs(t, err, new(database.NoRowFoundError))
}

// Turned off, the connection is offered to no one, a submit naming it is
// refused, and a sign-in already at the provider ends at the callback.
func TestTeamConnectionTurnedOff(t *testing.T) {
	f := newTeamSSOFixture(t)
	f.connect(t, "acme.example")

	inFlight, _ := f.startFlow(t, api.FlowHint{LoginName: api.NewOptString("erin@acme.example")})
	resp := f.submitSSO(t, inFlight, f.slug())
	require.Equal(t, http.StatusOK, resp.StatusCode)

	off := f.oktaRequest("acme.example")
	off.ClientSecret = api.OptString{}
	off.Enabled = api.NewOptBool(false)
	updated := f.set(t, off)
	require.IsType(t, &api.TeamConnection{}, updated, helpers.MustMarshal(t, updated))
	assert.False(t, updated.(*api.TeamConnection).Enabled)
	assert.True(t, updated.(*api.TeamConnection).ClientSecretSet, "a write without a secret keeps the stored one")

	flow, started := f.startFlow(t, api.FlowHint{LoginName: api.NewOptString("erin@acme.example")})
	assert.Empty(t, started.Step.SSOProviders)
	refused := f.submitSSO(t, flow, f.slug())
	assert.Equal(t, http.StatusBadRequest, refused.StatusCode, "a provider the step does not offer is refused")
	_, err := f.userByEmail(t, "erin@acme.example")
	assert.ErrorIs(t, err, new(database.NoRowFoundError))
}

func TestSetTeamConnectionAnswers(t *testing.T) {
	f := newTeamSSOFixture(t)

	t.Run("no connection yet", func(t *testing.T) {
		resp, err := f.client.GetTeamConnection(t.Context(), api.GetTeamConnectionParams{TeamID: f.teamID()})
		require.NoError(t, err)
		require.IsType(t, &api.GetTeamConnectionNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Contains(t, helpers.MustMarshal(t, resp), "team.connection_not_found")
	})

	t.Run("the first write needs the secret", func(t *testing.T) {
		req := f.oktaRequest("acme.example")
		req.ClientSecret = api.OptString{}
		resp := f.set(t, req)
		require.IsType(t, &api.SetTeamConnectionBadRequest{}, resp, helpers.MustMarshal(t, resp))
		assert.Contains(t, helpers.MustMarshal(t, resp), "team.connection_secret_required")
	})

	connected := f.connect(t, "acme.example")

	t.Run("get answers what set stored, without the secret", func(t *testing.T) {
		resp, err := f.client.GetTeamConnection(t.Context(), api.GetTeamConnectionParams{TeamID: f.teamID()})
		require.NoError(t, err)
		require.IsType(t, &api.TeamConnection{}, resp, helpers.MustMarshal(t, resp))
		got := resp.(*api.TeamConnection)
		assert.Equal(t, connected.RevisionID, got.RevisionID)
		assert.Equal(t, f.okta.srv.URL, got.Issuer)
		assert.Equal(t, teamOktaClientID, got.ClientID)
		assert.NotContains(t, helpers.MustMarshal(t, resp), teamOktaSecret)
	})

	t.Run("the same connection again appends no revision", func(t *testing.T) {
		req := f.oktaRequest("acme.example")
		req.ClientSecret = api.OptString{}
		resp := f.set(t, req)
		require.IsType(t, &api.TeamConnection{}, resp, helpers.MustMarshal(t, resp))
		again := resp.(*api.TeamConnection)
		assert.Equal(t, connected.RevisionID, again.RevisionID)
		assert.Equal(t, connected.UpdatedAt, again.UpdatedAt, "nothing changed, so nothing was written")
	})

	t.Run("the issuer is fixed", func(t *testing.T) {
		req := f.oktaRequest("acme.example")
		req.Issuer = "https://other.okta.example"
		resp := f.set(t, req)
		require.IsType(t, &api.SetTeamConnectionBadRequest{}, resp, helpers.MustMarshal(t, resp))
		assert.Contains(t, helpers.MustMarshal(t, resp), "idp.field_immutable")
	})

	t.Run("another team's domain is refused", func(t *testing.T) {
		other, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
			ProjectID: f.project.ID,
			Name:      "Other " + helpers.RandString(6),
		})
		require.NoError(t, err)
		resp, err := f.client.SetTeamConnection(t.Context(), f.oktaRequest("acme.example"), api.SetTeamConnectionParams{TeamID: api.TeamID(other.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.SetTeamConnectionConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Contains(t, helpers.MustMarshal(t, resp), "team.connection_domain_taken")
	})

	t.Run("a change of the document alone is written", func(t *testing.T) {
		req := f.oktaRequest("acme.example")
		req.ClientSecret = api.OptString{}
		req.DisplayName = api.NewOptString("Acme Corp")
		resp := f.set(t, req)
		require.IsType(t, &api.TeamConnection{}, resp, helpers.MustMarshal(t, resp))
		renamed := resp.(*api.TeamConnection)
		assert.NotEqual(t, connected.RevisionID, renamed.RevisionID)
		assert.Equal(t, "Acme Corp", renamed.DisplayName)
		// The API answers times in seconds: the event the next subtest
		// counts shows the write.
	})

	t.Run("the change is an event, without the secret", func(t *testing.T) {
		// A project's events are listed once it has an owning team (ADR 046).
		claimProject(t, string(f.projectID()))
		resp, err := f.client.ListEvents(t.Context(), api.ListEventsParams{
			ProjectID: f.projectID(),
			EventType: []string{string(domain.EventTypeTeamConnectionUpdated)},
		})
		require.NoError(t, err)
		require.IsType(t, &api.ListEventsResponse{}, resp, helpers.MustMarshal(t, resp))
		events := resp.(*api.ListEventsResponse).Events
		assert.Len(t, events, 2, "one event per change: the unchanged write and the refused ones wrote none")
		body := helpers.MustMarshal(t, resp)
		assert.Contains(t, body, connected.IdpID)
		assert.Contains(t, body, `"client_secret_changed":true`)
		assert.Contains(t, body, `"client_secret_changed":false`)
		assert.NotContains(t, body, teamOktaSecret)
	})

	t.Run("a deleted team frees its domains", func(t *testing.T) {
		deleted, err := f.client.DeactivateTeam(t.Context(), api.DeactivateTeamParams{TeamID: f.teamID()})
		require.NoError(t, err)
		require.IsType(t, &api.DeactivateTeamNoContent{}, deleted, helpers.MustMarshal(t, deleted))
		next, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
			ProjectID: f.project.ID,
			Name:      "Acme again " + helpers.RandString(6),
		})
		require.NoError(t, err)
		resp, err := f.client.SetTeamConnection(t.Context(), f.oktaRequest("acme.example"), api.SetTeamConnectionParams{TeamID: api.TeamID(next.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.TeamConnection{}, resp, helpers.MustMarshal(t, resp))
	})
}
