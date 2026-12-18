---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/api": minor
---

`POST /applications` and `zitadel deploy` accept a `"type": "public"` client,
for a single-page or native app that cannot keep a secret. It gets no secret,
sends a PKCE challenge with every sign-in, and redeems codes with its
`client_id` alone. A first-party public client that returns to a loopback
address still shows the consent step, since any program on the device can
present it. See
[Applications](https://preview.zitadel.com/docs/reference/api/applications).
