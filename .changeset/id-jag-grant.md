---
"@zitadel/server": minor
---

A project's agents can trade an identity assertion (ID-JAG) for a token: the jwt-bearer grant accepts assertions of the issuers a project trusts, a team connection's provider or a team's trusted issuer such as Claude's, set with the new `setTeamTrustedIssuer`. Each token stands under an `id_jag` delegation, and turning the issuer off revokes them.
