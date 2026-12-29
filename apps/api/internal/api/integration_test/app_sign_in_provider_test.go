//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// everyAction is a login page that can show whatever the server asks for.
var everyAction = api.SignInCan{
	api.SignInActionTypePassword, api.SignInActionTypePasskey, api.SignInActionTypePasskeyRegister,
	api.SignInActionTypeRedirect, api.SignInActionTypeCollect,
}

// TestAppSignInWithProvider covers the sign-in with an identity provider on a
// login the application draws: through the provider and back, for a stranger,
// for somebody the project knows, and for every answer that leads nowhere.
func TestAppSignInWithProvider(t *testing.T) {
	t.Parallel()
	const (
		email    = "ada@example.com"
		password = "correct-horse-battery-staple"
	)
	open := api.UserCreateConfig{Open: api.NewOptBool(true)}
	verified := map[string]any{"email": email, "email_verified": true}

	t.Run("a stranger gets an account and comes back to it", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified

		start := app.start(t, everyAction)
		require.Equal(t, []api.SignInActionType{api.SignInActionTypePassword, api.SignInActionTypePasskey, api.SignInActionTypeRedirect}, actionTypes(start))
		offer := start.Actions[2]
		assert.Equal(t, api.SignInConnection{Slug: "google", Name: "Google"}, offer.Connection.Value)
		assert.False(t, offer.URL.Set, "the person did not choose the provider yet")

		app.done(t, app.throughProvider(t, start.AttemptID.Value))
		require.Len(t, app.users(t, email), 1)

		// The provider account is the person's, whatever address it has now.
		app.provider.claims = map[string]any{"email": "other@example.com", "email_verified": true}
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
		assert.Empty(t, app.users(t, "other@example.com"))
	})

	t.Run("the sign-up page offers the provider too", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		res := app.createSignUp(t, &api.CreateSignUpRequest{Can: everyAction})
		require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
		page := res.(*api.SignInResponse)
		require.Equal(t, []api.SignInActionType{api.SignInActionTypePassword, api.SignInActionTypePasskeyRegister, api.SignInActionTypeRedirect}, actionTypes(page))
		app.done(t, app.throughProvider(t, page.AttemptID.Value))
		assert.Len(t, app.users(t, email), 1)
	})

	t.Run("what the provider does not say is asked for", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, func(doc map[string]any) {
			doc["required"] = []string{"email", "username"}
			doc["properties"].(map[string]any)["username"] = map[string]any{"type": "string", "minLength": 3}
		})
		app.provider.claims = verified

		// A page without a screen for it is told so, and nothing is created.
		app.refused(t, app.throughProvider(t, app.start(t, api.SignInCan{api.SignInActionTypeRedirect}).AttemptID.Value), "sign_in.action_not_supported")

		attempt := app.start(t, everyAction).AttemptID.Value
		page := app.asks(t, app.throughProvider(t, attempt), api.SignInActionTypeCollect)
		require.Len(t, page.Fields, 2)
		assert.Equal(t, "email", page.Fields[0].Name)
		assert.Equal(t, email, page.Fields[0].Value.Value)
		assert.True(t, page.Fields[0].ReadOnly.Value, "the provider verified it")
		assert.Equal(t, "username", page.Fields[1].Name)
		assert.False(t, page.Fields[1].Value.Set)

		app.refused(t, app.collect(t, attempt, map[string]string{"email": "eve@example.com", "username": "ada"}), "req.invalid")
		app.refused(t, app.collect(t, attempt, map[string]string{"email": email, "username": "a"}), "req.invalid")
		assert.Empty(t, app.users(t, email))
		app.asks(t, app.verify(t, attempt, ""), api.SignInActionTypeCollect)
		app.done(t, app.collect(t, attempt, map[string]string{"username": "ada"}))
		assert.Len(t, app.users(t, email), 1)
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
	})

	t.Run("an address somebody has is theirs to prove", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		app.done(t, app.signUpWithPassword(t, email, password))

		attempt := app.start(t, everyAction).AttemptID.Value
		page := app.asks(t, app.throughProvider(t, attempt), api.SignInActionTypePassword)
		assert.Equal(t, api.SignInResponseReasonAccountExists, page.Reason.Value)
		assert.False(t, page.SignUpOpen.Set)
		identifier := page.Actions[0].Identifier.Value
		assert.Equal(t, email, identifier.Value.Value)
		assert.True(t, identifier.ReadOnly.Value)
		app.refused(t, app.prove(t, attempt, "", "a guess"), "sign_in.refused")
		app.asks(t, app.verify(t, attempt, ""), api.SignInActionTypePassword)
		app.done(t, app.prove(t, attempt, "", password))
		assert.Len(t, app.users(t, email), 1)

		// Proving the account once links nothing, so the provider still opens
		// nothing.
		app.asks(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value), api.SignInActionTypePassword)

		// Of an address the provider did not verify, the page learns nothing.
		app.provider.claims = map[string]any{"email": email}
		page = app.asks(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value), api.SignInActionTypePassword)
		assert.False(t, page.Actions[0].Identifier.Set)
	})

	t.Run("the owner of an address proves it with their passkey", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		step := app.asks(t, app.signUpWithPassword(t, email, ""), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)
		authenticator.Options.UserHandle = []byte(app.users(t, email)[0])

		res := app.throughProvider(t, app.start(t, everyAction).AttemptID.Value)
		require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
		step = res.(*api.SignInResponse)
		require.Equal(t, []api.SignInActionType{api.SignInActionTypePassword, api.SignInActionTypePasskey}, actionTypes(step))
		request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, step.Actions[1].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)))
	})

	t.Run("a refusal of the provider is told once", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		attempt := app.start(t, everyAction).AttemptID.Value

		app.comeBack(t, app.leave(t, attempt), "error=access_denied")
		app.refused(t, app.verify(t, attempt, ""), "sign_in.provider_cancelled")
		again := app.verify(t, attempt, "")
		require.IsType(t, &api.SignInResponse{}, again, helpers.MustMarshal(t, again))
		assert.Len(t, again.(*api.SignInResponse).Actions, 3)

		app.provider.down = true
		app.refused(t, app.throughProvider(t, attempt), "sign_in.provider_failed")
		app.provider.down = false
		app.done(t, app.throughProvider(t, attempt))
	})

	t.Run("a provider account nobody may sign up with", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))

		app.publishSignUp(t, api.UserCreateConfig{Open: api.NewOptBool(false)})
		deployPrimary(t, app.project.ID)
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
		app.provider.subject, app.provider.claims = "sub-2", map[string]any{"email": "eve@example.com", "email_verified": true}
		attempt := app.start(t, everyAction).AttemptID.Value
		app.refused(t, app.throughProvider(t, attempt), "sign_in.no_account")
		assert.Empty(t, app.users(t, "eve@example.com"))
		app.provider.claims = nil
		app.refused(t, app.throughProvider(t, attempt), "sign_in.no_account")
		app.provider.claims = map[string]any{"email": "eve@example.com", "email_verified": true}

		app.publishSignUp(t, open)
		connection := appConnection(app.provider)
		connection.Provisioning = api.NewOptConnectionProvisioning(api.ConnectionProvisioning{
			Creation: api.NewOptConnectionProvisioningCreation(api.ConnectionProvisioningCreationDisabled),
		})
		app.publishConnection(t, connection)
		deployPrimary(t, app.project.ID)
		app.refused(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value), "sign_in.no_account")
		assert.Empty(t, app.users(t, "eve@example.com"))
	})

	t.Run("a page that cannot redirect", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		// One that says nothing is an older one, which knows no providers.
		assert.Equal(t, []api.SignInActionType{api.SignInActionTypePassword, api.SignInActionTypePasskey}, actionTypes(app.startSignIn(t)))

		publishProviderSchema(t, app.project, func(doc map[string]any) {
			doc["$id"] = "https://shop.example.com/schemas/provider-only.json"
			doc["x-auth-methods"] = map[string]any{"sso": map[string]any{"enabled": true, "providers": []string{"google"}}}
		})
		deployPrimary(t, app.project.ID)
		app.refused(t, app.createSignIn(t, &api.CreateSignInRequest{}), "sign_in.action_not_supported")
		assert.Equal(t, []api.SignInActionType{api.SignInActionTypeRedirect}, actionTypes(app.start(t, everyAction)))
	})

	t.Run("a provider the person's own user schema turned off is refused", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))

		// Another schema of the project keeps the provider on.
		publishProviderSchema(t, app.project, func(doc map[string]any) {
			doc["$id"], doc["objectType"] = "https://shop.example.com/schemas/partner.json", "partner"
		})
		publishProviderSchema(t, app.project, func(doc map[string]any) {
			doc["$id"] = "https://shop.example.com/schemas/without-provider.json"
			delete(doc["x-auth-methods"].(map[string]any), "sso")
		})
		deployPrimary(t, app.project.ID)
		attempt := app.start(t, everyAction).AttemptID.Value
		app.refused(t, app.throughProvider(t, attempt), "sign_in.refused")
		app.refused(t, app.verify(t, attempt, ""), "sign_in.refused")
	})

	t.Run("a second factor applies after a provider", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil, publishMFAPolicies)
		app.provider.claims = verified
		step := app.asks(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *creation)))
	})

	t.Run("a provider makes no account that cannot set up the second factor", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil, publishMFAPolicies)
		app.provider.claims = verified
		withoutPasskeys := api.SignInCan{api.SignInActionTypePassword, api.SignInActionTypeRedirect, api.SignInActionTypeCollect}
		app.refused(t, app.throughProvider(t, app.start(t, withoutPasskeys).AttemptID.Value), "sign_in.action_not_supported")
		assert.Empty(t, app.users(t, "ada@example.com"))
		app.asks(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value), api.SignInActionTypePasskeyRegister)
	})

	t.Run("only the browser that left comes back", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		attempt := app.start(t, everyAction).AttemptID.Value
		trip := app.leave(t, attempt)
		assert.Equal(t, "__Host-_zsso", trip.cookie.Name)
		assert.True(t, trip.cookie.Secure && trip.cookie.HttpOnly)

		assert.Equal(t, http.StatusBadRequest, ssoCallback(t, trip.path, trip.query("code=the-code")).StatusCode)
		assert.Zero(t, app.provider.tokenCalls)
		res := app.verify(t, attempt, "")
		require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
		assert.Equal(t, api.SignInResponseStateInProgress, res.(*api.SignInResponse).State)
		app.comeBack(t, trip, "code=the-code")
		app.done(t, app.verify(t, attempt, ""))
	})

	t.Run("a redirect stays with the application and its providers", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		attempt := app.start(t, everyAction).AttemptID.Value
		for _, elsewhere := range []string{"https://evil.example.com/login", "/login", "https://shop.example.com@evil.example.com/", "javascript:alert(1)"} {
			app.refused(t, app.redirect(t, attempt, "google", elsewhere), "req.invalid")
		}
		app.refused(t, app.redirect(t, attempt, "github", app.origin+"/login"), "sign_in.method_not_allowed")
	})
}

