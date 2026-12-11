package authz

import (
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// DelegationSchema binds the delegations filter and cursor fields for all
// dialects. revoked_at is NULL while a delegation is not revoked.
var DelegationSchema = database.NewSchema(map[domain.DelegationField]database.FieldBinding[domain.Delegation]{
	domain.DelegationFieldProjectID: {
		SQLName:  "project_id",
		Accessor: func(d *domain.Delegation) any { return d.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.DelegationFieldID: {
		SQLName:  "id",
		Accessor: func(d *domain.Delegation) any { return d.ID },
		Coerce:   database.CoerceString,
	},
	domain.DelegationFieldType: {
		SQLName:  "type",
		Accessor: func(d *domain.Delegation) any { return string(d.Type) },
		Coerce:   database.CoerceString,
	},
	domain.DelegationFieldUserID: {
		SQLName:  "user_id",
		Accessor: func(d *domain.Delegation) any { return d.UserID },
		Coerce:   database.CoerceString,
	},
	domain.DelegationFieldClientID: {
		SQLName:  "client_id",
		Accessor: func(d *domain.Delegation) any { return d.ClientID },
		Coerce:   database.CoerceString,
	},
	domain.DelegationFieldIDPConnectionID: {
		SQLName:  "idp_connection_id",
		Accessor: func(d *domain.Delegation) any { return d.IDPConnectionID },
		Coerce:   database.CoerceString,
	},
	domain.DelegationFieldResource: {
		SQLName:  "resource",
		Accessor: func(d *domain.Delegation) any { return d.Resource },
		Coerce:   database.CoerceString,
	},
	domain.DelegationFieldIssuer: {
		SQLName:  "issuer",
		Accessor: func(d *domain.Delegation) any { return d.Issuer },
		Coerce:   database.CoerceString,
	},
	domain.DelegationFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(d *domain.Delegation) any { return d.CreatedAt },
		Coerce:   database.CoerceTime,
	},
	domain.DelegationFieldExpiresAt: {
		SQLName:  "expires_at",
		Accessor: func(d *domain.Delegation) any { return d.ExpiresAt },
		Coerce:   database.CoerceTime,
	},
	domain.DelegationFieldRevokedAt: {
		SQLName:  "revoked_at",
		Accessor: func(d *domain.Delegation) any { return database.NullableValue(d.RevokedAt) },
		Coerce:   database.CoerceTime,
		Nullable: true,
	},
})
