---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
"@zitadel/config": minor
---

Adds the API fields of team connections, which are not available yet: `team_id` and `enabled` on a connection, `team_connections` in a user schema's SSO slot, and `sso_team_connection` on a flow step. A `publishConnection` with `client_secret` is refused with `501 not_implemented`, and a consent for `connection.write` is no longer remembered. `zitadel connection create` refuses a team connection.

**Breaking:** `oidc.client_secret` is optional in the client types, since a team connection has none. In the Go client, `ConnectionOidc.ClientSecret` is an `OptString` instead of a `string`: set it with `api.NewOptString("${{ NAME }}")`. A project connection still needs it. `publishConnection` now refuses with `400 req.invalid` a key beside `connection` and `client_secret`.
