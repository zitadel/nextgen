//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/crypto/pow"
	"github.com/zitadel/nextgen/internal/crypto/pow/powtest"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// TestAppSignIn covers the calls an application's own server makes for a login
// it draws itself: one call signs up, one call signs in, the rules hold
// whatever the page does, and a second factor adds one call.
func TestAppSignIn(t *testing.T) {
	t.Parallel()
	const (
		email    = "ada@example.com"
		password = "correct-horse-battery-staple"
	)

	t.Run("sign up and in, with the application's captcha", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{
			Open:      api.NewOptBool(true),
			Challenge: api.NewOptUserCreateConfigChallenge(api.UserCreateConfigChallengeTurnstile),
		})
		app.refused(t, app.signUp(t, email, password, helpers.TurnstileToken+"1"), "sign_up.captcha_not_configured")
		app.setCaptchaSecret(t)
		app.refused(t, app.signUp(t, email, password, ""), "sign_up.captcha_refused")
		app.refused(t, app.signUp(t, email, password, "a bot"), "sign_up.captcha_refused")

		app.done(t, app.signUp(t, email, password, helpers.TurnstileToken+"2"))
		app.refused(t, app.signUp(t, "eve@example.com", password, helpers.TurnstileToken+"2"), "sign_up.captcha_refused")

		app.done(t, app.signIn(t, email, password))
		app.refused(t, app.signIn(t, email, "not the password"), "sign_in.refused")
		app.refused(t, app.signIn(t, "nobody@example.com", password), "sign_in.refused")

		app.origin = "https://elsewhere.example.com"
		app.refused(t, app.signIn(t, email, password), "proj.origin_not_allowed")
	})

	t.Run("a closed sign-up refuses whatever the page shows", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(false)})
		app.refused(t, app.signUp(t, email, password, ""), "sign_up.closed")
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{}), "sign_up.closed")
		start := app.startSignIn(t)
		assert.Equal(t, api.NewOptBool(false), start.SignUpOpen, "a page has to know that before it links to one")
		assert.Equal(t, api.NewOptBool(false), app.verify(t, start.AttemptID.Value, "").(*api.SignInResponse).SignUpOpen)
	})

	t.Run("the built-in captcha is solved for the sign-up that asked", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		page := app.askSignUp(t)
		assert.Equal(t, []api.SignInAction{
			{Type: api.SignInActionTypePassword, PasswordLength: api.NewOptSignInActionPasswordLength(api.SignInActionPasswordLength{Min: 0, Max: 64})},
			{Type: api.SignInActionTypePasskeyRegister},
		}, page.Actions)
		assert.JSONEq(t, `[{"name": "email", "type": "email", "required": true, "read_only": false, "autocomplete": "username", "validation": {"format": "email"}}]`,
			helpers.MustMarshal(t, page.Fields))
		proof := api.NewOptString(solveCaptcha(t, page))
		signUp := func(attempt api.AttemptID, email string) *api.CreateSignUpRequest {
			req := &api.CreateSignUpRequest{Attributes: signUpEmail(email), Password: api.NewOptString(password), Captcha: proof}
			if attempt != "" {
				req.AttemptID = api.NewOptAttemptID(attempt)
			}
			return req
		}

		app.refused(t, app.createSignUp(t, signUp("", email)), "sign_up.captcha_refused")
		app.refused(t, app.createSignUp(t, signUp(app.askSignUp(t).AttemptID.Value, email)), "sign_up.captcha_refused")
		// What the person can correct costs no captcha.
		app.refused(t, app.createSignUp(t, signUp(page.AttemptID.Value, "not an email")), "req.invalid")
		app.done(t, app.createSignUp(t, signUp(page.AttemptID.Value, email)))
		app.refused(t, app.createSignUp(t, signUp(page.AttemptID.Value, "eve@example.com")), "att.not_found")
		app.done(t, app.signIn(t, email, password))

		next := app.askSignUp(t)
		again := signUp(next.AttemptID.Value, email)
		again.Captcha = api.NewOptString(solveCaptcha(t, next))
		app.refused(t, app.createSignUp(t, again), "user.already_exists")
		// The account that could not be stored has used up the captcha.
		again.Attributes = signUpEmail("eve@example.com")
		app.refused(t, app.createSignUp(t, again), "sign_up.captcha_refused")
	})

	t.Run("a passkey alone makes an account", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)}, publishPasskeyOnly)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		page := app.askSignUp(t)
		assert.Equal(t, []api.SignInAction{{Type: api.SignInActionTypePasskeyRegister}}, page.Actions)
		signUp := &api.CreateSignUpRequest{
			AttemptID:  page.AttemptID,
			Attributes: signUpEmail(email),
			Password:   api.NewOptString(password),
			Captcha:    api.NewOptString(solveCaptcha(t, page)),
		}
		app.refused(t, app.createSignUp(t, signUp), "sign_in.method_not_allowed")
		signUp.Password = api.OptString{}
		step := app.asks(t, app.createSignUp(t, signUp), api.SignInActionTypePasskeyRegister)
		assert.Contains(t, helpers.MustMarshal(t, step.Actions[0].Options), email, "the browser names the passkey after the account")
		// Without a passkey there is no account yet.
		app.refused(t, app.signIn(t, email, password), "sign_in.method_not_allowed")
		assert.Empty(t, app.users(t, email))

		// The person closed the prompt and tries again.
		step = app.asks(t, app.verify(t, step.AttemptID.Value, ""), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		assert.Len(t, app.users(t, email), 1)
		authenticator.AddCredential(credential)

		start := app.startSignIn(t)
		request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, start.Actions[len(start.Actions)-1].Options))
		require.NoError(t, err)
		authenticator.Options.UserHandle = []byte(app.users(t, email)[0])
		app.done(t, app.verify(t, start.AttemptID.Value, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)))

		// A taken login name is refused before the browser stores a passkey.
		page = app.askSignUp(t)
		signUp.AttemptID, signUp.Captcha = page.AttemptID, api.NewOptString(solveCaptcha(t, page))
		app.refused(t, app.createSignUp(t, signUp), "user.already_exists")
	})

	t.Run("a second factor comes from the settings alone", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{
			Challenge: api.NewOptUserCreateConfigChallenge(api.UserCreateConfigChallengeTurnstile),
		}, publishMFAPolicies)
		app.setCaptchaSecret(t)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)

		step := app.asks(t, app.signUp(t, email, password, helpers.TurnstileToken+"3"), api.SignInActionTypePasskeyRegister)
		assert.Equal(t, api.SignInResponseReasonSecondFactor, step.Reason.Value)
		assert.False(t, step.SignUpOpen.Set)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)

		step = app.asks(t, app.signIn(t, email, password), api.SignInActionTypePasskey)
		assert.Equal(t, api.SignInResponseReasonSecondFactor, step.Reason.Value)
		assert.False(t, step.SignUpOpen.Set)
		request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)))
	})

	t.Run("a passkey is offered after a password, and can be skipped", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		page := app.askSignUp(t)
		app.done(t, app.createSignUp(t, &api.CreateSignUpRequest{
			AttemptID:  page.AttemptID,
			Attributes: signUpEmail(email),
			Password:   api.NewOptString(password),
			Captcha:    api.NewOptString(solveCaptcha(t, page)),
		}))
		skip := &api.VerifySignInRequest{Skip: api.NewOptBool(true)}
		can := append(api.SignInCan{api.SignInActionTypeSkip}, api.SignInActionTypePassword, api.SignInActionTypePasskey, api.SignInActionTypePasskeyRegister)
		start := app.start(t, can)
		assert.Equal(t, api.NewOptBool(true), start.SignUpOpen)
		attempt := start.AttemptID.Value
		app.refused(t, app.verifySignIn(t, attempt, skip), "att.invalid_state")

		offered := []api.SignInActionType{api.SignInActionTypePasskeyRegister, api.SignInActionTypeSkip}
		offer := app.prove(t, attempt, email, password).(*api.SignInResponse)
		assert.Equal(t, offered, actionTypes(offer))
		assert.False(t, offer.Reason.Set)
		assert.False(t, offer.SessionToken.Set)
		app.done(t, app.verifySignIn(t, attempt, skip))

		attempt = app.start(t, can).AttemptID.Value
		app.prove(t, attempt, email, password)
		offer = app.verify(t, attempt, "").(*api.SignInResponse)
		require.Equal(t, offered, actionTypes(offer), "the page was loaded again")
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, offer.Actions[0].Options))
		require.NoError(t, err)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		app.done(t, app.verify(t, attempt, virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *creation)))
		app.done(t, app.prove(t, app.start(t, can).AttemptID.Value, email, password))
	})

	t.Run("a second factor cannot be skipped", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{
			Challenge: api.NewOptUserCreateConfigChallenge(api.UserCreateConfigChallengeTurnstile),
		}, publishMFAPolicies)
		app.setCaptchaSecret(t)
		res := app.createSignUp(t, &api.CreateSignUpRequest{
			Can:        api.SignInCan{api.SignInActionTypePassword, api.SignInActionTypePasskeyRegister, api.SignInActionTypeSkip},
			Attributes: signUpEmail(email),
			Password:   api.NewOptString(password),
			Captcha:    api.NewOptString(helpers.TurnstileToken + "4"),
		})
		step := app.asks(t, res, api.SignInActionTypePasskeyRegister)
		app.refused(t, app.verifySignIn(t, step.AttemptID.Value, &api.VerifySignInRequest{Skip: api.NewOptBool(true)}), "att.invalid_state")
	})

	t.Run("a second factor is set up in a sign-in that first offered a passkey", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		page := app.askSignUp(t)
		app.done(t, app.createSignUp(t, &api.CreateSignUpRequest{
			AttemptID:  page.AttemptID,
			Attributes: signUpEmail(email),
			Password:   api.NewOptString(password),
			Captcha:    api.NewOptString(solveCaptcha(t, page)),
		}))
		publishMFAPolicies(t, app.project)
		deployPrimary(t, app.project.ID)

		start := app.startSignIn(t)
		require.Len(t, start.Actions, 2)
		require.Equal(t, api.SignInActionTypePassword, start.Actions[0].Type)
		require.Equal(t, api.SignInActionTypePasskey, start.Actions[1].Type)
		app.refused(t, app.prove(t, start.AttemptID.Value, email, "a typo"), "sign_in.refused")
		step := app.asks(t, app.prove(t, start.AttemptID.Value, email, password), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *creation)))
	})

	t.Run("the root account sets up no passkey in a sign-in", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		page := app.askSignUp(t)
		app.done(t, app.createSignUp(t, &api.CreateSignUpRequest{
			AttemptID:  page.AttemptID,
			Attributes: signUpEmail(email),
			Password:   api.NewOptString(password),
			Captcha:    api.NewOptString(solveCaptcha(t, page)),
		}))
		publishMFAPolicies(t, app.project)
		deployPrimary(t, app.project.ID)
		users := app.users(t, email)
		require.Len(t, users, 1)
		resolution, err := harness.EnsureRuntimeResolver(t).Resolve(t.Context(), app.project.ID, app.origin)
		require.NoError(t, err)

		signIns := harness.NewSignInService(t, domain.RootAccount{ProjectID: app.project.ID, UserID: users[0]})
		_, err = signIns.Start(service.WithRuntimeResolution(t.Context(), resolution), service.SignInInput{
			SignInPage: service.SignInPage{Origin: app.origin},
			ProjectID:  app.project.ID,
			Proof:      service.SignInProof{Identifier: email, Password: password},
		})
		require.ErrorIs(t, err, domain.ErrUserRootProtected())
	})

	t.Run("the password follows a passkey that did not check who holds it", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		signUp := func(email string) *api.SignInResponse {
			page := app.askSignUp(t)
			return app.createSignUp(t, &api.CreateSignUpRequest{
				AttemptID:  page.AttemptID,
				Attributes: signUpEmail(email),
				Password:   api.NewOptString(password),
				Captcha:    api.NewOptString(solveCaptcha(t, page)),
			}).(*api.SignInResponse)
		}
		app.done(t, signUp("eve@example.com"))
		publishMFAPolicies(t, app.project)
		deployPrimary(t, app.project.ID)
		step := app.asks(t, signUp(email), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)

		authenticator.Options.UserHandle = []byte(app.users(t, email)[0])
		authenticator.Options.UserNotVerified = true
		withPasskey := func(t *testing.T) api.AttemptID {
			t.Helper()
			start := app.startSignIn(t)
			require.Len(t, start.Actions, 2)
			request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, start.Actions[1].Options))
			require.NoError(t, err)
			res := app.verify(t, start.AttemptID.Value, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request))
			require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
			step := res.(*api.SignInResponse)
			require.Len(t, step.Actions, 2)
			require.Equal(t, api.SignInActionTypePasskey, step.Actions[0].Type)
			require.Equal(t, api.SignInActionTypePassword, step.Actions[1].Type)
			return step.AttemptID.Value
		}
		for name, tc := range map[string]struct{ identifier, password, refused string }{
			"without the login name, which the passkey answered": {password: password},
			"with the login name of the passkey's owner":         {identifier: email, password: password},
			"a wrong password is refused":                        {password: "not the password", refused: "sign_in.refused"},
			"somebody else's login name is refused":              {identifier: "eve@example.com", password: password, refused: "sign_in.refused"},
			"an unknown login name is refused":                   {identifier: "nobody@example.com", password: password, refused: "sign_in.refused"},
		} {
			t.Run(name, func(t *testing.T) {
				res := app.prove(t, withPasskey(t), tc.identifier, tc.password)
				if tc.refused != "" {
					app.refused(t, res, tc.refused)
					return
				}
				app.done(t, res)
			})
		}
	})

	t.Run("a method the person's own user schema turned off is refused", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		signUp := func(schema, email, password string) any {
			page := app.askSignUp(t)
			req := &api.CreateSignUpRequest{
				AttemptID:  page.AttemptID,
				Attributes: signUpEmail(email),
				Captcha:    api.NewOptString(solveCaptcha(t, page)),
			}
			if schema != "" {
				req.Schema = api.NewOptString(schema)
			}
			if password != "" {
				req.Password = api.NewOptString(password)
			}
			return app.createSignUp(t, req)
		}
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		app.done(t, signUp("", email, password))
		step := app.asks(t, signUp("", "bob@example.com", ""), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)
		authenticator.Options.UserHandle = []byte(app.users(t, "bob@example.com")[0])
		bobSignsIn := func() (api.AttemptID, any) {
			start := app.startSignIn(t)
			require.Len(t, start.Actions, 2, "before a proof, the answer says nothing about whose schema allows what")
			request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, start.Actions[1].Options))
			require.NoError(t, err)
			return start.AttemptID.Value, app.verify(t, start.AttemptID.Value, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request))
		}

		// Another schema of the project keeps both methods on throughout.
		publishUserSchemaOf(t, app.project, "partner", true, true)
		publishUserSchemaOf(t, app.project, "", false, true)
		deployPrimary(t, app.project.ID)
		app.refused(t, app.signIn(t, email, password), "sign_in.refused")
		attempt, res := bobSignsIn()
		app.done(t, res)

		// A login name alone does not tell whose schema allows what either.
		guess := app.startSignIn(t)
		app.refused(t, app.prove(t, guess.AttemptID.Value, email, "a guess"), "sign_in.refused")
		after := app.verify(t, guess.AttemptID.Value, "")
		require.IsType(t, &api.SignInResponse{}, after, helpers.MustMarshal(t, after))
		assert.Len(t, after.(*api.SignInResponse).Actions, 2)

		publishUserSchemaOf(t, app.project, "", true, false)
		deployPrimary(t, app.project.ID)
		app.done(t, app.signIn(t, email, password))
		attempt, res = bobSignsIn()
		app.refused(t, res, "sign_in.refused")
		app.refused(t, app.verify(t, attempt, ""), "sign_in.refused")
	})

	t.Run("a wrong password does not tell whether somebody has the login name", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		signUp := func(email string, password api.OptString) any {
			page := app.askSignUp(t)
			return app.createSignUp(t, &api.CreateSignUpRequest{
				AttemptID:  page.AttemptID,
				Attributes: signUpEmail(email),
				Password:   password,
				Captcha:    api.NewOptString(solveCaptcha(t, page)),
			})
		}
		app.done(t, signUp(email, api.NewOptString(password)))
		// Eve guesses login names, and has an account with a passkey.
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		step := app.asks(t, signUp("eve@example.com", api.OptString{}), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID.Value, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)
		authenticator.Options.UserHandle = []byte(app.users(t, "eve@example.com")[0])

		for name, identifier := range map[string]string{"somebody has it": email, "nobody has it": "nobody@example.com"} {
			t.Run(name, func(t *testing.T) {
				attempt := app.startSignIn(t).AttemptID.Value
				app.refused(t, app.prove(t, attempt, identifier, "a guess"), "sign_in.refused")

				// What comes next on the same sign-in goes as if there had been
				// no guess.
				app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{
					AttemptID: api.NewOptAttemptID(attempt), Attributes: signUpEmail("new@example.com"), Password: api.NewOptString(password),
				}), "sign_up.captcha_refused")
				res := app.verify(t, attempt, "")
				require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
				actions := res.(*api.SignInResponse).Actions
				require.Len(t, actions, 2)
				request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, actions[1].Options))
				require.NoError(t, err)
				app.done(t, app.verify(t, attempt, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)))
			})
		}
	})

	t.Run("the users of a schema the release leaves out are refused", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		publishUserSchemaOf(t, app.project, "partner", true, true)
		deployPrimary(t, app.project.ID)
		page := app.createSignUp(t, &api.CreateSignUpRequest{Schema: api.NewOptString("partner")}).(*api.SignInResponse)
		app.done(t, app.createSignUp(t, &api.CreateSignUpRequest{
			AttemptID:  page.AttemptID,
			Schema:     api.NewOptString("partner"),
			Attributes: signUpEmail(email),
			Password:   api.NewOptString(password),
			Captcha:    api.NewOptString(solveCaptcha(t, page)),
		}))
		app.done(t, app.signIn(t, email, password))

		deployPrimaryLeavingOut(t, app.project.ID, func(pointer domain.ReleasePointer) bool {
			return pointer.Kind == domain.ReleasePointerKindSchema && pointer.Handle == "partner"
		})
		app.refused(t, app.signIn(t, email, password), "sign_in.refused")
	})

	t.Run("a page on an IP address is not offered a passkey, which no browser runs there", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{})
		app.moveTo(t, "http://127.0.0.1:3000")
		onlyPassword := []api.SignInActionType{api.SignInActionTypePassword}
		assert.Equal(t, onlyPassword, actionTypes(app.startSignIn(t)))
		assert.Equal(t, onlyPassword, actionTypes(app.askSignUp(t)))

		app = newLoginApp(t, api.UserCreateConfig{}, publishPasskeyOnly)
		app.moveTo(t, "http://[::1]:3000")
		app.refused(t, app.createSignIn(t, &api.CreateSignInRequest{}), "origin.invalid")
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{}), "origin.invalid")
		// Before the captcha, which this one does not even bring.
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{Attributes: signUpEmail(email)}), "origin.invalid")
	})

	t.Run("a sign-up that needs a passkey leaves no account behind where none can be set up", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)}, publishMFAPolicies)
		signUp := func(page *api.SignInResponse) any {
			return app.createSignUp(t, &api.CreateSignUpRequest{
				AttemptID:  page.AttemptID,
				Attributes: signUpEmail(email),
				Password:   api.NewOptString(password),
				Captcha:    api.NewOptString(solveCaptcha(t, page)),
			})
		}
		noScreen := api.CreateSignUpRequest{Can: api.SignInCan{api.SignInActionTypePassword}}
		app.refused(t, app.createSignUp(t, new(noScreen)), "sign_in.action_not_supported")
		secure, page := app.origin, app.askSignUp(t)
		app.moveTo(t, "http://shop.example.com:3000")
		// The page says so before anybody types something.
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{}), "origin.invalid")
		app.refused(t, app.createSignUp(t, new(noScreen)), "origin.invalid")
		app.refused(t, signUp(page), "origin.invalid")
		assert.Empty(t, app.users(t, email))

		app.origin = secure
		app.asks(t, signUp(app.askSignUp(t)), api.SignInActionTypePasskeyRegister)
	})

	t.Run("a project that turned every method off says so", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{}, func(t *testing.T, project *domain.Project) {
			publishUserSchemaOf(t, project, "", false, false)
		})
		app.refused(t, app.createSignIn(t, &api.CreateSignInRequest{}), "sign_in.method_not_allowed")
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{}), "sign_in.method_not_allowed")
	})
}

