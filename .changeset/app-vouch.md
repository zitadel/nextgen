---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/sdk-resource": minor
---

An application of the login config can vouch for the users it already has. Give it `vouch` (`clients`, `create`: `auto` or `link_only`, optional `schema`), and its server calls `POST /flows/{flow_id}/vouch` with a vouching client's credentials and the browser's flow cookie: the flow signs in the user linked to the application's own id (`app:<slug>` identity link), or creates and links one. An email another user holds answers `409 vouch.email_taken` and never merges accounts. Access tokens for the application's APIs carry `app_sub`, which `@zitadel/sdk-resource` exposes as `caller.appUserId`. A vouch is not a passkey or a second factor: approvals still ask for one.
