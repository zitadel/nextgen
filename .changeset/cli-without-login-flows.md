---
"@zitadel/cli": minor
"@zitadel/config": minor
---

The CLI no longer writes or publishes login flows. `sign-in password|passkey enable|disable` and `connection add` edit the user schema alone, and the login follows it once you deploy. A deploy, also with `--dry-run`, refuses an `x-sign-up` list that names a property the schema does not have.

**Breaking:** `deploy`, `preview` and `release create` refuse a project that still has files in `.zitadel/flows/`: delete the folder. If your flow left out sign-up to keep it closed, first set `"open": false` in `.zitadel/policies/sign_up.json`, because sign-up is open without it. `zitadel flow-definition` is gone, and so is `project create --preset`: give your login `first="passkey"` instead. In `--json`, `sign-in` and `connection add` no longer list `not_offered`, and a refusal no longer has `details.steps`.
