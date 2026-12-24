---
"@zitadel/server": minor
"@zitadel/cli": minor
---

`zitadel project create --team <name or id>` and `createProject`'s `team_id` have a shared team you are an admin of, such as your company's, own the new project instead of your personal team. See [`zitadel project create`](https://preview.zitadel.com/docs/reference/cli/project/create). A team deleted at the same moment no longer ends up owning the project.