// loginApp is the server of an application that draws its own login.
type loginApp struct {
	client  *helpers.ApiClient
	project *domain.Project
	origin  string
}

func newLoginApp(t *testing.T, signUp api.UserCreateConfig, publish ...func(*testing.T, *domain.Project)) *loginApp {
	t.Helper()
	// Without the default content: each test deploys what it needs.
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false, nil)
	require.NoError(t, err)
	app := &loginApp{project: project, origin: "https://shop.example.com"}
	_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: app.origin, Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	app.client, err = helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, app.client, project)
	publishUserSchema(t, project, true)
	for _, p := range publish {
		p(t, project)
	}
	app.publishSignUp(t, signUp)
	deployPrimary(t, project.ID)
	return app
}

func (a *loginApp) publishSignUp(t *testing.T, config api.UserCreateConfig) {
	t.Helper()
	published, err := a.client.PublishPolicy(t.Context(), api.NewUserCreatePolicyInputPublishPolicyRequest(api.UserCreatePolicyInput{
		Policy: api.SignUpPolicyNameSignUp,
		Config: config,
	}), api.PublishPolicyParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	require.Equal(t, config, userCreatePolicy(t, published).Config)
}

// moveTo opens the application's login on another origin.
func (a *loginApp) moveTo(t *testing.T, origin string) {
	t.Helper()
	_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), a.project.ID, domain.Origin{Pattern: origin, Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	deployPrimary(t, a.project.ID)
	a.origin = origin
}

// setCaptchaSecret also deploys, because a deployment freezes the variables.
func (a *loginApp) setCaptchaSecret(t *testing.T) {
	t.Helper()
	res, err := a.client.SetVariables(t.Context(), api.UpdateVariablesRequest{
		"TURNSTILE_SECRET_KEY": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value: api.NewStringVariableScalar(helpers.TurnstileSecret), Secret: true,
		}),
	}, api.SetVariablesParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.VariablesByKind{}, res, helpers.MustMarshal(t, res))
	deployPrimary(t, a.project.ID)
}

