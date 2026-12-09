---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

Who may work on a project now reads as members and roles. A project's [members](https://preview.zitadel.com/docs/reference/api/projects) are the read-only list of who can act on it; what you add or remove is a [role assignment](https://preview.zitadel.com/docs/reference/api/role-assignments). The console's Members page, `zitadel role-assignment` and the API all use these words.

**Breaking:** grants are now role assignments everywhere. The paths are `/projects/{project_id}/role_assignments` (and `/platform/role_assignments`), the operations `createRoleAssignment`, `getRoleAssignment`, `queryRoleAssignments` and `deleteRoleAssignment`, the list key `role_assignments`, the error codes `role_assignment.*` and the scopes `role_assignment.create`, `.read` and `.delete`. The `relation` field is now `role` on role assignments, members (and their `role` filter), invitations and their events, and a member's source says `role_assignment` with a `role_assignment_id`. The events are `role_assignment.created` and `role_assignment.deleted` in place of `authz.granted` and `authz.revoked`. The CLI's `zitadel grant` is `zitadel role-assignment`, and `--relation` is `--role` there and on `zitadel invitation create`. The MCP tool set `grants` is `role_assignments`, so a client connected to `/api/v1/mcp/x/grants` connects to `/api/v1/mcp/x/role_assignments` instead.

**Upgrading:** the server's migration renames the stored role assignment events and their payloads, and the scopes that access tokens, consents and sign-ins in flight hold. Refresh tokens are held by their clients, out of the migration's reach: a client that refreshes a token with the old `grant.*` scopes, such as a signed-in CLI or MCP client, loses them and needs to sign in again. Other stored events, such as issued tokens and API requests, keep the names they were recorded with. Event webhooks and clients that filter by `authz.granted` or `authz.revoked`, call the old paths or read `relation` need the new names.
