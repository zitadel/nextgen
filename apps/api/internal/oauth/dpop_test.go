package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
	"github.com/zitadel/nextgen/internal/service"
)

// proofs is a fake ProofStore: a proof is new the first time, unless err is
// set.
type proofs struct {
	used []string
	err  error
}

func (p *proofs) Use(_ context.Context, projectID string, proof dpop.Proof) (bool, error) {
	if p.err != nil {
		return false, p.err
	}
	id := projectID + " " + proof.Thumbprint + " " + proof.ID
	if slices.Contains(p.used, id) {
		return false, nil
	}
	p.used = append(p.used, id)
	return true, nil
}

// boundGrant is one of the grants of the token endpoint, for a client that
// proves a key.
type boundGrant struct {
	name string
	path string
	form url.Values
	// endpoint is the token endpoint of the issuer's metadata, which a proof
	// names.
	endpoint string
	user     string
	// binding is what the grant is asked to bind to a key.
	binding func(thumbprint string) service.KeyBinding
}

// boundGrants are the grants, each with the answer of the store behind it.
type boundGrants struct {
	codes      *codes
	refreshes  *refreshes
	assertions *assertionFixture
	proofs     *proofs
	cfg        Config
}

func newBoundGrants(t *testing.T) *boundGrants {
	t.Helper()
	g := &boundGrants{
		codes:      &codes{token: "the-access-token", expiresIn: domain.AccessTokenTTL},
		refreshes:  &refreshes{tokens: refreshed, granted: domain.RefreshToken{ClientID: "native", Issuer: "https://app.example.com/oauth/proj_123", Scopes: []string{"offline_access"}}},
		assertions: newAssertionFixture(t),
		proofs:     &proofs{},
	}
	g.cfg = g.assertions.cfg
	g.cfg.AuthRequests, g.cfg.RefreshTokens, g.cfg.Proofs, g.cfg.ProofWindow = g.codes, g.refreshes, g.proofs, time.Minute
	g.assertions.clients.ClientResolver = clients{
		"shop":         shop["shop"],
		"native":       refreshers["native"],
		documentClient: {Type: "public", GrantTypes: []string{"authorization_code"}},
	}
	return g
}

// cases are the grants a client may ask for with a proof.
func (g *boundGrants) cases(t *testing.T) []boundGrant {
	public := func(thumbprint string) service.KeyBinding {
		return service.KeyBinding{Thumbprint: thumbprint, RefreshToken: true}
	}
	return []boundGrant{
		{
			name: "code of a public client", path: tokenPath, endpoint: "https://api.example.com" + tokenPath,
			form: tokenForm(map[string]string{"client_id": "native"}), binding: public,
		},
		{
			// It authenticates on each refresh: its refresh token stays
			// usable when it changes its key.
			name: "code of a confidential client", path: tokenPath, endpoint: "https://api.example.com" + tokenPath,
			form: tokenForm(nil), user: "shop",
			binding: func(thumbprint string) service.KeyBinding { return service.KeyBinding{Thumbprint: thumbprint} },
		},
		{
			name: "refresh", path: tokenPath, endpoint: "https://api.example.com" + tokenPath,
			form: refreshForm(map[string]string{"client_id": "native"}), binding: public,
		},
		{
			name: "identity assertion", path: "/oauth/token", endpoint: "https://api.example.com/oauth/token",
			form: assertionForm(g.assertions.assertion(t, nil), nil), binding: public,
		},
	}
}

// asked are the keys the stores were asked to bind to, one for each grant
// that reached its store.
func (g *boundGrants) asked() []service.KeyBinding {
	var keys []service.KeyBinding
	for _, input := range g.codes.got {
		keys = append(keys, input.Key)
	}
	for _, input := range g.refreshes.got {
		keys = append(keys, input.Key)
	}
	for _, input := range g.assertions.grants.got {
		keys = append(keys, input.Key)
	}
	return keys
}

// send asks for a grant with the proofs in its DPoP headers. A project's
// request arrives at another host than its metadata names, as behind a proxy;
// the platform issuer is served at no other.
func (g *boundGrants) send(t *testing.T, grant boundGrant, proofs ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, grant.path, strings.NewReader(grant.form.Encode()))
	r.Host = "10.0.0.7:8080"
	if grant.path != tokenPath {
		r.Host = "api.example.com"
	}
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if grant.user != "" {
		r.Header.Set("Authorization", basic(grant.user, clientSecret))
	}
	for _, proof := range proofs {
		r.Header.Add("DPoP", proof)
	}
	rec := httptest.NewRecorder()
	newMux(t, g.cfg).ServeHTTP(rec, r)
	return rec
}

