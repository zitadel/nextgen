---
"@zitadel/cli": minor
"@zitadel/testing": minor
---

`zitadel check` (preview) checks a change to `.zitadel/` before you deploy it: it signs people up and signs them in on a throwaway local server, returning users included, and explains each failure with a suggested fix. See [Check a login change](https://preview.zitadel.com/docs/guides/check-login-changes). `zitadel check --list` prints every check a run would make and what each one asserts, from the files alone, without running any. `@zitadel/testing/checks` runs the same checks from a test, and lists them with `listChecks()`.
