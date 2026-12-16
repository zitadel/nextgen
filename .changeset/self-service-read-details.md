---
"@zitadel/server": minor
"@zitadel/api": minor
---

The identity links a person lists (`listMyIdentityLinks`, `GET /projects/{project_id}/users/me/identity_links`) and a user's identity links (`listUserIdentityLinks`) carry `connection_name`, the identity provider's display name such as `Google`, so a person sees the provider instead of its ID. The consents a person lists (`listMyConsents`) carry `client_name`, such as `Support assistant`: the client's name, or the application's when the client has none. Both names come from the revision the project's live release pins, and from the newest revision when the release pins none. The passkeys a person or an administrator lists carry `last_used_at`, when the passkey last signed the user in. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
