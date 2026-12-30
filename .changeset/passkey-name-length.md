---
"@zitadel/server": patch
"@zitadel/api": patch
---

A passkey name is at most 200 characters, as a personal access token's is. Adding a passkey (`completeMyPasskeyRegistration`, `completeUserPasskeyRegistration`) or renaming one (`updateMyPasskey`) with a longer name is refused with `req.invalid`. Passkeys that already have a longer name keep it.
