---
"@zitadel/server": patch
---

Events now say how a token was obtained: `auth.token.issued` records the OAuth `grant_type`, and an `id_jag` delegation's `authz.delegation.created` event names the assertion's `issuer`. Event lists that hold an ID-JAG delegation no longer fail.