// TestAppSignInSetsUpAPasskeyAfterAProvider is ADR 097 §4.5, rule 5: a provider
// may send somebody back from an older session of its own without asking them
// for anything, and that is no reason to add a passkey to their account.
func TestAppSignInSetsUpAPasskeyAfterAProvider(t *testing.T) {
	t.Parallel()
	verified := map[string]any{"email": "ada@example.com", "email_verified": true}
	// returning is an app that wants a second factor now, and the attempt of
	// somebody who has an account from their provider and nothing else.
	returning := func(t *testing.T, signedInAt time.Time) (*providerApp, api.AttemptID) {
		t.Helper()
		app := newProviderApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)}, nil)
		app.provider.claims = verified
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
		publishMFAPolicies(t, app.project)
		deployPrimary(t, app.project.ID)

		app.provider.signedInAt = signedInAt
		attempt := app.start(t, everyAction).AttemptID.Value
		res := app.throughProvider(t, attempt)
		assert.Empty(t, app.provider.maxAge, "nobody is asked for more before it is needed")
		if signedInAt.IsZero() || time.Since(signedInAt) > time.Minute {
			step := app.asks(t, res, api.SignInActionTypeRedirect)
			assert.Equal(t, api.SignInResponseReasonProofAgain, step.Reason.Value)
			assert.Equal(t, "google", step.Actions[0].Connection.Value.Slug)
		} else {
			app.asks(t, res, api.SignInActionTypePasskeyRegister)
		}
		return app, attempt
	}

	t.Run("who signed in there just now sets one up", func(t *testing.T) {
		t.Parallel()
		app, _ := returning(t, time.Now())
		assert.Empty(t, enrollmentRefusals(t, app.project.ID))
	})

	t.Run("who was remembered there signs in there again", func(t *testing.T) {
		t.Parallel()
		app, attempt := returning(t, time.Now().Add(-time.Hour))
		app.provider.asksAgain = true

		app.provider.subject = "sub-of-a-friend"
		app.refused(t, app.throughProvider(t, attempt), "sign_in.provider_account_mismatch")
		assert.Equal(t, "0", app.provider.maxAge)
		app.asks(t, app.verify(t, attempt, ""), api.SignInActionTypeRedirect)

		app.provider.subject = "sub-1"
		app.asks(t, app.throughProvider(t, attempt), api.SignInActionTypePasskeyRegister)
		assert.Empty(t, enrollmentRefusals(t, app.project.ID))
	})

	t.Run("a provider that does not say when they signed in", func(t *testing.T) {
		t.Parallel()
		app, attempt := returning(t, time.Time{})
		assert.Empty(t, enrollmentRefusals(t, app.project.ID))
		app.refused(t, app.throughProvider(t, attempt), "att.unmet_authentication_requirements")
		refusals := enrollmentRefusals(t, app.project.ID)
		require.Len(t, refusals, 1)
		assert.Contains(t, string(refusals[0].Payload), domain.PasskeyEnrollmentRefusedExternalSignInNotRecent)
		app.asks(t, app.verify(t, attempt, ""), api.SignInActionTypeRedirect)
	})

	t.Run("whose account the provider just made needs no second trip", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)}, nil, publishMFAPolicies)
		app.provider.claims = verified
		attempt := app.start(t, everyAction).AttemptID.Value
		app.asks(t, app.throughProvider(t, attempt), api.SignInActionTypePasskeyRegister)
		app.asks(t, app.throughProvider(t, attempt), api.SignInActionTypePasskeyRegister)
	})
}

