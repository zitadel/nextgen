---
"@zitadel/server": patch
---

`vouchFlow` records `user.email_verified` as the user's verified email when `user.email` is the user's email attribute, instead of dropping it.
