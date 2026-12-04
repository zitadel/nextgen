---
"@zitadel/server": minor
"@zitadel/api": minor
---

`POST /projects` (`createProject`) takes a person's token, an access token issued for them or one of their personal access tokens, with the `project.write` scope. The project is then owned from the start by the person's personal team in the platform project, as a claim would attach it, and the answer names that team in the new optional `team_id`. A person without an active personal team is refused with `claim.no_personal_team` or `claim.personal_team_not_active`, and a token without `project.write` with `auth.scope_insufficient`. Without a credential the request is answered as before, with an unowned project to claim, and a project secret still counts as no credential. Through the MCP endpoint, `createProject` is now a tool for a person's token with `project.write`, its arguments read from the spec as every tool's are, and is not shown to a project secret.
