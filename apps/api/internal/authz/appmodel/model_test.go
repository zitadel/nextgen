package appmodel_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/authz/appmodel"
)

// shopModel is the model of the on-ramp story (on-ramp.md §5).
const shopModel = `model
  schema 1.1

type user

type client

type team
  relations
    define member: [user]

type store
  relations
    define manager: [user, team#member]
    define refunder: [user, client] or manager

type order
  relations
    define store: [store]
    define can_refund: refunder from store
`

func TestCompileAcceptsTheProfile(t *testing.T) {
	t.Parallel()

	model, err := appmodel.Compile(shopModel)
	require.NoError(t, err)
	assert.Equal(t, []string{"client", "order", "store", "team", "user"}, model.Types())
	assert.Equal(t, []string{"can_refund", "store"}, model.Relations("order"))
	assert.Equal(t, shopModel, model.Source())
}

func TestCompileAcceptsFourHops(t *testing.T) {
	t.Parallel()

	_, err := appmodel.Compile(`model
  schema 1.1
type user
type a
  relations
    define viewer: [user]
type b
  relations
    define parent: [a]
    define viewer: viewer from parent
type c
  relations
    define parent: [b]
    define viewer: viewer from parent
type d
  relations
    define parent: [c]
    define viewer: viewer from parent
type e
  relations
    define parent: [d]
    define viewer: viewer from parent
`)
	require.NoError(t, err)
}

// refusal compiles model and returns its one refusal.
func refusal(t *testing.T, model string) appmodel.Refusal {
	t.Helper()
	_, err := appmodel.Compile(model)
	require.Error(t, err)
	var refusals appmodel.Refusals
	require.True(t, errors.As(err, &refusals), "error %v is not Refusals", err)
	require.Len(t, refusals, 1, "refusals: %v", refusals)
	return refusals[0]
}

func TestCompileRefusesEachUnsupportedConstruct(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		model string
		want  appmodel.Refusal
	}{
		{
			name: "intersection",
			model: `model
  schema 1.1
type user
type doc
  relations
    define viewer: [user]
    define editor: [user]
    define approver: viewer and editor
`,
			want: appmodel.Refusal{Code: "unsupported_operator", Type: "doc", Relation: "approver", Line: 8, Column: 29},
		},
		{
			name: "exclusion",
			model: `model
  schema 1.1
type user
type doc
  relations
    define viewer: [user]
    define blocked: [user]
    define reader: viewer but not blocked
`,
			want: appmodel.Refusal{Code: "unsupported_operator", Type: "doc", Relation: "reader", Line: 8, Column: 27},
		},
		{
			name: "wildcard",
			model: `model
  schema 1.1
type user
type doc
  relations
    define viewer: [user:*]
`,
			want: appmodel.Refusal{Code: "unsupported_wildcard", Type: "doc", Relation: "viewer", Line: 6, Column: 25},
		},
		{
			name: "condition on a restriction",
			model: `model
  schema 1.1
type user
type doc
  relations
    define viewer: [user with in_hours]
condition in_hours(hour: int) {
  hour < 18
}
`,
			// The condition itself is refused too.
			want: appmodel.Refusal{},
		},
		{
			name: "userset other than team#member",
			model: `model
  schema 1.1
type user
type group
  relations
    define owner: [user]
type doc
  relations
    define viewer: [group#owner]
`,
			want: appmodel.Refusal{Code: "unsupported_userset", Type: "doc", Relation: "viewer", Line: 9, Column: 26},
		},
		{
			name: "recursion",
			model: `model
  schema 1.1
type user
type folder
  relations
    define parent: [folder]
    define viewer: [user] or viewer from parent
`,
			want: appmodel.Refusal{Code: "unbounded_recursion", Type: "folder", Relation: "viewer", Line: 7, Column: 5},
		},
		{
			name: "five hops",
			model: `model
  schema 1.1
type user
type a
  relations
    define viewer: [user]
type b
  relations
    define parent: [a]
    define viewer: viewer from parent
type c
  relations
    define parent: [b]
    define viewer: viewer from parent
type d
  relations
    define parent: [c]
    define viewer: viewer from parent
type e
  relations
    define parent: [d]
    define viewer: viewer from parent
type f
  relations
    define parent: [e]
    define viewer: viewer from parent
`,
			want: appmodel.Refusal{Code: "too_deep", Type: "f", Relation: "viewer", Line: 26, Column: 27},
		},
		{
			name: "user with relations",
			model: `model
  schema 1.1
type user
  relations
    define friend: [user]
`,
			want: appmodel.Refusal{Code: "reserved_type", Type: "user", Relation: "friend", Line: 5, Column: 5},
		},
		{
			name: "team member other than [user]",
			model: `model
  schema 1.1
type user
type client
type team
  relations
    define member: [user, client]
`,
			want: appmodel.Refusal{Code: "reserved_type", Type: "team", Relation: "member", Line: 7, Column: 5},
		},
		{
			name: "undefined type",
			model: `model
  schema 1.1
type doc
  relations
    define viewer: [user]
`,
			want: appmodel.Refusal{Code: "type_not_found", Type: "doc", Relation: "viewer", Line: 5, Column: 5},
		},
		{
			name: "schema 1.0",
			model: `model
  schema 1.0
type user
`,
			want: appmodel.Refusal{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := appmodel.Compile(test.model)
			var refusals appmodel.Refusals
			require.True(t, errors.As(err, &refusals), "error %v is not Refusals", err)
			if test.want.Code == "" {
				require.NotEmpty(t, refusals)
				return
			}
			got := refusal(t, test.model)
			got.Message = ""
			assert.Equal(t, test.want, got)
		})
	}
}

