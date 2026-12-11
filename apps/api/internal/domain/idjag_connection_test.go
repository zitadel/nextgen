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

	got, err := domain.ParseIDJAGConnection("idp_1", []byte(`{"id_jag":{"issuer":"https://issuer.example","domains":["example.com"]}}`))
	require.NoError(t, err)
	assert.Equal(t, &domain.IDJAGConnection{ID: "idp_1", Issuer: "https://issuer.example", Domains: []string{"example.com"}, Enabled: true}, got, "on unless turned off")

	got, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"id_jag":{"issuer":"https://issuer.example","domains":["example.com"],"enabled":false}}`))
	require.NoError(t, err)
	assert.False(t, got.Enabled)

	got, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"oidc","oidc":{"issuer":"https://issuer.example"}}`))
	require.NoError(t, err)
	assert.Nil(t, got, "a connection without an id_jag block trusts no issuer for Cross App Access")

	// A sign-in connection may trust its issuer for Cross App Access too, and
	// keeps its sign-in fields.
	got, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"protocol":"oidc","subject_claim":"sub","oidc":{"issuer":"https://issuer.example"},"id_jag":{"issuer":"https://issuer.example","domains":["example.com"]}}`))
	require.NoError(t, err)
	assert.Equal(t, "https://issuer.example", got.Issuer)

	for _, field := range []string{`"subject_claim":"sub"`, `"claim_mapping":{}`, `"verified_claims":{"email":true}`, `"provisioning":{"creation":"auto"}`} {
		_, err = domain.ParseIDJAGConnection("idp_1", []byte(`{`+field+`,"id_jag":{"issuer":"https://issuer.example","domains":["example.com"]}}`))
		require.ErrorIs(t, err, domain.ErrRequestInvalid(), "%s is for sign-in providers", field)
	}

	// The schema's pattern lets these through; the server reads keys from
	// the issuer, so it must be a plain https URL.
	for _, issuer := range []string{
		"https://identity.anthropic.com@evil.example/issuers/a",
		"http://localhost:8080/issuers/a",
		"https://issuer.example/issuers/a?x=1",
		"https://issuer.example/issuers/a#x",
		"https://issuer.example/" + strings.Repeat("a", 512),
	} {
		_, err = domain.ParseIDJAGConnection("idp_1", []byte(`{"id_jag":{"issuer":"`+issuer+`","domains":["example.com"]}}`))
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

func TestIDJAGConnectionSame(t *testing.T) {
	t.Parallel()

	base := &domain.IDJAGConnection{ID: "idp_1", Issuer: "https://issuer.example", Domains: []string{"example.com"}, Enabled: true}
	assert.True(t, base.Same(&domain.IDJAGConnection{ID: "idp_1", Issuer: "https://issuer.example", Domains: []string{"example.com"}, Enabled: true}))
	assert.False(t, base.Same(&domain.IDJAGConnection{ID: "idp_1", Issuer: "https://issuer.example", Domains: []string{"example.com"}, Enabled: false}), "turned off")
	assert.False(t, base.Same(&domain.IDJAGConnection{ID: "idp_1", Issuer: "https://issuer.example", Domains: []string{"example.com", "example.org"}, Enabled: true}), "another domain")
	assert.False(t, base.Same(nil), "the block dropped")
	assert.True(t, (*domain.IDJAGConnection)(nil).Same(nil))
}
