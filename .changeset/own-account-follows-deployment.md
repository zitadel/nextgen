---
"@zitadel/server": patch
"@zitadel/api": patch
---

A signed-in person's own password state (`getMyPasswordState`) and passkey registration (`createMyPasskeyRegistration`, `completeMyPasskeyRegistration`) now read the release of the deployment the request comes from, as sign-in does: the `Origin` the request sends, or the host a proxy in front of the app forwards, and the newest primary deployment when neither is there. An origin with nothing deployed to it is refused with `rel.not_deployed`, and a project with no deployment at all reads password sign-in as on. Removing a passkey or unlinking a sign-in method still reads the newest primary deployment, so that a removal cannot lock the person out. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
