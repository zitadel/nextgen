---
"@zitadel/cli": patch
---

A `$file` reference in `.zitadel/` can no longer name a secret file, such as `.env.local` or `.zitadel/secret`, so `deploy` cannot upload your secret.
