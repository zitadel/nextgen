// Package appmodel is the app-group catalog of ADR 034 as a project's own
// authorization model (docs/design/api/on-ramp.md §5): an OpenFGA DSL 1.1
// model the project's login config carries, the profile it must fit, and
// the check that answers whether a subject holds a relation on an object.
//
// The model goes through the shared pipeline of ADR 032: the upstream
// parser ([openfga.ParseDSL]) and the profile validator ([profile.Validator]).
// This package adds what is specific to a customer's model: Zitadel's own
// types (user, team, client), the depth bound on tuple-to-userset, and the
// line and column of every refusal.
package appmodel

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/authz"
	"github.com/zitadel/nextgen/internal/authz/openfga"
	"github.com/zitadel/nextgen/internal/authz/profile"
)

// Zitadel's own types. A model that names them refers to the project's
// users, teams and clients; every other type is the customer's.
const (
	TypeUser   = "user"
	TypeTeam   = "team"
	TypeClient = "client"
	// RelationMember is the one relation of team: its members, which the
	// project's teams hold, not the model's relations.
	RelationMember = "member"
)

const (
	// MaxModelBytes caps the DSL a login config carries.
	MaxModelBytes = 64 << 10
	// MaxTypes caps the types of one model.
	MaxTypes = 64
	// MaxRelations caps the relations of one model, over all its types.
	MaxRelations = 512
	// MaxHops is how many tuple-to-userset steps one check may take.
	MaxHops = 4
)

// Refusal codes this package adds to the profile's ([profile.Code]).
const (
	// CodeSyntax: the upstream parser refused the DSL.
	CodeSyntax profile.Code = "syntax_error"
	// CodeTooLarge: the model is over one of the caps above.
	CodeTooLarge profile.Code = "too_large"
	// CodeReservedType: user, team or client declared other than Zitadel
	// answers them.
	CodeReservedType profile.Code = "reserved_type"
	// CodeUnsupportedUserset: a [type#relation] restriction other than
	// team#member.
	CodeUnsupportedUserset profile.Code = "unsupported_userset"
	// CodeTooDeep: a relation that takes more than [MaxHops]
	// tuple-to-userset steps to resolve.
	CodeTooDeep profile.Code = "too_deep"
)

// Refusal is one reason a model is refused, with where it is in the DSL.
// Line and Column count from 1; both are 0 when the refusal has no single
// place, such as a cap on the whole model.
type Refusal struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Type     string `json:"type,omitempty"`
	Relation string `json:"relation,omitempty"`
}

// Refusals is every reason one model is refused.
type Refusals []Refusal

func (r Refusals) Error() string {
	parts := make([]string, 0, len(r))
	for _, refusal := range r {
		where := ""
		if refusal.Line > 0 {
			where = fmt.Sprintf(" (line %d, column %d)", refusal.Line, refusal.Column)
		}
		parts = append(parts, fmt.Sprintf("%s: %s%s", refusal.Code, refusal.Message, where))
	}
	return "authorization model refused: " + strings.Join(parts, "; ")
}

// Model is a project's authorization model, checked against the profile.
type Model struct {
	source    string
	types     map[string]map[string]authz.Relation
	typeNames []string
}

// Source is the DSL the model was compiled from.
func (m *Model) Source() string { return m.source }

// Types are the model's type names, sorted.
func (m *Model) Types() []string { return slices.Clone(m.typeNames) }

// HasType reports whether the model declares objectType.
func (m *Model) HasType(objectType string) bool {
	_, ok := m.types[objectType]
	return ok
}

// Relation is the declaration of relation on objectType.
func (m *Model) Relation(objectType, relation string) (authz.Relation, bool) {
	relations, ok := m.types[objectType]
	if !ok {
		return authz.Relation{}, false
	}
	r, ok := relations[relation]
	return r, ok
}

// Relations are the relations of objectType, sorted.
func (m *Model) Relations(objectType string) []string {
	return slices.Sorted(maps.Keys(m.types[objectType]))
}

