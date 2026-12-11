---
"@zitadel/cli": patch
---

On Windows, the CLI now refuses a file path with a name that Windows can read as another file, such as `secret.` or `ZITADE~1`.
