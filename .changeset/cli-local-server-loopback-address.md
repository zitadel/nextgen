---
"@zitadel/cli": patch
---

The CLI addresses the local server it starts as `127.0.0.1`, not `localhost`. A name that can resolve to `::1` first let a program listening on `[::1]` at the same port receive the admin password or the project secret.
