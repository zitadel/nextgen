---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

`createDeployment` (`POST /deployments`) is marked destructive in the OpenAPI document, as `rollbackDeployment` already was: both replace what a project serves. `@zitadel/api`'s `destructiveOperations` lists it, the server's MCP endpoint asks the person at the client before it sends one, and `zitadel api createDeployment` asks first too, so without a terminal it needs `--force`. `zitadel deploy`, `zitadel deployment create` and `zitadel preview` are unchanged: they already ask on their own terms.

`setUserPassword` (`PUT /users/{user_id}/password`) is marked destructive as well: the password it replaces cannot be put back, and whoever sets one can sign in as that user. The MCP endpoint asks before it sends one, and so does `zitadel api setUserPassword`, which without a terminal now needs `--force`.
