package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A client ID is read as a document's URL only in the one form a server and
// a fetcher read alike.
func TestParseClientDocumentID(t *testing.T) {
	t.Parallel()
	for _, clientID := range []string{
		"https://claude.ai/oauth/claude-code-client-metadata",
		"https://vscode.dev/oauth/client-metadata.json",
		"https://client.example.com:8443/metadata",
		"https://client.example.com/a/b?version=2",
	} {
		target, err := ParseClientDocumentID(clientID)
		require.NoError(t, err, clientID)
		assert.Equal(t, clientID, target.String())
		assert.True(t, IsClientDocumentID(clientID))
	}
	for name, clientID := range map[string]string{
		"plain http":                     "http://client.example.com/metadata",
		"no path":                        "https://client.example.com",
		"the root path":                  "https://client.example.com/",
		"credentials":                    "https://user:secret@client.example.com/metadata",
		"a fragment":                     "https://client.example.com/metadata#client",
		"an empty fragment":              "https://client.example.com/metadata#",
		"a dot segment":                  "https://client.example.com/a/./metadata",
		"a dot-dot segment":              "https://client.example.com/a/../metadata",
		"an encoded dot-dot":             "https://client.example.com/a/%2e%2e/metadata",
		"no host":                        "https:///metadata",
		"an uppercase host":              "https://Client.Example.com/metadata",
		"a space":                        "https://client.example.com/meta data",
		"a line break":                   "https://client.example.com/metadata\n",
		"a NUL":                          "https://client.example.com/metadata\x00",
		"invalid UTF-8":                  "https://client.example.com/\xff",
		"a backslash for a host":         `https://client.example.com\@evil.example.com/metadata`,
		"an application's id":            "client_01JZ8C6Q2B4Y8F2K7N9T5W3X1D",
		"another scheme":                 "ftp://client.example.com/metadata",
		"longer than a client_id may be": "https://client.example.com/" + strings.Repeat("a", 229),
	} {
		_, err := ParseClientDocumentID(clientID)
		assert.Error(t, err, name)
	}
	assert.False(t, IsClientDocumentID("client_01JZ8C6Q2B4Y8F2K7N9T5W3X1D"))
	assert.False(t, IsClientDocumentID("http://client.example.com/metadata"), "plain http names no document")
}

const documentID = "https://client.example.com/oauth/client-metadata.json"

// A document is read as a public client with what of it the server serves.
// What the server does not serve is left out, not refused: a client lists
// redirect URIs and grants for other servers too.
func TestParseClientDocument(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want ApplicationClientDocument
	}{
		{
			// The shape command-line clients publish: loopback redirects
			// without a port, since they listen on whichever is free.
			name: "a command-line client",
			body: `{
				"client_id": "` + documentID + `",
				"client_name": "Example Code",
				"client_uri": "https://client.example.com",
				"redirect_uris": ["http://localhost/callback", "http://127.0.0.1/callback"],
				"grant_types": ["authorization_code", "refresh_token"],
				"response_types": ["code"],
				"token_endpoint_auth_method": "none"
			}`,
			want: ApplicationClientDocument{
				Name: "Example Code", Type: "public",
				GrantTypes:   []string{"authorization_code", "refresh_token"},
				RedirectURIs: []string{"http://localhost/callback", "http://127.0.0.1/callback"},
			},
		},
		{
			// RFC 7591 §2 and the draft: no grant types means the code
			// grant, no method means none.
			name: "only what is required",
			body: `{"client_id": "` + documentID + `", "redirect_uris": ["https://client.example.com/callback"]}`,
			want: ApplicationClientDocument{
				Type: "public", GrantTypes: []string{"authorization_code"},
				RedirectURIs: []string{"https://client.example.com/callback"},
			},
		},
		{
			name: "grants and redirects for other servers",
			body: `{
				"client_id": "` + documentID + `",
				"client_name": "Example IDE",
				"redirect_uris": [
					"http://127.0.0.1:33418/",
					"https://client.example.com/redirect",
					"example-ide://auth/callback",
					"http://client.example.com/plain",
					"https://client.example.com/redirect",
					"https://client.example.com/with#fragment"
				],
				"grant_types": ["authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:device_code", "urn:ietf:params:oauth:grant-type:jwt-bearer"],
				"jwks_uri": "https://client.example.com/keys",
				"logo_uri": "https://client.example.com/logo.png",
				"software_id": "ignored"
			}`,
			want: ApplicationClientDocument{
				Name: "Example IDE", Type: "public",
				GrantTypes:   []string{"authorization_code", "refresh_token"},
				RedirectURIs: []string{"http://127.0.0.1:33418/", "https://client.example.com/redirect"},
			},
		},
		{
			// A hosted client that prefers a key and can do without: it
			// picks among what its list and the server's metadata share,
			// which is none.
			name: "a client that prefers a key and also offers none",
			body: `{
				"client_id": "` + documentID + `",
				"client_name": "Example Chat",
				"redirect_uris": ["https://client.example.com/oauth/redirect"],
				"grant_types": ["authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:jwt-bearer"],
				"token_endpoint_auth_method": "private_key_jwt",
				"token_endpoint_auth_methods_supported": ["none", "private_key_jwt"],
				"token_endpoint_auth_signing_alg": "RS256",
				"jwks_uri": "https://client.example.com/oauth/jwks.json"
			}`,
			want: ApplicationClientDocument{
				Name: "Example Chat", Type: "public",
				GrantTypes:   []string{"authorization_code", "refresh_token"},
				RedirectURIs: []string{"https://client.example.com/oauth/redirect"},
			},
		},
		{
			// The name is shown to the person who decides: one line, no
			// character that hides or reorders the others.
			name: "a name written to mislead",
			body: `{"client_id": "` + documentID + `", "client_name": "  Trusted‮ App\n\tby\u0000 Nobody ​ ", "redirect_uris": ["https://client.example.com/callback"]}`,
			want: ApplicationClientDocument{
				Name: "Trusted App by Nobody", Type: "public", GrantTypes: []string{"authorization_code"},
				RedirectURIs: []string{"https://client.example.com/callback"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseClientDocument(documentID, []byte(tt.body))
			require.NoError(t, err)
			tt.want.ClientID = new(documentID)
			assert.Equal(t, tt.want, got)
			assert.True(t, got.IsPublic())
			assert.False(t, got.IsFirstParty, "a client with a document is never the project's own")
		})
	}

	t.Run("a long name is cut", func(t *testing.T) {
		t.Parallel()
		got, err := ParseClientDocument(documentID, []byte(`{"client_id": "`+documentID+`", "client_name": "`+strings.Repeat("é", 300)+`", "redirect_uris": ["https://client.example.com/callback"]}`))
		require.NoError(t, err)
		assert.Equal(t, strings.Repeat("é", 256), got.Name)
	})
}

