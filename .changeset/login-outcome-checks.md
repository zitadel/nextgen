---
"@zitadel/testing": minor
---

`zitadel-check` and `@zitadel/testing/outcomes` (preview) check a change to your `.zitadel/` login by what people can do: sign up, sign in again, sign in with each provider (its claims stored where the mapping says), pass MFA with a passkey, and still get in if they signed up before the change (`--baseline git:HEAD`). It runs on a throwaway local instance, without a browser. Every check has an id: `--accept <id>` takes something away on purpose, `.zitadel/checks.json` declares checks that must always pass, and `--revert` applies the baseline again and checks that everyone with an account still gets in. Each check comes back `passed`, `failed`, `unverified` (it could not be checked, so it says nothing either way) or `accepted`, and a run passes only when every check passed or was accepted by name.
