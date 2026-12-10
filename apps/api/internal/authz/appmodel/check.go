package appmodel

import (
	"context"
	"errors"
	"fmt"

	"github.com/zitadel/nextgen/internal/authz"
)

// Store reads a project's stored relations for [Checker].
type Store interface {
	// HasRelation reports whether exactly object#relation@subject is stored.
	HasRelation(ctx context.Context, projectID string, object Ref, relation string, subject Subject) (bool, error)
	// HasTeamRelation reports whether object#relation@team:T#member is
	// stored for a team T the user is an active member of.
	HasTeamRelation(ctx context.Context, projectID string, object Ref, relation, userID string) (bool, error)
	// IsTeamMember reports whether the user is an active member of the team.
	IsTeamMember(ctx context.Context, projectID, teamID, userID string) (bool, error)
	// Related lists the ids of the objects of targetType that
	// object#relation names, at most limit of them.
	Related(ctx context.Context, projectID string, object Ref, relation, targetType string, limit int) ([]string, error)
}

// MaxRelatedPerStep caps the objects one tuple-to-userset step follows.
const MaxRelatedPerStep = 100

// MaxReadsPerCheck caps the store reads one check makes.
const MaxReadsPerCheck = 256

// ErrTooComplex is returned when a check would read more than
// [MaxReadsPerCheck] times.
var ErrTooComplex = errors.New("authorization check is too complex: it reads more than 256 times")

// Checker answers checks of one project against its model.
type Checker struct {
	Model     *Model
	Store     Store
	ProjectID string
}

// Check reports whether subject holds relation on object. The subject is a
// user or a client; the relation and the object's type are the model's,
// which [CheckInput] verifies.
func (c Checker) Check(ctx context.Context, subject Subject, relation string, object Ref) (bool, error) {
	run := &checkRun{Checker: c, ctx: ctx, subject: subject, memo: map[checkKey]bool{}}
	return run.check(relation, object, 0)
}

type checkKey struct {
	relation string
	object   Ref
}

type checkRun struct {
	Checker
	ctx     context.Context
	subject Subject
	memo    map[checkKey]bool
	reads   int
}

func (r *checkRun) read() error {
	r.reads++
	if r.reads > MaxReadsPerCheck {
		return ErrTooComplex
	}
	return nil
}

func (r *checkRun) check(relation string, object Ref, hops int) (bool, error) {
	key := checkKey{relation: relation, object: object}
	if allowed, ok := r.memo[key]; ok {
		return allowed, nil
	}
	// Nothing reached through a cycle allows: the profile refuses cycles,
	// and this keeps a model compiled before that rule from looping.
	r.memo[key] = false
	allowed, err := r.resolve(relation, object, hops)
	if err != nil {
		return false, err
	}
	r.memo[key] = allowed
	return allowed, nil
}

func (r *checkRun) resolve(relation string, object Ref, hops int) (bool, error) {
	if hops > MaxHops {
		return false, nil
	}
	// A team's members are the project's team members.
	if object.Type == TypeTeam && relation == RelationMember {
		if r.subject.Type != TypeUser {
			return false, nil
		}
		if err := r.read(); err != nil {
			return false, err
		}
		return r.Store.IsTeamMember(r.ctx, r.ProjectID, object.ID, r.subject.ID)
	}
	declared, ok := r.Model.Relation(object.Type, relation)
	if !ok {
		return false, nil
	}
	return r.rewrite(declared, declared.Rewrite, object, hops)
}

func (r *checkRun) rewrite(declared authz.Relation, rewrite authz.Rewrite, object Ref, hops int) (bool, error) {
	switch rewrite.Kind {
	case authz.RewriteDirect:
		return r.direct(declared, object)
	case authz.RewriteComputedUserset:
		return r.check(rewrite.Relation, object, hops)
	case authz.RewriteTupleToUserset:
		tupleset, ok := r.Model.Relation(object.Type, rewrite.Tupleset)
		if !ok {
			return false, nil
		}
		for _, ref := range tupleset.DirectlyRelatedTypes {
			if ref.Relation != "" || ref.Wildcard {
				continue
			}
			if err := r.read(); err != nil {
				return false, err
			}
			ids, err := r.Store.Related(r.ctx, r.ProjectID, object, rewrite.Tupleset, ref.Type, MaxRelatedPerStep)
			if err != nil {
				return false, err
			}
			for _, id := range ids {
				allowed, err := r.check(rewrite.Relation, Ref{Type: ref.Type, ID: id}, hops+1)
				if err != nil || allowed {
					return allowed, err
				}
			}
		}
		return false, nil
	case authz.RewriteUnion:
		for _, child := range rewrite.Children {
			allowed, err := r.rewrite(declared, child, object, hops)
			if err != nil || allowed {
				return allowed, err
			}
		}
		return false, nil
	default:
		// The profile refuses everything else.
		return false, fmt.Errorf("authorization check: unsupported rewrite %d on %s#%s", rewrite.Kind, object.Type, declared.Name)
	}
}

// direct answers the relation's direct leaf: the subject itself, or a team
// it is a member of, written on the object.
func (r *checkRun) direct(declared authz.Relation, object Ref) (bool, error) {
	for _, ref := range declared.DirectlyRelatedTypes {
		switch {
		case ref.Wildcard:
			continue
		case ref.Relation == "" && ref.Type == r.subject.Type:
			if err := r.read(); err != nil {
				return false, err
			}
			allowed, err := r.Store.HasRelation(r.ctx, r.ProjectID, object, declared.Name, Subject{Type: r.subject.Type, ID: r.subject.ID})
			if err != nil || allowed {
				return allowed, err
			}
		case ref.Type == TypeTeam && ref.Relation == RelationMember && r.subject.Type == TypeUser:
			if err := r.read(); err != nil {
				return false, err
			}
			allowed, err := r.Store.HasTeamRelation(r.ctx, r.ProjectID, object, declared.Name, r.subject.ID)
			if err != nil || allowed {
				return allowed, err
			}
		}
	}
	return false, nil
}
