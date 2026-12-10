package domain_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// vouchingShop is a declared Shop with a confidential web client and a
// public spa client, and vouch as given.
func vouchingShop(vouch *domain.ApplicationVouchDocument) domain.ApplicationDocument {
	web := webClient("https://shop.example.com/cb")
	web.Type = "confidential"
	web.ClientID, web.Secret = new("shop-web"), new("${{ SHOP_WEB_SECRET }}")
	spa := webClient("https://shop.example.com/spa")
	spa.Slug, spa.Type, spa.ClientID = "spa", "public", new("shop-spa")
	return domain.ApplicationDocument{Slug: "shop", Name: "Shop", Clients: []domain.ApplicationClientDocument{web, spa}, Vouch: vouch}
}

func TestValidateApplicationVouch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		vouch *domain.ApplicationVouchDocument
		want  map[string]string
	}{
		{name: "no vouch passes"},
		{name: "a confidential client may vouch", vouch: &domain.ApplicationVouchDocument{Clients: []string{"web"}}},
		{
			name:  "a public client may not",
			vouch: &domain.ApplicationVouchDocument{Clients: []string{"spa"}},
			want:  map[string]string{"/vouch/clients/0": "names a public client; only a confidential client may vouch"},
		},
		{
			name:  "a client the application does not have",
			vouch: &domain.ApplicationVouchDocument{Clients: []string{"web", "cli"}},
			want:  map[string]string{"/vouch/clients/1": "names no client of the application"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := domain.ValidateDeclaredApplication(vouchingShop(tt.vouch))
			if tt.want == nil {
				require.NoError(t, err)
				return
			}
			var de domain.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, tt.want, de.Details)
		})
	}
}

func TestValidateRegisteredApplicationRefusesVouch(t *testing.T) {
	t.Parallel()
	doc := domain.ApplicationDocument{Slug: "shop", Name: "Shop", Clients: []domain.ApplicationClientDocument{webClient("https://shop.example.com/cb")},
		Vouch: &domain.ApplicationVouchDocument{Clients: []string{"web"}}}
	var de domain.Error
	require.True(t, errors.As(domain.ValidateRegisteredApplication(doc), &de))
	assert.Contains(t, de.Details, "/vouch")
}

func TestVouchingClient(t *testing.T) {
	t.Parallel()
	shop := vouchingShop(&domain.ApplicationVouchDocument{Clients: []string{"web", "spa"}})
	assert.True(t, shop.VouchingClient("web"))
	assert.False(t, shop.VouchingClient("spa"), "a public client never vouches, even when named")
	assert.False(t, shop.VouchingClient("cli"))
	assert.False(t, vouchingShop(nil).VouchingClient("web"), "an application without vouch has no vouching client")
}

func TestApplicationVouchCreates(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.ApplicationVouchDocument{}.Creates(), "empty is auto")
	assert.True(t, domain.ApplicationVouchDocument{Create: domain.VouchCreateAuto}.Creates())
	assert.False(t, domain.ApplicationVouchDocument{Create: domain.VouchCreateLinkOnly}.Creates())
}

func TestVouchCheckIsACredentialOfItsOwnClass(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.AuthCheckTypeVouch.IsCredential())
	assert.NotEqual(t, domain.AuthCheckTypeVouch.Class(), domain.AuthCheckTypePasskey.Class())
	assert.NotEqual(t, domain.AuthCheckTypeVouch.Class(), domain.AuthCheckTypeSSO.Class())
}
