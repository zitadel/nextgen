---
"@zitadel/server": patch
"@zitadel/api": patch
---

The server reads at most 4 MiB of a request's body, and the API answers a longer one with `413 req.too_large`, which `@zitadel/api` throws as a `ReqTooLargeError`.