// Compile parses dsl with the upstream parser and checks it against the
// profile. A refused model is [Refusals], each with its line and column.
func Compile(dsl string) (*Model, error) {
	if len(dsl) > MaxModelBytes {
		return nil, Refusals{{Code: string(CodeTooLarge), Message: fmt.Sprintf("the model is %d bytes, at most %d", len(dsl), MaxModelBytes)}}
	}
	parsed, err := openfga.ParseDSL(dsl)
	if err != nil {
		return nil, syntaxRefusals(err)
	}
	loc := newLocator(dsl)
	var refusals Refusals
	add := func(d profile.Diagnostic) {
		line, column := loc.position(d)
		refusals = append(refusals, Refusal{
			Code: string(d.Code), Message: d.Message,
			Line: line, Column: column, Type: d.Type, Relation: d.Relation,
		})
	}

	relationCount := 0
	for _, t := range parsed.Types {
		relationCount += len(t.Relations)
	}
	if len(parsed.Types) > MaxTypes {
		add(profile.Diagnostic{Code: CodeTooLarge, Message: fmt.Sprintf("the model declares %d types, at most %d", len(parsed.Types), MaxTypes)})
	}
	if relationCount > MaxRelations {
		add(profile.Diagnostic{Code: CodeTooLarge, Message: fmt.Sprintf("the model declares %d relations, at most %d", relationCount, MaxRelations)})
	}

	// Any of the model's own types may be a tuple-to-userset edge; the depth
	// bound below keeps a check's steps predictable instead.
	names := make([]string, 0, len(parsed.Types))
	for _, t := range parsed.Types {
		names = append(names, t.Name)
	}
	if err := (profile.Validator{HierarchyTypes: names}).Validate(parsed); err != nil {
		diagnostics, ok := err.(profile.Diagnostics)
		if !ok {
			return nil, err
		}
		for _, d := range diagnostics {
			add(d)
		}
	}
	for _, d := range reservedTypeDiagnostics(parsed) {
		add(d)
	}
	for _, d := range usersetDiagnostics(parsed) {
		add(d)
	}
	model := newModel(dsl, parsed)
	if len(refusals) == 0 {
		// Depth is measured only on a model without cycles: the profile
		// refuses recursion, and a walk over a cycle would not end.
		for _, d := range model.depthDiagnostics() {
			add(d)
		}
	}
	if len(refusals) > 0 {
		return nil, refusals
	}
	return model, nil
}

func newModel(source string, parsed authz.Model) *Model {
	m := &Model{source: source, types: make(map[string]map[string]authz.Relation, len(parsed.Types))}
	for _, t := range parsed.Types {
		relations := make(map[string]authz.Relation, len(t.Relations))
		for _, r := range t.Relations {
			relations[r.Name] = r
		}
		m.types[t.Name] = relations
		m.typeNames = append(m.typeNames, t.Name)
	}
	slices.Sort(m.typeNames)
	return m
}

// reservedTypeDiagnostics refuses user and client with relations of their
// own, and team with anything but `define member: [user]`: Zitadel answers
// these types from the project's users, clients and teams.
func reservedTypeDiagnostics(model authz.Model) profile.Diagnostics {
	var out profile.Diagnostics
	for _, t := range model.Types {
		switch t.Name {
		case TypeUser, TypeClient:
			for _, r := range t.Relations {
				out = append(out, profile.Diagnostic{
					Code: CodeReservedType, Type: t.Name, Relation: r.Name,
					Message: fmt.Sprintf("%s is Zitadel's type and holds no relations of its own: declare it as `type %s`", t.Name, t.Name),
				})
			}
		case TypeTeam:
			for _, r := range t.Relations {
				direct := r.Rewrite.Kind == authz.RewriteDirect &&
					len(r.DirectlyRelatedTypes) == 1 &&
					r.DirectlyRelatedTypes[0] == authz.RelationReference{Type: TypeUser}
				if r.Name == RelationMember && direct {
					continue
				}
				out = append(out, profile.Diagnostic{
					Code: CodeReservedType, Type: t.Name, Relation: r.Name,
					Message: "team is Zitadel's type: declare it as `type team` with `define member: [user]`; its members are the project's team members",
				})
			}
		}
	}
	return out
}

// usersetDiagnostics refuses every [type#relation] restriction but
// team#member, the one userset Zitadel answers.
func usersetDiagnostics(model authz.Model) profile.Diagnostics {
	var out profile.Diagnostics
	for _, t := range model.Types {
		for _, r := range t.Relations {
			for _, ref := range r.DirectlyRelatedTypes {
				if ref.Relation == "" || (ref.Type == TypeTeam && ref.Relation == RelationMember) {
					continue
				}
				out = append(out, profile.Diagnostic{
					Code: CodeUnsupportedUserset, Type: t.Name, Relation: r.Name,
					Message: fmt.Sprintf("userset %s#%s is not supported: the one userset is team#member", ref.Type, ref.Relation),
				})
			}
		}
	}
	return out
}

