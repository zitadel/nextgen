package oauth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssertionScopes(t *testing.T) {
	t.Parallel()
	offered := []string{"project.read", "user.read", "team.read"}
	for name, tc := range map[string]struct {
		requested []string
		asserted  string
		want      []string
	}{
		"nothing named gets every offered scope":     {want: offered},
		"only sign-in scopes named is none named":    {requested: []string{"openid", "profile"}, want: offered},
		"the assertion's scopes when none requested": {asserted: "user.read user.write", want: []string{"user.read"}},
		"writes asked for are left out":              {requested: []string{"project.read", "project.write", "user.read", "openid"}, want: []string{"project.read", "user.read"}},
		"requested within the assertion's":           {requested: []string{"project.read", "user.read"}, asserted: "user.read", want: []string{"user.read"}},
		"repeats are granted once":                   {requested: []string{"user.read", "user.read"}, want: []string{"user.read"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := assertionScopes(tc.requested, tc.asserted, offered)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
	for name, tc := range map[string]struct {
		requested []string
		asserted  string
	}{
		"only writes":                       {requested: []string{"user.write"}},
		"a scope no API has":                {requested: []string{"no.such"}},
		"requested outside the assertion's": {requested: []string{"project.read"}, asserted: "user.read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := assertionScopes(tc.requested, tc.asserted, offered)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "invalid_scope")
		})
	}
}
