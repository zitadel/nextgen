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
	"go.zitadel.com/auth/internal/vectors"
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
	var v struct {
		Cases []struct {
			Name     string
			Issuer   identifier.ZitadelIssuer
			Document json.RawMessage
			Error    failure.ZitadelErrorCode
		}
	}
	vectors.Load(t, "metadata.json", &v)
	for _, c := range v.Cases {
		_, err := metadata.Parse(c.Document, c.Issuer)
		if c.Error == "" && err != nil || c.Error != "" && !errors.Is(err, c.Error) {
			t.Error(c.Name, err)
		}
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