func TestCompileRefusesConditionsWithTheirPosition(t *testing.T) {
	t.Parallel()

	_, err := appmodel.Compile(`model
  schema 1.1
type user
type doc
  relations
    define viewer: [user with in_hours]
condition in_hours(hour: int) {
  hour < 18
}
`)
	var refusals appmodel.Refusals
	require.True(t, errors.As(err, &refusals))
	codes := map[string]appmodel.Refusal{}
	for _, r := range refusals {
		r.Message = ""
		codes[r.Relation+r.Code] = r
	}
	assert.Equal(t, appmodel.Refusal{Code: "unsupported_condition", Line: 7, Column: 1}, codes["unsupported_condition"])
	assert.Equal(t, appmodel.Refusal{Code: "unsupported_condition", Type: "doc", Relation: "viewer", Line: 6, Column: 26}, codes["viewerunsupported_condition"])
}

func TestCompileRefusesSyntaxWithItsPosition(t *testing.T) {
	t.Parallel()

	_, err := appmodel.Compile("model\n  schema 1.1\ntype user\ntype doc\n  relations\n    define viewer [user]\n")
	var refusals appmodel.Refusals
	require.True(t, errors.As(err, &refusals))
	require.NotEmpty(t, refusals)
	assert.Equal(t, "syntax_error", refusals[0].Code)
	assert.Equal(t, 6, refusals[0].Line)
	assert.Positive(t, refusals[0].Column)
}

func TestCompileRefusesTooLarge(t *testing.T) {
	t.Parallel()

	got := refusal(t, strings.Repeat("#", appmodel.MaxModelBytes+1))
	assert.Equal(t, "too_large", got.Code)
	assert.Zero(t, got.Line)
}

func TestRemoved(t *testing.T) {
	t.Parallel()

	old, err := appmodel.Compile(shopModel)
	require.NoError(t, err)
	next, err := appmodel.Compile(`model
  schema 1.1
type user
type client
type team
  relations
    define member: [user]
type store
  relations
    define manager: [user, team#member]
`)
	require.NoError(t, err)

	types, relations := old.Removed(next)
	assert.Equal(t, []string{"order"}, types)
	assert.Equal(t, [][2]string{{"store", "refunder"}}, relations)

	types, relations = old.Removed(nil)
	assert.Equal(t, []string{"client", "order", "store", "team", "user"}, types)
	assert.Empty(t, relations)
}
