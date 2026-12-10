package oauth

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// customerAPIs is a fake APIResolver: Shop's MCP server, declared by
// app_shop, and the application of each client.
type customerAPIs struct {
	apis         map[string]*service.ServedAPI
	applications map[string]string
}

func (c customerAPIs) API(_ context.Context, _, _, identifier string) (*service.ServedAPI, error) {
	served, ok := c.apis[identifier]
	if !ok {
		return nil, domain.ErrApplicationAPINotFound()
	}
	return served, nil
}

func (c customerAPIs) ApplicationOf(_ context.Context, _, _, clientID string) (string, error) {
	return c.applications[clientID], nil
}

func (c customerAPIs) APIs(context.Context, string, string) ([]*service.ServedAPI, error) {
	served := make([]*service.ServedAPI, 0, len(c.apis))
	for _, identifier := range slices.Sorted(maps.Keys(c.apis)) {
		served = append(served, c.apis[identifier])
	}
	return served, nil
}

const (
	shopMCP   = "https://shop.example/mcp"
	shopAdmin = "https://shop.example/admin"
)

func shopAPIs() customerAPIs {
	scopes := []domain.ApplicationAPIScope{{Name: "orders.read", Description: "See your orders"}, {Name: "refunds.write", Description: "Refund your orders"}}
	application := &domain.Application{ID: "app_shop", RevisionID: "apprev_1"}
	return customerAPIs{
		apis: map[string]*service.ServedAPI{
			shopMCP:   {Application: application, API: domain.ApplicationAPIDocument{Identifier: shopMCP, ThirdParty: true, Scopes: scopes}},
			shopAdmin: {Application: application, API: domain.ApplicationAPIDocument{Identifier: shopAdmin, Scopes: scopes}},
		},
		applications: map[string]string{"own": "app_shop", "shop": "app_shop"},
	}
}

// In a customer project, resource must name an API the login config
// declares (invalid_target), scopes must be that API's (invalid_scope), and
// an API that is not open to third parties takes only the declaring
// application's first-party clients (agent-authority.md §1).
func TestAuthorizeForACustomerAPI(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		client     string
		resource   string
		scope      string
		wantScopes []string
		wantError  string
	}{
		{name: "a third-party client, a third-party API", client: "shop", resource: shopMCP, scope: "orders.read refunds.write", wantScopes: []string{"orders.read", "refunds.write"}},
		{name: "a first-party client, a closed API", client: "own", resource: shopAdmin, scope: "orders.read", wantScopes: []string{"orders.read"}},
		{name: "a third-party client, a closed API", client: "shop", resource: shopAdmin, scope: "orders.read", wantError: "invalid_target"},
		{name: "an undeclared resource", client: "own", resource: "https://shop.example/other", scope: "orders.read", wantError: "invalid_target"},
		{name: "a scope the API does not define", client: "shop", resource: shopMCP, scope: "orders.read user.read", wantError: "invalid_scope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{PlatformEnabled: true, Settings: deployed, Clients: shop, AuthRequests: store, PlatformAPI: platformAPI, APIs: shopAPIs()})

			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(map[string]string{"client_id": tt.client, "resource": tt.resource, "scope": tt.scope}), "app.example.com", browser)

			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			if tt.wantError != "" {
				location, err := url.Parse(rec.Header().Get("Location"))
				require.NoError(t, err)
				assert.Equal(t, tt.wantError, location.Query().Get("error"))
				assert.Empty(t, store.stored)
				return
			}
			require.Len(t, store.stored, 1, rec.Header().Get("Location"))
			assert.Equal(t, tt.resource, store.stored[0].Resource)
			assert.Equal(t, tt.wantScopes, store.stored[0].Scopes)
		})
	}
}

// The platform issuer never reads a customer's APIs: a customer's identifier
// there is still invalid_target.
func TestAuthorizePlatformIgnoresCustomerAPIs(t *testing.T) {
	t.Parallel()
	store := &authRequests{}
	mux := newMux(t, Config{PlatformEnabled: true, Settings: deployed, Clients: shop, AuthRequests: store, PlatformAPI: platformAPI, APIs: shopAPIs()})

	rec := send(t, mux, http.MethodGet, "/oauth/authorize"+authorizeQuery(map[string]string{"resource": shopMCP, "scope": "orders.read"}), "api.example.com", browser)

	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	location, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "invalid_target", location.Query().Get("error"))
}
