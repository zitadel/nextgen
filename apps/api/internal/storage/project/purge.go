package project

// PurgedInBatches are the tables that can hold many rows of one project, in
// the order the purge of a deleted project empties them: a row goes before
// the rows its foreign keys hold in place. Deleting the project's own row
// cascades to every other table, and to what is written here meanwhile.
var PurgedInBatches = []string{
	"authz_assignments", // holds teams
	"authz_membership_edges",
	"refresh_grants",
	"tokens",
	"sessions",
	"auth_attempts",
	"auth_requests",
	"user_agents", // held by sessions
	"search_entries",
	"resource_scope_index",
	"idp_identity_links",
	"team_memberships",
	"users", // held by team_memberships
	"teams", // held by team_memberships and by the users they own
}
