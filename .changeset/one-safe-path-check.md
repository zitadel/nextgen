---
"@zitadel/sdk-core": minor
"@zitadel/components": minor
"@zitadel/api": minor
---

The SDKs and `<zitadel-login>` now share one check for a path on the site, so a path that could lead to another host cannot reach a redirect. A space or a non-ASCII character in a path option is percent-encoded, and `signIn()` drops a `next` parameter that its `redirectTo` carries itself.

**Breaking:** `signIn()` refuses a `loginPath` or `redirectTo` with a control character, and a `loginPath` with an empty, `.` or `..` segment. The `loginPath`, `redirectTo` and `basePath` options of the middleware and the route guards refuse such segments too, plain or percent-encoded, such as `/auth//login` or `/app/./home`: change those paths to ones without them. `sameOriginPath` is no longer exported from `@zitadel/sdk-core/session`.
