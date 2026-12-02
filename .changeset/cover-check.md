---
"@zitadel/server": minor
"@zitadel/cli": patch
---

Writes that can take over or lock out a user, and team memberships that confer a project role, now need the caller to hold at least what the user holds or would gain, on every project; a refusal answers `permission_denied` with a `details.details.reason` ([ADR 094](https://github.com/zitadel/nextgen/blob/main/docs/adrs/094-project-permission-model.md) §4, §7).

**Breaking:** `PUT /users/{user_id}/password`, the passkey registrations, `DELETE /users/{user_id}` and a `PATCH /users/{user_id}` that changes the schema's `x-identifier` attribute (such as `email`) ask `admin`, not `editor`, and refuse a user who holds a role the caller lacks (`target_holds_more`); on the platform project only an operator does them to another account (`operators_only`). Adding a member to a team that owns a project, through `POST /teams/{team_id}/memberships` or `POST /users` with `team_id`, is for that team's active members and operators (`owning_team_members_only`). Ask an admin of the project, or an operator, to make these changes.