func tokenType(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		TokenType string `json:"token_type"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.TokenType
}

// Every grant binds its tokens to the key a DPoP proof shows, and says so in
// token_type (RFC 9449 §5). Without a proof nothing changes.
func TestTokenBindsToAProvenKey(t *testing.T) {
	t.Parallel()
	for i, name := range []string{"code of a public client", "code of a confidential client", "refresh", "identity assertion"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := newBoundGrants(t)
			grant := g.cases(t)[i]
			require.Equal(t, name, grant.name)
			key := dpoptest.NewKey(t)

			assert.Equal(t, "Bearer", tokenType(t, g.send(t, grant)), "without a proof")
			assert.Empty(t, g.proofs.used)
			assert.Equal(t, "DPoP", tokenType(t, g.send(t, grant, key.Proof(t, http.MethodPost, grant.endpoint, ""))))

			assert.Equal(t, []service.KeyBinding{{}, grant.binding(key.Thumbprint)}, g.asked())
		})
	}
}

// A client that sent a proof never gets a bearer token instead: a proof that
// does not hold refuses the request, and the code, the refresh token or the
// assertion stays unused, so the client can send a good one.
func TestTokenRefusesAProof(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// proofs are what the client sends for the grant's endpoint.
		proofs func(t *testing.T, key dpoptest.Key, endpoint string) []string
		// again sends the same proofs a second time, after a good answer.
		again       bool
		storeErr    error
		wantStatus  int
		want        string
		description string
	}{
		{
			name:       "not a proof",
			proofs:     func(*testing.T, dpoptest.Key, string) []string { return []string{"proof"} },
			wantStatus: http.StatusBadRequest, want: "invalid_dpop_proof", description: "the proof",
		},
		{
			// A client that sends the header empty asked for bound tokens.
			name:       "empty",
			proofs:     func(*testing.T, dpoptest.Key, string) []string { return []string{""} },
			wantStatus: http.StatusBadRequest, want: "invalid_dpop_proof", description: "the proof",
		},
		{
			name: "two proofs",
			proofs: func(t *testing.T, key dpoptest.Key, endpoint string) []string {
				return []string{key.Proof(t, http.MethodPost, endpoint, ""), key.Proof(t, http.MethodPost, endpoint, "")}
			},
			wantStatus: http.StatusBadRequest, want: "invalid_dpop_proof", description: "one",
		},
		{
			name: "for another method",
			proofs: func(t *testing.T, key dpoptest.Key, endpoint string) []string {
				return []string{key.Proof(t, http.MethodGet, endpoint, "")}
			},
			wantStatus: http.StatusBadRequest, want: "invalid_dpop_proof", description: "POST",
		},
		{
			name: "for the address the request arrived at",
			proofs: func(t *testing.T, key dpoptest.Key, endpoint string) []string {
				return []string{key.Proof(t, http.MethodPost, strings.Replace(endpoint, "https://api.example.com", "https://10.0.0.7:8080", 1), "")}
			},
			wantStatus: http.StatusBadRequest, want: "invalid_dpop_proof", description: "https://api.example.com/oauth/",
		},
		{
			name: "used before",
			proofs: func(t *testing.T, key dpoptest.Key, endpoint string) []string {
				return []string{key.Proof(t, http.MethodPost, endpoint, "")}
			},
			again:      true,
			wantStatus: http.StatusBadRequest, want: "invalid_dpop_proof", description: "used before",
		},
		{
			name: "the store does not answer",
			proofs: func(t *testing.T, key dpoptest.Key, endpoint string) []string {
				return []string{key.Proof(t, http.MethodPost, endpoint, "")}
			},
			storeErr:   domain.ErrUnavailable(),
			wantStatus: http.StatusServiceUnavailable, want: "temporarily_unavailable",
		},
		{
			name: "the store fails",
			proofs: func(t *testing.T, key dpoptest.Key, endpoint string) []string {
				return []string{key.Proof(t, http.MethodPost, endpoint, "")}
			},
			storeErr:   domain.ErrInternal(errors.New("boom")),
			wantStatus: http.StatusInternalServerError, want: "server_error",
		},
	}
	for _, tt := range tests {
		for i, name := range []string{"code of a public client", "code of a confidential client", "refresh", "identity assertion"} {
			t.Run(tt.name+"/"+name, func(t *testing.T) {
				t.Parallel()
				g := newBoundGrants(t)
				g.proofs.err = tt.storeErr
				grant := g.cases(t)[i]
				proofs := tt.proofs(t, dpoptest.NewKey(t), grant.endpoint)
				reached := 0
				if tt.again {
					require.Equal(t, "DPoP", tokenType(t, g.send(t, grant, proofs...)))
					reached = 1
				}

				rec := g.send(t, grant, proofs...)

				require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
				got := decodeTokenError(t, rec)
				assert.Equal(t, tt.want, got.Error)
				assert.Contains(t, got.Description, tt.description)
				assert.Len(t, g.asked(), reached, "nothing is redeemed")
			})
		}
	}
}

// A proof is used up only by a client the project knows, and an assertion's
// only once the assertion holds.
func TestTokenUsesNoProofUpForAnUnknownClient(t *testing.T) {
	t.Parallel()
	g := newBoundGrants(t)
	key := dpoptest.NewKey(t)
	for _, grant := range []boundGrant{
		{path: tokenPath, form: tokenForm(map[string]string{"client_id": "nobody"})},
		{path: tokenPath, form: refreshForm(map[string]string{"client_id": "nobody"})},
		{path: "/oauth/token", form: assertionForm("not an assertion", nil)},
	} {
		rec := g.send(t, grant, key.Proof(t, http.MethodPost, "https://api.example.com"+grant.path, ""))
		assert.GreaterOrEqual(t, rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	assert.Empty(t, g.proofs.used)
}

// An identity assertion its issuer bound to a key is good only beside a proof
// of that key, and one bound in a way this server does not check is refused
// (draft-ietf-oauth-identity-assertion-authz-grant, "Sender Constraining
// Tokens"). The assertion stays unused, for the client it was issued to.
func TestTokenHoldsAnAssertionToItsKey(t *testing.T) {
	t.Parallel()
	const certificate = "bwcK0esc3ACC3DB2Y5_lESsXE8o9ltc05O89jdN-dg2"
	key, other := dpoptest.NewKey(t), dpoptest.NewKey(t)
	proofOf := func(key dpoptest.Key) func(t *testing.T) []string {
		return func(t *testing.T) []string {
			return []string{key.Proof(t, http.MethodPost, "https://api.example.com/oauth/token", "")}
		}
	}
	noProof := func(*testing.T) []string { return nil }
	tests := []struct {
		name         string
		confirmation any
		proofs       func(t *testing.T) []string
		wantBound    bool
	}{
		{name: "its key", confirmation: map[string]any{"jkt": key.Thumbprint}, proofs: proofOf(key), wantBound: true},
		{name: "no key", confirmation: map[string]any{"jkt": key.Thumbprint}, proofs: noProof},
		{name: "another key", confirmation: map[string]any{"jkt": key.Thumbprint}, proofs: proofOf(other)},
		{name: "a certificate", confirmation: map[string]any{"x5t#S256": certificate}, proofs: proofOf(key)},
		{name: "a certificate, and no proof", confirmation: map[string]any{"x5t#S256": certificate}, proofs: noProof},
		{name: "its key and a certificate", confirmation: map[string]any{"jkt": key.Thumbprint, "x5t#S256": certificate}, proofs: proofOf(key)},
		{name: "an empty thumbprint", confirmation: map[string]any{"jkt": ""}, proofs: noProof},
		{name: "no method", confirmation: map[string]any{}, proofs: noProof},
		{name: "no object", confirmation: key.Thumbprint, proofs: proofOf(key)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g := newBoundGrants(t)
			assertion := g.assertions.assertion(t, map[string]any{"cnf": tt.confirmation})

			rec := g.send(t, boundGrant{path: "/oauth/token", form: assertionForm(assertion, nil)}, tt.proofs(t)...)

			if tt.wantBound {
				assert.Equal(t, "DPoP", tokenType(t, rec))
				assert.Equal(t, []service.KeyBinding{{Thumbprint: key.Thumbprint, RefreshToken: true}}, g.asked())
				return
			}
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, "invalid_grant", decodeTokenError(t, rec).Error)
			assert.Empty(t, g.asked(), "nothing is granted")
		})
	}
}

// A refresh token bound to a key says what the client must do, instead of
// that it is invalid.
func TestTokenAsksForTheKeyOfABoundRefreshToken(t *testing.T) {
	t.Parallel()
	g := newBoundGrants(t)
	g.refreshes.refreshErr = service.ErrRefreshTokenKeyNotProven

	rec := g.send(t, boundGrant{path: tokenPath, form: refreshForm(map[string]string{"client_id": "native"})})

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, tokenError{
		Error: "invalid_grant", Description: "the refresh token is bound to a key: send a DPoP proof of that key",
	}, decodeTokenError(t, rec))
}
