# ADR 101: The Project in the Path, and the Platform's Own Tree

> **Status:** Proposed
> **Date:** 2026-12-12
> **Context:** Most operations named their project in the body, in a query
> parameter or not at all, and left the credential to fill in the rest. A
> person's credential belongs to the platform project, so a call that forgot
> its project acted on the platform. Anything that routes by URL (a regional
> edge, a cache, a rate limit) could not tell which project a call was for.
> **Related:** [ADR 077](077-api-path-prefix.md) (the `/api/v1` prefix and
> its 0.x aliases), [ADR 094](094-project-permission-model.md),
> [ADR 095](095-personal-access-tokens.md),
> [ADR 098](098-root-account-and-platform-admins.md) (`/platform/admins`),
> [ADR 099](099-roles-at-every-level.md)

## Context

- The platform is a project (`proj_platform`): the people who use Zitadel,
  their teams and sessions, and the console's sign-in live there. Customers
  have projects of their own.
- A person's token, PAT or console session is recorded in the platform
  project. Code that used "the credential's project" when a call named none
  (the REST list operations, the MCP server, the CLI) quietly turned a
  forgotten project into the platform.
- Vercel's routing rules, and most edges, read the path, query, headers and
  cookies, never the body. A project named in a body cannot be routed on.
- Some operations make sense only on a customer project (role assignments,
  members, releases of a customer's app), some only on the platform (search
  across projects, invitations to a project, a person's own projects and
  PATs), most on both.

## Decision

### 1. Every project operation names its project in the path

Each operation that acts inside a project is served at
`/api/v1/projects/{project_id}/…`: `GET /projects/{project_id}/users/{user_id}`,
`POST /projects/{project_id}/sessions/query`,
`POST /projects/{project_id}/flows`. The body and the query string no longer
carry `project_id`, and the server reads none from them. The one exception
is `POST /platform/search`, which searches across projects and takes
`project_id` as a filter on what it finds, not as the project it acts on.

- A credential bound to one project (a project secret or a preview secret)
  used on another project's path, the platform's included, is refused with
  `403 auth.project_mismatch` before anything is looked up. A person's
  credential is held to the path's project by the permission check.
- Nothing stands in for a missing project. A path without one names no
  operation, and `/projects/query/…` names a project called `query`, which
  does not exist.

### 2. The platform has a tree of its own, generated

The platform's operations are served under `/api/v1/platform/…`, not at
`/projects/proj_platform/…`, which answers `404`. Each operation carries
`x-zitadel-availability`:

| Value | Served at | Example |
|---|---|---|
| `both` | `/projects/{project_id}/…` and a twin at `/platform/…` | users, teams, sessions, flows, auth attempts, releases, deployments, variables, origins, previews |
| `project` | `/projects/{project_id}/…` only | role assignments, project members, deleting the project |
| `platform` | `/platform/…` only | `search`, `invitations/{lookup,accept,reject}`, `users/me/projects`, `users/me/personal_access_tokens` |

The twins are generated from the `both` operations by
`api/cmd/gen_platform_paths` into `endpoints/platform/`, each marked
`x-zitadel-platform-of: <operationId>`, with `Platform` in the operation id
(`queryPlatformUsers`). The server serves and authorizes a twin as its
source operation on `proj_platform`; it is the same code. The spec gains
98 twins; `/platform/admins` stays reserved for ADR 098. A path may hold
operations of both kinds: `deleteProject` is `project`, beside `getProject`
and `updateProject`, which are `both`. The generator lists the methods of the
`project` ones for the server, which serves them on no `/platform` path, so
`DELETE /platform` answers `405`. A server with no platform project answers
the twins `404`.

A person's own account is `/platform/users/me/…`, beside the rest of the
platform, not a tree of its own.

### 3. Clients name the project, and call the platform's own operations

