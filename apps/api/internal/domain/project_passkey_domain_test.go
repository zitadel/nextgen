package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizePasskeyDomain(t *testing.T) {
	t.Parallel()

	// No record is published for a passkey domain: it may be as long as a
	// hostname.
	longest := strings.Repeat("a.", 122) + "examples9"
	require.Len(t, longest, 253)
	for raw, want := range map[string]string{
		"acme.com":         "acme.com",
		longest:            longest,
		" Login.Acme.com.": "login.acme.com",
		"acme.co.uk":       "acme.co.uk",
		"acme.vercel.app":  "acme.vercel.app",
		"acme.localhost":   "acme.localhost",
	} {
		got, err := NormalizePasskeyDomain(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got)
	}
	for _, raw := range []string{
		"", longest + "9", "com", "localhost", "co.uk", "vercel.app", "github.io", "*.acme.com",
		"https://acme.com", "acme.com:443", "acme.com/login", "192.0.2.1",
	} {
		_, err := NormalizePasskeyDomain(raw)
		assert.ErrorIs(t, err, ErrProjectPasskeyDomainInvalid(), raw)
	}
}

func TestProjectCheckPasskeyDomain(t *testing.T) {
	t.Parallel()

	project := &Project{Origins: []Origin{
		{Pattern: "https://app.acme.com:8443", Kind: OriginKindPrimary},
		{Pattern: "https://*.preview.acme.dev", Kind: OriginKindPreview},
		{Pattern: "https://*-acme.example.org", Kind: OriginKindPreview},
	}}
	now := time.Now()
	domains := []*ProjectDomain{
		{Hostname: "auth.acme.net", VerificationToken: "a", VerifiedAt: &now},
		{Hostname: "auth.acme.io", VerificationToken: "b"},
		{Hostname: "01kwh9d4.projects.example", VerifiedAt: &now},
	}
	for _, ok := range []string{
		"acme.com", "app.acme.com", "acme.dev", "preview.acme.dev", "example.org", "acme.net", "auth.acme.net",
		"01kwh9d4.projects.example",
	} {
		assert.NoError(t, project.CheckPasskeyDomain(ok, domains), ok)
	}
	for _, refused := range []string{
		"cme.com",            // a suffix of the text, not a parent
		"other.acme.com",     // a sibling
		"x.app.acme.com",     // below the page
		"acme.io",            // its domain is pending
		"x-acme.example.org", // one page of the wildcard only
		"projects.example",   // every project's
	} {
		assert.ErrorIs(t, project.CheckPasskeyDomain(refused, domains), ErrProjectPasskeyDomainInvalid(), refused)
	}
}

func TestProjectPasskeyRPID(t *testing.T) {
	t.Parallel()

	set := &Project{PasskeyDomain: "acme.com"}
	for hostname, want := range map[string]string{
		"acme.com":          "acme.com",
		"auth.acme.com":     "acme.com",
		"App.Acme.com":      "acme.com",
		"notacme.com":       "notacme.com",
		"acme.com.evil.org": "acme.com.evil.org",
		"acme.vercel.app":   "acme.vercel.app",
		"localhost":         "localhost",
	} {
		assert.Equal(t, want, set.PasskeyRPID(hostname), hostname)
	}
	assert.Equal(t, "auth.acme.com", (&Project{}).PasskeyRPID("auth.acme.com"))
	assert.Equal(t, "auth.acme.com", (*Project)(nil).PasskeyRPID("auth.acme.com"))
}
