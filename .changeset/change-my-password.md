---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person changes their own password with `PUT /users/me/password` (`updateMyPassword`), and a person who has none sets a first one. Changing it signs out the person's other sessions, and the password policy applies as it does everywhere. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
