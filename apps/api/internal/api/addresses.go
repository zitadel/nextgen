package api

import (
	"net/url"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// Addresses are where the server is reached, and with it the logins on the
// projects' domains (ADR 104 §6). The answers name them, so that a caller
// reads an address and never builds one.
type Addresses struct {
	// Server is the server's own address, server.public_base.
	Server *url.URL
	// API and MCP are the URLs of the API and of the MCP endpoint there. MCP
	// is empty on a server without the endpoint.
	API, MCP string
	// HostedLogin and OAuth report whether the server serves the login on the
	// projects' domains, and OAuth with it.
	HostedLogin, OAuth bool
}

// WithAddresses gives the answers the addresses they name. Same chainable
// shape as WithPersonalTeamEnsurer, for the same reason.
func (h *Handler) WithAddresses(addresses Addresses) *Handler {
	h.addresses = addresses
	return h
}

// onDomain is where the login and the OAuth issuer of d's project are on d,
// each null where there is none. A nil d is a project without a domain.
func (a Addresses) onDomain(d *domain.ProjectDomain) (loginURL, issuer api.NilString) {
	loginURL.SetToNull()
	issuer.SetToNull()
	if d == nil || d.VerifiedAt == nil || !a.HostedLogin {
		return loginURL, issuer
	}
	origin := d.Origin(a.Server)
	loginURL.SetTo(origin + domain.LoginPath)
	if a.OAuth {
		issuer.SetTo(origin)
	}
	return loginURL, issuer
}

func (a Addresses) mcpURL() api.NilString {
	if a.MCP == "" {
		return api.NilString{Null: true}
	}
	return api.NewNilString(a.MCP)
}
