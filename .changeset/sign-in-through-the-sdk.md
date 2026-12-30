---
"@zitadel/sdk-core": minor
---

Your own login page now takes one call: `zitadel.signIn` in `@zitadel/sdk-core/zitadel`, and `Client.SignIn` in the Go SDK, sign a person in with a password or a passkey and say what is missing when the project asks for a second factor. Your server makes it with the project secret.
