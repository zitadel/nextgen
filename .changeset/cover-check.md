---
"@zitadel/server": minor
"@zitadel/cli": patch
---

Writes that can take over or lock out a user of the platform project, and memberships in its teams, now need the caller to hold at least what the user holds or would gain, on every project; elsewhere they ask the user's project's `admin`; a refusal answers `permission_denied` with a `details.details.reason` ([ADR 094](https://github.com/zitadel/nextgen/blob/main/docs/adrs/094-project-permission-model.md) §4, §7).

**Breaking:** `PUT /users/{user_id}/password`, the passkey registrations, `DELETE /users/{user_id}` and a `PATCH /users/{user_id}` that changes the schema's `x-identifier` attribute (such as `email`) ask `admin`, not `editor`, and, for a user of the deployment's platform project, refuse one who holds a role the caller lacks (`target_holds_more`); on the reserved platform project only an operator does them to another account (`operators_only`), or its admins where the deployment names no operator. Adding a member to a platform team that owns a project, through `POST /teams/{team_id}/memberships` or `POST /users` with `team_id`, is for that team's active members and operators (`owning_team_members_only`); where the deployment names no operator, an admin of the platform project may add one to such a team that has no active member, and the events say so (`authorization.path` `owning_team_recovery`). A user of the platform project who holds roles on more than 200 projects is an operator's alone (`operators_only`). Ask an admin of the project, or an operator, to make these changes.
