package lockout

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// passwordThenPasskey is email, then password, then a passkey sign-in.
func passwordThenPasskey(withRegister bool) Flow {
	passkey := []Move{{Kind: "passkey", Needs: "passkey", To: "done"}}
	if withRegister {
		passkey = append(passkey, Move{Kind: "passkey_register", Needs: "nothing", To: "done"})
	}
	return Flow{
		Name: "default-login", Schema: "human-user", Entry: "identify",
		Steps: map[string]Step{
			"identify": {Moves: []Move{{Kind: "submit", Needs: "nothing", NeedsFields: []string{"email"}, To: "password"}}},
			"password": {Moves: []Move{{Kind: "submit", Needs: "password", To: "passkey"}}},
			"passkey":  {Moves: passkey},
			"done":     {Complete: true},
		},
	}
}

// passwordOnly is email, then password, then done.
func passwordOnly() Flow {
	return Flow{
		Name: "default-login", Schema: "human-user", Entry: "identify",
		Steps: map[string]Step{
			"identify": {Moves: []Move{
				{Kind: "submit", Needs: "nothing", NeedsFields: []string{"email"}, To: "password"},
				{Kind: "passkey", Needs: "passkey", To: "done"},
			}},
			"password": {Moves: []Move{{Kind: "submit", Needs: "password", To: "done"}}},
			"done":     {Complete: true},
		},
	}
}

// ssoOffering is a step that offers the connections, each signing the user
// in, then a step that finishes.
func ssoOffering(connections ...string) Flow {
	moves := []Move{}
	for _, slug := range connections {
		moves = append(moves, Move{Kind: "sso", Needs: SSOCredential(slug), To: "done"})
	}
	return Flow{
		Name: "sso-login", Schema: "human-user", Entry: "identify",
		Steps: map[string]Step{
			"identify": {Moves: moves},
			"done":     {Complete: true},
		},
	}
}

// ssoThenPasskey is a provider sign-in followed by a passkey step.
func ssoThenPasskey(connection string) Flow {
	return Flow{
		Name: "sso-then-passkey", Schema: "human-user", Entry: "identify",
		Steps: map[string]Step{
			"identify": {Moves: []Move{{Kind: "sso", Needs: SSOCredential(connection), To: "passkey"}}},
			"passkey":  {Moves: []Move{{Kind: "passkey", Needs: "passkey", To: "done"}}},
			"done":     {Complete: true},
		},
	}
}

var (
	google       = UserKind{Schema: "human-user", Has: []string{"sso:google"}, Count: 30}
	linkedToBoth = UserKind{Schema: "human-user", Has: []string{"sso:google", "sso:okta"}, Count: 20}
	ssoKey       = UserKind{Schema: "human-user", Has: []string{"passkey", "sso:google"}, Count: 10}

	sarah = UserKind{Schema: "human-user", Has: []string{"password"}, Count: 1_840_000}
	tom   = UserKind{Schema: "human-user", Has: []string{"password", "passkey"}, Count: 150_000}
	pia   = UserKind{Schema: "human-user", Has: []string{"passkey"}, Count: 4_000}
)

func both() Schema { return Schema{Methods: []string{"password", "passkey"}} }

