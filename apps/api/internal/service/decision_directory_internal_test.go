package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

type fakeServed struct {
	api     *ServedAPI
	err     error
	secrets map[string]string
}

func (f fakeServed) API(_ context.Context, _, deploymentID, _ string) (*ServedAPI, error) {
	if deploymentID != "" {
		return nil, domain.ErrApplicationAPINotFound()
	}
	return f.api, f.err
}

func (f fakeServed) AuthenticateClient(_ context.Context, _, _, clientID, secret string) (*ServedApplicationClient, error) {
	if f.secrets[clientID] != secret {
		return nil, domain.ErrApplicationClientSecretInvalid()
	}
	return &ServedApplicationClient{}, nil
}

func TestDecisionDirectory(t *testing.T) {
	t.Parallel()

	ptr := func(s string) *string { return &s }
	document, err := json.Marshal(domain.ApplicationDocument{Clients: []domain.ApplicationClientDocument{
		{Slug: "backend", ClientID: ptr("cli_backend")},
		{Slug: "web", ClientID: ptr("cli_web")},
	}})
	require.NoError(t, err)
	refund := domain.DecisionAction{Name: "refund.create"}
	served := &ServedAPI{
		Application: &domain.Application{ID: "app_shop", RevisionID: "rev_7", Document: document},
		API: domain.ApplicationAPIDocument{
			Identifier: "https://shop.example/mcp",
			Clients:    []string{"backend", "gone"},
			Actions:    []domain.DecisionAction{refund},
		},
	}

	t.Run("the API with the client ids its clients name", func(t *testing.T) {
		t.Parallel()
		got, err := NewDecisionDirectory(fakeServed{api: served}).ResolveDecisionAPI(t.Context(), "proj_1", "https://shop.example/mcp")
		require.NoError(t, err)
		assert.Equal(t, &DecisionAPI{
			ApplicationID: "app_shop", RevisionID: "rev_7", Identifier: "https://shop.example/mcp",
			Clients: []string{"cli_backend"}, Actions: []domain.DecisionAction{refund},
		}, got)
	})

	t.Run("an API the login config does not serve", func(t *testing.T) {
		t.Parallel()
		_, err := NewDecisionDirectory(fakeServed{err: domain.ErrApplicationAPINotFound()}).ResolveDecisionAPI(t.Context(), "proj_1", "https://other.example")
		require.ErrorIs(t, err, domain.ErrApplicationNotFound())
	})

	t.Run("a client's secret", func(t *testing.T) {
		t.Parallel()
		dir := NewDecisionDirectory(fakeServed{secrets: map[string]string{"cli_backend": "s3cret"}})
		require.NoError(t, dir.AuthenticateDecisionClient(t.Context(), "proj_1", "cli_backend", "s3cret"))
		require.Error(t, dir.AuthenticateDecisionClient(t.Context(), "proj_1", "cli_backend", "wrong"))
	})
}
