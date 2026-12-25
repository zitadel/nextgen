package domain_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/secrets"
)

func webClient(redirectURIs ...string) domain.ApplicationClientDocument {
	return domain.ApplicationClientDocument{
		Slug:         "web",
		GrantTypes:   []string{"authorization_code"},
		RedirectURIs: redirectURIs,
	}
}

func TestValidateRegisteredApplication(t *testing.T) {
	t.Parallel()

	public := func(redirectURIs ...string) domain.ApplicationClientDocument {
		client := webClient(redirectURIs...)
		client.Type = "public"
		return client
	}
	publicWithSecret := public("https://shop.example.com/cb")
	publicWithSecret.Secret = new("${{ SHOP_SPA_SECRET }}")
	tests := []struct {
		name    string
		clients []domain.ApplicationClientDocument
		wantErr error
		want    map[string]string
	}{
		{
			name:    "https and loopback http pass",
			clients: []domain.ApplicationClientDocument{webClient("https://shop.example.com/callback", "http://localhost:3000/cb", "http://127.0.0.1:8080/cb", "http://[::1]/cb", "https://shop.example.com/cb?tenant=acme&next=%2Fdashboard")},
		},
		{
			name: "refresh_token with authorization_code passes",
			clients: []domain.ApplicationClientDocument{
				{Slug: "web", GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{"https://shop.example.com/cb"}},
			},
		},
		{
			name: "refresh_token without a grant that issues one",
			clients: []domain.ApplicationClientDocument{
				{Slug: "worker", GrantTypes: []string{"refresh_token"}},
			},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/0/grant_types": "refresh_token requires a grant that issues refresh tokens"},
		},
		{
			name:    "authorization_code without redirect URIs",
			clients: []domain.ApplicationClientDocument{webClient()},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/0/redirect_uris": "authorization_code requires at least one redirect URI"},
		},
		{
			name:    "http on a public host",
			clients: []domain.ApplicationClientDocument{webClient("https://ok.example.com/cb", "http://shop.example.com/cb")},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/0/redirect_uris/1": "an http redirect URI must be on a loopback host"},
		},
		{
			name:    "a confidential client's http on a name under localhost passes",
			clients: []domain.ApplicationClientDocument{webClient("http://shop.localhost:5173/cb")},
		},
		{
			name:    "a public client's http on localhost and loopback passes",
			clients: []domain.ApplicationClientDocument{public("http://localhost/cb", "http://127.0.0.1/cb", "http://[::1]/cb")},
		},
		{
			name:    "a public client's http on a name under localhost",
			clients: []domain.ApplicationClientDocument{public("https://shop.localhost/cb", "http://shop.localhost:5173/cb")},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/0/redirect_uris/1": "a public client's http redirect URI must be on localhost or a loopback IP address, not on a name under localhost"},
		},
		{
			name:    "a public client that names a secret is told it holds none",
			clients: []domain.ApplicationClientDocument{publicWithSecret},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/0/secret": "a public client holds no secret; only a confidential client names one"},
		},
		{
			name:    "a fragment",
			clients: []domain.ApplicationClientDocument{webClient("https://shop.example.com/cb#x")},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/0/redirect_uris/0": "a redirect URI may not have a fragment"},
		},
		{
			name:    "an uppercase host",
			clients: []domain.ApplicationClientDocument{webClient("https://Shop.example.com/cb")},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/0/redirect_uris/0": "the redirect URI is not in its canonical form"},
		},
		{
			name:    "an uppercase scheme",
			clients: []domain.ApplicationClientDocument{webClient("HTTPS://shop.example.com/cb")},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/0/redirect_uris/0": "the redirect URI is not in its canonical form"},
		},
		{
			name: "a duplicate client slug",
			clients: []domain.ApplicationClientDocument{
				webClient("https://shop.example.com/cb"),
				webClient("https://shop.example.com/cb"),
			},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/1/slug": "another client of the application has this slug"},
		},
		{
			name: "a client_id supplied twice",
			clients: []domain.ApplicationClientDocument{
				{Slug: "web", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://shop.example.com/cb"}, ClientID: new("shared")},
				{Slug: "api", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://shop.example.com/cb"}, ClientID: new("shared")},
			},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want:    map[string]string{"/clients/1/client_id": "another client of the application has this client_id"},
		},
		{
			name: "a client_id supplied twice and a bad redirect URI",
			clients: []domain.ApplicationClientDocument{
				{Slug: "web", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"http://shop.example.com/cb"}, ClientID: new("shared")},
				{Slug: "api", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://shop.example.com/cb"}, ClientID: new("shared")},
			},
			wantErr: domain.ErrApplicationInvalid(nil, nil),
			want: map[string]string{
				"/clients/0/redirect_uris/0": "an http redirect URI must be on a loopback host",
				"/clients/1/client_id":       "another client of the application has this client_id",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := domain.ValidateRegisteredApplication(domain.ApplicationDocument{Slug: "shop", Name: "Shop", Clients: tt.clients})
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
			if tt.want != nil {
				var de domain.Error
				ok := errors.As(err, &de)
				require.True(t, ok)
				assert.Equal(t, tt.want, de.Details)
			}
		})
	}
}

func TestValidateRegisteredApplicationRefusesASecretVariable(t *testing.T) {
	t.Parallel()

	client := webClient("https://shop.example.com/cb")
	client.Secret = new("${{ SHOP_WEB_SECRET }}")
	err := domain.ValidateRegisteredApplication(domain.ApplicationDocument{Slug: "shop", Name: "Shop", Clients: []domain.ApplicationClientDocument{client}})
	require.ErrorIs(t, err, domain.ErrApplicationInvalid(nil, nil))
	var de domain.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, map[string]string{
		"/clients/0/secret": "only a client declared in a release names its secret; the server generates a registered client's secret",
	}, de.Details)
}

func TestValidateDeclaredApplication(t *testing.T) {
	t.Parallel()

	declared := func(clientID, secret *string) domain.ApplicationClientDocument {
		client := webClient("https://shop.example.com/cb")
		client.Type = "confidential"
		client.ClientID, client.Secret = clientID, secret
		return client
	}
	withoutRedirect := declared(new("shop-web"), new("${{ SHOP_WEB_SECRET }}"))
	withoutRedirect.RedirectURIs = nil
	public := func(secret *string) domain.ApplicationClientDocument {
		client := declared(new("shop-spa"), secret)
		client.Type = "public"
		return client
	}
	tests := []struct {
		name   string
		client domain.ApplicationClientDocument
		want   map[string]string
	}{
		{
			name:   "a client with its client_id and secret variable passes",
			client: declared(new("shop-web"), new("${{ SHOP_WEB_SECRET }}")),
		},
		{
			name:   "a client without its client_id or secret variable",
			client: declared(nil, nil),
			want: map[string]string{
				"/clients/0/client_id": "a client declared in a release sets its client_id",
				"/clients/0/secret":    "a confidential client declared in a release names the variable holding its secret",
			},
		},
		{
			name:   "a public client passes without a secret variable",
			client: public(nil),
		},
		{
			name:   "a public client that names a secret variable",
			client: public(new("${{ SHOP_SPA_SECRET }}")),
			want:   map[string]string{"/clients/0/secret": "a public client holds no secret; only a confidential client names one"},
		},
		{
			name:   "the rules both writers share still hold",
			client: withoutRedirect,
			want:   map[string]string{"/clients/0/redirect_uris": "authorization_code requires at least one redirect URI"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := domain.ValidateDeclaredApplication(domain.ApplicationDocument{Slug: "shop", Name: "Shop", Clients: []domain.ApplicationClientDocument{tt.client}})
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

func TestReviseRegisteredApplication(t *testing.T) {
	t.Parallel()

	current := domain.ApplicationDocument{Clients: []domain.ApplicationClientDocument{
		{Slug: "web", ClientID: new("client_01KWH3B")},
	}}

	tests := []struct {
		name        string
		current     domain.ApplicationDocument
		document    []domain.ApplicationClientDocument
		want        []string
		wantErr     error
		wantDetails any
	}{
		{
			name:     "every client of an application without clients is new",
			document: []domain.ApplicationClientDocument{{Slug: "web"}, {Slug: "api", ClientID: new("289374592837459283@shop")}},
			want:     []string{"web", "api"},
		},
		{
			name:     "a current client may leave its id out",
			current:  current,
			document: []domain.ApplicationClientDocument{{Slug: "web"}},
		},
		{
			name:     "a current client keeps a reserved prefix",
			current:  current,
			document: []domain.ApplicationClientDocument{{Slug: "web", ClientID: new("client_01KWH3B")}, {Slug: "api"}},
			want:     []string{"api"},
		},
		{
			name:        "a changed client_id",
			current:     current,
			document:    []domain.ApplicationClientDocument{{Slug: "web", ClientID: new("other")}},
			wantErr:     domain.ErrApplicationFieldImmutable(nil),
			wantDetails: map[string][]string{"fields": {"/clients/0/client_id"}},
		},
		{
			name: "a changed type",
			current: domain.ApplicationDocument{Clients: []domain.ApplicationClientDocument{
				{Slug: "web", ClientID: new("client_01KWH3B"), Type: "confidential"},
			}},
			document:    []domain.ApplicationClientDocument{{Slug: "web", Type: "public"}},
			wantErr:     domain.ErrApplicationFieldImmutable(nil),
			wantDetails: map[string][]string{"fields": {"/clients/0/type"}},
		},
		{
			name:        "an omitted client",
			current:     current,
			document:    []domain.ApplicationClientDocument{{Slug: "api"}},
			wantErr:     domain.ErrApplicationFieldImmutable(nil),
			wantDetails: map[string][]string{"fields": {"/clients/web"}},
		},
		{
			name: "every omitted client and changed client_id",
			current: domain.ApplicationDocument{Clients: []domain.ApplicationClientDocument{
				{Slug: "web", ClientID: new("client_01KWH3B")},
				{Slug: "api", ClientID: new("client_01KWH3C")},
				{Slug: "cli", ClientID: new("client_01KWH3D")},
			}},
			document:    []domain.ApplicationClientDocument{{Slug: "cli", ClientID: new("other")}},
			wantErr:     domain.ErrApplicationFieldImmutable(nil),
			wantDetails: map[string][]string{"fields": {"/clients/web", "/clients/api", "/clients/0/client_id"}},
		},
		{
			name:     "every new client with a reserved prefix",
			document: []domain.ApplicationClientDocument{{Slug: "web", ClientID: new("client_mine")}, {Slug: "api"}, {Slug: "cli", ClientID: new("dcr_mine")}},
			wantErr:  domain.ErrApplicationInvalid(nil, nil),
			wantDetails: map[string]string{
				"/clients/0/client_id": "a supplied client_id may not start with client_ or dcr_",
				"/clients/2/client_id": "a supplied client_id may not start with client_ or dcr_",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			current, err := json.Marshal(tt.current)
			require.NoError(t, err)
			old := &domain.Application{ProjectID: "prj", ID: "app", Slug: "shop", Document: current}
			_, added, _, err := domain.ReviseRegisteredApplication(old, domain.ApplicationDocument{Clients: tt.document}, []byte("{}"), secrets.NewRandomSecretGenerator())
			if tt.wantErr == nil {
				require.NoError(t, err)
				var got []string
				for _, client := range added {
					got = append(got, client.Slug)
				}
				assert.Equal(t, tt.want, got)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
			var de domain.Error
			ok := errors.As(err, &de)
			require.True(t, ok)
			assert.Equal(t, tt.wantDetails, de.Details)
		})
	}
}

func TestNewRegisteredApplicationGivesOnlyAConfidentialClientASecret(t *testing.T) {
	t.Parallel()

	confidential := webClient("https://shop.example.com/cb")
	confidential.Type = "confidential"
	public := webClient("https://shop.example.com/spa")
	public.Slug, public.Type = "spa", "public"
	doc := domain.ApplicationDocument{Slug: "shop", Name: "Shop", Clients: []domain.ApplicationClientDocument{confidential, public}}

	_, clients, plainSecrets, err := domain.NewRegisteredApplication("prj", doc, []byte("{}"), secrets.NewRandomSecretGenerator())
	require.NoError(t, err)
	require.Len(t, clients, 2)
	require.Len(t, plainSecrets, 2)
	assert.NotEmpty(t, plainSecrets[0], "the confidential client gets its first secret")
	assert.Empty(t, plainSecrets[1], "the public client holds none")
}

// A release checks clients against every client the application ever
// stored: it may drop one and declare it again, never under another
// client_id. It checks a client's type against the newest revision.
func TestReviseDeclaredApplication(t *testing.T) {
	t.Parallel()

	declared := &domain.Application{ProjectID: "prj", ID: "app", Slug: "shop", IsDeclared: true, Document: []byte(`{"clients":[{"slug":"web","client_id":"shop-web"},{"slug":"api","client_id":"shop-api"}]}`)}
	confidential := &domain.Application{ProjectID: "prj", ID: "app", Slug: "shop", IsDeclared: true, Document: []byte(`{"clients":[{"slug":"web","client_id":"shop-web","type":"confidential"}]}`)}
	stored := []*domain.ApplicationClient{
		{Slug: "web", ClientID: "shop-web"},
		{Slug: "api", ClientID: "shop-api"},
	}

	tests := []struct {
		name        string
		old         *domain.Application
		document    []domain.ApplicationClientDocument
		want        []*domain.ApplicationClient
		wantErr     error
		wantDetails any
	}{
		{
			name:     "a dropped client is not an error",
			old:      declared,
			document: []domain.ApplicationClientDocument{{Slug: "web", ClientID: new("shop-web")}},
			want:     []*domain.ApplicationClient{},
		},
		{
			name:     "a client declared again under its client_id is not created again",
			old:      declared,
			document: []domain.ApplicationClientDocument{{Slug: "api", ClientID: new("shop-api")}, {Slug: "cli", ClientID: new("shop-cli")}},
			want:     []*domain.ApplicationClient{{ProjectID: "prj", Slug: "cli", ClientID: "shop-cli"}},
		},
		{
			name:        "a client declared again under another client_id",
			old:         declared,
			document:    []domain.ApplicationClientDocument{{Slug: "api", ClientID: new("shop-api-2")}},
			wantErr:     domain.ErrApplicationFieldImmutable(nil),
			wantDetails: map[string][]string{"fields": {"/clients/0/client_id"}},
		},
		{
			name:        "the location is the client's index in the new document",
			old:         declared,
			document:    []domain.ApplicationClientDocument{{Slug: "web", ClientID: new("shop-web")}, {Slug: "api", ClientID: new("shop-api-2")}},
			wantErr:     domain.ErrApplicationFieldImmutable(nil),
			wantDetails: map[string][]string{"fields": {"/clients/1/client_id"}},
		},
		{
			name:        "a client turned public",
			old:         confidential,
			document:    []domain.ApplicationClientDocument{{Slug: "web", ClientID: new("shop-web"), Type: "public"}},
			wantErr:     domain.ErrApplicationFieldImmutable(nil),
			wantDetails: map[string][]string{"fields": {"/clients/0/type"}},
		},
		{
			name:     "a new client with a reserved prefix",
			old:      declared,
			document: []domain.ApplicationClientDocument{{Slug: "cli", ClientID: new("client_mine")}},
			wantErr:  domain.ErrApplicationInvalid(nil, nil),
			wantDetails: map[string]string{
				"/clients/0/client_id": "a supplied client_id may not start with client_ or dcr_",
			},
		},
		{
			name:     "a registered application",
			old:      &domain.Application{ProjectID: "prj", ID: "app", Slug: "shop"},
			document: []domain.ApplicationClientDocument{{Slug: "web", ClientID: new("shop-web")}},
			wantErr:  domain.ErrApplicationRegistered(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			revised, got, err := tt.old.ReviseDeclaredApplication(stored, domain.ApplicationDocument{Slug: "shop", Name: "Shop", Clients: tt.document}, []byte("{}"))
			if tt.wantErr == nil {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
				assert.Equal(t, &domain.Application{ProjectID: "prj", ID: "app", Slug: "shop", IsDeclared: true, Document: []byte("{}")}, revised)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantDetails == nil {
				return
			}
			var de domain.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, tt.wantDetails, de.Details)
		})
	}
}

// A client that leaves first_party out takes its writer's default; one that
// sets it keeps it. Fields the server does not model stay as written.
func TestFillFirstPartyDefaults(t *testing.T) {
	t.Parallel()
	document := []byte(`{"slug":"shop","x-note":12345678901234567890,"clients":[` +
		`{"slug":"web"},{"slug":"api","first_party":true},{"slug":"cli","first_party":false}]}`)
	tests := []struct {
		name     string
		declared bool
		want     string
	}{
		{
			name:     "declared",
			declared: true,
			want: `{"slug":"shop","x-note":12345678901234567890,"clients":[` +
				`{"slug":"web","first_party":true},{"slug":"api","first_party":true},{"slug":"cli","first_party":false}]}`,
		},
		{
			name: "registered",
			want: `{"slug":"shop","x-note":12345678901234567890,"clients":[` +
				`{"slug":"web","first_party":false},{"slug":"api","first_party":true},{"slug":"cli","first_party":false}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := domain.FillFirstPartyDefaults(document, tt.declared)
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(got))
		})
	}
}

// A secret works until a newer one has been issued for a day, so a rotation
// that keeps the previous secrets signs nobody out while every app moves to
// the new one.
func TestLiveApplicationClientSecrets(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	issued := func(name string, ago time.Duration) *domain.ApplicationClientSecret {
		return &domain.ApplicationClientSecret{ID: name, CreatedAt: now.Add(-ago)}
	}
	tests := []struct {
		name    string
		secrets []*domain.ApplicationClientSecret
		want    []string
	}{
		{name: "none", secrets: nil, want: nil},
		{name: "one, however old", secrets: []*domain.ApplicationClientSecret{issued("a", 400*24*time.Hour)}, want: []string{"a"}},
		{
			name:    "a newer one issued within the day",
			secrets: []*domain.ApplicationClientSecret{issued("a", 30*24*time.Hour), issued("b", time.Hour)},
			want:    []string{"a", "b"},
		},
		{
			name:    "a newer one issued exactly a day ago",
			secrets: []*domain.ApplicationClientSecret{issued("a", 30*24*time.Hour), issued("b", 24*time.Hour)},
			want:    []string{"b"},
		},
		{
			name:    "two rotations, the last within the day",
			secrets: []*domain.ApplicationClientSecret{issued("a", 30*24*time.Hour), issued("b", 25*time.Hour), issued("c", time.Hour)},
			want:    []string{"b", "c"},
		},
		{
			name:    "two rotations within the day",
			secrets: []*domain.ApplicationClientSecret{issued("a", 30*24*time.Hour), issued("b", 5*time.Hour), issued("c", time.Hour)},
			want:    []string{"a", "b", "c"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			live := domain.LiveApplicationClientSecrets(tt.secrets, now)

			var got []string
			for _, secret := range live {
				got = append(got, secret.ID)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

// A client is shown by its own name, and by the application's when it has none.
func TestApplicationDocumentClientDisplayName(t *testing.T) {
	t.Parallel()

	app := domain.ApplicationDocument{Name: "Shop"}
	tests := []struct {
		name   string
		client domain.ApplicationClientDocument
		want   string
	}{
		{name: "the client's own name", client: domain.ApplicationClientDocument{Slug: "web", Name: "Shop web"}, want: "Shop web"},
		{name: "the application's name when the client has none", client: domain.ApplicationClientDocument{Slug: "api"}, want: "Shop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, app.ClientDisplayName(tt.client))
		})
	}
}
