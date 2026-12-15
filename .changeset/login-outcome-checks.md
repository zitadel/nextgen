---
"@zitadel/testing": minor
---

`zitadel-check` and `@zitadel/testing/outcomes` (preview) check a change to your `.zitadel/` login by what people can do: sign up, sign in again, sign in with each provider (its claims stored where the mapping says), pass MFA with a passkey, and still get in if they signed up before the change (`--baseline git:HEAD`). It runs on a throwaway local instance, without a browser.
