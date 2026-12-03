---
"@zitadel/server": patch
---

The events the OAuth authorization and token endpoints write name their client in `client_id`, as every other event does, so `GET /events?client_id=…` finds the tokens a client was issued beside the requests it made with them: `auth.request.created` names the client the authorization request names, `auth.request.exchange.failed` the client that presented the code, and the `auth.token.issued` of a redeemed code the client it was issued to. They left `client_id` empty before and named the client only in the payload, which they still do.
