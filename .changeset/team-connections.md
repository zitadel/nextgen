---
"@zitadel/server": minor
---

A team can now have its own sign-in connection, such as a customer's Okta: `setTeamConnection` writes it at runtime with the email domains it answers for and a write-only client secret, and a login step with `team_connections` offers it by the user's email domain or the `team_id` hint, with no login config change per customer.

An issuer belongs to one team of a project: `setTeamConnection` answers 409 `team.connection_issuer_taken` when another team's connection already names it. One service call finds or creates the person an assertion from a team's issuer names, by the identity link or else, for a verified email in one of the team's domains, as a new account of that team. A second call names the person of a team's trusted issuer: the one active member of the team that holds the asserted email as a unique claim, never creating or linking anyone.
