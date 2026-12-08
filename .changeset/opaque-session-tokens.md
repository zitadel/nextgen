---
"@zitadel/server": minor
---

Session tokens are opaque: the session cookie and the token a sign-in returns are now `zst_<project>.<id>_<secret>`, checked against its stored record on every request, instead of an encrypted JWT. Signing keys also keep their public half readable, so verifying an access token unseals nothing.

**Breaking:** session tokens issued before the upgrade are refused, so everyone signs in once after upgrading. Clients that read the session token's shape should treat it as an opaque string.
