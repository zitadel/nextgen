package cell

import (
	"fmt"
	"strings"
)

// ReadContract is every table of the control plane's database that a cell's
// own work reads there (D95): where a project lives and whether its entry is
// active, how far behind the copy is and the platform epoch, and what it
// takes to check a platform credential and a person's access to a project.
// Anything else of the control plane's (its people's profiles and secrets,
// its keys' sealed halves, invitations, its own projects' configuration) is
// none of a cell's business. A cell's checks take ContractRole on the
// control plane's databases where Config.PlatformRole names it, and the role
// is granted exactly these. The control plane's read side, which answers the
// platform's own reads in a region, reads more and connects as itself.
//
// A statement of a cell's checks that starts to read another table fails
// with a permission error until the table is added here; the storage test
// TestCellReadContract runs each of them as the role.
var ReadContract = []string{
	// Where a project lives (Placement) and the abandon guard.
	"project_registry",
	// How far behind the copy is, and the platform epoch.
	"cell_platform_heartbeat",
	"cell_platform_epoch",
	// A platform credential: the token record (a session token's and a
	// personal access token's hash), the public half of an access token's
	// signing key, the session an access token stands in with its user agent
	// and factors, the refresh grant it was issued under, and whether its
	// person is active (the user's row, none of its attributes).
	"tokens",
	"signing_keys",
	"sessions",
	"user_agents",
	"checks",
	"refresh_grants",
	"users",
	// A person's access to a project: CheckAuthz, CheckAuthzProjects,
	// ListAuthzGrantScopes, CheckPlatformOperator and the active catalog.
	"authz_catalogs",
	"authz_assignments",
	"authz_expression_edges",
	"authz_membership_edges",
	"authz_relation_closure",
}

// ContractRole is the role of the control plane's database a cell's checks
// take (NEXTGEN_CELL_PLATFORM_ROLE). Every migrate of the control plane
// grants it ReadContract and takes every other table of the schema from it,
// where the role exists: an operator creates it once, without login, and
// makes each cell's login a member.
const ContractRole = "cell_auth"

// The cell's own statements on the control plane's database, beside the
// service statements of its credential and access checks.
const (
	// probeQuery reads how old the copy's heartbeat is and the platform
	// epoch (Platform.Source, EpochAt).
	probeQuery = `SELECT h.at, (extract(epoch FROM clock_timestamp() - h.at) * 1000)::bigint, h.source,
			(SELECT at FROM zitadel_nextgen.cell_platform_epoch WHERE id)
		FROM (SELECT true AS id) one LEFT JOIN zitadel_nextgen.cell_platform_heartbeat h ON h.id`
	// placementQuery reads where an active project lives (Platform.Placement).
	placementQuery = `SELECT cell, jurisdiction, edge_cache FROM zitadel_nextgen.project_registry WHERE project_id = $1 AND state = 'active' AND cell <> ''`
	// entryActiveQuery is the abandon guard: the primary holds the project's
	// entry active.
	entryActiveQuery = `SELECT EXISTS (SELECT 1 FROM zitadel_nextgen.project_registry WHERE project_id = $1 AND state = 'active')`
)

// ContractQuery is one of the cell's own statements on the control plane's
// database, with arguments to run it with.
type ContractQuery struct {
	Name string
	SQL  string
	Args []any
}

// ContractQueries are the cell's own statements on the control plane's
// database (the probe, Placement, the abandon guard) about projectID, for
// the test that runs every read of a cell's there as ContractRole.
func ContractQueries(projectID string) []ContractQuery {
	return []ContractQuery{
		{Name: "probe", SQL: probeQuery},
		{Name: "placement", SQL: placementQuery, Args: []any{projectID}},
		{Name: "abandon guard", SQL: entryActiveQuery, Args: []any{projectID}},
	}
}

// ReadContractGrants is the SQL that gives role SELECT on ReadContract and
// takes every other table of the schema from it. It does nothing where the
// role does not exist; a table of the contract that does not exist yet is
// skipped.
func ReadContractGrants(role string) string {
	var b strings.Builder
	b.WriteString("DO $grants$\nDECLARE t text;\nBEGIN\n")
	fmt.Fprintf(&b, "\tIF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = %s) THEN RETURN; END IF;\n", quoteLiteral(role))
	fmt.Fprintf(&b, "\tEXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA zitadel_nextgen FROM %%I', %s);\n", quoteLiteral(role))
	fmt.Fprintf(&b, "\tEXECUTE format('GRANT USAGE ON SCHEMA zitadel_nextgen TO %%I', %s);\n", quoteLiteral(role))
	b.WriteString("\tFOREACH t IN ARRAY ARRAY[")
	for i, table := range ReadContract {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(quoteLiteral(table))
	}
	b.WriteString("]::text[] LOOP\n")
	b.WriteString("\t\tIF to_regclass(format('zitadel_nextgen.%I', t)) IS NOT NULL THEN\n")
	fmt.Fprintf(&b, "\t\t\tEXECUTE format('GRANT SELECT ON zitadel_nextgen.%%I TO %%I', t, %s);\n", quoteLiteral(role))
	b.WriteString("\t\tEND IF;\n\tEND LOOP;\nEND $grants$")
	return b.String()
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
