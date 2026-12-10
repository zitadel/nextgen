package appmodel

import (
	"fmt"
	"regexp"
	"strings"
)

// Ref is an object: a type and an id, written `type:id`.
type Ref struct {
	Type string
	ID   string
}

func (r Ref) String() string { return r.Type + ":" + r.ID }

// Subject is who holds a relation: a user, a client, a customer object, or
// the members of a team (`team:<id>#member`).
type Subject struct {
	Type     string
	ID       string
	Relation string
}

func (s Subject) String() string {
	if s.Relation != "" {
		return s.Type + ":" + s.ID + "#" + s.Relation
	}
	return s.Type + ":" + s.ID
}

// Relation is one stored fact: subject holds relation on object.
type Relation struct {
	Object   Ref
	Relation string
	Subject  Subject
}

var (
	// customerID is the id of an object of the customer's own types.
	customerID   = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,255}$`)
	typeName     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,253}$`)
	relationName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,49}$`)
	// zitadelID is a user or team id: its prefix, then letters, digits, _ or -.
	zitadelID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,255}$`)
)

// MaxClientIDLength caps a client id in a relation: a client id can be a
// URL (a client ID metadata document), longer than a customer id.
const MaxClientIDLength = 512

// ParseRef reads `type:id`. The id of a user starts with user_, of a team
// with team_; a client's is its client_id; a customer object's is 1 to 255
// of letters, digits, _ . : or -.
func ParseRef(text string) (Ref, error) {
	objectType, id, ok := strings.Cut(text, ":")
	if !ok || objectType == "" || id == "" {
		return Ref{}, fmt.Errorf("%q must be type:id", text)
	}
	if !typeName.MatchString(objectType) {
		return Ref{}, fmt.Errorf("%q: %q is not a type name", text, objectType)
	}
	ref := Ref{Type: objectType, ID: id}
	switch objectType {
	case TypeUser:
		if !strings.HasPrefix(id, "user_") || !zitadelID.MatchString(id) {
			return Ref{}, fmt.Errorf("%q: a user's id starts with user_", text)
		}
	case TypeTeam:
		if !strings.HasPrefix(id, "team_") || !zitadelID.MatchString(id) {
			return Ref{}, fmt.Errorf("%q: a team's id starts with team_", text)
		}
	case TypeClient:
		if len(id) > MaxClientIDLength || strings.ContainsAny(id, " \t\r\n#") {
			return Ref{}, fmt.Errorf("%q: a client's id is its client_id, at most %d bytes, without spaces or #", text, MaxClientIDLength)
		}
	default:
		if !customerID.MatchString(id) {
			return Ref{}, fmt.Errorf("%q: an id is 1 to 255 letters, digits, _ . : or -", text)
		}
	}
	return ref, nil
}

// ParseSubject reads `type:id` or `team:<id>#member`.
func ParseSubject(text string) (Subject, error) {
	base, relation, hasRelation := strings.Cut(text, "#")
	// A client id may hold no #, so the cut is the userset's.
	ref, err := ParseRef(base)
	if err != nil {
		return Subject{}, err
	}
	subject := Subject{Type: ref.Type, ID: ref.ID}
	if hasRelation {
		if ref.Type != TypeTeam || relation != RelationMember {
			return Subject{}, fmt.Errorf("%q: the one userset is team:<id>#member", text)
		}
		subject.Relation = relation
	}
	return subject, nil
}

// ParseRelation reads one relation as the API sends it.
func ParseRelation(object, relation, subject string) (Relation, error) {
	ref, err := ParseRef(object)
	if err != nil {
		return Relation{}, fmt.Errorf("object %w", err)
	}
	if !relationName.MatchString(relation) {
		return Relation{}, fmt.Errorf("relation %q is not a relation name", relation)
	}
	s, err := ParseSubject(subject)
	if err != nil {
		return Relation{}, fmt.Errorf("subject %w", err)
	}
	return Relation{Object: ref, Relation: relation, Subject: s}, nil
}

// CheckWrite verifies that the model allows r to be written: the object's
// type declares the relation, and the relation admits the subject's type
// directly. A team's members are not written: they are the team's.
func (m *Model) CheckWrite(r Relation) error {
	if r.Object.Type == TypeTeam && r.Relation == RelationMember {
		return fmt.Errorf("team members are the project's team members: add the user to the team instead")
	}
	if !m.HasType(r.Object.Type) {
		return fmt.Errorf("the model declares no type %q", r.Object.Type)
	}
	if _, ok := m.Relation(r.Object.Type, r.Relation); !ok {
		return fmt.Errorf("type %q declares no relation %q", r.Object.Type, r.Relation)
	}
	if !m.HasType(r.Subject.Type) {
		return fmt.Errorf("the model declares no type %q", r.Subject.Type)
	}
	if !m.Assignable(r.Object.Type, r.Relation, r.Subject.Type, r.Subject.Relation) {
		subject := r.Subject.Type
		if r.Subject.Relation != "" {
			subject += "#" + r.Subject.Relation
		}
		return fmt.Errorf("%s#%s does not admit %s directly", r.Object.Type, r.Relation, subject)
	}
	return nil
}

// CheckQuestion verifies a check against the model: the subject is a user
// or a client, and the object's type declares the relation.
func (m *Model) CheckQuestion(subject Subject, relation string, object Ref) error {
	if subject.Relation != "" || (subject.Type != TypeUser && subject.Type != TypeClient) {
		return fmt.Errorf("the subject of a check is a user or a client")
	}
	if object.Type == TypeTeam && relation == RelationMember {
		return nil
	}
	if !m.HasType(object.Type) {
		return fmt.Errorf("the model declares no type %q", object.Type)
	}
	if _, ok := m.Relation(object.Type, relation); !ok {
		return fmt.Errorf("type %q declares no relation %q", object.Type, relation)
	}
	return nil
}
