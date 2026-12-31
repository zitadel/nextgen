package project

import (
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// DomainSchema binds the project_domains filter and cursor fields for all
// dialects.
var DomainSchema = database.NewSchema(map[domain.ProjectDomainField]database.FieldBinding[domain.ProjectDomain]{
	domain.ProjectDomainFieldProjectID: {
		SQLName:  "project_id",
		Accessor: func(d *domain.ProjectDomain) any { return d.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.ProjectDomainFieldID: {
		SQLName:  "id",
		Accessor: func(d *domain.ProjectDomain) any { return d.ID },
		Coerce:   database.CoerceString,
	},
	domain.ProjectDomainFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(d *domain.ProjectDomain) any { return d.CreatedAt },
		Coerce:   database.CoerceTime,
	},
})
