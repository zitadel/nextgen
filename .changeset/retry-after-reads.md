---
"@zitadel/api": patch
"@zitadel/cli": patch
"@zitadel/server": patch
---
A read answered `503`, `502` or `429` with a `Retry-After` of five seconds or less is sent once more after that wait, in `@zitadel/api` and the CLI; writes never are. The console no longer shows the sign-in page when the server cannot answer the session check: it keeps you signed in and offers to try again.
