package domain

import "encoding/json"

// CLIClientDocumentPath is where the platform project's issuer serves the
// client ID metadata document of the zitadel CLI, relative to the issuer.
// The CLI signs in with "<issuer>/cli-client.json" as its client ID, which
// it builds from the server it signs in to (ADR 095 §5). The server answers
// that one URL from memory and never fetches it, so the CLI signs in to a
// server no other host can reach, a local one on plain http included.
const CLIClientDocumentPath = "/cli-client.json"

// CLIClientName is the name the consent step shows for the CLI.
const CLIClientName = "Zitadel CLI"

// cliClientRedirectURI is where the CLI listens for the answer: plain http
// on the IPv4 loopback address, on whichever port is free (RFC 8252 §7.3).
const cliClientRedirectURI = "http://127.0.0.1/callback"

// cliClientMetadata is the CLI's document, in the order a reader expects.
type cliClientMetadata struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// CLIClientDocument is the CLI's document at clientID, the URL it is served
// at: a public client that holds no secret, proves itself with PKCE,
// returns to a loopback port, and keeps its sign-in with a refresh token.
// It is the document any client publishes, and the server reads it with
// [ParseClientDocument] like one, so the CLI is never first-party and is
// always shown the consent step.
func CLIClientDocument(clientID string) []byte {
	document, err := json.Marshal(cliClientMetadata{
		ClientID:                clientID,
		ClientName:              CLIClientName,
		RedirectURIs:            []string{cliClientRedirectURI},
		GrantTypes:              []string{grantTypeAuthorizationCode, grantTypeRefreshToken},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	})
	if err != nil {
		// Only strings and slices of them: marshaling cannot fail.
		panic(err)
	}
	return document
}
