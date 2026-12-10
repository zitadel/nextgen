---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/api": minor
---

An application's client can now be `"type": "public"`, for a single-page app or a native app that cannot keep a secret. `POST /applications` and `zitadel deploy` accept it. A public client gets no secret: `client_secrets` leaves it out, and a declared one that names a `secret` is refused. It must send a PKCE challenge (`S256`) with every authorization request, and it redeems its code and refreshes its tokens with its `client_id` alone. Its redirect URIs follow the same rules as a confidential client's: `https`, or `http` on a loopback host on any port. A revision of a registered application may not change a client's `type`, and is refused with `app.field_immutable`.
