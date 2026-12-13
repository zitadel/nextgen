---
"@zitadel/server": minor
"@zitadel/api": minor
---

The new `PUT /users/me/password` (`updateMyPassword`) lets a signed-in person change their own password on their session cookie. The request carries `new_password`, and `current_password` when the person has a password: a wrong current password answers `400` `user.password_invalid` and changes nothing. A person with no password, such as one who signs in with a passkey or an identity provider only, sets a first one without `current_password`. The new password goes through the project's password policy as every other way of setting a password does, with the policy's `history_depth` applied because the person sets their own. Setting it emits `auth.factor.password.set`, ends the person's personal access tokens and their client grants, as `setUserPassword` does, and ends every other session of the person in the same transaction, so a browser that signed in before the change is signed out. The session that made the request stays signed in. The policy is the one in the release that serves the request's `Origin`. A wrong current password is not counted against any limit, as at sign-in.
