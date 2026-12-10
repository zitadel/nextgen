---
"@zitadel/server": minor
---

A project admin lists, reads and revokes the delegations agents hold for users: `listDelegations` (`POST /delegations/query`, filters `user_id`, `client_id`, `resource`, `type`, `active`), `getDelegation` and `revokeDelegation`, which ends the delegation and every one exchanged from it. New scopes `delegation.read` and `delegation.delete`; the MCP server serves them as the `delegations` tool set.