func TestCheck(t *testing.T) {
	tests := []struct {
		name  string
		input Input
		want  []Finding
	}{
		{
			name:  "a passkey step with no way to create one locks out password-only users",
			input: Input{MFAEnabled: true, Flows: []Flow{passwordThenPasskey(false)}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{sarah, tom}},
			want:  []Finding{{Schema: "human-user", Has: []string{"password"}, Users: 1_840_000, StuckAt: []string{"identify", "passkey", "password"}}},
		},
		{
			name:  "offering to create a passkey there lets them in",
			input: Input{MFAEnabled: true, Flows: []Flow{passwordThenPasskey(true)}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{sarah, tom}},
		},
		{
			name:  "MFA on with a password-only flow locks out everyone without a passkey path",
			input: Input{MFAEnabled: true, Flows: []Flow{passwordOnly()}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{sarah, pia}},
			want: []Finding{
				{Schema: "human-user", Has: []string{"password"}, Users: 1_840_000, StuckAt: []string{"done", "identify", "password"}},
				{Schema: "human-user", Has: []string{"passkey"}, Users: 4_000, StuckAt: []string{"done", "identify", "password"}, Conditional: ConditionalPasskeyUserVerification},
			},
		},
		{
			name:  "turning passkeys off strands users who only have one",
			input: Input{Flows: []Flow{passwordOnly()}, Schemas: map[string]Schema{"human-user": {Methods: []string{"password"}}}, UserKinds: []UserKind{sarah, pia}},
			want:  []Finding{{Schema: "human-user", Has: []string{"passkey"}, Users: 4_000, StuckAt: []string{"identify", "password"}}},
		},
		{
			name:  "looking users up by a field they lack strands them",
			input: Input{Flows: []Flow{passwordOnly()}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{{Schema: "human-user", Has: []string{"password"}, Missing: []string{"email"}, Count: 12}}},
			want:  []Finding{{Schema: "human-user", Has: []string{"password"}, Missing: []string{"email"}, Users: 12, StuckAt: []string{"identify"}}},
		},
		{
			name:  "a schema no flow serves strands its users",
			input: Input{Flows: []Flow{passwordOnly()}, Schemas: map[string]Schema{"human-user": both(), "partner": both()}, UserKinds: []UserKind{{Schema: "partner", Has: []string{"password"}, Count: 7}}},
			want:  []Finding{{Schema: "partner", Has: []string{"password"}, Users: 7}},
		},
		{
			name: "a provider that never sends a required field breaks its sign-ups",
			input: Input{
				Flows:     []Flow{passwordOnly()},
				Schemas:   map[string]Schema{"human-user": {Methods: []string{"password", "sso"}, Required: []string{"email", "company"}, Asked: []string{"email"}}},
				IDPClaims: map[string][]string{"google": {"email", "name"}},
			},
			want: []Finding{{Schema: "human-user", Provider: "google", NeverSent: "company"}},
		},
		{
			name: "registering a passkey before proving anything does not let an existing user in",
			input: Input{MFAEnabled: true, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{sarah}, Flows: []Flow{{
				Name: "default-login", Schema: "human-user", Entry: "identify",
				Steps: map[string]Step{
					"identify": {Moves: []Move{
						{Kind: "submit", Needs: "nothing", NeedsFields: []string{"email"}, To: "password"},
						{Kind: "passkey_register", Needs: "nothing", To: "done"},
					}},
					"password": {Moves: []Move{{Kind: "submit", Needs: "password", To: "done"}}},
					"done":     {Complete: true},
				},
			}}},
			want: []Finding{{Schema: "human-user", Has: []string{"password"}, Users: 1_840_000, StuckAt: []string{"done", "identify", "password"}}},
		},
		{
			name:  "a password and a passkey meet MFA",
			input: Input{MFAEnabled: true, Flows: []Flow{passwordThenPasskey(false)}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{tom}},
		},
		{
			name:  "a passkey alone on a schema without a password verifies the user and meets MFA",
			input: Input{MFAEnabled: true, Flows: []Flow{passwordOnly()}, Schemas: map[string]Schema{"human-user": {Methods: []string{"passkey"}}}, UserKinds: []UserKind{pia}},
		},
		{
			name:  "a passkey alone on a schema with a password signs in only if it verifies the user",
			input: Input{MFAEnabled: true, Flows: []Flow{passwordOnly()}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{pia}},
			want:  []Finding{{Schema: "human-user", Has: []string{"passkey"}, Users: 4_000, StuckAt: []string{"done", "identify", "password"}, Conditional: ConditionalPasskeyUserVerification}},
		},
		{
			name:  "without MFA a passkey alone signs in whatever it verifies",
			input: Input{Flows: []Flow{passwordOnly()}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{pia}},
		},
		{
			name:  "a provider sign-in then a passkey that may not verify the user is conditional under MFA",
			input: Input{MFAEnabled: true, Flows: []Flow{ssoThenPasskey("google")}, Schemas: map[string]Schema{"human-user": {Methods: []string{"password", "passkey", "sso"}}}, UserKinds: []UserKind{ssoKey}},
			want:  []Finding{{Schema: "human-user", Has: []string{"passkey", "sso:google"}, Users: 10, StuckAt: []string{"done", "identify", "passkey"}, Conditional: ConditionalPasskeyUserVerification}},
		},
		{
			name:  "a provider sign-in then a passkey that must verify the user meets MFA",
			input: Input{MFAEnabled: true, Flows: []Flow{ssoThenPasskey("google")}, Schemas: map[string]Schema{"human-user": {Methods: []string{"passkey", "sso"}}}, UserKinds: []UserKind{ssoKey}},
		},
		{
			name:  "a provider sign-in alone is refused under MFA",
			input: Input{MFAEnabled: true, Flows: []Flow{ssoOffering("google")}, Schemas: map[string]Schema{"human-user": {Methods: []string{"password", "passkey", "sso"}}}, UserKinds: []UserKind{google}},
			want:  []Finding{{Schema: "human-user", Has: []string{"sso:google"}, Users: 30, StuckAt: []string{"done", "identify"}}},
		},
		{
			name:  "a provider sign-in alone signs in without MFA",
			input: Input{Flows: []Flow{ssoOffering("google")}, Schemas: map[string]Schema{"human-user": {Methods: []string{"sso"}}}, UserKinds: []UserKind{google}},
		},
		{
			name:  "a user linked to google facing a step that offers only okta is locked out",
			input: Input{Flows: []Flow{ssoOffering("okta")}, Schemas: map[string]Schema{"human-user": {Methods: []string{"sso"}}}, UserKinds: []UserKind{google}},
			want:  []Finding{{Schema: "human-user", Has: []string{"sso:google"}, Users: 30, StuckAt: []string{"identify"}}},
		},
		{
			name:  "a user linked to both connections signs in through the one the step offers",
			input: Input{Flows: []Flow{ssoOffering("okta")}, Schemas: map[string]Schema{"human-user": {Methods: []string{"sso"}}}, UserKinds: []UserKind{linkedToBoth}},
		},
		{
			name:  "a step offering both connections lets either user in",
			input: Input{Flows: []Flow{ssoOffering("google", "okta")}, Schemas: map[string]Schema{"human-user": {Methods: []string{"sso"}}}, UserKinds: []UserKind{google, linkedToBoth}},
		},
		{
			name:  "a schema that turns sso off strands a linked user",
			input: Input{Flows: []Flow{ssoOffering("google")}, Schemas: map[string]Schema{"human-user": {Methods: []string{"password"}}}, UserKinds: []UserKind{google}},
			want:  []Finding{{Schema: "human-user", Has: []string{"sso:google"}, Users: 30, StuckAt: []string{"identify"}}},
		},
		{
			name:  "nothing changed, nothing found",
			input: Input{Flows: []Flow{passwordOnly()}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{sarah, tom, pia}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Check(t.Context(), tt.input)
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestCheckRefusesInputItCannotRead(t *testing.T) {
	flow := func(edit func(*Flow)) Input {
		f := passwordOnly()
		edit(&f)
		return Input{Flows: []Flow{f}, Schemas: map[string]Schema{"human-user": both()}, UserKinds: []UserKind{sarah}}
	}
	tests := map[string]Input{
		"a flow with no schema":   flow(func(f *Flow) { f.Schema = "" }),
		"a flow starting nowhere": flow(func(f *Flow) { f.Entry = "missing" }),
		"a move to a missing step": flow(func(f *Flow) {
			f.Steps["password"] = Step{Moves: []Move{{Kind: "submit", Needs: "password", To: "missing"}}}
		}),
		"a move needing a typo": flow(func(f *Flow) {
			f.Steps["password"] = Step{Moves: []Move{{Kind: "submit", Needs: "pasword", To: "done"}}}
		}),
		"a move with no kind":        flow(func(f *Flow) { f.Steps["password"] = Step{Moves: []Move{{Needs: "password", To: "done"}}} }),
		"a flow that never finishes": flow(func(f *Flow) { f.Steps["done"] = Step{} }),
		"a schema enabling a typo":   {Schemas: map[string]Schema{"human-user": {Methods: []string{"pasword"}}}},
		"users holding a typo":       {UserKinds: []UserKind{{Schema: "human-user", Has: []string{"pasword"}, Count: 1}}},
		"a user kind with no users":  {UserKinds: []UserKind{{Schema: "human-user", Has: []string{"password"}}}},
		"a move needing sso with no connection": flow(func(f *Flow) {
			f.Steps["password"] = Step{Moves: []Move{{Kind: "sso", Needs: "sso:", To: "done"}}}
		}),
		"a move needing sso without naming a connection": flow(func(f *Flow) {
			f.Steps["password"] = Step{Moves: []Move{{Kind: "sso", Needs: "sso", To: "done"}}}
		}),
		"users holding sso without a connection":     {UserKinds: []UserKind{{Schema: "human-user", Has: []string{"sso"}, Count: 1}}},
		"users holding sso with an empty connection": {UserKinds: []UserKind{{Schema: "human-user", Has: []string{"sso:"}, Count: 1}}},
		"a user kind with no schema":                 {UserKinds: []UserKind{{Has: []string{"password"}, Count: 1}}},
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Check(t.Context(), input)
			require.Error(t, err)
		})
	}
}

// BenchmarkCheck is a large project: 10 flows of 30 steps, 64 kinds of user.
func BenchmarkCheck(b *testing.B) {
	input := Input{MFAEnabled: true, Schemas: map[string]Schema{}}
	creds := []string{"password", "passkey", "sso:google"}
	for f := range 10 {
		schema := fmt.Sprintf("schema-%d", f)
		input.Schemas[schema] = Schema{Methods: []string{"password", "passkey", "sso"}}
		flow := Flow{Name: schema, Schema: schema, Entry: "s0", Steps: map[string]Step{"done": {Complete: true}}}
		for s := range 30 {
			next := fmt.Sprintf("s%d", s+1)
			if s == 29 {
				next = "done"
			}
			flow.Steps[fmt.Sprintf("s%d", s)] = Step{Moves: []Move{
				{Kind: "submit", Needs: creds[s%3], To: next},
				{Kind: "passkey_register", Needs: "nothing", To: next},
				{Kind: "back", Needs: "nothing", To: "s0"},
			}}
		}
		input.Flows = append(input.Flows, flow)
		for k := range 7 {
			var has []string
			for i, c := range creds {
				if (k+1)&(1<<i) != 0 {
					has = append(has, c)
				}
			}
			input.UserKinds = append(input.UserKinds, UserKind{Schema: schema, Has: has, Count: 100_000})
		}
	}
	for b.Loop() {
		if _, err := Check(b.Context(), input); err != nil {
			b.Fatal(err)
		}
	}
}

func TestFindingString(t *testing.T) {
	assert.Equal(t,
		`7 users of "partner" holding [password] can no longer sign in: no login flow in this release serves their schema`,
		Finding{Schema: "partner", Has: []string{"password"}, Users: 7}.String())
	assert.Equal(t,
		`2 users of "human-user" holding [password] (missing []) can no longer sign in; they reach only [identify password]`,
		Finding{Schema: "human-user", Has: []string{"password"}, Users: 2, StuckAt: []string{"identify", "password"}}.String())
}
