package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Each template's provider vouches for the email by its own claim: Entra ID
// sends no email_verified, so its connection would create no one with that
// default.
func TestTeamConnectionEmailVerifiedClaim(t *testing.T) {
	t.Parallel()
	for template, want := range map[string]string{
		"okta":   "email_verified",
		"google": "email_verified",
		"oidc":   "email_verified",
		"entra":  "xms_edov",
	} {
		assert.Equal(t, want, teamConnectionEmailVerifiedClaim(template), template)
	}
}
