---
"@zitadel/server": minor
"@zitadel/cli": minor
---

A team can trust an issuer of identity assertions (ID-JAG), such as a Claude organization's: `setTeamTrustedIssuer` and `getTeamTrustedIssuer` on `/teams/{team_id}/trusted_issuer`. An issuer is enabled by at most one team of a project. Turning it off or replacing it, deactivating the team, and removing a member revoke the team's (or that member's) delegations.

A delegation records one client's authority to act for one user. `queryDelegations` (`POST /delegations/query`), `getDelegation` and `revokeDelegation` let a project admin find and end them, with the new scopes `delegation.read` and `delegation.delete`. The new `authz` event category carries `authz.delegation.revoked`, and `team.trusted_issuer.updated` records each change to a team's issuer. The platform's token endpoint answers the JWT bearer grant with an ID-JAG: when a team of the platform project trusts a Claude organization, its members reach Zitadel's MCP endpoint from Claude without signing in, read-only and within their own roles. Each grant records an `id_jag` delegation and emits `authz.delegation.created` ([guide](https://preview.zitadel.com/docs/guides/claude-for-your-team)).

The CLI gains `zitadel delegation list`, `get` and `revoke`.
