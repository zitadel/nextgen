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

	t.Run("the publishable key signs nobody in", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		harness.SetPreviewSecretOnApiClient(t, app.client, app.project)
		app.refused(t, app.signIn(t, email, password), "auth.unauthorized")
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{}), "auth.unauthorized")
		app.refused(t, app.verify(t, api.AttemptID("att_1"), ""), "auth.unauthorized")
	})

	t.Run("a closed sign-up refuses whatever the page shows", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(false)})
		app.refused(t, app.signUp(t, email, password, ""), "sign_up.closed")
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{}), "sign_up.closed")
	})

	t.Run("the built-in captcha is solved for the sign-up that asked", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		page := app.askSignUp(t)
		assert.Equal(t, []api.SignInAction{{Type: api.SignInActionTypePassword}, {Type: api.SignInActionTypePasskeyRegister}}, page.Actions)
		proof := api.NewOptString(solveCaptcha(t, page))
		signUp := func(attempt api.AttemptID, email string) *api.CreateSignUpRequest {
			req := &api.CreateSignUpRequest{Attributes: signUpEmail(email), Password: api.NewOptString(password), Captcha: proof}
			if attempt != "" {
				req.AttemptID = api.NewOptAttemptID(attempt)
			}
			return req
		}

		app.refused(t, app.createSignUp(t, signUp("", email)), "sign_up.captcha_refused")
		app.refused(t, app.createSignUp(t, signUp(app.askSignUp(t).AttemptID, email)), "sign_up.captcha_refused")
		// What the person can correct costs no captcha.
		app.refused(t, app.createSignUp(t, signUp(page.AttemptID, "not an email")), "req.invalid")
		app.done(t, app.createSignUp(t, signUp(page.AttemptID, email)))
		app.refused(t, app.createSignUp(t, signUp(page.AttemptID, "eve@example.com")), "att.not_found")
		app.done(t, app.signIn(t, email, password))

		next := app.askSignUp(t)
		again := signUp(next.AttemptID, email)
		again.Captcha = api.NewOptString(solveCaptcha(t, next))
		app.refused(t, app.createSignUp(t, again), "user.already_exists")
	})

	t.Run("a passkey alone makes an account", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)}, publishPasskeyOnly)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		page := app.askSignUp(t)
		assert.Equal(t, []api.SignInAction{{Type: api.SignInActionTypePasskeyRegister}}, page.Actions)
		signUp := &api.CreateSignUpRequest{
			AttemptID:  api.NewOptAttemptID(page.AttemptID),
			Attributes: signUpEmail(email),
			Password:   api.NewOptString(password),
			Captcha:    api.NewOptString(solveCaptcha(t, page)),
		}
		app.refused(t, app.createSignUp(t, signUp), "sign_in.method_not_allowed")
		signUp.Password = api.OptString{}
		step := app.asksPasskey(t, app.createSignUp(t, signUp), api.SignInActionTypePasskeyRegister)
		assert.Contains(t, helpers.MustMarshal(t, step.Actions[0].Options), email, "the browser names the passkey after the account")
		// Without a passkey there is no account yet.
		app.refused(t, app.signIn(t, email, password), "sign_in.method_not_allowed")
		assert.Empty(t, app.users(t, email))

		// The person closed the prompt and tries again.
		step = app.asksPasskey(t, app.verify(t, step.AttemptID, ""), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		assert.Len(t, app.users(t, email), 1)
		authenticator.AddCredential(credential)

		start := app.startSignIn(t)
		request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, start.Actions[len(start.Actions)-1].Options))
		require.NoError(t, err)
		authenticator.Options.UserHandle = []byte(app.users(t, email)[0])
		app.done(t, app.verify(t, start.AttemptID, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)))

		// A taken login name is refused before the browser stores a passkey.
		page = app.askSignUp(t)
		signUp.AttemptID, signUp.Captcha = api.NewOptAttemptID(page.AttemptID), api.NewOptString(solveCaptcha(t, page))
		app.refused(t, app.createSignUp(t, signUp), "user.already_exists")
	})

	t.Run("a second factor needs no stored flow", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{
			Challenge: api.NewOptUserCreateConfigChallenge(api.UserCreateConfigChallengeTurnstile),
		}, publishMFAPolicies)
		app.setCaptchaSecret(t)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)

		step := app.asksPasskey(t, app.signUp(t, email, password, helpers.TurnstileToken+"3"), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)

		step = app.asksPasskey(t, app.signIn(t, email, password), api.SignInActionTypePasskey)
		request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request)))
	})

	t.Run("a second factor is set up in a sign-in that first offered a passkey", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		page := app.askSignUp(t)
		app.done(t, app.createSignUp(t, &api.CreateSignUpRequest{
			AttemptID:  api.NewOptAttemptID(page.AttemptID),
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
		app.refused(t, app.tryPassword(t, start.AttemptID, email, "a typo"), "sign_in.refused")
		step := app.asksPasskey(t, app.tryPassword(t, start.AttemptID, email, password), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *creation)))
	})

	t.Run("the root account sets up no passkey in a sign-in", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
		page := app.askSignUp(t)
		app.done(t, app.createSignUp(t, &api.CreateSignUpRequest{
			AttemptID:  api.NewOptAttemptID(page.AttemptID),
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
			ProjectID: app.project.ID,
			Origin:    app.origin,
			Proof:     service.SignInProof{Identifier: email, Password: password},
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
				AttemptID:  api.NewOptAttemptID(page.AttemptID),
				Attributes: signUpEmail(email),
				Password:   api.NewOptString(password),
				Captcha:    api.NewOptString(solveCaptcha(t, page)),
			}).(*api.SignInResponse)
		}
		app.done(t, signUp("eve@example.com"))
		publishMFAPolicies(t, app.project)
		deployPrimary(t, app.project.ID)
		step := app.asksPasskey(t, signUp(email), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)

		authenticator.Options.UserHandle = []byte(app.users(t, email)[0])
		authenticator.Options.UserNotVerified = true
		withPasskey := func(t *testing.T) api.AttemptID {
			t.Helper()
			start := app.startSignIn(t)
			require.Len(t, start.Actions, 2)
			request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, start.Actions[1].Options))
			require.NoError(t, err)
			res := app.verify(t, start.AttemptID, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request))
			require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
			step := res.(*api.SignInResponse)
			require.Len(t, step.Actions, 2)
			require.Equal(t, api.SignInActionTypePasskey, step.Actions[0].Type)
			require.Equal(t, api.SignInActionTypePassword, step.Actions[1].Type)
			return step.AttemptID
		}
		for name, tc := range map[string]struct{ identifier, password, refused string }{
			"without the login name, which the passkey answered": {password: password},
			"with the login name of the passkey's owner":         {identifier: email, password: password},
			"a wrong password is refused":                        {password: "not the password", refused: "sign_in.refused"},
			"somebody else's login name is refused":              {identifier: "eve@example.com", password: password, refused: "sign_in.refused"},
			"an unknown login name is refused":                   {identifier: "nobody@example.com", password: password, refused: "sign_in.refused"},
		} {
			t.Run(name, func(t *testing.T) {
				req := &api.VerifySignInRequest{Origin: api.AppOrigin(app.origin), Password: api.NewOptString(tc.password)}
				if tc.identifier != "" {
					req.Identifier = api.NewOptString(tc.identifier)
				}
				res, err := app.client.VerifySignIn(t.Context(), req, api.VerifySignInParams{ProjectID: api.ProjectID(app.project.ID), AttemptID: withPasskey(t)})
				require.NoError(t, err)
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
				AttemptID:  api.NewOptAttemptID(page.AttemptID),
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
		step := app.asksPasskey(t, signUp("", "bob@example.com", ""), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)
		authenticator.Options.UserHandle = []byte(app.users(t, "bob@example.com")[0])
		bobSignsIn := func() (api.AttemptID, any) {
			start := app.startSignIn(t)
			require.Len(t, start.Actions, 2, "before a proof, the answer says nothing about whose schema allows what")
			request, err := virtualwebauthn.ParseAssertionOptions(helpers.MustMarshal(t, start.Actions[1].Options))
			require.NoError(t, err)
			return start.AttemptID, app.verify(t, start.AttemptID, virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *request))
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
		app.refused(t, app.tryPassword(t, guess.AttemptID, email, "a guess"), "sign_in.refused")
		after := app.verify(t, guess.AttemptID, "")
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
				AttemptID:  api.NewOptAttemptID(page.AttemptID),
				Attributes: signUpEmail(email),
				Password:   password,
				Captcha:    api.NewOptString(solveCaptcha(t, page)),
			})
		}
		app.done(t, signUp(email, api.NewOptString(password)))
		// Eve guesses login names, and has an account with a passkey.
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: app.origin}
		authenticator, credential := virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		step := app.asksPasskey(t, signUp("eve@example.com", api.OptString{}), api.SignInActionTypePasskeyRegister)
		creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
		require.NoError(t, err)
		app.done(t, app.verify(t, step.AttemptID, virtualwebauthn.CreateAttestationResponse(rp, authenticator, credential, *creation)))
		authenticator.AddCredential(credential)
		authenticator.Options.UserHandle = []byte(app.users(t, "eve@example.com")[0])

		for name, identifier := range map[string]string{"somebody has it": email, "nobody has it": "nobody@example.com"} {
			t.Run(name, func(t *testing.T) {
				attempt := app.startSignIn(t).AttemptID
				app.refused(t, app.tryPassword(t, attempt, identifier, "a guess"), "sign_in.refused")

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
			AttemptID:  api.NewOptAttemptID(page.AttemptID),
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

	t.Run("a sign-up whose schema leaves the release before its passkey is set up makes no account", func(t *testing.T) {
		t.Parallel()
		rp := virtualwebauthn.RelyingParty{ID: "shop.example.com", Name: "Shop", Origin: "https://shop.example.com"}
		for name, deploy := range map[string]func(*testing.T, *loginApp){
			"the release leaves the schema out": func(t *testing.T, app *loginApp) {
				deployPrimaryLeavingOut(t, app.project.ID, func(pointer domain.ReleasePointer) bool {
					return pointer.Kind == domain.ReleasePointerKindSchema && pointer.Handle == "partner"
				})
			},
			"the schema turns passkeys off": func(t *testing.T, app *loginApp) {
				publishUserSchemaOf(t, app.project, "partner", true, false)
				deployPrimary(t, app.project.ID)
			},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				// The project's other schema keeps passkeys on throughout.
				app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)})
				publishUserSchemaOf(t, app.project, "partner", true, true)
				deployPrimary(t, app.project.ID)
				page := app.createSignUp(t, &api.CreateSignUpRequest{Schema: api.NewOptString("partner")}).(*api.SignInResponse)
				step := app.asksPasskey(t, app.createSignUp(t, &api.CreateSignUpRequest{
					AttemptID:  api.NewOptAttemptID(page.AttemptID),
					Schema:     api.NewOptString("partner"),
					Attributes: signUpEmail(email),
					Captcha:    api.NewOptString(solveCaptcha(t, page)),
				}), api.SignInActionTypePasskeyRegister)
				creation, err := virtualwebauthn.ParseAttestationOptions(helpers.MustMarshal(t, step.Actions[0].Options))
				require.NoError(t, err)
				created := virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *creation)

				deploy(t, app)
				app.refused(t, app.verify(t, step.AttemptID, created), "sign_in.refused")
				app.refused(t, app.verify(t, step.AttemptID, ""), "sign_in.refused")
				assert.Empty(t, app.users(t, email))
			})
		}
	})

	t.Run("a page on an IP address is not offered a passkey, which no browser runs there", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{})
		app.moveTo(t, "http://127.0.0.1:3000")
		onlyPassword := []api.SignInAction{{Type: api.SignInActionTypePassword}}
		assert.Equal(t, onlyPassword, app.startSignIn(t).Actions)
		assert.Equal(t, onlyPassword, app.askSignUp(t).Actions)

		app = newLoginApp(t, api.UserCreateConfig{}, publishPasskeyOnly)
		app.moveTo(t, "http://[::1]:3000")
		app.refused(t, app.askSignIn(t), "origin.invalid")
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{}), "origin.invalid")
		// Before the captcha, which this one does not even bring.
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{Attributes: signUpEmail(email)}), "origin.invalid")
	})

	t.Run("a sign-up that needs a passkey leaves no account behind on a page where none runs", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)}, publishMFAPolicies)
		signUp := func(page *api.SignInResponse) any {
			return app.createSignUp(t, &api.CreateSignUpRequest{
				AttemptID:  api.NewOptAttemptID(page.AttemptID),
				Attributes: signUpEmail(email),
				Password:   api.NewOptString(password),
				Captcha:    api.NewOptString(solveCaptcha(t, page)),
			})
		}
		secure, page := app.origin, app.askSignUp(t)
		app.moveTo(t, "http://shop.example.com:3000")
		app.refused(t, app.createSignUp(t, &api.CreateSignUpRequest{}), "origin.invalid")
		app.refused(t, signUp(page), "origin.invalid")
		assert.Empty(t, app.users(t, email))

		app.origin = secure
		app.asksPasskey(t, signUp(app.askSignUp(t)), api.SignInActionTypePasskeyRegister)
	})

	t.Run("a project that turned every method off says so", func(t *testing.T) {
		t.Parallel()
		app := newLoginApp(t, api.UserCreateConfig{}, func(t *testing.T, project *domain.Project) {
			publishUserSchemaOf(t, project, "", false, false)
		})
		app.refused(t, app.askSignIn(t), "sign_in.method_not_allowed")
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
	// Without the default content, so the project has no stored flow.
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false)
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
	published, err := app.client.PublishPolicy(t.Context(), api.NewUserCreatePolicyInputPublishPolicyRequest(api.UserCreatePolicyInput{
		Policy: api.SignUpPolicyNameSignUp,
		Config: signUp,
	}), api.PublishPolicyParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.Equal(t, signUp, userCreatePolicy(t, published).Config)
	deployPrimary(t, project.ID)
	return app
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
	req.Origin = api.AppOrigin(a.origin)
	res, err := a.client.CreateSignUp(t.Context(), req, api.CreateSignUpParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	return res
}

// startSignIn asks what the sign-in page can offer.
func (a *loginApp) startSignIn(t *testing.T) *api.SignInResponse {
	t.Helper()
	res := a.askSignIn(t)
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	return res.(*api.SignInResponse)
}

func (a *loginApp) askSignIn(t *testing.T) any {
	t.Helper()
	res, err := a.client.CreateSignIn(t.Context(), &api.CreateSignInRequest{Origin: api.AppOrigin(a.origin)}, api.CreateSignInParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	return res
}

func (a *loginApp) signIn(t *testing.T, email, password string) any {
	t.Helper()
	res, err := a.client.CreateSignIn(t.Context(), &api.CreateSignInRequest{
		Origin: api.AppOrigin(a.origin), Identifier: api.NewOptString(email), Password: api.NewOptString(password),
	}, api.CreateSignInParams{ProjectID: api.ProjectID(a.project.ID)})
	require.NoError(t, err)
	return res
}

// tryPassword sends a login name and a password to a sign-in in progress.
func (a *loginApp) tryPassword(t *testing.T, attempt api.AttemptID, identifier, password string) any {
	t.Helper()
	res, err := a.client.VerifySignIn(t.Context(), &api.VerifySignInRequest{
		Origin: api.AppOrigin(a.origin), Identifier: api.NewOptString(identifier), Password: api.NewOptString(password),
	}, api.VerifySignInParams{ProjectID: api.ProjectID(a.project.ID), AttemptID: attempt})
	require.NoError(t, err)
	return res
}

func (a *loginApp) verify(t *testing.T, attempt api.AttemptID, credential string) any {
	t.Helper()
	req := &api.VerifySignInRequest{Origin: api.AppOrigin(a.origin)}
	if credential != "" {
		req.Passkey.Set = true
		require.NoError(t, json.Unmarshal([]byte(credential), &req.Passkey.Value))
	}
	res, err := a.client.VerifySignIn(t.Context(), req, api.VerifySignInParams{ProjectID: api.ProjectID(a.project.ID), AttemptID: attempt})
	require.NoError(t, err)
	return res
}

func (a *loginApp) done(t *testing.T, res any) {
	t.Helper()
	require.IsType(t, &api.SignInResponse{}, res, helpers.MustMarshal(t, res))
	step := res.(*api.SignInResponse)
	assert.Equal(t, api.SignInResponseStateDone, step.State)
	assert.NotEmpty(t, step.SessionToken.Value)
	assert.Empty(t, step.Actions)
}

func (a *loginApp) asksPasskey(t *testing.T, res any, action api.SignInActionType) *api.SignInResponse {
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
