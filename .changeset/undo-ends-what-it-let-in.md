---
"@zitadel/server": minor
"@zitadel/api": patch
---

`undoLoginConfig` now ends what the change it takes back let in. When that change added an identity provider, a client, an API (or a scope, grant type or redirect URI of one), or changed a flow definition, the sessions and refresh grants issued under it end, and sign-ins still running under it stop. Each writes `session.deleted` or `auth.token.revoked` with the new reason `config_undone`. An undo of any other change signs nobody out.
