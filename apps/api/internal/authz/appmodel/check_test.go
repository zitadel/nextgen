package appmodel_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/authz/appmodel"
)

// memoryStore holds relations in memory, with team members beside them.
type memoryStore struct {
	relations []appmodel.Relation
	members   map[string][]string // team id -> user ids
	reads     int
}

func (s *memoryStore) HasRelation(_ context.Context, _ string, object appmodel.Ref, relation string, subject appmodel.Subject) (bool, error) {
	s.reads++
	return slices.Contains(s.relations, appmodel.Relation{Object: object, Relation: relation, Subject: subject}), nil
}

func (s *memoryStore) HasTeamRelation(_ context.Context, _ string, object appmodel.Ref, relation, userID string) (bool, error) {
	s.reads++
	for _, r := range s.relations {
		if r.Object == object && r.Relation == relation && r.Subject.Type == "team" && r.Subject.Relation == "member" &&
			slices.Contains(s.members[r.Subject.ID], userID) {
			return true, nil
		}
	}
	return false, nil
}

func (s *memoryStore) IsTeamMember(_ context.Context, _ string, teamID, userID string) (bool, error) {
	s.reads++
	return slices.Contains(s.members[teamID], userID), nil
}

func (s *memoryStore) Related(_ context.Context, _ string, object appmodel.Ref, relation, targetType string, limit int) ([]string, error) {
	s.reads++
	var ids []string
	for _, r := range s.relations {
		if r.Object == object && r.Relation == relation && r.Subject.Type == targetType && r.Subject.Relation == "" {
			ids = append(ids, r.Subject.ID)
		}
	}
	if len(ids) > limit {
		ids = ids[:limit]
	}
	return ids, nil
}

func rel(t *testing.T, object, relation, subject string) appmodel.Relation {
	t.Helper()
	r, err := appmodel.ParseRelation(object, relation, subject)
	require.NoError(t, err)
	return r
}

