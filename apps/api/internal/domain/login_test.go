package domain

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLiveReleaseID(t *testing.T) {
	t.Parallel()

	slug, ok := ParseLiveReleaseID(LiveReleaseIDFor("web"))
	assert.True(t, ok)
	assert.Equal(t, "web", slug)

	slug, ok = ParseLiveReleaseID(LiveReleaseIDFor(""))
	assert.True(t, ok)
	assert.Empty(t, slug, "the project's configuration without a login")

	_, ok = ParseLiveReleaseID("rel_01KB3F7Y4Q2M8XVN")
	assert.False(t, ok, "a stored release is not live config")
	_, ok = ParseLiveReleaseID("")
	assert.False(t, ok)
}

func TestLoginPolicyLoosens(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		operation    string
		floor, login string
		want         []string
	}{
		{"a higher minimum tightens", "auth.factor.password.set", `{"min_length":8}`, `{"min_length":12}`, nil},
		{"a lower minimum loosens", "auth.factor.password.set", `{"min_length":12}`, `{"min_length":8}`, []string{"min_length"}},
		{"a shorter history loosens", "auth.factor.password.set", `{"history_depth":5}`, `{"history_depth":1}`, []string{"history_depth"}},
		{"a maximum is never a login's", "auth.factor.password.set", `{"max_length":64}`, `{"max_length":128}`, []string{"max_length"}},
		{"no floor: nothing loosens it", "auth.factor.password.set", ``, `{"min_length":4}`, nil},
		{"fewer client hosts tighten", "auth.client.admit", `{"document_hosts":["a.test","b.test"]}`, `{"document_hosts":["a.test"]}`, nil},
		{"another client host loosens", "auth.client.admit", `{"document_hosts":["a.test"]}`, `{"document_hosts":["c.test"]}`, []string{"document_hosts"}},
		{"a sign-up challenge never loosens", "user.create", `{}`, `{"challenge":"captcha"}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var floor []byte
			if tt.floor != "" {
				floor = []byte(tt.floor)
			}
			got, err := LoginPolicyLoosens(tt.operation, floor, []byte(tt.login))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	_, err := LoginPolicyLoosens("auth.session.create", nil, []byte(`{}`))
	require.ErrorIs(t, err, ErrLoginInvalid(nil), "a login tightens only the operations it may")
}

func TestMergeLoginPolicy(t *testing.T) {
	t.Parallel()

	merge := func(t *testing.T, operation, floor, login string) map[string]any {
		t.Helper()
		var f []byte
		if floor != "" {
			f = []byte(floor)
		}
		raw, err := MergeLoginPolicy(operation, f, []byte(login))
		require.NoError(t, err)
		var out map[string]any
		require.NoError(t, json.Unmarshal(raw, &out))
		return out
	}

	t.Run("the stricter setting wins, either way round", func(t *testing.T) {
		t.Parallel()
		got := merge(t, "auth.factor.password.set", `{"min_length":14,"history_depth":1}`, `{"min_length":12,"history_depth":3}`)
		assert.EqualValues(t, 14, got["min_length"], "a floor raised after the save still holds")
		assert.EqualValues(t, 3, got["history_depth"])
	})
	t.Run("a minimum above the floor's maximum moves the maximum", func(t *testing.T) {
		t.Parallel()
		got := merge(t, "auth.factor.password.set", `{"min_length":8,"max_length":10}`, `{"min_length":12}`)
		assert.EqualValues(t, 12, got["min_length"])
		assert.EqualValues(t, 12, got["max_length"])
	})
	t.Run("client hosts are the ones both allow", func(t *testing.T) {
		t.Parallel()
		got := merge(t, "auth.client.admit", `{"document_hosts":["a.test","b.test"]}`, `{"document_hosts":["b.test","c.test"]}`)
		assert.Equal(t, []any{"b.test"}, got["document_hosts"])
	})
	t.Run("no floor: the login's settings", func(t *testing.T) {
		t.Parallel()
		got := merge(t, "auth.factor.password.set", ``, `{"min_length":12}`)
		assert.EqualValues(t, 12, got["min_length"])
	})
}

func TestNormalizeLoginBody(t *testing.T) {
	t.Parallel()

	flows := []LoginFlow{{Name: "signup", RevisionID: "fd_2"}, {Name: "login", RevisionID: "fd_1"}}

	t.Run("sorts flows and normalizes preview URLs", func(t *testing.T) {
		t.Parallel()
		got, err := NormalizeLoginBody(LoginBody{
			Targets: LoginTargets{PreviewURLs: []string{"https://b.example.test", "https://a.example.test", "https://a.example.test"}},
			Flows:   flows,
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"https://a.example.test", "https://b.example.test"}, got.Targets.PreviewURLs)
		assert.Equal(t, "login", got.Flows[0].Name)
	})
	for name, body := range map[string]LoginBody{
		"no target":                           {Flows: flows},
		"primary and previews":                {Targets: LoginTargets{Primary: true, PreviewURLs: []string{"https://a.example.test"}}, Flows: flows},
		"no flow":                             {Targets: LoginTargets{Primary: true}},
		"a flow twice":                        {Targets: LoginTargets{Primary: true}, Flows: []LoginFlow{{Name: "login", RevisionID: "a"}, {Name: "login", RevisionID: "b"}}},
		"a preview URL that is not an origin": {Targets: LoginTargets{PreviewURLs: []string{"not a url"}}, Flows: flows},
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			t.Parallel()
			_, err := NormalizeLoginBody(body)
			require.ErrorIs(t, err, ErrLoginInvalid(nil))
		})
	}
}
