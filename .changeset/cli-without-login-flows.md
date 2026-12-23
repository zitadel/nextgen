---
"@zitadel/cli": minor
"@zitadel/config": minor
---

The CLI no longer writes or publishes login flows. `sign-in password|passkey enable|disable` and `connection add` edit the user schema alone, and the login follows it once you deploy.

**Breaking:** `deploy`, `preview` and `release create` refuse a project that still has files in `.zitadel/flows/`: delete the folder. If your flow left out sign-up to keep it closed, first set `"open": false` in `.zitadel/policies/sign_up.json`, because sign-up is open without it. `project create --preset` is gone: give your login `first="passkey"` instead. In `--json`, `sign-in` and `connection add` no longer list `not_offered`, and a refusal no longer has `details.steps`.
