# ADR 099: The Platform's Own Paths

> **Status:** Implemented — 2026-12-08
> **Date:** 2026-12-08
> **Context:** How a client addresses the platform and how it addresses a
> project, in the API, the console, the sign-in widget, the CLI and MCP.
> **Amends:** [ADR 077](077-api-path-prefix.md) §4 (no deprecated form is
> kept for the platform project's old paths); decisions D42 and D44 in the
> [design decisions log](../design/decisions.md), as D93 did.
> **Related:** [ADR 097](097-platform-and-projects-storage-and-trust.md),
> [ADR 053](053-cross-project-principals.md) §9,
> [ADR 075](075-platform-operators.md),
> [ADR 092](092-mcp-server.md),
> [ADR 094](094-project-permission-model.md), decision D93.

## Context

The platform is a project in the data model (ADR 097 §1), the root above
every customer project (D42). Its accounts were already answered at
`/api/v1/platform/...`, but everything else of the platform's (flows,
branding, identity providers, policies, schemas, events, deployments) only
under `/api/v1/projects/proj_platform/...`, and the console's root screens
were project screens with `?project=proj_platform` in the URL. So the
platform read as one of the projects in the address bar and in every
client, which it is not.

With cells it also mattered for routing. A server has to tell the
platform's requests from a project's without a lookup: the platform's go
to the control plane, a project's to the project's cell.

## Decision

### 1. Two path families, nothing else

| Who is addressed | Path                                        |
| ---------------- | ------------------------------------------- |
| The platform     | `/api/v1/platform/...`                      |
| A project        | `/api/v1/projects/{project_id}/...`         |

There is no third form: no query parameter that names a project, no region
or cell in a client's path, and, before 1.0, no legacy form kept beside
these. A server finds a project's place itself: a cell from its own
registry entries, and the control plane, which a cell asks about any other
project, from the registry (ADR 097 §2, ADR 098 §7).

### 2. Every project operation has a platform twin

Every operation under a project's path is also the platform's at
`/api/v1/platform/...`, generated from the project's operation
(`api/cmd/gen_platform_paths`), so an operation a project gains is the
platform's too. Claiming and deleting a project have no twin: the platform
is neither claimed nor deleted.

The server answers every `/api/v1/projects/{the platform project}/...` with
404, before it reads a credential. The console, the sign-in widget (a
project handle marked `platform`), the CLI and the SDKs reach the platform
only at its own paths.

This amends ADR 077 §4, under which a path renamed inside `/api/v1` keeps
answering, deprecated, until 1.0. The platform project's old paths do not:
the package line is 0.x and the old form named the platform as a project.

### 3. Platform access to a project stays under the project

A project's members, roles, invitations and claim are platform data that
the control plane owns (ADR 097 §4), but they are about the project, so
their paths stay under it: `/api/v1/projects/{project_id}/members` and the
rest. The spec marks these operations `x-zitadel-control-plane`, and a
table generated from the spec sends them to the control plane wherever the
request entered.

Moving them under `/api/v1/platform/projects/{project_id}/...` was
considered and rejected: it splits one project's screens and tools across
two path families for a routing gain a generated table already gives.

### 4. The console

The console draws the root's screens at `/platform/...`
(`/platform/users`, `/platform/project/general`, `/platform/projects`), for
someone who may act on the platform. `/platform` alone opens Projects. A
root screen is still the project's screen with the platform project
selected (D42); a pair of router rewrites maps `/platform/x` to that screen
and back, so no screen is copied. An old `?project=proj_platform` link
opens the root and is written back as `/platform/...`. For anyone who may
not act on the platform, `/platform/...` goes on in their own project.

### 5. MCP

The MCP endpoint lists no platform twin as a tool. Its tool is the project
operation, for the platform project too, and it calls the API in process,
where the 404 of §2 does not apply. Whether MCP gets a `platform` tool set
and project tools that require `project_id` is open.

### 6. One server

A server without cells serves both families from one database: the
platform's paths answer the reserved platform project. Nothing about a
single server depends on cells.

## Consequences

- A client never needs to know a project's region, and never sees the
  platform's project id in a path.
- A request's path alone says whether it is the platform's, except for the
  operations of §3, which a generated table routes.
- Clients built before this change that called the platform under
  `/projects/proj_platform/...` get 404 and must move to `/platform/...`.

## Open questions

- **Cell prefixes from clients.** Servers address each other under a
  cell's prefix (`/<cell>/...`, `/cp/...`). A server still answers such a
  path when a client sends it. Recommended: accept a cell prefix only with
  a signed relay marker.
- **MCP tool sets** (§5).
