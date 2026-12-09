package domain_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// shopAPI is the contract's example API (agent-authority.md §1, §3).
func shopAPI() domain.ApplicationAPIDocument {
	return domain.ApplicationAPIDocument{
		Slug:                "support",
		Identifier:          "https://shop.example/mcp",
		Kind:                domain.APIKindMCP,
		Name:                "Shop support",
		ThirdParty:          true,
		AccessTokenLifetime: "5m",
		Clients:             []string{"web"},
		Scopes: []domain.ApplicationAPIScope{
			{Name: "orders.read", Description: "See your orders"},
			{Name: "refunds.write", Description: "Refund your orders"},
		},
		Actions: []domain.DecisionAction{{
			Name:    "refund.create",
			Scope:   "refunds.write",
			Context: map[string]string{"amount": "number"},
			Rules: []domain.DecisionRule{
				{Name: "small", When: "context.amount <= 500", Decide: "allow"},
				{Name: "medium", When: "context.amount <= 5000", Decide: "ask", Approvals: new(2)},
				{Name: "large", Decide: "deny"},
			},
		}},
	}
}

func declaredShop(apis ...domain.ApplicationAPIDocument) domain.ApplicationDocument {
	client := webClient("https://shop.example.com/cb")
	client.Type = "confidential"
	client.ClientID, client.Secret = new("shop-web"), new("${{ SHOP_WEB_SECRET }}")
	return domain.ApplicationDocument{Slug: "shop", Name: "Shop", Clients: []domain.ApplicationClientDocument{client}, APIs: apis}
}

func TestValidateApplicationAPIs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(api *domain.ApplicationAPIDocument)
		want   map[string]string
	}{
		{name: "the contract's example passes", change: func(*domain.ApplicationAPIDocument) {}},
		{name: "a loopback http identifier passes", change: func(api *domain.ApplicationAPIDocument) { api.Identifier = "http://localhost:3000/mcp" }},
		{
			name:   "http on a public host",
			change: func(api *domain.ApplicationAPIDocument) { api.Identifier = "http://shop.example/mcp" },
			want:   map[string]string{"/apis/0/identifier": "an API identifier must be an https URL, or http on a loopback host"},
		},
		{
			name:   "a query",
			change: func(api *domain.ApplicationAPIDocument) { api.Identifier = "https://shop.example/mcp?tenant=1" },
			want:   map[string]string{"/apis/0/identifier": "an API identifier may not have a query or fragment"},
		},
		{
			name:   "not canonical",
			change: func(api *domain.ApplicationAPIDocument) { api.Identifier = "https://Shop.example/mcp" },
			want:   map[string]string{"/apis/0/identifier": "the API identifier is not in its canonical form"},
		},
		{
			name:   "a lifetime over an hour",
			change: func(api *domain.ApplicationAPIDocument) { api.AccessTokenLifetime = "2h" },
			want:   map[string]string{"/apis/0/access_token_lifetime": "must be a duration of at most 1h"},
		},
		{
			name:   "a client the application lacks",
			change: func(api *domain.ApplicationAPIDocument) { api.Clients = []string{"web", "mcp"} },
			want:   map[string]string{"/apis/0/clients/1": "names no client of the application"},
		},
		{
			name: "an OpenID Connect scope and a repeated scope",
			change: func(api *domain.ApplicationAPIDocument) {
				api.Scopes = append(api.Scopes, domain.ApplicationAPIScope{Name: "openid", Description: "x"}, domain.ApplicationAPIScope{Name: "orders.read", Description: "y"})
			},
			want: map[string]string{
				"/apis/0/scopes/2/name": "is an OpenID Connect scope, which is built in",
				"/apis/0/scopes/3/name": "another scope of the API has this name",
			},
		},
		{
			name: "an action on an undefined scope, a repeated rule, approvals on allow",
			change: func(api *domain.ApplicationAPIDocument) {
				api.Actions[0].Scope = "refunds.delete"
				api.Actions[0].Rules[1].Name = "small"
				api.Actions[0].Rules[0].Approvals = new(1)
			},
			want: map[string]string{
				"/apis/0/actions/0/scope":             "names no scope of the API",
				"/apis/0/actions/0/rules/1/name":      "another rule of the action has this name",
				"/apis/0/actions/0/rules/0/approvals": "only a rule that decides ask takes approvals",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			api := shopAPI()
			tt.change(&api)
			err := domain.ValidateDeclaredApplication(declaredShop(api))
			if tt.want == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, domain.ErrApplicationInvalid(nil, nil))
			var de domain.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, tt.want, de.Details)
		})
	}
}

func TestValidateApplicationAPIsAcrossAPIs(t *testing.T) {
	t.Parallel()

	err := domain.ValidateDeclaredApplication(declaredShop(shopAPI(), shopAPI()))
	var de domain.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, map[string]string{
		"/apis/1/slug":       "another API of the application has this slug",
		"/apis/1/identifier": "another API of the application has this identifier",
	}, de.Details)
}

func TestRegisteredApplicationDeclaresNoAPIs(t *testing.T) {
	t.Parallel()

	doc := declaredShop(shopAPI())
	doc.Clients[0].ClientID, doc.Clients[0].Secret = nil, nil
	err := domain.ValidateRegisteredApplication(doc)
	var de domain.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, map[string]string{"/apis": "only an application of the login config (applyLoginConfig) declares APIs"}, de.Details)
}

func TestApplicationAPILifetime(t *testing.T) {
	t.Parallel()

	assert.Equal(t, domain.DefaultAPIAccessTokenLifetime, domain.ApplicationAPIDocument{}.Lifetime())
	assert.Equal(t, 90*time.Second, domain.ApplicationAPIDocument{AccessTokenLifetime: "90s"}.Lifetime())
	assert.Equal(t, time.Hour, domain.ApplicationAPIDocument{AccessTokenLifetime: "1h"}.Lifetime())
}

func TestAPIAdmitsClient(t *testing.T) {
	t.Parallel()

	closed := shopAPI()
	closed.ThirdParty = false
	assert.True(t, domain.APIAdmitsClient(shopAPI(), "app_1", "", false), "a third-party API admits a client document")
	assert.True(t, domain.APIAdmitsClient(closed, "app_1", "app_1", true), "a first-party client of the API's application")
	assert.False(t, domain.APIAdmitsClient(closed, "app_1", "app_1", false), "a third-party client of the same application")
	assert.False(t, domain.APIAdmitsClient(closed, "app_1", "app_2", true), "a first-party client of another application")
	assert.False(t, domain.APIAdmitsClient(closed, "app_1", "", false), "a client document")
}

func TestValidateReleaseAPIIdentifiers(t *testing.T) {
	t.Parallel()

	application := func(slug string, api domain.ApplicationAPIDocument) *domain.Application {
		doc := declaredShop(api)
		doc.Slug = slug
		bs, err := json.Marshal(doc)
		require.NoError(t, err)
		return &domain.Application{ID: "app_" + slug, Slug: slug, RevisionID: "apprev_" + slug, Document: bs}
	}
	other := shopAPI()
	other.Slug = "other"

	err := domain.ValidateRelease(domain.ReleaseContent{Applications: []*domain.Application{application("shop", shopAPI()), application("admin", other)}})
	require.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
	assert.Contains(t, err.Error(), "API identifier https://shop.example/mcp is declared by application shop too")

	other.Identifier = "https://shop.example/admin"
	require.NoError(t, domain.ValidateRelease(domain.ReleaseContent{Applications: []*domain.Application{application("shop", shopAPI()), application("admin", other)}}))
}
