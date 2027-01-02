// Package permission answers "can this caller do this" for roles, scopes and
// actions on objects.
package permission

import (
	"context"

	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/deciders"
	"go.zitadel.com/auth/internal/fail"
)

// ZitadelSubject is what is asked for: Role, Scope or Action.
type ZitadelSubject interface{ subject() }

// Role asks for a role.
type Role identifier.ZitadelRole

// Scope asks for a scope of the token.
type Scope identifier.ZitadelScope

// ZitadelAction asks for an action on an object, and needs a decider.
type ZitadelAction string

// Action names one action, such as read.
func Action(name string) ZitadelAction { return ZitadelAction(name) }

func (Role) subject()          {}
func (Scope) subject()         {}
func (ZitadelAction) subject() {}

// ZitadelObjectRef names one object.
type ZitadelObjectRef struct {
	Type string
	ID   string
}

// ZitadelQuestion is one question.
type ZitadelQuestion struct {
	Principal dialect.ZitadelPrincipal
	Subject   ZitadelSubject
	// Team limits a role. Empty means the active team of the principal.
	Team   identifier.ZitadelTeamID
	Object *ZitadelObjectRef
}

// ZitadelAnswer is one answer. The zero value denies.
type ZitadelAnswer struct {
	Allowed bool
}

// ZitadelDecider answers questions, one answer for each in the same order.
// A decider can also have a method `Answers() []string` that names the kinds of
// subject that it answers: "role", "scope" or "action". For a kind that it names,
// the built-in decider is not asked. Without the method it answers actions.
type ZitadelDecider interface {
	Decide(ctx context.Context, questions []ZitadelQuestion) ([]ZitadelAnswer, error)
}

// ZitadelQuestionOption changes a question.
type ZitadelQuestionOption func(*ZitadelQuestion)

// WithTeam asks in a team.
func WithTeam(team identifier.ZitadelTeamID) ZitadelQuestionOption {
	return func(q *ZitadelQuestion) { q.Team = team }
}

// WithObject asks about an object.
func WithObject(object ZitadelObjectRef) ZitadelQuestionOption {
	return func(q *ZitadelQuestion) { q.Object = &object }
}

// ZitadelRoleDecider answers role questions from the token.
type ZitadelRoleDecider struct{}

// Decide denies everything that is not a role question without an object.
func (ZitadelRoleDecider) Decide(_ context.Context, questions []ZitadelQuestion) ([]ZitadelAnswer, error) {
	answers := make([]ZitadelAnswer, len(questions))
	for i, q := range questions {
		role, ok := q.Subject.(Role)
		if !ok || q.Object != nil {
			return answers, fail.ConfigInvalid("decider")
		}
		team := q.Team
		if team == "" {
			team = q.Principal.Team()
		}
		answers[i].Allowed = !q.Principal.IsZero() && team != "" && q.Principal.HasRole(identifier.ZitadelRole(role), team)
	}
	return answers, nil
}

// ZitadelScopeDecider answers scope questions from the token.
type ZitadelScopeDecider struct{}

// Decide denies everything that is not a scope question without an object.
func (ZitadelScopeDecider) Decide(_ context.Context, questions []ZitadelQuestion) ([]ZitadelAnswer, error) {
	answers := make([]ZitadelAnswer, len(questions))
	for i, q := range questions {
		scope, ok := q.Subject.(Scope)
		if !ok || q.Object != nil {
			return answers, fail.ConfigInvalid("decider")
		}
		answers[i].Allowed = !q.Principal.IsZero() && q.Principal.HasScope(identifier.ZitadelScope(scope))
	}
	return answers, nil
}

// Decide answers roles and scopes without an object from the token, and sends
// every other question to own. Without own such a question fails and is denied.
func Decide(ctx context.Context, own ZitadelDecider, questions []ZitadelQuestion) ([]ZitadelAnswer, error) {
	answers := make([]ZitadelAnswer, len(questions))
	var rest []ZitadelQuestion
	var at []int
	for i, q := range questions {
		var builtIn ZitadelDecider
		if !named(q.Subject) {
			return make([]ZitadelAnswer, len(questions)), fail.ConfigInvalid("subject")
		}
		if _, action := q.Subject.(ZitadelAction); !action && q.Object != nil {
			return make([]ZitadelAnswer, len(questions)), fail.ConfigInvalid("decider")
		}
		if own != nil && deciders.Answers(own, kind(q.Subject)) {
			rest, at = append(rest, q), append(at, i)
			continue
		}
		if q.Object == nil {
			switch q.Subject.(type) {
			case Role:
				builtIn = ZitadelRoleDecider{}
			case Scope:
				builtIn = ZitadelScopeDecider{}
			}
		}
		if builtIn == nil {
			rest, at = append(rest, q), append(at, i)
			continue
		}
		one, err := builtIn.Decide(ctx, questions[i:i+1])
		if err != nil {
			return make([]ZitadelAnswer, len(questions)), err
		}
		answers[i] = one[0]
	}
	if len(rest) == 0 {
		return answers, nil
	}
	if own == nil {
		return make([]ZitadelAnswer, len(questions)), fail.ConfigInvalid("decider")
	}
	decided, err := own.Decide(ctx, rest)
	if err != nil || len(decided) != len(rest) {
		if err == nil {
			err = failure.New(failure.CodeServerRefused)
		}
		return make([]ZitadelAnswer, len(questions)), err
	}
	for i, answer := range decided {
		answers[at[i]] = answer
	}
	return answers, nil
}

// named reports whether a subject has a name. An empty role, scope or action
// never reaches a decider, so that it can never pass.
func named(subject ZitadelSubject) bool {
	switch s := subject.(type) {
	case Role:
		return s != ""
	case Scope:
		return s != ""
	case ZitadelAction:
		return s != ""
	}
	return false
}

// kind is the name of a kind of subject, as a decider lists it.
func kind(subject ZitadelSubject) string {
	switch subject.(type) {
	case Role:
		return "role"
	case Scope:
		return "scope"
	}
	return "action"
}
