---
"@zitadel/server": minor
"@zitadel/api": minor
---

An application can vouch for the users it already has: its server calls `POST /flows/{flow_id}/vouch` on the sign-in flow, Zitadel signs in (or creates and links) the user behind the app's own id, and tokens for the app's APIs carry that id as `app_sub` ([guide](https://preview.zitadel.com/docs/guides/existing-users#sign-in-through-your-app)).
