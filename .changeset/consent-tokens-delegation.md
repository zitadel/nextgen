---
"@zitadel/server": minor
---

An access token a client gets for a person who consented to it names the consent's delegation (`delegation_id`), so it stops working at once when the consent or its delegation is revoked. Its `auth.token.issued` event carries `delegation_id`, `grantor` and `delegation_type`.
