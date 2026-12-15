---
"@zitadel/server": minor
---

**Breaking:** platform admins are managed through the API (ADR 098 §3). `GET /platform/admins` lists them, the root account first, for a platform admin (scope `platform.read`). `POST /platform/admins` makes an active user of the platform project one, and `DELETE /platform/admins/{user_id}` ends it; configuration's platform admins, the root account's included, stay configuration's (`409 platform.admin_from_configuration`). Both writes take only the person's own console session, signed in within the last 15 minutes and after their password was last set: a token answers `401`, an older sign-in `403 auth.sign_in_required`. A platform admin now needs that same session to set a platform-project user's password or change their identifier, their own included; `setUserPassword` takes the console session cookie for it. A token issued on an identity assertion never holds `platform.read`.
