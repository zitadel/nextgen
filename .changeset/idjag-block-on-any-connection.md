---
"@zitadel/server": minor
"@zitadel/cli": minor
---

Cross App Access (ID-JAG) is now an `id_jag` block that any identity provider connection may carry, instead of the protocol `id_jag`. A company's Okta can sign people in over `oidc` and trust its ID-JAGs on the same connection. A connection that only trusts an issuer, such as a Claude organization's, has no `protocol` and signs nobody in: publish it with `slug`, `display_name` and `id_jag`, and leave `protocol` out. `protocol` is optional, `oidc` is its only value, and it stays fixed for the life of a connection, absent included. A revision may add or drop the `id_jag` block, and its `issuer` stays fixed while the block stays. A revision revokes the delegations granted on a connection's assertions only when it changes or drops the `id_jag` block, not when it changes only the sign-in settings. Stored connections of protocol `id_jag` lose the `protocol` field when the server migrates. `zitadel connection create` no longer requires `--protocol`.