func (a *loginApp) signUp(t *testing.T, email, password, captcha string) any {
	t.Helper()
	req := &api.CreateSignUpRequest{Attributes: signUpEmail(email), Password: api.NewOptString(password)}
	if captcha != "" {
		req.Captcha = api.NewOptString(captcha)
	}
	return a.createSignUp(t, req)
}

// askSignUp asks what the sign-up page has to show.
func (a *loginApp) askSignUp(t *testing.T) *api.SignInResponse {
	t.Helper()
	res := a.createSignUp(t, &api.CreateSignUpRequest{})
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	page := res.(*api.SignInResponse)
	assert.Equal(t, api.SignInResponseStateInProgress, page.State)
	assert.False(t, page.SessionToken.Set)
	return page
}

func (a *loginApp) createSignUp(t *testing.T, req *api.CreateSignUpRequest) any {
	t.Helper()
	req.Origin = api.NewOptAppOrigin(api.AppOrigin(a.origin))
	res, err := a.client.CreateSignUp(t.Context(), req, api.CreateSignUpParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	return answerToServer(t, res)
}

// answerToServer takes the answer out of its headers, which hold nothing for
// an application's own server but the word that it is not to be stored.
func answerToServer(t *testing.T, res any) any {
	t.Helper()
	answer, ok := res.(*api.SignInResponseHeaders)
	if !ok {
		return res
	}
	assert.Empty(t, answer.SetCookie, "only a browser is given cookies")
	assert.False(t, answer.Response.HandoffToken.Set, "only a browser is given a handoff token")
	return &answer.Response
}

// startSignIn asks what the sign-in page can offer.
func (a *loginApp) startSignIn(t *testing.T) *api.SignInResponse {
	t.Helper()
	return a.start(t, nil)
}

// start begins a sign-in on a page that can show these actions.
func (a *loginApp) start(t *testing.T, can api.SignInCan) *api.SignInResponse {
	t.Helper()
	res := a.createSignIn(t, &api.CreateSignInRequest{Can: can})
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	return res.(*api.SignInResponse)
}

func (a *loginApp) signIn(t *testing.T, email, password string) any {
	t.Helper()
	return a.createSignIn(t, &api.CreateSignInRequest{Identifier: api.NewOptString(email), Password: api.NewOptString(password)})
}

func (a *loginApp) createSignIn(t *testing.T, req *api.CreateSignInRequest) any {
	t.Helper()
	req.Origin = api.NewOptAppOrigin(api.AppOrigin(a.origin))
	res, err := a.client.CreateSignIn(t.Context(), req, api.CreateSignInParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	return answerToServer(t, res)
}

// verify sends the browser's passkey, or nothing when credential is empty.
func (a *loginApp) verify(t *testing.T, attempt api.AttemptID, credential string) any {
	t.Helper()
	req := &api.VerifySignInRequest{}
	if credential != "" {
		req.Passkey.Set = true
		require.NoError(t, json.Unmarshal([]byte(credential), &req.Passkey.Value))
	}
	return a.verifySignIn(t, attempt, req)
}

// prove sends a password, with its identifier unless that is empty.
func (a *loginApp) prove(t *testing.T, attempt api.AttemptID, identifier, password string) any {
	t.Helper()
	req := &api.VerifySignInRequest{Password: api.NewOptString(password)}
	if identifier != "" {
		req.Identifier = api.NewOptString(identifier)
	}
	return a.verifySignIn(t, attempt, req)
}

func (a *loginApp) verifySignIn(t *testing.T, attempt api.AttemptID, req *api.VerifySignInRequest) any {
	t.Helper()
	req.Origin = api.NewOptAppOrigin(api.AppOrigin(a.origin))
	res, err := a.client.VerifySignIn(t.Context(), req, api.VerifySignInParams{ProjectID: api.ProjectID(a.project.ID), AttemptID: attempt})
	require.NoError(t, err)
	return answerToServer(t, res)
}

func (a *loginApp) done(t *testing.T, res any) {
	t.Helper()
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	step := res.(*api.SignInResponse)
	assert.Equal(t, api.SignInResponseStateDone, step.State)
	assert.NotEmpty(t, step.SessionToken.Value)
	assert.Empty(t, step.Actions)
}

func (a *loginApp) asks(t *testing.T, res any, action api.SignInActionType) *api.SignInResponse {
	t.Helper()
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	step := res.(*api.SignInResponse)
	assert.Equal(t, api.SignInResponseStateInProgress, step.State)
	assert.False(t, step.SessionToken.Set)
	require.Len(t, step.Actions, 1)
	require.Equal(t, action, step.Actions[0].Type)
	return step
}

func (a *loginApp) refused(t *testing.T, res any, code string) {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	body := helpers.MustMarshal(t, res)
	require.NoError(t, json.Unmarshal([]byte(body), &problem), body)
	assert.Equal(t, code, problem.Code, body)
}

// users are the ids of the project's users with this email.
func (a *loginApp) users(t *testing.T, email string) []string {
	t.Helper()
	page, err := harness.EnsureUserService(t).ListUsers(service.WithAuthzListUnrestricted(t.Context()), service.ListUsersInput{ProjectID: a.project.ID})
	require.NoError(t, err)
	var ids []string
	for _, user := range page.Items {
		if user.Ref.Identifier == email {
			ids = append(ids, user.ID)
		}
	}
	return ids
}

// publishPasskeyOnly turns passwords off in the project's user schema.
func publishPasskeyOnly(t *testing.T, project *domain.Project) {
	t.Helper()
	publishUserSchema(t, project, false)
}

func publishUserSchema(t *testing.T, project *domain.Project, passwords bool) {
	t.Helper()
	publishUserSchemaOf(t, project, "", passwords, true)
}

// publishUserSchemaOf publishes a revision of the user schema objectType, the
// default one when it is empty.
func publishUserSchemaOf(t *testing.T, project *domain.Project, objectType string, passwords, passkeys bool) {
	t.Helper()
	var doc map[string]any
	require.NoError(t, json.Unmarshal(apischemas.DefaultHumanUserSchema(helpers.BuiltinSchemaBaseURL), &doc))
	if objectType != "" {
		doc["objectType"] = objectType
	}
	doc["x-auth-methods"] = map[string]any{"password": map[string]any{"enabled": passwords}, "passkey": map[string]any{"enabled": passkeys}}
	doc["$id"] = fmt.Sprintf("https://shop.example.com/schemas/%v-passwords-%t-passkeys-%t.json", doc["objectType"], passwords, passkeys)
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	harness.CreateUserSchema(t, project, string(raw))
}

func signUpEmail(email string) api.OptCreateSignUpRequestAttributes {
	return api.NewOptCreateSignUpRequestAttributes(api.CreateSignUpRequestAttributes{"email": jx.Raw(`"` + email + `"`)})
}

// solveCaptcha solves the built-in captcha as the visitor's browser does.
func solveCaptcha(t *testing.T, page *api.SignInResponse) string {
	t.Helper()
	require.Equal(t, api.SignInResponseCaptchaProviderZitadelPow, page.Captcha.Value.Provider)
	c, ok := page.Captcha.Value.Challenge.Get()
	require.True(t, ok)
	return powtest.Solve(t, &pow.PublicChallenge{Protocol: c.Protocol, ChallengeID: c.ChallengeID, ProfileID: c.ProfileID, Salt: c.Salt, Nonce: c.Nonce, KeyPrefix: c.KeyPrefix, ExpiresAt: c.ExpiresAt})
}
