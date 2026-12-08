---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
"@zitadel/sdk-core": minor
"@zitadel/testing": minor
---

**Breaking:** every API path now says whose it is. A project's operations live under `/api/v1/projects/{project_id}/...` (users, teams, sessions, flows, schemas, deployments, variables and every other project resource), and the platform's under `/api/v1/platform/...`: `/platform/projects` and `/platform/projects/{project_id}` with its members, claim, grants and invitations, `/platform/me/projects` and `/platform/me/personal_access_tokens`, `/platform/residencies`, `/platform/search` and `/platform/invitations/{lookup,accept,reject}`. The `project_id` query parameter and body field are gone, and so are the root paths the server answered with a `Deprecation` header: a request names its project in the path or it reaches no operation. `/livez` and `/readyz` stay where they are.

The generated TypeScript client takes the project as the argument after the client, `createTeam(client, projectId, body)` or `api.createTeam(projectId, body)`, in place of `{ project_id }` in the params. The SDKs' session proxy reads and signs out at `/projects/{project_id}/sessions/me`, and `zitadel api` fills the leading `project_id` from the linked project, so `zitadel api getUser usr_1` still works; give the project first to name another one.

Zitadel Cloud routes by the path alone: platform paths go to the control plane, project paths to the project's cell.
