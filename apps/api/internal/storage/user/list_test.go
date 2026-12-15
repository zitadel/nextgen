package user

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestEnsureListOptions_DefaultsOrderBy(t *testing.T) {
	opts := EnsureListOptions(nil)
	require.NotNil(t, opts)
	assert.Equal(t, []database.Column[domain.UserField]{
		database.Col(domain.UserFieldCreatedAt),
		database.Col(domain.UserFieldID),
	}, opts.Pagination.OrderBy.Columns)
	assert.Equal(t, database.OrderAsc, opts.Pagination.OrderBy.Direction)
}

func TestGroupByProject_ClearsAttributesAndIndexes(t *testing.T) {
	users := []*domain.User{
		{ProjectID: "p1", ID: "u1", Attributes: []domain.Attribute{{Key: "email", Value: "a"}}},
		{ProjectID: "p1", ID: "u2", Attributes: []domain.Attribute{{Key: "email", Value: "b"}}},
		{ProjectID: "p2", ID: "u3", Attributes: []domain.Attribute{{Key: "email", Value: "c"}}},
	}
	groups := GroupByProject(users)
	require.Len(t, groups, 2)
	assert.Equal(t, "p1", groups[0].ProjectID)
	assert.Equal(t, []string{"u1", "u2"}, groups[0].IDs)
	assert.Nil(t, groups[0].ByID["u1"].Attributes)
	assert.Equal(t, "p2", groups[1].ProjectID)
	assert.Equal(t, []string{"u3"}, groups[1].IDs)
}

func TestDecodeAttributes(t *testing.T) {
	got, err := DecodeAttributes(nil)
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = DecodeAttributes([]byte(`[]`))
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = DecodeAttributes([]byte(`[["email","alice@example.com"],["age",42],["verified",true],["empty",null],["meta",{"role":"admin"}]]`))
	require.NoError(t, err)
	assert.Equal(t, domain.Attributes{
		{Key: "email", Value: "alice@example.com"},
		{Key: "age", Value: float64(42)},
		{Key: "verified", Value: true},
		{Key: "empty", Value: nil},
		{Key: "meta", Value: map[string]any{"role": "admin"}},
	}, got)
}
