package view_test

import (
	"time"

	"strings"
	"testing"

	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5/api"
	"go.zitadel.com/zitadel/v5/login/view"
)

// upper stands in for a locale: every key renders upper-cased, so a test can
// tell a resolved key from a literal; an error payload is one key per "; ",
// each naming the step it was resolved for.
type upper struct{}

func (upper) Text(key string) string { return strings.ToUpper(key) }

func (u upper) Errors(step, raw string) []string {
	var out []string
	for key := range strings.SplitSeq(raw, "; ") {
		out = append(out, step+":"+u.Text(key))
	}
	return out
}

// The variant selectors are the login package's to decide; here the step must
// simply render whatever key it is handed, so these pass the key through. The
// selection itself is covered by TestTextsCustomIdentifier.
func (upper) DescriptionKey(key string, _ []api.Field) string { return key }

func (upper) NoticeKey(notice string, _ []api.Field) string { return notice }

func render(t *testing.T, step api.FlowStep) string {
	t.Helper()
	var out strings.Builder
	require.NoError(t, view.Step(step, upper{}, "?flow=flow_1").Render(t.Context(), &out))
	return out.String()
}

func TestField(t *testing.T) {
	for _, tc := range []struct {
		typ   api.FieldType
		value string
		want  string
	}{
		{api.FieldTypeText, `"Ada"`, `<input type="text" value="Ada" autocomplete="name" data-testid="zitadel-input-f" name="f" required>`},
		{api.FieldTypeEmail, ``, `<input type="email" value="" autocomplete="name" data-testid="zitadel-input-f" name="f" required>`},
		{api.FieldTypePassword, ``, `<input type="password" value=""`},
		{api.FieldTypeTel, ``, `<input type="tel"`},
		{api.FieldTypeNumber, `42.50`, `<input type="number" value="42.50"`},
		{api.FieldTypeURL, ``, `<input type="url"`},
		{api.FieldTypeDate, ``, `<input type="date"`},
		{api.FieldTypeDateTime, ``, `<input type="datetime-local"`},
		{api.FieldTypeHidden, `"x"`, `<input type="hidden" name="f" value="x">`},
		{api.FieldTypeCheckbox, `true`, `<input type="checkbox" value="true" checked autocomplete="name" data-testid="zitadel-checkbox-f" name="f" required>`},
		{api.FieldTypeSelect, `"b"`, `<select autocomplete="name" data-testid="zitadel-select-f" name="f" required><option value=""></option> <option value="a">a</option><option value="b" selected>b</option></select>`},
	} {
		t.Run(string(tc.typ), func(t *testing.T) {
			field := api.Field{
				Name:         "f",
				Type:         tc.typ,
				TextKey:      "f.label",
				Autocomplete: api.NewOptString("name"),
				Required:     api.NewOptBool(true),
				Value:        jx.Raw(tc.value),
				Validation:   api.NewOptFieldValidation(api.FieldValidation{Enum: []string{"a", "b"}}),
			}
			html := render(t, api.FlowStep{Fields: []api.Field{field}})
			assert.Contains(t, html, tc.want)
			if tc.typ != api.FieldTypeHidden {
				assert.Contains(t, html, "F.LABEL", "the label is resolved")
			}
		})
	}

	html := render(t, api.FlowStep{Fields: []api.Field{{Name: "f", Type: api.FieldTypeText, ReadOnly: api.NewOptBool(true)}}})
	assert.Contains(t, html, `<input type="text" value="" data-testid="zitadel-input-f" name="f" readonly>`, "no autocomplete attribute when the API sends none")
	html = render(t, api.FlowStep{Fields: []api.Field{{Name: "f", Type: api.FieldTypeText, Value: jx.Raw(`null`)}}})
	assert.Contains(t, html, `value=""`, "a null value is no value")

	// A credential field is named for its method in the automation hooks,
	// while the control keeps the wire key it submits under.
	html = render(t, api.FlowStep{Fields: []api.Field{{Name: "x-auth-methods#password", Type: api.FieldTypePassword}}})
	assert.Contains(t, html, `data-testid="zitadel-input-password"`, "the hook drops the credential prefix")
	assert.Contains(t, html, `name="x-auth-methods#password"`, "the submitted name keeps it")
}

