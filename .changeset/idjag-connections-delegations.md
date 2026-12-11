---
"@zitadel/server": minor
"@zitadel/cli": minor
---

An identity provider connection can have protocol `id_jag`: it trusts an issuer of identity assertions (ID-JAG), such as a Claude organization's, for the project's users at its email domains (`id_jag.issuer`, `id_jag.domains`, `id_jag.enabled`). Publish it with `publishIdp`. It signs nobody in, so a release refuses a user schema or flow that names it. Its issuer is fixed, a project trusts an issuer on one connection at most (`409 idp.issuer_taken`), and every new revision revokes the delegations granted on it.

A delegation records one client's authority to act for one user. `queryDelegations` (`POST /delegations/query`), `getDelegation` and `revokeDelegation` let a project admin find and end them, with the new scopes `delegation.read` and `delegation.delete`. The new `authz` event category carries `authz.delegation.created` and `authz.delegation.revoked`. The platform's token endpoint answers the JWT bearer grant with an ID-JAG: when the platform project has an `id_jag` connection for a Claude organization, its people reach Zitadel's MCP endpoint from Claude without signing in, read-only and within their own roles. A platform admin's token reaches only the projects their own roles cover, unless the connection sets `id_jag.platform_admin_reach` to `true` (off by default). Each grant records an `id_jag` delegation ([guide](https://preview.zitadel.com/docs/guides/claude-connection)).

The CLI gains `zitadel delegation list`, `get` and `revoke`.
