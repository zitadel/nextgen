---
"@zitadel/server": minor
"@zitadel/api": minor
---

`DELETE /users/me` (`deleteMyUser`) lets a signed-in person delete their own account. It needs a recent sign-in, and the account's sessions go with it. The root account answers `403` `user.root_protected`.