func TestFieldReadOnlyCheckboxAndSelect(t *testing.T) {
	// A browser lets a readonly checkbox or select be changed anyway, so the
	// control is disabled and its value submitted beside it instead.
	checked := api.Field{Name: "f", Type: api.FieldTypeCheckbox, ReadOnly: api.NewOptBool(true), Value: jx.Raw(`true`)}
	html := render(t, api.FlowStep{Fields: []api.Field{checked}})
	assert.Contains(t, html, "disabled")
	assert.NotContains(t, html, "readonly", "readonly would not hold it")
	assert.Contains(t, html, `<input type="hidden" name="f" value="true">`, "and the value is still submitted")

	unchecked := api.Field{Name: "f", Type: api.FieldTypeCheckbox, ReadOnly: api.NewOptBool(true), Value: jx.Raw(`false`)}
	html = render(t, api.FlowStep{Fields: []api.Field{unchecked}})
	assert.NotContains(t, html, `type="hidden"`, "an unchecked box submits nothing, as a live one would")

	sel := api.Field{
		Name: "f", Type: api.FieldTypeSelect, ReadOnly: api.NewOptBool(true), Value: jx.Raw(`"b"`),
		Validation: api.NewOptFieldValidation(api.FieldValidation{Enum: []string{"a", "b"}}),
	}
	html = render(t, api.FlowStep{Fields: []api.Field{sel}})
	assert.Contains(t, html, "disabled")
	assert.Contains(t, html, `<input type="hidden" name="f" value="b">`)
}

func TestStepDescriptionDropsTheProviderWording(t *testing.T) {
	// The API appends .sso whenever the step has providers, and that wording
	// offers to continue with one; this renderer shows no provider buttons.
	html := render(t, api.FlowStep{
		Name:         "password",
		Texts:        api.NewOptStepTexts(api.StepTexts{DescriptionKey: api.NewOptNilString("password.description.sso")}),
		SSOProviders: []api.SSOProvider{{ID: "idp_1", Name: "Example IdP", Template: "generic"}},
	})
	assert.Contains(t, html, `<p class="description">PASSWORD.DESCRIPTION</p>`, "the plain sentence, not the provider one")
	assert.NotContains(t, html, "PASSWORD.DESCRIPTION.SSO")
}

func TestStep(t *testing.T) {
	html := render(t, api.FlowStep{
		Name: "password",
		Texts: api.NewOptStepTexts(api.StepTexts{
			TitleKey:       api.NewOptString("password.title"),
			DescriptionKey: api.NewOptNilString("password.description"),
		}),
		Error:      api.NewOptNilString("error.email_required; error.password_required"),
		Notice:     api.NewOptNilString("notice.user_already_exists"),
		Identifier: api.NewOptFlowStepIdentifier(api.FlowStepIdentifier{Value: "a@example.com", Autocomplete: "username"}),
		Actions: []api.FlowStepAction{
			{Name: "submit", Kind: api.FlowStepActionKindSubmit, Primary: api.NewOptBool(true), TextKey: api.NewOptString("password.action.signin")},
			{Name: "back", Kind: api.FlowStepActionKindBack},
			{Name: "passkey", Kind: api.FlowStepActionKindPasskey},
		},
		SSOProviders: []api.SSOProvider{{ID: "idp_1", Name: "Example"}},
	})

	// novalidate: without it the browser refuses the passkey button's
	// requestSubmit() while a required field is empty, and drops the proof.
	assert.Contains(t, html, `<form method="post" action="?flow=flow_1" class="step" data-step="password" novalidate>`)
	assert.Contains(t, html, "<h1>PASSWORD.TITLE</h1>")
	assert.Contains(t, html, `<p class="description">PASSWORD.DESCRIPTION</p>`)
	assert.Contains(t, html, `<p class="notice" role="status">NOTICE.USER_ALREADY_EXISTS</p>`)
	assert.Contains(t, html, `<p class="error" role="alert">password:ERROR.EMAIL_REQUIRED</p><p class="error" role="alert">password:ERROR.PASSWORD_REQUIRED</p>`, "one alert per key, resolved for the step it belongs to")
	assert.Contains(t, html, `<input id="zl-paired-identifier" class="identifier" type="text" value="a@example.com" autocomplete="username" readonly`)
	assert.Contains(t, html, `<button type="submit" name="action" value="submit" class="action primary" data-testid="zitadel-action-submit">PASSWORD.ACTION.SIGNIN</button>`)
	assert.Contains(t, html, `<button type="submit" name="action" value="back" class="action back" data-testid="zitadel-action-back" data-skips-gate>BACK</button>`, "back sends no fields, so it never waits for the gate")
	assert.Contains(t, html, `<button type="submit" name="action" value="passkey" class="action" data-testid="zitadel-action-passkey">PASSKEY</button>`, "a passkey action posts like any other")
	assert.NotContains(t, html, "<zl-passkey", "no challenge, no atom")
	assert.NotContains(t, html, "challenge_response")
	assert.NotContains(t, html, "passkey.js")
	// The step offers a provider and the page offers nothing: external
	// sign-in ends on a callback path this host does not serve, so a button
	// would send the visitor to a 404 after a successful provider login.
	assert.NotContains(t, html, "sso_provider_id", "no provider button until the callback proxy exists")
	assert.NotContains(t, html, `class="sso"`)
	assert.NotContains(t, html, "SSO.DIVIDER")
}

