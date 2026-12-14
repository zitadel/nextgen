package compiler

import (
	"fmt"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/authz"
	"github.com/zitadel/nextgen/internal/authz/profile"
	"github.com/zitadel/nextgen/internal/domain"
)

// impliedParentTypes are the types an object hangs off by a fact about the
// object itself, never by an assignment: the deployment's one platform, above
// every project, and the project every object below one lives in. No
// assignment names either as its principal, so a tupleset that references one
// holds no rows and only the resolver can answer it (ADR 094 §2).
var impliedParentTypes = []string{domain.AuthzObjectTypePlatform, "project"}

// rowObjectTypes are the types whose objects are rows of their own, never
// assignments: every relation of one that can be assigned is a fact about
// the row (ADR 094 §2). ValidateAssignment refuses every assignment naming one.
var rowObjectTypes = []string{domain.AuthzObjectTypeSession}

// impliedTuplesetDiagnostics refuses every relation that can hold no
// assignment and is not one the resolver answers
// (domain.AuthzImpliedTuplesets): a tupleset that hangs its object off an
// implied parent, and a directly assignable relation of a row type. Such a
// relation would never allow, or would allow through a path nobody wrote, so
// adding one is a decision for domain.AuthzImpliedTuplesets and the resolver,
// not something a model can do alone.
func impliedTuplesetDiagnostics(model authz.Model) profile.Diagnostics {
	var diagnostics profile.Diagnostics
	for _, objectType := range model.Types {
		for _, relation := range objectType.Relations {
			if !relationImplied(model, objectType.Name, relation) ||
				domain.AuthzImpliedTupleset(objectType.Name, relation.Name) {
				continue
			}
			diagnostics = append(diagnostics, profile.Diagnostic{
				Code:     profile.CodeUnknownImpliedTupleset,
				Type:     objectType.Name,
				Relation: relation.Name,
				Message:  fmt.Sprintf("can hold no assignment, and the resolver answers only %s", impliedTuplesetNames()),
			})
		}
	}
	return diagnostics
}

// relationImplied reports whether relation, on objectType, can hold no
// assignment: a directly assignable relation of a row type, or one that
// another relation reads as a tupleset and that references an implied parent.
func relationImplied(model authz.Model, objectType string, relation authz.Relation) bool {
	if !assignable(relation.Rewrite) {
		return false
	}
	if slices.Contains(rowObjectTypes, objectType) {
		return true
	}
	if !readAsTupleset(model, objectType, relation.Name) {
		return false
	}
	return slices.ContainsFunc(relation.DirectlyRelatedTypes, func(reference authz.RelationReference) bool {
		return slices.Contains(impliedParentTypes, reference.Type)
	})
}

// assignable reports whether rewrite admits direct assignment.
func assignable(rewrite authz.Rewrite) bool {
	switch rewrite.Kind {
	case authz.RewriteDirect:
		return true
	case authz.RewriteUnion:
		return slices.ContainsFunc(rewrite.Children, assignable)
	default:
		return false
	}
}

// readAsTupleset reports whether any relation of objectType reads name with
// "<relation> from <name>".
func readAsTupleset(model authz.Model, objectType, name string) bool {
	for _, candidate := range model.Types {
		if candidate.Name != objectType {
			continue
		}
		for _, relation := range candidate.Relations {
			if rewriteReadsTupleset(relation.Rewrite, name) {
				return true
			}
		}
	}
	return false
}

func rewriteReadsTupleset(rewrite authz.Rewrite, name string) bool {
	switch rewrite.Kind {
	case authz.RewriteTupleToUserset:
		return rewrite.Tupleset == name
	case authz.RewriteUnion, authz.RewriteIntersection, authz.RewriteDifference:
		return slices.ContainsFunc(rewrite.Children, func(child authz.Rewrite) bool {
			return rewriteReadsTupleset(child, name)
		})
	default:
		return false
	}
}

func impliedTuplesetNames() string {
	var names strings.Builder
	for i, tupleset := range domain.AuthzImpliedTuplesets {
		if i > 0 {
			names.WriteString(", ")
		}
		names.WriteString(tupleset.ObjectType + "#" + tupleset.Relation)
	}
	return names.String()
}