// TestAppSignInKnowsAProviderAccount is whom a provider account belongs to:
// one person, for as long as they have it, whatever the project publishes.
func TestAppSignInKnowsAProviderAccount(t *testing.T) {
	t.Parallel()
	const (
		email    = "ada@example.com"
		password = "correct-horse-battery-staple"
	)
	open := api.UserCreateConfig{Open: api.NewOptBool(true)}
	verified := map[string]any{"email": email, "email_verified": true}
	// republish is a later revision of the user schema and of the connection.
	republish := func(t *testing.T, app *providerApp) {
		t.Helper()
		publishProviderSchema(t, app.project, func(doc map[string]any) {
			doc["$id"] = "https://shop.example.com/schemas/revised.json"
			doc["properties"].(map[string]any)["nickname"] = map[string]any{"type": "string"}
		})
		connection := appConnection(app.provider)
		connection.DisplayName = "Google Workspace"
		app.publishConnection(t, connection)
		deployPrimary(t, app.project.ID)
		assert.Equal(t, "Google Workspace", app.start(t, everyAction).Actions[2].Connection.Value.Name)
	}

	t.Run("it outlives revisions of the connection and the user schema", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
		republish(t, app)
		app.provider.claims = nil
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
		assert.Len(t, app.users(t, email), 1)
	})

	t.Run("an address keeps its owner across revisions of the user schema", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		app.done(t, app.signUpWithPassword(t, email, password))
		republish(t, app)
		attempt := app.start(t, everyAction).AttemptID.Value
		assert.Equal(t, api.SignInResponseReasonAccountExists, app.asks(t, app.throughProvider(t, attempt), api.SignInActionTypePassword).Reason.Value)
		app.done(t, app.prove(t, attempt, "", password))
		assert.Len(t, app.users(t, email), 1)
	})

	t.Run("the same subject at another provider is somebody else", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		corp := appConnection(app.provider)
		corp.Slug = "corp"
		app.publishConnection(t, corp)
		publishProviderSchema(t, app.project, func(doc map[string]any) {
			doc["$id"] = "https://shop.example.com/schemas/two-providers.json"
			doc["x-auth-methods"].(map[string]any)["sso"].(map[string]any)["providers"] = []string{"google", "corp"}
		})
		deployPrimary(t, app.project.ID)
		app.provider.claims = verified
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
		app.connection, app.provider.claims = "corp", map[string]any{"email": "eve@example.com", "email_verified": true}
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
		assert.NotEqual(t, app.users(t, email), app.users(t, "eve@example.com"))
	})

	t.Run("a person who proved who they are cannot come back as another", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		app.done(t, app.throughProvider(t, app.start(t, everyAction).AttemptID.Value))
		app.done(t, app.signUpWithPassword(t, "eve@example.com", password))
		publishMFAPolicies(t, app.project)
		deployPrimary(t, app.project.ID)

		for subject, claims := range map[string]map[string]any{
			"sub-1":           verified, // Ada's
			"sub-of-a-friend": {"email": "friend@example.com", "email_verified": true},
		} {
			app.provider.subject, app.provider.claims = subject, claims
			attempt := app.start(t, everyAction).AttemptID.Value
			trip := app.leave(t, attempt)
			app.asks(t, app.prove(t, attempt, "eve@example.com", password), api.SignInActionTypePasskeyRegister)
			app.comeBack(t, trip, "code=the-code")
			app.refused(t, app.verify(t, attempt, ""), "sign_in.provider_account_mismatch")
		}
		assert.Empty(t, app.users(t, "friend@example.com"))
	})

	t.Run("a stranger in two tabs gets one account", func(t *testing.T) {
		t.Parallel()
		app := newProviderApp(t, open, nil)
		app.provider.claims = verified
		var attempts []api.AttemptID
		for range 2 {
			attempt := app.start(t, everyAction).AttemptID.Value
			app.comeBack(t, app.leave(t, attempt), "code=the-code")
			attempts = append(attempts, attempt)
		}
		var group sync.WaitGroup
		results := make([]api.VerifySignInRes, len(attempts))
		errs := make([]error, len(attempts))
		for i, attempt := range attempts {
			group.Go(func() {
				results[i], errs[i] = app.client.VerifySignIn(t.Context(), &api.VerifySignInRequest{Origin: api.NewOptAppOrigin(api.AppOrigin(app.origin))}, api.VerifySignInParams{ProjectID: api.ProjectID(app.project.ID), AttemptID: attempt})
			})
		}
		group.Wait()
		for i := range attempts {
			require.NoError(t, errs[i])
			app.done(t, answerToServer(t, results[i]))
		}
		assert.Len(t, app.users(t, email), 1)
	})
}

