package metadata_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"encoding/json"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/port"
)

func TestDiscoverCachesAndFallsBack(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server"} {
		calls := 0
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != path {
				http.NotFound(w, r)
				return
			}
			calls++
			fmt.Fprintf(w, `{"issuer":%q,"token_endpoint":%q,"authorization_response_iss_parameter_supported":true}`, server.URL, server.URL+"/token")
		}))
		defer server.Close()
		d := metadata.NewDiscovery(server.Client(), port.NewMemoryCache(time.Now, 0), time.Now)
		for range 2 {
			m, err := d.Discover(t.Context(), identifier.ZitadelIssuer(server.URL))
			if err != nil || m.TokenEndpoint.Path != "/token" || !m.IssuerInResponse {
				t.Fatal(path, m, err)
			}
		}
		if calls != 1 {
			t.Fatal(path, calls)
		}
	}
}

func TestParseRefusals(t *testing.T) {
	t.Parallel()
	issuer := identifier.ZitadelIssuer("https://id.example.com")
	for body, want := range map[string]error{
		`{"issuer":"https://id.example.com/"}`:                                       failure.CodeIssuerMismatch,
		`{"issuer":"https://id.example.com","token_endpoint":"http://evil.example"}`: failure.CodeServerRefused,
		`nope`: failure.CodeServerRefused,
	} {
		if _, err := metadata.Parse([]byte(body), issuer); !errors.Is(err, want) {
			t.Error(body, err)
		}
	}
}

func TestDocumentRoundTrip(t *testing.T) {
	t.Parallel()
	in := `{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","dpop_signing_alg_values_supported":["ES256"]}`
	m, err := metadata.Parse([]byte(in), "https://id.example.com")
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.Document()
	if err != nil || string(out) != in {
		t.Fatal(string(out), err)
	}
}

func TestMetadataVectors(t *testing.T) {
	t.Parallel()
	type metadataCase struct {
		Name     string
		Issuer   identifier.ZitadelIssuer
		Document json.RawMessage
		Error    failure.ZitadelErrorCode
	}
	for _, c := range []metadataCase{
		{
			Name:     "v4",
			Issuer:   "https://zitadel.example.com",
			Document: json.RawMessage(`{"issuer":"https://zitadel.example.com","authorization_endpoint":"https://zitadel.example.com/oauth/v2/authorize","token_endpoint":"https://zitadel.example.com/oauth/v2/token","jwks_uri":"https://zitadel.example.com/oauth/v2/keys","introspection_endpoint":"https://zitadel.example.com/oauth/v2/introspect","end_session_endpoint":"https://zitadel.example.com/oidc/v1/end_session"}`),
		},
		{
			Name:     "v5",
			Issuer:   "https://zitadel.example.com/project",
			Document: json.RawMessage(`{"issuer":"https://zitadel.example.com/project","authorization_endpoint":"https://zitadel.example.com/project/oauth/v2/authorize","token_endpoint":"https://zitadel.example.com/project/oauth/v2/token","jwks_uri":"https://zitadel.example.com/project/oauth/v2/keys","authorization_response_iss_parameter_supported":true,"client_id_metadata_document_supported":true,"code_challenge_methods_supported":["S256"]}`),
		},
		{
			Name:     "loopback",
			Issuer:   "http://localhost:8080",
			Document: json.RawMessage(`{"issuer":"http://localhost:8080","authorization_endpoint":"http://localhost:8080/oauth/v2/authorize","token_endpoint":"http://localhost:8080/oauth/v2/token","jwks_uri":"http://localhost:8080/oauth/v2/keys"}`),
		},
		{
			Name:     "other issuer",
			Issuer:   "https://zitadel.example.com",
			Document: json.RawMessage(`{"issuer":"https://zitadel.example.com/","authorization_endpoint":"https://zitadel.example.com//oauth/v2/authorize","token_endpoint":"https://zitadel.example.com//oauth/v2/token","jwks_uri":"https://zitadel.example.com//oauth/v2/keys"}`),
			Error:    "issuer_mismatch",
		},
		{
			Name:     "plain endpoint",
			Issuer:   "https://zitadel.example.com",
			Document: json.RawMessage(`{"issuer":"https://zitadel.example.com","authorization_endpoint":"https://zitadel.example.com/oauth/v2/authorize","token_endpoint":"http://zitadel.example.com/token","jwks_uri":"https://zitadel.example.com/oauth/v2/keys"}`),
			Error:    "server_refused",
		},
		{
			Name:     "not an object",
			Issuer:   "https://zitadel.example.com",
			Document: json.RawMessage(`[1]`),
			Error:    "server_refused",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			_, err := metadata.Parse(c.Document, c.Issuer)
			if c.Error == "" && err != nil || c.Error != "" && !errors.Is(err, c.Error) {
				t.Error(c.Name, err)
			}
		})
	}
}

func TestAServerThatIsDownIsNotARefusal(t *testing.T) {
	t.Parallel()
	for _, down := range []string{"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == down {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			http.NotFound(w, r)
		}))
		defer server.Close()
		d := metadata.NewDiscovery(server.Client(), port.NewMemoryCache(time.Now, 0), time.Now)
		if _, err := d.Discover(t.Context(), identifier.ZitadelIssuer(server.URL)); !errors.Is(err, failure.CodeServerUnavailable) {
			t.Fatal(down, err)
		}
	}
}
