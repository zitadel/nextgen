// Package loginstore holds what both dialects share for logins (POC: logins
// instead of releases): the body's stored form and the actor columns.
package loginstore

import (
	"encoding/json"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// MarshalBody is the stored form of a login revision's body.
func MarshalBody(body domain.LoginBody) ([]byte, error) {
	return json.Marshal(body)
}

// UnmarshalBody reads a stored body back.
func UnmarshalBody(raw []byte) (domain.LoginBody, error) {
	var body domain.LoginBody
	if err := json.Unmarshal(raw, &body); err != nil {
		return body, err
	}
	return body, nil
}

// ActorType is the created_by_type column of a revision, nil for none.
func ActorType(actor *domain.EventActorType) *string {
	if actor == nil {
		return nil
	}
	s := string(*actor)
	return &s
}

// ParseActorType reads the created_by_type column back.
func ParseActorType(s *string) *domain.EventActorType {
	if s == nil {
		return nil
	}
	actor := domain.EventActorType(*s)
	return &actor
}

// ReviseNotFound reports a revise of an unknown login, which the foreign key
// on (project_id, login_id) answers, as no row found.
func ReviseNotFound(err error) error {
	if fk, ok := errors.AsType[*database.ForeignKeyError](err); ok {
		return database.NewNoRowFoundError(fk)
	}
	return err
}
