---
"@zitadel/cli": minor
---

After `zitadel login`, `zitadel api` and the resource commands such as `zitadel connection create` take `--project` and act as you on that project, where the folder's project secret does not fit. A read with no `--project` also acts as you on the folder's project when the folder holds no secret, or on your home project, the platform project, when nothing names one; a change acts as you only on a project `--project` names. `zitadel api` also calls the operations that read you, such as `getMyUser`. The folder's project secret is still sent only to the folder's own project, and the other commands, such as `claim` and `deploy`, use it as before. See the [CLI reference](https://preview.zitadel.com/docs/reference/cli).
