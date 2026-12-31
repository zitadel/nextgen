package api

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// An answer names the login and the issuer of a domain only where the server
// answers there: on a verified domain, with the hosted login on, and as an
// issuer only with OAuth.
func TestAddressesOnDomain(t *testing.T) {
	t.Parallel()
	server := &url.URL{Scheme: "http", Host: "localhost:8080"}
	now := time.Now()
	verified := &domain.ProjectDomain{Hostname: "auth.example.com", VerifiedAt: &now}
	local := &domain.ProjectDomain{Hostname: "app.localhost", VerifiedAt: &now}
	null := api.NilString{Null: true}

	for _, tt := range []struct {
		name          string
		addresses     Addresses
		domain        *domain.ProjectDomain
		login, issuer api.NilString
	}{
		{
			"a verified domain", Addresses{Server: server, HostedLogin: true, OAuth: true}, verified,
			api.NewNilString("https://auth.example.com/login"), api.NewNilString("https://auth.example.com"),
		},
		{
			"a name of the local machine", Addresses{Server: server, HostedLogin: true, OAuth: true}, local,
			api.NewNilString("http://app.localhost:8080/login"), api.NewNilString("http://app.localhost:8080"),
		},
		{
			"without OAuth", Addresses{Server: server, HostedLogin: true}, verified,
			api.NewNilString("https://auth.example.com/login"), null,
		},
		{"without the hosted login", Addresses{Server: server, OAuth: true}, verified, null, null},
		{"a pending domain", Addresses{Server: server, HostedLogin: true, OAuth: true}, &domain.ProjectDomain{Hostname: "auth.example.com"}, null, null},
		{"no domain", Addresses{Server: server, HostedLogin: true, OAuth: true}, nil, null, null},
	} {
		login, issuer := tt.addresses.onDomain(tt.domain)
		assert.Equal(t, tt.login, login, tt.name)
		assert.Equal(t, tt.issuer, issuer, tt.name)
	}
}

func TestAddressesMCP(t *testing.T) {
	t.Parallel()
	assert.Equal(t, api.NewNilString("https://zitadel.example/mcp"), Addresses{MCP: "https://zitadel.example/mcp"}.mcpURL())
	assert.True(t, Addresses{}.mcpURL().IsNull())
}
