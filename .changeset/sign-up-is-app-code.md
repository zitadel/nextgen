---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/sdk-core": minor
---

What a new person starts with is now your code: `onSignup` in `@zitadel/sdk-core/zitadel`, and `zitadel.OnSignup` in the Go SDK, run it once per person, and the console uses it to give them a team and a first project.

**Breaking:** the server no longer makes a personal team for the people of the platform, and team lists no longer carry `personal`. `POST /projects` as a person (which now also takes a session cookie) and `POST /projects/{project_id}/claim/complete` need `team_id`, a team the person is an admin of; without it the first answers `400 proj.team_required`, and for any other team both answer `403 auth.permission_denied`. `createTeam` takes `only_if_none`, which refuses a person who already had a team (`409 team.not_first`). Whoever creates a team on the platform becomes its first member and admin, platform admins included. Team names no longer have to be unique (`team.already_exists` is gone). In the CLI, `project create` as you takes `--team` and needs `team.read` without it, and `team.write` to make a team for someone who has none. In the Terraform provider, set `owning_team_id` on a project created with a personal access token. Existing personal teams stay as ordinary teams of their owners.
