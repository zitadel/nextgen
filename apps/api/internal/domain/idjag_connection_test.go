package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestParseIDJAGConnection(t *testing.T) {
	t.Parallel()

	got, err := domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"id_jag","id_jag":{"issuer":"https://issuer.example","domains":["example.com"]}}`))
	require.NoError(t, err)
	assert.Equal(t, &domain.IDJAGConnection{ID: "idp_1", Issuer: "https://issuer.example", Domains: []string{"example.com"}, Enabled: true}, got, "on unless turned off, with no platform admin reach")

	got, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"id_jag","id_jag":{"issuer":"https://issuer.example","domains":["example.com"],"enabled":false}}`))
	require.NoError(t, err)
	assert.False(t, got.Enabled)

	got, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"id_jag","id_jag":{"issuer":"https://issuer.example","domains":["example.com"],"platform_admin_reach":true}}`))
	require.NoError(t, err)
	assert.True(t, got.PlatformAdminReach, "only when the document turns it on")

	got, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"oidc","oidc":{"issuer":"https://issuer.example"}}`))
	require.NoError(t, err)
	assert.Nil(t, got, "a sign-in provider is no id_jag connection")

	for _, field := range []string{`"subject_claim":"sub"`, `"claim_mapping":{}`, `"verified_claims":{"email":true}`, `"provisioning":{"creation":"auto"}`} {
		_, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"id_jag",`+field+`,"id_jag":{"issuer":"https://issuer.example","domains":["example.com"]}}`))
		require.ErrorIs(t, err, domain.ErrRequestInvalid(), "%s is for sign-in providers", field)
	}
	_, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"id_jag"}`))
	var de domain.Error
	require.ErrorAs(t, err, &de)
	assert.Equal(t, domain.ErrIDPProtocolBlockMissing(domain.IDPProtocolIDJAG).Code, de.Code)

	// The schema's pattern lets these through; the server reads keys from
	// the issuer, so it must be a plain https URL.
	for _, issuer := range []string{
		"https://identity.anthropic.com@evil.example/issuers/a",
		"http://localhost:8080/issuers/a",
		"https://issuer.example/issuers/a?x=1",
		"https://issuer.example/issuers/a#x",
		"https://issuer.example/" + strings.Repeat("a", 512),
	} {
		_, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"id_jag","id_jag":{"issuer":"`+issuer+`","domains":["example.com"]}}`))
		require.ErrorIs(t, err, domain.ErrRequestInvalid(), issuer)
	}
}

func TestIDJAGConnectionCovers(t *testing.T) {
	t.Parallel()

	c := &domain.IDJAGConnection{Domains: []string{"example.com"}}
	for email, want := range map[string]bool{
		"ada@example.com":      true,
		"Ada@EXAMPLE.com":      true,
		"ada@sub.example.com":  false,
		"ada@example.com.evil": false,
		"ada@notexample.com":   false,
		"example.com":          false,
		"ada@":                 false,
		"@example.com":         false,
		"a@b@example.com":      true,
	} {
		assert.Equal(t, want, c.Covers(email), email)
	}
	var none *domain.IDJAGConnection
	assert.False(t, none.Covers("ada@example.com"))
}