The platform's id is an id the server keeps for itself: no client takes it,
sends it or swaps it. Response bodies still carry it where a resource says
which project it belongs to (`project_id`), and `GET /platform` answers it as
`id`.

- **TypeScript (`@zitadel/api`) and Go clients** are generated from every
  path: the platform's operations are methods of their own
  (`queryPlatformUsers` beside `queryUsers`, `getMyPlatformUser`), and each
  carries the project operation it stands for (`platformOf`,
  `x-zitadel-platform-of`). Neither client has a platform id or a prefix
  swap.
- **MCP:** a project tool takes `project_id`. A person's call must name it;
  a project secret's own project stands in when left out. The platform's
  tools are listed only where the connection URL names the `platform` or
  `platform_accounts` set. The person's own (`getMyPlatformUser`) is also
  listed on a connection that names no sets, or all of them.
- **CLI:** acts on the platform only through `zitadel platform …` commands
  (`platform user list`, `platform team member add`, `platform team role
  set`, `platform admin list`) and `zitadel api` with a platform operation.
  Acting as you without a project named, and outside a project's folder, is
  refused with a hint to those commands, instead of falling back to the
  platform.
- **Console:** learns the platform's id from `runtime.json` and keeps it to
  itself: its screens for the platform are the root's, `/users` with no
  `?project=` (D44), and its one client sends a call on the platform's id to
  `/platform`.
- **`listMyProjects`** never lists the platform, so no client asks it to
  leave it out.

### 4. No aliases for the old paths

Before 1.0 the API breaks when that makes it better. ADR 077 §4 kept a path
renamed inside `/api/v1` answering through 0.x; this move is amended out of
that promise: the old body, query and credential forms stop answering on
the release that ships this record. Clients, SDKs, the console and the CLI
move in the same release.

## Consequences

### Positive

- An edge can route, cache and limit every call by its URL alone.
- A forgotten project fails loudly instead of acting on the platform.
- The platform's surface is explicit: the spec lists exactly what reaches it.
- One generated client method per operation, in every SDK.

### Negative

- Every client breaks at once, including apps built on older SDKs that call
  the end-user paths (`flows`, `auth_attempts`, `sessions/me`). They need the
  new SDK before the server upgrade reaches them.
- The spec grows by 98 generated operations; the API reference shows both.
- The generator and the marker are one more thing a new operation must get
  right; `check-generate` fails when a twin is missing or stale.

## Decided after review

- The end-user paths (`flows`, `auth_attempts`, `sessions`) get no alias
  either: an old path answers `404` like every other (§4).
- A customer may create teams in the platform project. A person signed in
  to the platform creates one without a role there and becomes its first
  member and its team admin. Team admins and platform admins rename the
  team, add and remove its members and deactivate it; a member who is no
  team admin reads it. The creator holds ADR 099's `team.admin` on the team,
  as a personal team's owner does (ADR 099 §6 step 2). As ADR 099 §2 says, a
  project admin who gives a role to a team's members trusts its team admins
  to choose them.
- A member's role on a team (`admin`, `editor`, `viewer`) is the platform's
  alone: `GET`, `PUT` and `DELETE
  /platform/teams/{team_id}/memberships/{user_id}/role`
  (`getPlatformTeamRole`, `setPlatformTeamRole`, `deletePlatformTeamRole`)
  are operations of the platform's own, with no project twin. A team of a
  customer project is one of that project's tenants and needs roles of its
  own, which these are not; the path under `/projects/{project_id}/teams/...`
  answers `404`. The CLI has `zitadel platform team role get|set|rm` and no
  `zitadel team role`. A bootstrap user file makes its user the admin only
  of a platform team, and a migration revokes the team roles an older server
  gave on a customer project's team.
- On the platform project nobody but an operator takes a user out of the
  personal team sign-up gave them or deactivates one, and no team takes a
  name of the form personal teams get. A person creates teams without a role
  until they are the admin of 50. Teams they are only a member of don't
  count.
