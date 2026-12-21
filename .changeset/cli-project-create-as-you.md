---
"@zitadel/cli": minor
---

[`zitadel project create`](https://preview.zitadel.com/docs/reference/cli/project/create) now creates the project as you, with `ZITADEL_TOKEN` or your `zitadel login` sign-in, so your personal team owns it at once and nothing is left to claim.

**Breaking:** a script that ran `project create` with `ZITADEL_TOKEN` set, or on a machine with a `zitadel login` sign-in, used to create the project with no owner. Now that credential is sent and needs the `project.write` scope: without it, or when the server refuses it, the run fails with `E_AUTH` and creates nothing. Pass `--anonymous` to keep the old behavior, creating the project with no owner to claim later.
