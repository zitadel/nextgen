package compiler_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/authz/compiler"
	"github.com/zitadel/nextgen/internal/authz/profile"
)

// sessionModel is the system catalog's session type (ADR 094 §2) with the
// types it reads.
const sessionModel = `model
  schema 1.1

type user

type team
  relations
    define member: [user]

type platform
  relations
    define operator: [user]

type project
  relations
    define team: [team]
    define platform: [platform]
    define admin: [user, team#member] or member from team or operator from platform
    define editor: [user, team#member] or admin
    define viewer: [user, team#member] or editor

type session
  relations
    define project: [project]
    define user: [user]
    define reader: user or admin from project
    define revoker: user or admin from project
`

func TestCompilerAcceptsTheImpliedTuplesets(t *testing.T) {
	t.Parallel()

	output, err := compiler.Compile(parse(t, sessionModel))
	require.NoError(t, err)

	assert.ElementsMatch(t, []compiler.QueryTerm{
		{Kind: compiler.TermComputedUserset, Source: relation("session", "user")},
		{Kind: compiler.TermTupleToUserset, Source: relation("project", "admin"), Tupleset: relation("session", "project")},
	}, plan(t, output, relation("session", "reader")).Terms)

	var fromUser []compiler.Implication
	for _, implication := range output.Catalog.Closure {
		if implication.Source == relation("session", "user") && implication.Depth > 0 {
			fromUser = append(fromUser, implication)
		}
	}
	assert.ElementsMatch(t, []compiler.Implication{
		{Source: relation("session", "user"), Implied: relation("session", "reader"), Depth: 1},
		{Source: relation("session", "user"), Implied: relation("session", "revoker"), Depth: 1},
	}, fromUser, "only the session's own user closes to its relations")
}

// TestCompilerRefusesAnUnknownImpliedTupleset makes a new implied tupleset a
// decision: one the resolver does not answer would never allow, or allow
// through a path nobody wrote.
func TestCompilerRefusesAnUnknownImpliedTupleset(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, dsl, objectType, relation string
	}{
		{
			name: "a session relation that is assignable",
			dsl: sessionModel + `    define owner: [user]
`,
			objectType: "session", relation: "owner",
		},
		{
			name: "another type hung off its project",
			dsl: `model
  schema 1.1

type user

type project
  relations
    define admin: [user]

type document
  relations
    define parent: [project]
    define viewer: admin from parent
`,
			objectType: "document", relation: "parent",
		},
		{
			name: "another type hung off the platform",
			dsl: `model
  schema 1.1

type user

type platform
  relations
    define operator: [user]

type team
  relations
    define deployment: [platform]
    define member: [user] or operator from deployment
`,
			objectType: "team", relation: "deployment",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := compiler.Compile(parse(t, tc.dsl))
			require.Error(t, err)
			var diagnostics profile.Diagnostics
			require.True(t, errors.As(err, &diagnostics))
			require.Len(t, diagnostics, 1)
			assert.Equal(t, profile.CodeUnknownImpliedTupleset, diagnostics[0].Code)
			assert.Equal(t, tc.objectType, diagnostics[0].Type)
			assert.Equal(t, tc.relation, diagnostics[0].Relation)
		})
	}
}
