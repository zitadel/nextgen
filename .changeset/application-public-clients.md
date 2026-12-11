---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/api": minor
---

`POST /applications` and `zitadel deploy` accept a `"type": "public"` client,
for a single-page or native app that cannot keep a secret. It gets no secret,
sends a PKCE challenge with every sign-in, and redeems codes with its
`client_id` alone. See
[Applications](https://preview.zitadel.com/docs/reference/api/applications).
