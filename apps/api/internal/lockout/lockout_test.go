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

var (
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
			want:  []Finding{{Schema: "human-user", Has: []string{"password"}, Users: 1_840_000, StuckAt: []string{"done", "identify", "password"}}},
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
		"a user kind with no schema": {UserKinds: []UserKind{{Has: []string{"password"}, Count: 1}}},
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
	creds := []string{"password", "passkey", "sso"}
	for f := range 10 {
		schema := fmt.Sprintf("schema-%d", f)
		input.Schemas[schema] = Schema{Methods: creds}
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
