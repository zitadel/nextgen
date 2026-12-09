---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
"@zitadel/sdk-core": minor
"@zitadel/components": minor
"@zitadel/testing": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-tanstack-start": minor
---

**Breaking:** every API path now says whose it is. Everything about projects lives under `/api/v1/projects`: create (`POST /projects`), list (`POST /projects/query`), and under `/projects/{project_id}/...` the project itself, its members, claim, role assignments and invitations, and its users, teams, sessions, flows, schemas, deployments, variables and every other resource. What is about no project lives under `/api/v1/platform/...`: `/platform/me/projects` and `/platform/me/personal_access_tokens`, `/platform/residencies`, `/platform/search` and `/platform/invitations/{lookup,accept,reject}`. The platform, which the console signs in to, is none of the projects, so it has its own paths for everything a project has: `/platform/users`, `/platform/teams`, `/platform/sessions` and `/platform/me` for its accounts, the people who sign in to the console and manage projects, and `/platform/flows`, `/platform/flow_definitions`, `/platform/idps`, `/platform/branding`, `/platform/policies`, `/platform/schemas`, `/platform/events`, `/platform/deployments` and the rest for its sign-in setup and configuration. Each is the project operation of the same name for the platform (`createPlatformUser`, `queryPlatformTeams`, `getMyPlatformUser`, `createPlatformFlow`, `listPlatformEvents`, …). The CLI manages its accounts with `zitadel platform user`, `zitadel platform team` and `zitadel platform session`, which act as you, never as a project, so they take no `--env` or `--env-file`. Those are the platform's only paths: every `/projects/{platform}/...` path answers `404 req.not_found` naming the `/platform` path to use. A `ZitadelProject` handle can say `platform: true`; `<zitadel-login>`, `<zitadel-session>` and `<zitadel-logout>` then run the flow at `/platform/flows` and exchange, read and revoke the session at `/platform/sessions`. The console draws the platform's screens at `/console/platform/...` (`/console/platform/users`, `/console/platform/projects`), no longer at `?project=` with the platform's id; an old link still opens them. The `project_id` query parameter and body field are gone, and so are the root paths the server answered with a `Deprecation` header: a request names its project in the path or it reaches no operation. `/livez` and `/readyz` stay where they are.

**Breaking:** `useMyProjects` (`injectMyProjects` in Angular) and `me.projects()` are removed from `@zitadel/sdk-core` and every UI SDK. The list of projects a person can act on is now `GET /platform/me/projects`, which answers a platform account, the one the console and the CLI sign in with, and refuses an app's session with `403`: an app's users belong to its own project. Remove the hook from your app; a tool that signs in to the platform can still call `listMyProjects` from `@zitadel/api`.

The generated TypeScript client takes the project as the argument after the client, `createTeam(client, projectId, body)` or `api.createTeam(projectId, body)`, in place of `{ project_id }` in the params. The SDKs' session proxy reads and signs out at `/projects/{project_id}/sessions/me`, and `zitadel api` fills the leading `project_id` from the linked project, so `zitadel api getUser usr_1` still works; give the project first to name another one.

**Upgrading the Go client (`go.zitadel.com/zitadel/v5`):** most `*Params` structs gain a required `ProjectID`, and the platform's resources move to the `*Platform*` methods (`CreatePlatformUser`, `QueryPlatformTeams`, …). Code that leaves `ProjectID` out still compiles, so a client made by `api.New` refuses such a request with `api.ErrEmptyPathParam` before it is sent, rather than letting it come back as the operation's typed NotFound with no error. Set `ProjectID` on every call, and treat that error as a bug in the caller, never as a resource that is gone.

Zitadel Cloud routes by the path alone: platform paths go to the control plane, project paths to the project's cell.
