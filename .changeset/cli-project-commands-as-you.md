---
"@zitadel/cli": minor
---

After `zitadel login`, every project command, `zitadel api` and the resource commands such as `zitadel idp create` act as you where no project secret fits: on the project `--project` names, on the folder's project when the folder holds no secret, or on your home project, the platform project, when nothing names one. `zitadel api` also calls the operations that read you, such as `getMyUser`. The folder's project secret is still sent only to the folder's own project. See the [CLI reference](https://preview.zitadel.com/docs/reference/cli).
