package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A resource's own refusal goes into the bag, even one that is a server fault
// elsewhere; a failure of the server bubbles, so a Spanner abort, reported as
// unavailable, is retried.
func TestIsBundleResourceFailure(t *testing.T) {
	t.Parallel()

	assert.True(t, isBundleResourceFailure(domain.ErrApplicationInvalid(nil, nil)))
	assert.True(t, isBundleResourceFailure(domain.ErrIDPDiscoveryFailed(nil)),
		"a provider that does not answer is the bundle's entry, not a 500")
	assert.False(t, isBundleResourceFailure(domain.ErrInternal(nil)))
	assert.False(t, isBundleResourceFailure(domain.ErrUnavailable()))
	assert.False(t, isBundleResourceFailure(errors.New("raw storage error")))
}

// ValidateRelease reports the first failing connection, so the pin order
// decides which one a refused build names.
func TestAutoPinReferences_PinsConnectionsInSlugOrder(t *testing.T) {
	t.Parallel()

	slugs := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	document, err := json.Marshal(map[string]any{
		"type":           "object",
		"x-auth-methods": map[string]any{"sso": map[string]any{"enabled": true, "providers": slugs}},
	})
	require.NoError(t, err)
	content := domain.ReleaseContent{Schemas: []*domain.JSONSchema{{ObjectType: new("human-user"), Schema: document}}}

	err = new(releaseService).autoPinReferences(t.Context(), connectionStatements{}, "proj_1", &content)
	require.NoError(t, err)

	var pinned []string
	for _, connection := range content.IDPConnections {
		pinned = append(pinned, connection.Slug)
	}
	assert.Equal(t, slugs, pinned)
}

// connectionStatements holds a connection for every slug asked for. Any other
// statement panics on the nil interface.
type connectionStatements struct{ AllStatements }

func (connectionStatements) GetIDPConnection(_ context.Context, filter database.Filter[domain.IDPConnectionField]) (*domain.IDPConnection, error) {
	slug := filter.(database.AndFilter[domain.IDPConnectionField]).Filters[1].(*database.CompareFilter[domain.IDPConnectionField]).Terms[0].Value.(string)
	return &domain.IDPConnection{Slug: slug}, nil
}
