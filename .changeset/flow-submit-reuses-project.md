---
"@zitadel/server": patch
---

A sign-in or sign-up step that sets or checks a password no longer reads the project a second time to find its password hashing method: it uses the project the request already read.
