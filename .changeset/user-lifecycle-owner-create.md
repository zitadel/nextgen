---
"@zitadel/server": minor
"@zitadel/api": minor
---

`POST /users` takes a new query parameter, `lifecycle_owner_team_id`, which creates the user under that team's lifecycle: the team owns the account, the user is an active member of it, and deactivating the team deactivates the user. Until now every user the API created was self-owned. The team must be active, and a `team_id` beside it must name the same team, or the request answers `400 user.invalid`. In the deployment's platform project only an operator creates such a user; other callers are answered `403 user.permission_denied` with the reason `operators_only`. The `user.created` event carries `lifecycle_owner_team_id` for a user created this way. No operation changes the owner of an existing user.
