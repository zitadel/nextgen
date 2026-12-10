---
"@zitadel/server": minor
"@zitadel/cli": minor
---

A team can trust an issuer of identity assertions (ID-JAG), such as a Claude organization's: `setTeamTrustedIssuer` and `getTeamTrustedIssuer` on `/teams/{team_id}/trusted_issuer`. An issuer is enabled by at most one team of a project. Turning it off or replacing it, deactivating the team, and removing a member revoke the team's (or that member's) delegations.

A delegation records one client's authority to act for one user. `queryDelegations` (`POST /delegations/query`), `getDelegation` and `revokeDelegation` let a project admin find and end them, with the new scopes `delegation.read` and `delegation.delete`. The new `authz` event category carries `authz.delegation.revoked`, and `team.trusted_issuer.updated` records each change to a team's issuer. Nothing grants a delegation yet: the ID-JAG grant that creates them follows.

The CLI gains `zitadel delegation list`, `get` and `revoke`.
