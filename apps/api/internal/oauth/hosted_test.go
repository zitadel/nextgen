package oauth

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
	"github.com/zitadel/nextgen/internal/service"
)

// customDomain is the custom domain of proj_123 in these tests.
const customDomain = "auth.example.com"

// onItsDomain marks the requests to h as arrived on proj_123's custom domain,
// as the router in front of the server does.
func onItsDomain(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(service.WithHostedDomain(r.Context(), &service.HostedDomain{ProjectID: "proj_123", Origin: "https://" + customDomain})))
	})
}

// On a project's custom domain the issuer is the domain itself, and every
// address a client is given is on it and names no project (ADR 104 §5).
func TestTheCustomDomainIsTheIssuer(t *testing.T) {
	t.Parallel()
	store := &authRequests{}
	mux := onItsDomain(newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store}))

	rec := send(t, mux, http.MethodGet, metadataPath+"/oauth/proj_123", customDomain, https)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var doc map[string]any
	require.NoError(t, decodeJSON(rec.Body.String(), &doc))
	for field, want := range map[string]string{
		"issuer":                 "https://auth.example.com",
		"authorization_endpoint": "https://auth.example.com/oauth/authorize",
		"token_endpoint":         "https://auth.example.com/oauth/token",
		"revocation_endpoint":    "https://auth.example.com/oauth/revoke",
		"jwks_uri":               "https://auth.example.com/oauth/jwks",
	} {
		assert.Equal(t, want, doc[field], field)
	}

	rec = send(t, mux, http.MethodGet, authorizePath+authorizeQuery(nil), customDomain, https)
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	assert.Equal(t, "https://auth.example.com/login?auth_request=authreq_1", rec.Header().Get("Location"))
	require.Len(t, store.stored, 1)
	assert.Equal(t, "https://auth.example.com", store.stored[0].Issuer, "what the code's tokens name")

	rec = postForm(t, mux, authorizePath, customDomain, map[string]string{"X-Forwarded-Proto": "https", "Sec-Fetch-Site": "cross-site"}, "client_id=shop")
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	assert.Equal(t, "https://auth.example.com/oauth/authorize?client_id=shop", rec.Header().Get("Location"))
}

// A proof names the token endpoint of the issuer the client talks to: on a
// custom domain the domain's, and not the one under the public base.
func TestTokenTakesAProofForTheCustomDomain(t *testing.T) {
	t.Parallel()
	for endpoint, want := range map[string]int{
		"https://auth.example.com/oauth/token":         http.StatusOK,
		"https://api.example.com/oauth/proj_123/token": http.StatusBadRequest,
	} {
		t.Run(endpoint, func(t *testing.T) {
			t.Parallel()
			mux := onItsDomain(newMux(t, Config{Clients: refreshers, RefreshTokens: &refreshes{tokens: refreshed}, Proofs: &proofs{}, ProofWindow: time.Minute}))
			headers := map[string]string{"X-Forwarded-Proto": "https", "DPoP": dpoptest.NewKey(t).Proof(t, http.MethodPost, endpoint, "")}

			rec := postForm(t, mux, tokenPath, customDomain, headers, refreshForm(map[string]string{"client_id": "native"}).Encode())

			assert.Equal(t, want, rec.Code, rec.Body.String())
		})
	}
}