func TestCheck(t *testing.T) {
	t.Parallel()

	model, err := appmodel.Compile(shopModel)
	require.NoError(t, err)
	store := &memoryStore{
		relations: []appmodel.Relation{
			rel(t, "order:ord_42", "store", "store:s1"),
			rel(t, "order:ord_43", "store", "store:s2"),
			rel(t, "store:s1", "manager", "user:user_alice"),
			rel(t, "store:s2", "manager", "team:team_ops#member"),
			rel(t, "store:s1", "refunder", "client:client_agent"),
		},
		members: map[string][]string{"team_ops": {"user_bob"}},
	}
	checker := appmodel.Checker{Model: model, Store: store, ProjectID: "proj_shop"}

	tests := []struct {
		name     string
		subject  string
		relation string
		object   string
		want     bool
	}{
		{"direct", "user:user_alice", "manager", "store:s1", true},
		{"direct, another object", "user:user_alice", "manager", "store:s2", false},
		{"computed userset", "user:user_alice", "refunder", "store:s1", true},
		{"tuple to userset", "user:user_alice", "can_refund", "order:ord_42", true},
		{"tuple to userset, another store", "user:user_alice", "can_refund", "order:ord_43", false},
		{"via team", "user:user_bob", "manager", "store:s2", true},
		{"via team and tuple to userset", "user:user_bob", "can_refund", "order:ord_43", true},
		{"not a member", "user:user_carol", "can_refund", "order:ord_43", false},
		{"a client on its own", "client:client_agent", "can_refund", "order:ord_42", true},
		{"a client with no relation", "client:client_other", "can_refund", "order:ord_42", false},
		{"team member through the team type", "user:user_bob", "member", "team:team_ops", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			subject, err := appmodel.ParseSubject(test.subject)
			require.NoError(t, err)
			object, err := appmodel.ParseRef(test.object)
			require.NoError(t, err)
			require.NoError(t, model.CheckQuestion(subject, test.relation, object))
			got, err := checker.Check(context.Background(), subject, test.relation, object)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestCheckWrite(t *testing.T) {
	t.Parallel()

	model, err := appmodel.Compile(shopModel)
	require.NoError(t, err)

	require.NoError(t, model.CheckWrite(rel(t, "store:s1", "manager", "team:team_ops#member")))
	require.NoError(t, model.CheckWrite(rel(t, "order:o1", "store", "store:s1")))
	require.NoError(t, model.CheckWrite(rel(t, "store:s1", "refunder", "client:https://agent.example/client.json")))

	for name, r := range map[string]appmodel.Relation{
		"computed only":       rel(t, "order:o1", "can_refund", "user:user_a"),
		"subject type denied": rel(t, "store:s1", "manager", "client:c1"),
		"unknown type":        rel(t, "invoice:i1", "viewer", "user:user_a"),
		"unknown relation":    rel(t, "store:s1", "owner", "user:user_a"),
		"team member":         rel(t, "team:team_ops", "member", "user:user_a"),
	} {
		assert.Error(t, model.CheckWrite(r), name)
	}
}

func TestParseRelationRefuses(t *testing.T) {
	t.Parallel()

	for _, test := range [][3]string{
		{"store", "manager", "user:user_a"},
		{"store:s 1", "manager", "user:user_a"},
		{"store:s1", "manager", "user:alice"},
		{"store:s1", "manager", "team:ops#member"},
		{"store:s1", "manager", "team:team_ops#admin"},
		{"store:s1", "manager", "store:s2#manager"},
		{"store:s1", "man ager", "user:user_a"},
	} {
		_, err := appmodel.ParseRelation(test[0], test[1], test[2])
		assert.Error(t, err, "%v", test)
	}
}

func TestCheckQuestionRefusesAUsersetSubject(t *testing.T) {
	t.Parallel()

	model, err := appmodel.Compile(shopModel)
	require.NoError(t, err)
	subject, err := appmodel.ParseSubject("team:team_ops#member")
	require.NoError(t, err)
	assert.Error(t, model.CheckQuestion(subject, "manager", appmodel.Ref{Type: "store", ID: "s1"}))
	user := appmodel.Subject{Type: "user", ID: "user_a"}
	assert.Error(t, model.CheckQuestion(user, "owner", appmodel.Ref{Type: "store", ID: "s1"}))
	assert.Error(t, model.CheckQuestion(user, "manager", appmodel.Ref{Type: "invoice", ID: "i1"}))
}

// After an undo the live model can be narrower than the one the relations
// were written under. A stored relation the model no longer allows is
// ignored: it never allows, and it is no error.
func TestCheckIgnoresRelationsTheModelNoLongerAllows(t *testing.T) {
	t.Parallel()

	const narrower = `model
  schema 1.1

type user

type client

type team
  relations
    define member: [user]

type warehouse

type store
  relations
    define manager: [user]
    define refunder: [user] or manager

type order
  relations
    define store: [store]
    define can_refund: refunder from store
`
	model, err := appmodel.Compile(narrower)
	require.NoError(t, err)
	store := &memoryStore{
		relations: []appmodel.Relation{
			// Written under shopModel, which allowed team#member managers
			// and client refunders.
			rel(t, "order:ord_42", "store", "store:s1"),
			rel(t, "store:s1", "manager", "team:team_ops#member"),
			rel(t, "store:s1", "refunder", "client:client_agent"),
			// A relation of a type the model never related.
			rel(t, "order:ord_42", "store", "warehouse:w1"),
			rel(t, "store:s1", "manager", "user:user_alice"),
		},
		members: map[string][]string{"team_ops": {"user_bob"}},
	}
	checker := appmodel.Checker{Model: model, Store: store, ProjectID: "proj_shop"}

	for _, tc := range []struct {
		subject, relation, object string
		want                      bool
	}{
		{"user:user_bob", "manager", "store:s1", false},
		{"user:user_bob", "can_refund", "order:ord_42", false},
		{"client:client_agent", "refunder", "store:s1", false},
		{"client:client_agent", "can_refund", "order:ord_42", false},
		// What the narrower model still allows keeps allowing.
		{"user:user_alice", "can_refund", "order:ord_42", true},
	} {
		subject, err := appmodel.ParseSubject(tc.subject)
		require.NoError(t, err)
		object, err := appmodel.ParseRef(tc.object)
		require.NoError(t, err)
		allowed, err := checker.Check(context.Background(), subject, tc.relation, object)
		require.NoError(t, err, "%s %s %s", tc.subject, tc.relation, tc.object)
		assert.Equal(t, tc.want, allowed, "%s %s %s", tc.subject, tc.relation, tc.object)
	}
}
