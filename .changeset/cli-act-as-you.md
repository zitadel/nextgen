---
"@zitadel/cli": minor
---

The CLI acts as you on any project you can reach. `ZITADEL_TOKEN` takes a personal access token in place of `zitadel login`, for scripts and CI; it is sent only to a server `--server`, the process environment or `zitadel project use` names, never to one only a file in the folder names. `zitadel project use <project-id>` keeps a project, and its server, for the commands you run outside a linked folder; `--unset` forgets it. `--project`, `ZITADEL_PROJECT_ID` and a linked folder still win; the choice is never read with `--env` or `--env-file` or by a coding agent, which names its project with `--project`, and an agent cannot make it.

`zitadel platform team role get|set|rm <team> <user>` reads, gives and takes away a member's `admin`, `editor` or `viewer` role on one of the platform's teams; a customer project's teams hold no team roles, so there is no `zitadel team role`. `zitadel platform admin list` lists the platform admins; making or ending one stays in the console. The `team` commands take `--project`; the platform's teams have the same member commands under `zitadel platform team member …`.

**Breaking:** a run as you on no named project now fails with `E_VALIDATION` instead of acting on your home project; act on the platform with a `zitadel platform …` command. No command sends a `zsk_<project>.…` secret to another project than the one it names (`E_CREDENTIAL_MISSING`). `personal-access-token create` checks scopes against the sign-in only when it is the credential sent.
