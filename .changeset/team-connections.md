---
"@zitadel/server": minor
---

A team can now have its own sign-in connection, such as a customer's Okta: `setTeamConnection` writes it at runtime with the email domains it answers for and a write-only client secret, and a login step with `team_connections` offers it by the user's email domain or the `team_id` hint, with no login config change per customer.