// depthDiagnostics refuses a relation that takes more than [MaxHops]
// tuple-to-userset steps to resolve.
func (m *Model) depthDiagnostics() profile.Diagnostics {
	memo := map[[2]string]int{}
	var out profile.Diagnostics
	for _, typeName := range m.typeNames {
		for _, relation := range m.Relations(typeName) {
			if hops := m.hops(typeName, relation, memo); hops > MaxHops {
				out = append(out, profile.Diagnostic{
					Code: CodeTooDeep, Type: typeName, Relation: relation,
					Message: fmt.Sprintf("resolving it takes %d tuple-to-userset steps, at most %d", hops, MaxHops),
				})
			}
		}
	}
	return out
}

func (m *Model) hops(objectType, relation string, memo map[[2]string]int) int {
	key := [2]string{objectType, relation}
	if hops, ok := memo[key]; ok {
		return hops
	}
	memo[key] = 0
	r, ok := m.Relation(objectType, relation)
	if !ok {
		return 0
	}
	hops := m.rewriteHops(objectType, r.Rewrite, memo)
	memo[key] = hops
	return hops
}

func (m *Model) rewriteHops(objectType string, rewrite authz.Rewrite, memo map[[2]string]int) int {
	switch rewrite.Kind {
	case authz.RewriteComputedUserset:
		return m.hops(objectType, rewrite.Relation, memo)
	case authz.RewriteTupleToUserset:
		tupleset, _ := m.Relation(objectType, rewrite.Tupleset)
		most := 0
		for _, ref := range tupleset.DirectlyRelatedTypes {
			most = max(most, m.hops(ref.Type, rewrite.Relation, memo))
		}
		return 1 + most
	case authz.RewriteUnion:
		most := 0
		for _, child := range rewrite.Children {
			most = max(most, m.rewriteHops(objectType, child, memo))
		}
		return most
	default:
		return 0
	}
}

// Assignable reports whether a relation can be written: objectType declares
// relation with a direct leaf that admits subjects of subjectType (and
// subjectRelation, for team#member).
func (m *Model) Assignable(objectType, relation, subjectType, subjectRelation string) bool {
	r, ok := m.Relation(objectType, relation)
	if !ok || !hasDirect(r.Rewrite) {
		return false
	}
	return slices.ContainsFunc(r.DirectlyRelatedTypes, func(ref authz.RelationReference) bool {
		return ref.Type == subjectType && ref.Relation == subjectRelation && !ref.Wildcard
	})
}

func hasDirect(rewrite authz.Rewrite) bool {
	switch rewrite.Kind {
	case authz.RewriteDirect:
		return true
	case authz.RewriteUnion:
		return slices.ContainsFunc(rewrite.Children, hasDirect)
	default:
		return false
	}
}

// Removed is what next drops of m: the types it no longer declares, and the
// relations it no longer declares on a type it keeps. A nil next drops
// everything.
func (m *Model) Removed(next *Model) (types []string, relations [][2]string) {
	if m == nil {
		return nil, nil
	}
	for _, typeName := range m.typeNames {
		if next == nil || !next.HasType(typeName) {
			types = append(types, typeName)
			continue
		}
		for _, relation := range m.Relations(typeName) {
			if _, ok := next.Relation(typeName, relation); !ok {
				relations = append(relations, [2]string{typeName, relation})
			}
		}
	}
	return types, relations
}

// syntaxPosition reads the upstream parser's "syntax error at line=L,
// column=C: msg", whose line counts from 0 and column from 0.
var syntaxPosition = regexp.MustCompile(`syntax error at line=(\d+), column=(\d+): (.*)`)

func syntaxRefusals(err error) Refusals {
	var refusals Refusals
	for _, match := range syntaxPosition.FindAllStringSubmatch(err.Error(), -1) {
		var line, column int
		_, _ = fmt.Sscan(match[1], &line)
		_, _ = fmt.Sscan(match[2], &column)
		refusals = append(refusals, Refusal{
			Code: string(CodeSyntax), Message: strings.TrimSpace(match[3]),
			Line: line + 1, Column: column + 1,
		})
	}
	if len(refusals) == 0 {
		message := strings.TrimPrefix(err.Error(), "parse OpenFGA DSL: ")
		refusals = Refusals{{Code: string(CodeSyntax), Message: strings.TrimSpace(message)}}
	}
	return refusals
}
