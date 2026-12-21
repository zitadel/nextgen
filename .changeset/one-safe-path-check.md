---
"@zitadel/sdk-core": patch
"@zitadel/components": patch
"@zitadel/api": patch
---

`signIn()` now refuses a `loginPath` or `redirectTo` that holds a control character, and a `loginPath` in the middleware or a route guard is refused when it holds a `.` or `..` segment. The SDKs and `<zitadel-login>` now share one check for a path on the site, so a path that could lead to another host cannot reach a redirect.
