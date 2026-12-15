---
"@zitadel/cli": minor
"@zitadel/config": patch
---

In a flow from the `password-passkey` preset, `zitadel auth-method sso enable` now sends a provider sign-in to the passkey step, and a new user who fills in missing fields to the step that creates a passkey. Flows that already end a provider sign-in on `done` keep their routes, and the command warns about them. See https://preview.zitadel.com/docs/guides/social-sign-in.