// TestAppSignInKeepsItsRules covers what a running sign-in is held to: the
// release it started on, and the surface it belongs to.
func TestAppSignInKeepsItsRules(t *testing.T) {
	t.Parallel()
	const (
		email    = "ada@example.com"
		password = "correct-horse-battery-staple"
	)
	app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
	app.done(t, app.signUpWithPassword(t, email, password))

	running, page := app.startSignIn(t), app.askSignUp(t)
	publishUserSchemaOf(t, app.project, "", false, true)
	deployPrimary(t, app.project.ID)
	app.refused(t, app.signIn(t, email, password), "sign_in.method_not_allowed")
	app.done(t, app.prove(t, running.AttemptID.Value, email, password))
	app.done(t, app.createSignUp(t, &api.CreateSignUpRequest{
		AttemptID:  page.AttemptID,
		Attributes: signUpEmail("bob@example.com"),
		Password:   api.NewOptString(password),
		Captcha:    api.NewOptString(solveCaptcha(t, page)),
	}))

	app.refused(t, app.verify(t, newAttempt(t, app.client, app.project), ""), "att.not_found")

	t.Run("an account that waits for its passkey is not created once the release is revoked", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		step := app.asks(t, app.signUpWithPassword(t, email, ""), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		created := virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *creation)

		started, err := app.client.ListReleases(t.Context(), api.ListReleasesParams{ProjectID: api.ProjectID(app.project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListReleasesResponse{}, started, helpers.MustMarshal(t, started))
		publishUserSchemaOf(t, app.project, "", true, false)
		deployPrimary(t, app.project.ID)
		for _, release := range started.(*api.ListReleasesResponse).Releases {
			revoked, err := app.client.RevokeRelease(t.Context(), api.RevokeReleaseParams{ProjectID: api.ProjectID(app.project.ID), ReleaseID: release.ID})
			require.NoError(t, err)
			require.IsType(t, &api.Release{}, revoked, helpers.MustMarshal(t, revoked))
		}

		app.refused(t, app.verify(t, step.AttemptID.Value, created), "rel.revoked")
		assert.Empty(t, app.users(t, email))
	})
}

// providerApp is a [loginApp] whose people can also sign in with a provider.
type providerApp struct {
	*loginApp
	provider *ssoProviderStub
	// connection is the slug of the provider the browser goes to.
	connection string
}

// newProviderApp lets edit change the user schema before it is published.
func newProviderApp(t *testing.T, signUp api.UserCreateConfig, edit func(doc map[string]any), publish ...func(*testing.T, *domain.Project)) *providerApp {
	t.Helper()
	provider := newSSOProviderStub(t)
	publish = append(publish, func(t *testing.T, project *domain.Project) {
		t.Helper()
		require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(), domain.VariableOwner{ProjectID: project.ID}, nil, []service.VariableToSet{
			{Name: "GOOGLE_CLIENT_ID", Value: "client-1"},
			{Name: "GOOGLE_SECRET", Value: ssoTestClientSecret, IsSecret: true},
		}))
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, client, project)
		(&loginApp{client: client, project: project}).publishConnection(t, appConnection(provider))
		publishProviderSchema(t, project, edit)
	})
	return &providerApp{loginApp: newLoginApp(t, signUp, publish...), provider: provider, connection: "google"}
}

