---
"@zitadel/server": minor
"@zitadel/api": minor
---

Each item of `GET /users/me/identity_links` (`listMyIdentityLinks`) now carries `connection_name`, the display name of the identity provider connection the account signs in through, such as `Google`, so a client can show the provider instead of its ID. The name comes from the connection's current configuration and is read in the same query as the link, with no extra lookup. The admin list of a user's identity links carries the same field. Each item also carries `email`, the email the provider reported for the account when the link was created, and it is absent when the provider sent none or the link predates the field.
