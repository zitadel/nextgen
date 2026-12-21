package invitation

import (
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// NewSchema binds invitation list/filter/order fields for one dialect's JSON
// path to payload.user_id. userIDSQL must match the expression behind
// idx_invitations_project_type_user (Postgres payload->>'user_id', SQLite
// json_extract(payload, '$.user_id')). The type's object, the metadata and the
// token hash are read off the row by ToDomain and never filtered on through
// the list except for UserID.
func NewSchema(userIDSQL string) database.Schema[domain.InvitationField, domain.Invitation] {
	return database.NewSchema(map[domain.InvitationField]database.FieldBinding[domain.Invitation]{
		domain.InvitationFieldProjectID: {
			SQLName:  "project_id",
			Accessor: func(i *domain.Invitation) any { return i.ProjectID },
			Coerce:   database.CoerceString,
		},
		domain.InvitationFieldID: {
			SQLName:  "id",
			Accessor: func(i *domain.Invitation) any { return i.ID },
			Coerce:   database.CoerceString,
		},
		domain.InvitationFieldType: {
			SQLName:  "type",
			Accessor: func(i *domain.Invitation) any { return string(i.Type) },
			Coerce:   database.CoerceString,
		},
		domain.InvitationFieldStatus: {
			SQLName:  "status",
			Accessor: func(i *domain.Invitation) any { return string(i.Status) },
			Coerce:   database.CoerceString,
		},
		domain.InvitationFieldCreatedAt: {
			SQLName:  "created_at",
			Accessor: func(i *domain.Invitation) any { return i.CreatedAt },
			Coerce:   database.CoerceTime,
		},
		domain.InvitationFieldExpiresAt: {
			SQLName:  "expires_at",
			Accessor: func(i *domain.Invitation) any { return i.ExpiresAt },
			Coerce:   database.CoerceTime,
		},
		domain.InvitationFieldUserID: {
			SQLName: userIDSQL,
			Accessor: func(i *domain.Invitation) any {
				if i.UserActivation == nil {
					return ""
				}
				return i.UserActivation.UserID
			},
			Coerce:   database.CoerceString,
			Computed: true,
		},
	})
}

// Schema is the invitation bindings with a Postgres-shaped user_id expression
// for tests that only need column nullability (Computed fields are skipped).
var Schema = NewSchema(`payload->>'user_id'`)
