---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in user can add a passkey to their own account with `createMyPasskeyRegistration` and `completeMyPasskeyRegistration`, after verifying with one of their passkeys, or with their password when they have none. The `Origin` header is required, and a user whose schema does not enable passkeys is refused with `user.passkeys_not_enabled`.
