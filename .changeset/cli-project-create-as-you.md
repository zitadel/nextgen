---
"@zitadel/cli": minor
---

`zitadel project create` now creates the project as you, as every other command that acts as you does: with `ZITADEL_TOKEN`, else with your `zitadel login` sign-in. Your personal team owns the project at once, so nothing is left to claim; the credential needs the `project.write` scope. Pass `--anonymous` to create the project with no owner and claim it later, as before. When the server refuses the credential (not accepted, no `project.write`, no personal team yet, or a personal team that is not active), the run says which and offers the same command with `--anonymous`.
