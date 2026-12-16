---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

`listMyProjects` (`GET /platform/users/me/projects`) now reads the platform's registry of projects. Each project carries the `team_id` that holds it, or `null`, and no longer carries the password hashing method. On a server with the platform project, such as the cloud or one `zitadel start` runs, adding and removing a platform person's or team's role on a project is now recorded in the platform project's events, naming the project in `project_id`. It is no longer recorded in the project's own events. See [Events](https://preview.zitadel.com/docs/reference/api/events).

**Breaking:** `getProject` (`GET /projects/{project_id}`) and `updateProject` no longer answer `owning_team_id`. Read the team that holds a project from `listMyProjects`, or from the project's members (`listProjectMembers`). The Terraform provider's `zitadel_project` resource and data source drop `owning_team_id` too. `zitadel status` and `zitadel doctor` read a project's team from `.zitadel/secret` alone. A project claimed from another machine shows as not claimed until `zitadel claim` records its team. `doctor --fix` no longer writes it.
