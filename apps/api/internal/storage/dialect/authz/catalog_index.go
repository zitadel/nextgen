package authz

import (
	"slices"

	"github.com/zitadel/nextgen/internal/domain"
)

// CatalogIndex holds what a check asks of one catalog's relation closure and
// expression edges. A catalog version is written once (the system catalog
// changes only by migration, before the process that serves it starts), so
// a process may keep it for good.
//
// With it a check names the granting relations and the tuple-to-userset
// edges itself instead of joining authz_relation_closure and
// authz_expression_edges. The answer is the same; the statement
// is smaller, and on CockroachDB planning it was most of the check's time
// (48 of 59 ms in the home region).
type CatalogIndex struct {
	ID       string
	granting map[relationKey][]relationKey
	ttu      map[relationKey][]ttuEdge
	// operator holds, per checked relation, the platform project
	// assignments that confer it through the platform operator path (ADR
	// 075 §3): what writePlatformOperatorExists joins three catalog tables
	// for.
	operator map[relationKey][]relationKey
}

type relationKey struct{ objectType, relation string }

// ttuEdge is a tuple_to_userset edge as a check reads it: a tupleset
// assignment (tupleset relation on the checked object type, held by a
// principal of the source object type) borrows the source relation.
type ttuEdge struct{ source, tupleset relationKey }

// NewCatalogIndex indexes catalog.
func NewCatalogIndex(catalog *domain.AuthzCatalog) *CatalogIndex {
	idx := &CatalogIndex{
		ID:       catalog.ID,
		granting: map[relationKey][]relationKey{},
		ttu:      map[relationKey][]ttuEdge{},
		operator: map[relationKey][]relationKey{},
	}
	closes := map[relationKey]map[relationKey]bool{}
	for _, c := range catalog.Closure {
		from := relationKey{c.FromObjectType, c.FromRelation}
		to := relationKey{c.ToObjectType, c.ToRelation}
		idx.granting[to] = append(idx.granting[to], from)
		if closes[from] == nil {
			closes[from] = map[relationKey]bool{}
		}
		closes[from][to] = true
	}
	// writeFullTTUExists joins a tuple_to_userset edge on the checked object
	// type through the closure from the edge's own relation.
	for _, e := range catalog.Edges {
		if e.Kind != "tuple_to_userset" || e.SourceObjectType == nil || e.SourceRelation == nil ||
			e.TuplesetObjectType == nil || e.TuplesetRelation == nil {
			continue
		}
		edge := ttuEdge{
			source:   relationKey{*e.SourceObjectType, *e.SourceRelation},
			tupleset: relationKey{*e.TuplesetObjectType, *e.TuplesetRelation},
		}
		for to := range closes[relationKey{e.ObjectType, e.Relation}] {
			if to.objectType == e.ObjectType && !slices.Contains(idx.ttu[to], edge) {
				idx.ttu[to] = append(idx.ttu[to], edge)
			}
		}
	}
	// writePlatformOperatorExists: a tuple_to_userset edge whose tupleset is
	// its own type's platform relation and whose source is the platform
	// object; the checked relation is reached through the closure from the
	// edge's relation, the assignment through the closure to its source.
	for _, e := range catalog.Edges {
		if e.Kind != "tuple_to_userset" || e.SourceObjectType == nil || e.SourceRelation == nil ||
			e.TuplesetObjectType == nil || e.TuplesetRelation == nil ||
			*e.TuplesetObjectType != e.ObjectType || *e.TuplesetRelation != domain.AuthzTuplesetPlatform ||
			*e.SourceObjectType != domain.AuthzObjectTypePlatform {
			continue
		}
		granting := idx.granting[relationKey{*e.SourceObjectType, *e.SourceRelation}]
		for to := range closes[relationKey{e.ObjectType, e.Relation}] {
			for _, g := range granting {
				if !slices.Contains(idx.operator[to], g) {
					idx.operator[to] = append(idx.operator[to], g)
				}
			}
		}
	}
	return idx
}

// appliesTo reports whether idx describes catalogID.
func (idx *CatalogIndex) appliesTo(catalogID string) bool {
	return idx != nil && idx.ID != "" && idx.ID == catalogID
}

// applies reports whether idx describes the catalog params check.
func (idx *CatalogIndex) applies(params domain.AuthzCheckParams) bool {
	return idx.appliesTo(params.CatalogID)
}

func (idx *CatalogIndex) grantingRelations(objectType, relation string) []relationKey {
	return idx.granting[relationKey{objectType, relation}]
}

func (idx *CatalogIndex) ttuEdges(objectType, relation string) []ttuEdge {
	return idx.ttu[relationKey{objectType, relation}]
}

func (idx *CatalogIndex) operatorRelations(objectType, relation string) []relationKey {
	return idx.operator[relationKey{objectType, relation}]
}
