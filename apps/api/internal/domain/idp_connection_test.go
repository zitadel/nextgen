package domain_test

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

const oidcConnection = `{"slug":"google","protocol":"oidc","display_name":"Google",
	"oidc":{"issuer":"https://accounts.google.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`

func TestIDPConnectionImmutableFieldsChanged(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		stored string
		next   string
		want   []string
	}{
		{
			name:   "an unchanged identity reports nothing",
			stored: oidcConnection,
			next: `{"slug":"google","protocol":"oidc","display_name":"Renamed",
				"oidc":{"issuer":"https://accounts.google.com","client_id":"other","client_secret":"${{ T }}","scopes":["openid","email"]}}`,
		},
		{
			name:   "a new oidc issuer is reported",
			stored: oidcConnection,
			next: `{"slug":"google","protocol":"oidc","display_name":"Google",
				"oidc":{"issuer":"https://evil.example.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`,
			want: []string{"oidc.issuer"},
		},
		{
			// The provider publishes one form; the other never verifies. A
			// correction waits on discovery running on a revision.
			name:   "an issuer that differs by a trailing slash is reported",
			stored: oidcConnection,
			next: `{"slug":"google","protocol":"oidc","display_name":"Google",
				"oidc":{"issuer":"https://accounts.google.com/","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`,
			want: []string{"oidc.issuer"},
		},
		{
			name:   "absent OIDC subject_claim equals sub",
			stored: oidcConnection,
			next: `{"slug":"google","protocol":"oidc","display_name":"Google","subject_claim":"sub",
				"oidc":{"issuer":"https://accounts.google.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`,
		},
		{
			name: "dropping an OIDC subject_claim of sub is no change",
			stored: `{"slug":"google","protocol":"oidc","display_name":"Google","subject_claim":"sub",
				"oidc":{"issuer":"https://accounts.google.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`,
			next: oidcConnection,
		},
		{
			name: "sub to oid is reported",
			stored: `{"slug":"google","protocol":"oidc","display_name":"Google","subject_claim":"sub",
				"oidc":{"issuer":"https://accounts.google.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`,
			next: `{"slug":"google","protocol":"oidc","display_name":"Google","subject_claim":"oid",
				"oidc":{"issuer":"https://accounts.google.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`,
			want: []string{"subject_claim"},
		},
		{
			// The schema allows only oidc, so this guards a protocol added later.
			name:   "every changed field is reported, protocol first",
			stored: oidcConnection,
			next: `{"slug":"google","protocol":"saml","display_name":"Google","subject_claim":"oid",
				"oidc":{"issuer":"https://evil.example.com","client_id":"id","client_secret":"${{ S }}","scopes":["openid"]}}`,
			want: []string{"protocol", "subject_claim", "oidc.issuer"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.IDPConnectionImmutableFieldsChanged([]byte(tt.stored), []byte(tt.next))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("an invalid document is an error", func(t *testing.T) {
		t.Parallel()
		_, err := domain.IDPConnectionImmutableFieldsChanged([]byte(oidcConnection), []byte(`{`))
		assert.Error(t, err)
	})
}

func TestIDPConnectionTrustChanged(t *testing.T) {
	t.Parallel()

	const (
		issuer = `"issuer":"https://accounts.google.com"`
		client = `"client_id":"id","client_secret":"${{ S }}"`
		own    = `"authorization_endpoint":"https://idp.example.com/authorize","token_endpoint":"https://idp.example.com/token",` +
			`"userinfo_endpoint":"https://idp.example.com/userinfo","jwks_uri":"https://idp.example.com/keys"`
		idjag = `"id_jag":{"issuer":"https://idp.example.com","domains":["example.com"]}`
		alone = `{"slug":"claude","display_name":"Claude",` + idjag + `}`
	)
	signIn := func(oidc, rest string) string {
		return `{"slug":"google","protocol":"oidc","display_name":"Google","oidc":{` + oidc + `,"scopes":["openid"]}` + rest + `}`
	}

	tests := []struct {
		name string
		// stored is empty for a new connection.
		stored, next string
		want         bool
	}{
		{name: "a new connection on its issuer's endpoints", next: oidcConnection},
		{name: "a new connection that names its endpoints", next: signIn(issuer+","+client+","+own, ""), want: true},
		{name: "a new connection that trusts assertions", next: alone, want: true},
		{name: "a new connection that does both", next: signIn(issuer+","+client, ","+idjag), want: true},
		{name: "the same document in another order", stored: oidcConnection, next: signIn(client+","+issuer, "")},
		{
			name: "everything outside the two blocks", stored: oidcConnection,
			next: `{"slug":"google","protocol":"oidc","display_name":"Renamed","template":"google","claim_mapping":{"email":"email"},
				"verified_claims":{"email":true},"provisioning":{"creation":"disabled"},"oidc":{` + issuer + "," + client + `,"scopes":["openid"]}}`,
		},
		{name: "its own endpoints", stored: oidcConnection, next: signIn(issuer+","+client+","+own, ""), want: true},
		{name: "back to the issuer's endpoints", stored: signIn(issuer+","+client+","+own, ""), next: oidcConnection, want: true},
		{name: "an added id_jag block", stored: oidcConnection, next: signIn(issuer+","+client, ","+idjag), want: true},
		{name: "a dropped id_jag block", stored: signIn(issuer+","+client, ","+idjag), next: oidcConnection, want: true},
		{name: "one more domain", stored: alone, next: strings.Replace(alone, `["example.com"]`, `["example.com","example.org"]`, 1), want: true},
		{name: "a renamed connection that trusts assertions", stored: alone, next: strings.Replace(alone, `"Claude"`, `"Claude Enterprise"`, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stored []byte
			if tt.stored != "" {
				stored = []byte(tt.stored)
			}
			got, err := domain.IDPConnectionTrustChanged(stored, []byte(tt.next))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("a document that is no JSON", func(t *testing.T) {
		t.Parallel()
		_, err := domain.IDPConnectionTrustChanged(nil, []byte(`{`))
		assert.Error(t, err)
		_, err = domain.IDPConnectionTrustChanged([]byte(`{`), []byte(oidcConnection))
		assert.Error(t, err)
	})
}

// Every property a connection has is sorted here, so a new one cannot stay
// with editors because nobody thought about it. A policy that links a sign-in
// to a user who exists needs admin, and with it the claims it finds them by.
func TestIDPConnectionTrustChanged_SortsEveryProperty(t *testing.T) {
	t.Parallel()
	needsAdmin := map[string]bool{
		"oidc.authorization_endpoint": true, "oidc.token_endpoint": true, "oidc.userinfo_endpoint": true, "oidc.jwks_uri": true,
		"oidc.client_id": true, "oidc.client_secret": true,
		"id_jag.issuer": true, "id_jag.domains": true, "id_jag.enabled": true,

		"$schema": false, "display_name": false, "template": false,
		"claim_mapping": false, "verified_claims": false, "provisioning.creation": false,
		"oidc.scopes": false, "oidc.id_token_mapping": false, "oidc.pkce_enabled": false,
		"oidc.static_authorize_parameters": false, "oidc.token_endpoint_auth_method": false,

		// Fixed for the life of the connection.
		"slug": false, "protocol": false, "subject_claim": false, "oidc.issuer": false,
	}
	raw, err := os.ReadFile("../../api/openapi/endpoints/schemas/connection.json")
	require.NoError(t, err)
	var schema struct {
		Properties map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"properties"`
	}
	require.NoError(t, json.Unmarshal(raw, &schema))
	var properties []string
	for name, property := range schema.Properties {
		if len(property.Properties) == 0 {
			properties = append(properties, name)
		}
		for nested := range property.Properties {
			properties = append(properties, name+"."+nested)
		}
	}
	require.ElementsMatch(t, properties, slices.Collect(maps.Keys(needsAdmin)),
		"can a change to the new property decide who signs in as a person? Then IDPConnectionTrustChanged reads it. Sort it here")

	for property, want := range needsAdmin {
		var document map[string]any
		require.NoError(t, json.Unmarshal([]byte(oidcConnection), &document))
		if block, nested, ok := strings.Cut(property, "."); ok {
			if document[block] == nil {
				document[block] = map[string]any{}
			}
			document[block].(map[string]any)[nested] = "changed"
		} else {
			document[property] = "changed"
		}
		next, err := json.Marshal(document)
		require.NoError(t, err)
		got, err := domain.IDPConnectionTrustChanged([]byte(oidcConnection), next)
		require.NoError(t, err)
		assert.Equal(t, want, got, property)
	}
}
