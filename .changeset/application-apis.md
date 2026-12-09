---
"@zitadel/server": minor
"@zitadel/api": minor
---

An application in the login config can declare the APIs and MCP servers it serves under `apis`: each with its identifier (the `resource` a client names and the token's audience), its scopes and their consent descriptions, whether third-party clients may ask for it, its access token lifetime, the clients that serve it, and the actions Zitadel decides at use. `applyLoginConfig` refuses an identifier two applications declare, a scope or client the application does not have, and an action on a scope its API does not define.
