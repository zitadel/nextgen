package domain_test

import (
	"net/url"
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
		"App.localhost":          "app.localhost",
	} {
		got, err := domain.NormalizeHostname(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got)
	}

	for _, raw := range []string{
		"", ".", "example", "localhost",
		"*.example.com", "https://auth.example.com", "auth.example.com:8443", "auth.example.com/login",
		"user@example.com", "auth..example.com", ".example.com", "auth.example.com..",
		"-auth.example.com", "auth-.example.com", "my_app.example.com", "münchen.example",
		"127.0.0.1", "127.1", "0x7f.1", "::1", "[::1]",
		strings.Repeat("a", 64) + ".example.com",
		strings.Repeat("a.", 124) + "examples", // 256 characters
	} {
		_, err := domain.NormalizeHostname(raw)
		require.ErrorIs(t, err, domain.ErrProjectDomainInvalid(), "%q", raw)
	}
}

// A hostname to prove leaves room for the label of its record, so that the
// record's name is one DNS takes.
func TestNormalizeProjectDomain(t *testing.T) {
	t.Parallel()
	longest := strings.Repeat("a.", 113) + "example" + "s" // 234 characters
	got, err := domain.NormalizeProjectDomain(longest)
	require.NoError(t, err)
	assert.Len(t, (&domain.ProjectDomain{Hostname: got}).VerificationRecordName(), 253)
	for _, raw := range []string{"a" + longest, "localhost"} {
		_, err = domain.NormalizeProjectDomain(raw)
		require.ErrorIs(t, err, domain.ErrProjectDomainInvalid(), raw)
	}
}

// A name of the local machine is found where the server is; every other one on
// https and its port.
func TestProjectDomainOrigin(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ hostname, server, want string }{
		{"auth.example.com", "https://zitadel.example", "https://auth.example.com"},
		{"auth.example.com", "http://localhost:8080", "https://auth.example.com"},
		{"app.localhost", "http://localhost:8080", "http://app.localhost:8080"},
		{"app.localhost", "http://127.0.0.1", "http://app.localhost"},
		{"app.localhost", "https://zitadel.localhost:8443/base", "https://app.localhost:8443"},
	} {
		server, err := url.Parse(tt.server)
		require.NoError(t, err)
		assert.Equal(t, tt.want, (&domain.ProjectDomain{Hostname: tt.hostname}).Origin(server), tt)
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

func TestProjectHostname(t *testing.T) {
	t.Parallel()
	for projectID, want := range map[string]string{
		"proj_01KWH1P4MYS7F0N9WD3P2E4YM5": "01kwh1p4mys7f0n9wd3p2e4ym5.eu1.projects.example",
		"proj_platform":                   "platform.eu1.projects.example",
		"proj_eu1_01KWH1P4":               "eu1-01kwh1p4.eu1.projects.example",
	} {
		got := domain.ProjectHostname(projectID, "eu1.projects.example")
		assert.Equal(t, want, got)
		_, err := domain.NormalizeProjectDomain(got)
		assert.NoError(t, err, got)
	}
}
