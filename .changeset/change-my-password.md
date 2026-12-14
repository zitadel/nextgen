---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person changes their own password with `PUT /users/me/password` (`updateMyPassword`), and a person who has none sets a first one. Changing it signs out the person's other sessions and leaves their connected apps connected, and on the project whose people hold personal access tokens it ends those tokens too. The password policy applies as it does everywhere. A wrong current password is recorded as `auth.factor.password.failed`, which names the person and the session and never the password. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
