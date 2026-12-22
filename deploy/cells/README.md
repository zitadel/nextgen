# Cells: the router's rules

[`router.json`](router.json) is how one public origin reaches a deployment
with cells (ADR 103 §8, §11): the `platform` (`NEXTGEN_ROLE=platform`, with
its built-in cell `eu1` in the same process) and the remote cell `us1`
(`NEXTGEN_ROLE=cell`). The router is `apps/api/cmd/cloud-router`, the one
that routes the hosted cloud by `vercel.json`; this file uses the same
format. Each server still refuses the other side's paths with
`421 cell.misdirected`, so a wrong rule fails loudly instead of serving.

## Running it

```sh
cd apps/api && go build -o nextgen-router ./cmd/cloud-router
ROUTER_CONFIG=deploy/cells/router.json \
ROUTER_SERVICES=platform=http://platform:8080,us1=http://us1:8080 \
PORT=8080 ./nextgen-router
```

`ROUTER_SERVICES` must name both services: a rule whose service it lacks is
skipped, and its requests fall through to the platform.

## The rules

The first matching rule wins, in this order:

1. **Refused**: `/_cp/…` and `/_cell/…` answer the router's own `404`.
   These are the server-to-server calls (ADR 103 §7); a cell reaches the
   platform at `NEXTGEN_CELL_PLATFORM_URL`, on the internal network.
2. **A us1 project's search and secret**: `/api/v1/platform/search` with
   `?project_id=proj_us1_<id>` goes to us1, which holds what it searches. A
   bearer that is a us1 project's secret (`bearer_project`) takes
   `/api/v1/projects/query` and a us1 project's `role_assignments`,
   `members` and `invitations` to us1: only us1 can open the secret, and it
   forwards the access requests to the platform with its word for it (ADR
   103 §5).
3. **Platform**: `/api/v1/platform/…` (residencies, teams,
   `users/me/teams`, sessions), `/api/v1/mcp…`, `/api/v1/projects/query`,
   any project's `role_assignments`, `members` and `invitations`, and
   `/console/…` (sign-in and `runtime.json`; a server's default
   `console_path`, `/ui/console`, reaches the platform by rule 6). The
   API's root alias (the same paths without `/api/v1`) routes the same way.
4. **us1**: a `proj_us1_<id>` project's paths: `/api/v1/projects/{id}/…`
   (its claim window and completion and its MCP endpoint included),
   `/oauth/…` and `/.well-known/…` with the id as one segment.
5. **Create**, `POST /api/v1/projects`:
   - `?residency=us1` goes to us1; any other `residency` to the platform
     (eu1, or the platform's `400 proj.residency_unknown`);
   - else an `X-Client-Region` of `us` (any case) goes to us1;
   - else the platform's eu1. A signed-in person whose team's default names
     another cell gets a `307` to the same path with `?residency=` naming
     it, which the first rule then sends there. A named residency that
     still reaches another cell is `421 cell.misdirected`: the rule is
     wrong, and a redirect would only repeat it.
6. **Everything else** goes to the platform: probes, the OpenAPI document,
   IdP callbacks, `eu1` projects, and ids that name an unknown cell or none,
   which the platform answers with `421` or `404`.

Before forwarding, the router drops every `X-Zitadel-*` header the client
sent, such as `X-Zitadel-Cell-Assertion`, except `X-Zitadel-CSRF` (a cookie
session's writes) and `X-Zitadel-Login-Path` (the SDK proxy's login page).

`X-Client-Region` is the client's country as a load balancer in front sets
it (Google Cloud: `X-Client-Region: {client_region}`). Without one, as in
Docker Compose, the client sends it itself; it only picks a cell for a
create, so a spoofed value costs nothing.

## Rule format

`vercel.json`'s rewrites, plus what the router adds (see
[`main.go`](../../apps/api/cmd/cloud-router/main.go)):

- `has`: `{"type": "host" | "header" | "query", "key", "value"}`, all of
  which must match. `value` is an anchored regular expression over the
  key's first value; without it the key need only be present.
  `{"type": "bearer_project", "value"}` is the router's own: the bearer is
  a sealed token whose protected header names a project matching `value`.
  Nothing is decrypted; the cell checks the secret.
- `methods`: the methods a rule applies to.
- `destination`: `{"service": name}`, or `{"status": code}` for an answer
  of the router's own.
- `dropRequestHeaders` (an entry ending in `*` is a prefix) and
  `keepRequestHeaders`.

## Checks

`go test ./cmd/cloud-router` in `apps/api` checks every rule above, and
routes every operation of the OpenAPI document against `api.SideOfPath`
(`internal/api/side.go`): a path that side.go gives a cell must reach the
cell its id names, everything else the platform. Change a side in side.go
and this file together.
