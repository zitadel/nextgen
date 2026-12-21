---
"@zitadel/sdk-core": patch
"@zitadel/components": patch
"@zitadel/api": patch
---

`signIn()` now refuses a `loginPath` or `redirectTo` that holds a control character. The `loginPath`, `redirectTo` and `basePath` options of the middleware and the route guards are now refused when they hold an empty, `.` or `..` segment, plain or percent-encoded, such as `/auth//login` or `/app/./home`. A space or a non-ASCII character in them is percent-encoded, and `signIn()` drops a `next` parameter that its `redirectTo` carries itself. A `pageUrl` still accepts such segments, because it is resolved the way a browser reads it. The SDKs and `<zitadel-login>` now share one check for a path on the site, so a path that could lead to another host cannot reach a redirect.
