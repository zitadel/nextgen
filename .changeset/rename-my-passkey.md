---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person renames one of their passkeys with `PATCH /users/me/passkeys/{passkey_id}` (`updateMyPasskey`), and no recent sign-in is needed. `GET /users/me/passkeys` also carries `last_used_at`, the time each passkey last signed the person in. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