func TestParseClientDocumentRefuses(t *testing.T) {
	t.Parallel()
	redirect := `"redirect_uris": ["https://client.example.com/callback"]`
	for name, body := range map[string]string{
		"not JSON":      `<html>`,
		"a JSON array":  `[]`,
		"a JSON string": `"` + documentID + `"`,
		"no client_id":  `{` + redirect + `}`,
		// One host must not serve the document of another.
		"another client_id":                   `{"client_id": "https://other.example.com/oauth/client-metadata.json", ` + redirect + `}`,
		"a client_id that differs by a slash": `{"client_id": "` + documentID + `/", ` + redirect + `}`,
		"a client_id that differs by case":    `{"client_id": "` + strings.ToUpper(documentID) + `", ` + redirect + `}`,
		// The server reads no key of a client, and a document names no
		// shared secret.
		"private_key_jwt": `{"client_id": "` + documentID + `", "token_endpoint_auth_method": "private_key_jwt", ` + redirect + `}`,
		"a client secret": `{"client_id": "` + documentID + `", "token_endpoint_auth_method": "client_secret_basic", ` + redirect + `}`,
		// The list says what the client can do, whatever it prefers.
		"a list of methods without none":     `{"client_id": "` + documentID + `", "token_endpoint_auth_method": "none", "token_endpoint_auth_methods_supported": ["private_key_jwt"], ` + redirect + `}`,
		"no redirect URIs":                   `{"client_id": "` + documentID + `"}`,
		"empty redirect URIs":                `{"client_id": "` + documentID + `", "redirect_uris": []}`,
		"only a custom scheme":               `{"client_id": "` + documentID + `", "redirect_uris": ["example-ide://auth/callback"]}`,
		"only plain http to another machine": `{"client_id": "` + documentID + `", "redirect_uris": ["http://client.example.com/callback"]}`,
		"grant types without the code grant": `{"client_id": "` + documentID + `", "grant_types": ["refresh_token"], ` + redirect + `}`,
		"response types without code":        `{"client_id": "` + documentID + `", "response_types": ["token"], ` + redirect + `}`,
		"redirect URIs that are no list":     `{"client_id": "` + documentID + `", "redirect_uris": "https://client.example.com/callback"}`,
	} {
		_, err := ParseClientDocument(documentID, []byte(body))
		assert.Error(t, err, name)
	}
}