// appConnection also takes the address over, and whether it is verified.
func appConnection(provider *ssoProviderStub) api.Connection {
	connection := provider.connection()
	connection.ClaimMapping = api.NewOptConnectionClaimMapping(api.ConnectionClaimMapping{"email": "email"})
	connection.VerifiedClaims = api.NewOptConnectionVerifiedClaims(api.ConnectionVerifiedClaims{"email": api.NewStringConnectionVerifiedClaimsItem("email_verified")})
	return connection
}

// publishProviderSchema publishes a revision of the default user schema that
// also lets people sign in with google.
func publishProviderSchema(t *testing.T, project *domain.Project, edit func(doc map[string]any)) {
	t.Helper()
	var doc map[string]any
	require.NoError(t, json.Unmarshal(apischemas.DefaultHumanUserSchema(helpers.BuiltinSchemaBaseURL), &doc))
	doc["$id"] = "https://shop.example.com/schemas/with-provider.json"
	doc["x-auth-methods"].(map[string]any)["sso"] = map[string]any{"enabled": true, "providers": []string{"google"}}
	if edit != nil {
		edit(doc)
	}
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	harness.CreateUserSchema(t, project, string(raw))
}

func (a *loginApp) publishConnection(t *testing.T, connection api.Connection) {
	t.Helper()
	res, err := a.client.PublishConnection(t.Context(), &api.PublishConnectionRequest{Connection: connection}, api.PublishConnectionParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	switch res.(type) {
	case *api.PublishConnectionCreated, *api.PublishConnectionOK:
	default:
		t.Fatalf("publish connection: %s", helpers.MustMarshal(t, res))
	}
}

// signUpWithPassword signs up with a password, or with a passkey without one.
func (a *loginApp) signUpWithPassword(t *testing.T, email, password string) any {
	t.Helper()
	page := a.askSignUp(t)
	req := &api.CreateSignUpRequest{
		AttemptID:  page.AttemptID,
		Attributes: signUpEmail(email),
		Captcha:    api.NewOptString(solveCaptcha(t, page)),
	}
	if password != "" {
		req.Password = api.NewOptString(password)
	}
	return a.createSignUp(t, req)
}

// collect sends what the provider did not say.
func (a *loginApp) collect(t *testing.T, attempt api.AttemptID, entered map[string]string) any {
	t.Helper()
	attributes := api.VerifySignInRequestAttributes{}
	for name, value := range entered {
		attributes[name] = jx.Raw(`"` + value + `"`)
	}
	return a.verifySignIn(t, attempt, &api.VerifySignInRequest{Attributes: api.NewOptVerifySignInRequestAttributes(attributes)})
}

func (a *loginApp) redirect(t *testing.T, attempt api.AttemptID, connection, returnTo string) any {
	t.Helper()
	return a.verifySignIn(t, attempt, &api.VerifySignInRequest{Redirect: api.NewOptVerifySignInRequestRedirect(api.VerifySignInRequestRedirect{
		Connection: connection, ReturnTo: returnTo,
	})})
}

// providerTrip is a browser on the provider's page.
type providerTrip struct {
	path, state, returnTo string
	cookie                *http.Cookie
}

// query is what the provider adds to the callback's path to give an answer.
func (p providerTrip) query(answer string) string {
	return "state=" + url.QueryEscape(p.state) + "&" + answer
}

// leave sends the browser to the provider.
func (a *providerApp) leave(t *testing.T, attempt api.AttemptID) providerTrip {
	t.Helper()
	trip := providerTrip{returnTo: a.origin + "/login?attempt=" + string(attempt)}
	step := a.asks(t, a.redirect(t, attempt, a.connection, trip.returnTo), api.SignInActionTypeRedirect)
	authorize, err := url.Parse(step.Actions[0].URL.Value)
	require.NoError(t, err)
	require.Equal(t, a.provider.srv.URL, authorize.Scheme+"://"+authorize.Host)
	a.provider.pin(*authorize)
	trip.state = authorize.Query().Get("state")
	callback, err := url.Parse(a.provider.redirectURI)
	require.NoError(t, err)
	require.Equal(t, a.origin, callback.Scheme+"://"+callback.Host)
	trip.path = callback.Path
	trip.cookie, err = http.ParseSetCookie(step.Actions[0].SetCookie.Value)
	require.NoError(t, err)
	return trip
}

// comeBack brings the browser back with the provider's answer.
func (a *providerApp) comeBack(t *testing.T, trip providerTrip, answer string) {
	t.Helper()
	res := ssoCallback(t, trip.path, trip.query(answer), trip.cookie)
	require.Equal(t, http.StatusSeeOther, res.StatusCode)
	require.Equal(t, trip.returnTo, res.Header.Get("Location"))
}

// throughProvider signs in at the provider and answers where that leaves the
// sign-in.
func (a *providerApp) throughProvider(t *testing.T, attempt api.AttemptID) any {
	t.Helper()
	a.comeBack(t, a.leave(t, attempt), "code=the-code")
	return a.verify(t, attempt, "")
}

func actionTypes(page *api.SignInResponse) []api.SignInActionType {
	types := make([]api.SignInActionType, len(page.Actions))
	for i, action := range page.Actions {
		types[i] = action.Type
	}
	return types
}
