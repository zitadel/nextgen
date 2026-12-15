---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person renames one of their passkeys with `PATCH /users/me/passkeys/{passkey_id}` (`updateMyPasskey`), and no recent sign-in is needed. The answer is the renamed passkey, with its ID, name and times. `GET /users/me/passkeys` and the admin `GET /users/{user_id}/passkeys` also carry `last_used_at`, the time each passkey last signed the person in. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).

**Breaking:** in the Go client, the items of a passkey list are now `UserPasskey`, not `ListUserPasskeysResponsePasskeysItem`; rename the type where you use it.
