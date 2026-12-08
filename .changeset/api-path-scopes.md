---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
"@zitadel/sdk-core": minor
"@zitadel/components": minor
"@zitadel/testing": minor
---

**Breaking:** every API path now says whose it is. Everything about projects lives under `/api/v1/projects`: create (`POST /projects`), list (`POST /projects/query`), and under `/projects/{project_id}/...` the project itself, its members, claim, grants and invitations, and its users, teams, sessions, flows, schemas, deployments, variables and every other resource. What is about no project lives under `/api/v1/platform/...`: `/platform/me/projects` and `/platform/me/personal_access_tokens`, `/platform/residencies`, `/platform/search` and `/platform/invitations/{lookup,accept,reject}`. The platform's own accounts, the people who sign in to the console and manage projects, have their own paths too: `/platform/users`, `/platform/teams`, `/platform/sessions` and `/platform/me` (`createPlatformUser`, `queryPlatformTeams`, `getMyPlatformUser`, …), the same operations as a project's users, teams and sessions, for the platform. The CLI manages them with `zitadel platform user`, `zitadel platform team` and `zitadel platform session`, which act as you, never as a project, so they take no `--env` or `--env-file`. Those are their only paths: the platform project's `/projects/{platform}/users`, `/teams`, `/sessions` and `/users/me` answer `404 req.not_found` naming the `/platform` path to use. The platform's sign-in setup (flows, flow definitions, identity providers, branding, policies) stays under its project path like any project's. A `ZitadelProject` handle can say `platform: true`; `<zitadel-login>`, `<zitadel-session>` and `<zitadel-logout>` then exchange, read and revoke the session at `/platform/sessions`. The `project_id` query parameter and body field are gone, and so are the root paths the server answered with a `Deprecation` header: a request names its project in the path or it reaches no operation. `/livez` and `/readyz` stay where they are.

The generated TypeScript client takes the project as the argument after the client, `createTeam(client, projectId, body)` or `api.createTeam(projectId, body)`, in place of `{ project_id }` in the params. The SDKs' session proxy reads and signs out at `/projects/{project_id}/sessions/me`, and `zitadel api` fills the leading `project_id` from the linked project, so `zitadel api getUser usr_1` still works; give the project first to name another one.

Zitadel Cloud routes by the path alone: platform paths go to the control plane, project paths to the project's cell.
