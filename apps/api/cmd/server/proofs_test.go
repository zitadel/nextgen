package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every server that takes the platform's access tokens reads the proof beside
// one: the server whose issuer signs them, and a remote cell, which signs none.
func TestReadsProofs(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		role          Role
		oauth, people bool
		want          bool
	}{
		"all, with the platform's issuer":         {role: RoleAll, oauth: true, people: true, want: true},
		"platform, with its issuer":               {role: RolePlatform, oauth: true, people: true, want: true},
		"a cell, which has no issuer":             {role: RoleCell, want: true},
		"all, without oauth":                      {role: RoleAll, people: true},
		"all, with oauth but no platform project": {role: RoleAll, oauth: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var cfg Config
			cfg.Role = tt.role
			cfg.OAuth.Enabled = tt.oauth
			cfg.OAuth.DPoPProofWindow = time.Minute
			cfg.Platform.BootstrapProject = tt.people
			cfg.Server.PublicBase = "https://api.example.com"
			reads, err := readsProofs(cfg)
			require.NoError(t, err)
			assert.Equal(t, tt.want, reads != nil)
		})
	}
}
