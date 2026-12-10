---
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/components": minor
---

`zitadel setup --preset password-passkey` scaffolds a login flow that follows the password with a passkey step, where a user can use a passkey, create one or skip, and a sign-up that offers to create a passkey after the password. Users can enroll a passkey before a project requires MFA; remove the skip actions first. `<zitadel-login>` shows both steps in English, German and Italian.
