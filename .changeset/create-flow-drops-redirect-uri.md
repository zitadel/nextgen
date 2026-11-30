---
"@zitadel/server": patch
"@zitadel/api": minor
---

`POST /flows` no longer takes a `redirect_uri`. The server stored it unchecked and the login widget sent the browser there once the sign-in finished, so anyone who could start a flow could choose where a user landed. A plain sign-in ends at the widget's `post-sign-in-url`, and an OAuth sign-in returns to the `redirect_uri` that `/authorize` already matched against the client's registered URIs.

**Breaking:** `redirect_uri` is gone from the `createFlow` request body. A request that still sends it starts the flow as if it had not.
