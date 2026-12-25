package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestNormalizeHostname(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"auth.example.com":       "auth.example.com",
		" Auth.Example.COM. ":    "auth.example.com",
		"example.com":            "example.com",
		"xn--mnchen-3ya.example": "xn--mnchen-3ya.example",
		"1.example.com":          "1.example.com",
	} {
		got, err := domain.NormalizeHostname(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got)
	}

	for _, raw := range []string{
		"", ".", "example", "localhost", "app.localhost",
		"*.example.com", "https://auth.example.com", "auth.example.com:8443", "auth.example.com/login",
		"user@example.com", "auth..example.com", ".example.com", "auth.example.com..",
		"-auth.example.com", "auth-.example.com", "my_app.example.com", "münchen.example",
		"127.0.0.1", "127.1", "0x7f.1", "::1", "[::1]",
		strings.Repeat("a", 64) + ".example.com",
		// Too long once the record's own label stands before it.
		strings.Repeat("a.", 120) + "example",
	} {
		_, err := domain.NormalizeHostname(raw)
		require.ErrorIs(t, err, domain.ErrProjectDomainInvalid(), "%q", raw)
	}
}

func TestProjectDomainProof(t *testing.T) {
	t.Parallel()
	d := domain.ProjectDomain{Hostname: "auth.example.com", VerificationToken: "abc"}
	assert.Equal(t, "_zitadel-challenge.auth.example.com", d.VerificationRecordName())
	assert.True(t, d.ProvenBy([]string{"v=spf1 -all", " zitadel-domain-verification=abc "}))
	for _, records := range [][]string{
		nil,
		{"abc"},
		{"zitadel-domain-verification="},
		{"zitadel-domain-verification=abcd"},
		{"zitadel-domain-verification=ABC"},
	} {
		assert.False(t, d.ProvenBy(records), "%q", records)
	}

	assert.Len(t, domain.NewDomainVerificationToken(), 32)
	assert.NotEqual(t, domain.NewDomainVerificationToken(), domain.NewDomainVerificationToken())
}
