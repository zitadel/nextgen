---
"@zitadel/server": patch
---

A request that used a project secret on another project's path, which answers 403 `auth.project_mismatch`, is now recorded as a `request.api` event in the project the secret belongs to.
