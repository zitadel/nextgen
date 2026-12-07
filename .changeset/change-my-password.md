---
"@zitadel/server": minor
"@zitadel/api": minor
---

The new `PUT /users/me/password` (`updateMyPassword`) lets a signed-in person change their own password on their session cookie. The request carries `current_password` and `new_password`: a wrong current password answers `400` `user.password_invalid` and changes nothing, and the new one goes through the project's password policy as every other way of setting a password does, with the policy's `history_depth` applied because the person sets their own. Setting it emits `auth.factor.password.set`, ends the person's personal access tokens and their client grants, as `setUserPassword` does. The policy is the one in the release that serves the request's `Origin`. A user with no password gets `user.password_invalid`, and a wrong current password is not counted against any limit, as at sign-in. Their other sessions stay open.
