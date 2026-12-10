package authz

import (
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ProjectRoleGrantConjunct narrows authz_assignments to the managed roles on
// the project (viewer, editor, admin), without approvers: the rows that make
// a principal a member of the project.
const ProjectRoleGrantConjunct = `revoked_at IS NULL AND object_type = 'project' AND principal_type IN ('user', 'team') AND relation IN ('viewer', 'editor', 'admin') AND catalog_id = '` + domain.SystemCatalogID + `' AND scope_kind = 'project'`

// ManagedGrantListConjunct is ANDed into the managed-grants list SELECT so
// setup (sk_proj), owning-team (relation=team), app-group catalog, and
// team-scoped or other resource-scoped system rows cannot leak into a page.
// It admits the roles on the project and approver on an API, the classes
// service.isManagedGrant names. Literals are portable across postgres,
// sqlite, and spanner.
const ManagedGrantListConjunct = `revoked_at IS NULL AND principal_type IN ('user', 'team') AND catalog_id = '` + domain.SystemCatalogID + `' AND (` +
	`(object_type = 'project' AND relation IN ('viewer', 'editor', 'admin') AND scope_kind = 'project')` +
	` OR (object_type = '` + domain.AuthzObjectTypeAPI + `' AND relation = '` + domain.AuthzRelationAPIApprover + `' AND scope_kind = 'resource' AND scope_resource_id IS NOT NULL))`

// ScopeManagedGrantList ANDs project_id into opts so ListManagedGrants cannot
// list across projects even if a caller omits that filter.
func ScopeManagedGrantList(projectID string, opts *database.ListOptions[domain.AuthzAssignmentField]) (*database.ListOptions[domain.AuthzAssignmentField], error) {
	if projectID == "" {
		return nil, fmt.Errorf("project id is required")
	}
	if opts == nil {
		opts = &database.ListOptions[domain.AuthzAssignmentField]{}
	}
	scoped := *opts
	scoped.Filter = database.And(
		database.Equal(database.Col(domain.AuthzAssignmentFieldProjectID), projectID),
		opts.Filter,
	)
	return &scoped, nil
}