func TestStepChallenge(t *testing.T) {
	challenge := func(method api.FlowStepChallengeMethod, options string) api.FlowStep {
		var opts api.FlowStepChallengeOptions
		require.NoError(t, opts.UnmarshalJSON([]byte(options)))
		return api.FlowStep{Name: "password", Challenge: api.NewOptFlowStepChallenge(api.FlowStepChallenge{
			Method:      api.NewOptFlowStepChallengeMethod(method),
			ChallengeID: api.NewOptString("ch_1"),
			Options:     api.NewOptFlowStepChallengeOptions(opts),
		})}
	}

	// A sign-in: the atom over the options, escaped as any attribute, the
	// input the glue fills, the paragraph it writes an error to, the script.
	html := render(t, challenge(api.FlowStepChallengeMethodPasskey, `{"challenge":"a<b\"c"}`))
	assert.Contains(t, html, `<zl-passkey ceremony="authenticate" method="passkey" challenge-id="ch_1" options="{&#34;challenge&#34;:&#34;a&lt;b\&#34;c&#34;}" pending-label="PASSKEY.PENDING.STATUS" cancel-label="ACTION.CANCEL"></zl-passkey>`)
	assert.Contains(t, html, `<input type="hidden" name="challenge_response">`)
	assert.Contains(t, html, `<p class="error passkey-error" role="alert" hidden data-cancelled="ERROR.PASSKEY_CANCELLED" data-timeout="ERROR.PASSKEY_TIMEOUT" data-failed="ERROR.PASSKEY_FAILED"></p>`)
	assert.Contains(t, html, `<script type="module" src="passkey.js"></script></form>`, "inside the form, so the glue finds it from the atom")

	// A registration, by its method or by the user in the options.
	html = render(t, challenge(api.FlowStepChallengeMethodPasskeyRegister, `{"challenge":"x"}`))
	assert.Contains(t, html, `<zl-passkey ceremony="register" method="passkey_register"`)
	html = render(t, challenge(api.FlowStepChallengeMethodPasskey, `{"user":{"id":"u_1"}}`))
	assert.Contains(t, html, `<zl-passkey ceremony="register" method="passkey_register" challenge-id="ch_1" options="{&#34;user&#34;:{&#34;id&#34;:&#34;u_1&#34;}}"`)
}

func TestStepSignupGate(t *testing.T) {
	challenge := api.PowChallenge{
		Protocol: "zitadel_pow_poc_v1", ChallengeID: "chl_1",
		ProfileID: "pbkdf2_sha256_5000_l1", Salt: "0011", Nonce: "aabb", KeyPrefix: "ffee",
		ExpiresAt: time.Date(2026, 11, 2, 15, 5, 0, 0, time.UTC),
	}

	t.Run("a gate carrying a puzzle gives the browser what it needs", func(t *testing.T) {
		html := render(t, api.FlowStep{
			Name: "register-password",
			Gates: api.FlowStepGates{"signup_pow": {
				Kind: "captcha", Provider: "zitadel_pow",
				Challenge: api.NewOptPowChallenge(challenge),
			}},
		})
		assert.Contains(t, html, `data-signup-pow-field="gate_proof.signup_pow"`)
		assert.Contains(t, html, `name="gate_proof.signup_pow"`, "the field the driver routes to gate_proofs")
		assert.Contains(t, html, `src="signup-pow.js"`)
		// The puzzle is an attribute value, so templ escapes it.
		assert.Contains(t, html, "&#34;challenge_id&#34;:&#34;chl_1&#34;")
		assert.NotContains(t, html, `"challenge_id":"chl_1"`, "unescaped JSON would break out of the attribute")
		// The solver refuses a puzzle with no expiry, so every field it reads
		// has to be there, not only the ones the proof is built from.
		assert.Contains(t, html, "&#34;expires_at&#34;:&#34;2026-11-02T15:05:00Z&#34;")
		for _, field := range []string{"protocol", "profile_id", "salt", "nonce", "key_prefix"} {
			assert.Contains(t, html, "&#34;"+field+"&#34;:", field)
		}
	})

	t.Run("a gate that only announces itself asks the browser for nothing", func(t *testing.T) {
		html := render(t, api.FlowStep{
			Name:  "register-password",
			Gates: api.FlowStepGates{"signup_pow": {Kind: "captcha", Provider: "zitadel_pow"}},
		})
		assert.NotContains(t, html, "data-signup-pow", "no puzzle until a step read issues one")
		assert.NotContains(t, html, "signup-pow.js")
		assert.NotContains(t, html, "gate_proof.")
	})

	t.Run("no gate, nothing", func(t *testing.T) {
		html := render(t, api.FlowStep{Name: "password"})
		assert.NotContains(t, html, "signup-pow")
		assert.NotContains(t, html, "gate_proof.")
	})
}
