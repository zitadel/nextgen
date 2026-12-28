# Plan: route cells with Google's global load balancer

**Status: steps 1 to 5 and 7 implemented, step 6 (the try-out) to do.** It
lives on its own branch on top of the cells prototype (PR 13,
`claude/project-thread-vzrkr8-pr13`). Nothing here goes into the stack's
branches until the try-out says it works. Step 7 is recorded in ADR 103
§12.

Where the implementation differs from the steps below:

- Step 1: the platform's built-in cell's secrets get the prefix too
  (`zs_eu1_…`); only the `local` cell of an `all` server gets none.
- Step 3: the generator is `nextgen-router cells-urlmap CELLS_JSON`, a
  command of its own beside `urlmap`. The URL map lists the cells and the
  backends with their cells, so OpenTofu and the router read only it.
  Priorities come in blocks per kind of rule, so a new cell adds rules
  without moving any.
- Steps 3 and 4: there is no `cells-nearest` and no `nearest`. Every create
  names its residency (ADR 103 §11, amended 2026-12-24), so nothing is
  routed by where the client is. `bearer_project` is removed with
  `router.json`.
- Step 5: the ID token transport sits under the cell's assertion, as its
  base, and the join uses it too. The service templates are in
  `cells-trial/services/`, not `release/services/`, and the trial's
  Cloud Run services keep invoker IAM off: Cloud Run checks an ID token
  only with invoker IAM on, which the load balancer's anonymous requests
  rule out on the same service (`cells-trial/README.md`).

## Goal

Adding a region (a cell, ADR 103) should be one entry in one list, then one
apply. Today it means hand-editing eight order-sensitive rules in
`deploy/cells/router.json`, naming the cell in `ROUTER_SERVICES` (a rewrite
to a service the router does not run is skipped silently), and touching
Compose, the bootstrap, preview cleanup and the tests.

On Google Cloud, the global external Application Load Balancer already does
what the router does at the edge: clients enter at the nearest Google
edge, and requests go straight to the region that holds the project. It does
not fail a region over: see [When a region is down](#when-a-region-is-down).
This plan routes cells with the load
balancer's URL map. The URL map is generated from one list of cells, and
the router stays only to run the same rules locally.

## What the URL map can match

Staging's load balancer is `EXTERNAL_MANAGED` with global scope
(`deploy/cloud/base/staging-lb.tf`). Per the Compute API v1
(`HttpRouteRuleMatch`, `HttpHeaderMatch`, `HttpQueryParameterMatch`):

- Paths: `prefixMatch`, `fullPathMatch` and `pathTemplateMatch`
  (`*`, `**`, `{var}`, at most 5 operators).
- Headers: `exactMatch`, `prefixMatch`, `suffixMatch` and `presentMatch`.
  `:method` is matched as a header.
- Query parameters: `exactMatch` and `presentMatch`.
- **No `regexMatch`.** Regular expressions are only for regional external,
  internal and Traffic Director schemes. Every rule below is a prefix, a
  template or an exact value.
- `headerAction.requestHeadersToRemove` takes exact names only.
- A route can abort with a status (fault injection, 100 %). This is not
  supported on the classic load balancer, and staging is not classic.

How each `router.json` rule maps:

| `router.json` rule | URL map form |
| --- | --- |
| `/_cp/…`, `/_cell/…` → 404 | prefix → abort 404 |
| `/platform/search?project_id=proj_us1_…` → us1 | **not expressible** (query regex): replaced by a project search path (step 2) |
| `/projects/query` with a us1 secret (`bearer_project`) → us1 | full path + header `Authorization` prefix `Bearer zs_us1_` (step 1) |
| a us1 project's `members`/`role_assignments`/`invitations` with a us1 secret → us1 | template `/api/v1/projects/*/members/**` (etc.) + the same header prefix |
| platform paths, access paths, `/console/…` → platform | prefix and template, priority above the cell prefixes |
| `/api/v1/projects/proj_us1_[^/_]+/…` → us1 | prefix `/api/v1/projects/proj_us1_` |
| `/oauth/…proj_us1_…`, `/.well-known/…proj_us1_…` → us1 | one prefix per known shape (`/oauth/proj_us1_`, `/.well-known/oauth-authorization-server/oauth/proj_us1_`, …) |
| `POST /projects?residency=us1` → us1 | full path + `:method` exact `POST` + query exact |
| `POST /projects?residency=<other>` → platform | full path + `:method` + query present |
| `POST /projects` with `X-Client-Region` matching `us` → us1 | **dropped**: a create names its residency, and one that names none goes to the platform, which refuses it |
| everything else → platform | default service |

Each cell needs three route rules (secret on access paths, project paths,
create with residency), each with a few match rules. The rules every cell
shares are written once.

Two behaviours change from the router:

- `proj_us1_a_b` (a name with no valid cell) used to go to the platform.
  The prefix now sends it to us1, which answers 404. Either way the answer
  is 404.
- An unknown cell (`proj_ap1_…` before ap1 exists) still falls through to
  the platform, which answers 404 or `421` naming a known cell.

## Target shape

- **One Cloud Run service per region**, holding only the server. The
  platform's service, in `europe-west3`, is `NEXTGEN_ROLE=platform` with
  the built-in `eu1`. Every other cell is `NEXTGEN_ROLE=cell`, with its own
  Cloud SQL, service account and secrets. Ingress is
  `internal-and-cloud-load-balancing`.
- **One global load balancer.** Each cell has a serverless NEG in its region
  and a backend service of its own. The URL map is generated from the cells list.
- **Cells reach the platform's `/_cp/v1` directly**, never through the load
  balancer, which aborts `/_cp` with 404:
  - the platform's `run.app` URL;
  - Direct VPC egress from the cell;
  - `roles/run.invoker` for the cell's service account;
  - a Google ID token in `X-Serverless-Authorization`, so the request's own
    `Authorization` and the cell assertion pass through untouched.
- **Local and Compose:** `nextgen-router` executes the same generated URL
  map. One rule set has two executors, and `pnpm e2e:cells` tests the rules
  production uses.

## When a region is down

Each cell runs in one region: one Cloud Run service, one serverless NEG in
its backend service, one Cloud SQL instance. The load balancer has nowhere
else to send a cell's requests, and must not send them to another cell,
which does not hold the project.

- **A cell's region is down:** that cell's projects are unavailable, their
  users' sign-ins included, and no project can be created there. Requests
  get the load balancer's `5xx`. Other cells and the platform go on.
- **The platform's region is down:** the projects of its built-in cell are
  unavailable, and so is everything the platform serves: the console, the
  sign-in of the people who manage projects, their access, teams and new
  claims. Other cells keep serving their projects' own traffic (end users,
  project secrets); a call with a platform person's credential gets
  `503 platform.unavailable` there, except a `GET` whose access answer is at
  most 60 s old (ADR 103 §6).
- **Recovery:** the cell serves again when its region does, with the data its
  database holds; no route changes. Nothing moves a cell to another region,
  and the trial's databases are zonal and have no backups configured, so a
  lost database is lost. A cell keeps what it owes the platform (deleted
  projects, `request.api` events) in its outbox and sends it once the
  platform answers.

Regional failover is future work and needs more than a second NEG: a replica
of the cell's database in another region of the same jurisdiction, a way to
promote it, and the service, its secrets and egress there too.

## Steps

Each step is one commit on this branch, with its own tests.

### 1. Sealed project secrets name their cell in clear text

The load balancer cannot read the JWE protected header (base64 JSON), so it
cannot route `bearer_project`. Give the cell a clear-text prefix.

- Format: `zs_<cell>_<jwe>`. Cell ids are `[a-z][a-z0-9]{1,15}` with no
  `_`, and a compact JWE starts with `eyJ`, so the split is unambiguous.
- Scope: only `TokenTypeProjectToken` and `TokenTypeProjectPreview`. These
  are the credentials that reach the platform's access paths and search by
  bearer. Cookies, refresh tokens and OIDC tokens are routed by their path
  already.
- `domain.Token.JWE` adds the prefix when `domain.ProjectCell(projectID)`
  names a cell. A project with no cell gets no prefix.
- One `domain.SplitSealedToken(raw) (cell, jwe string)` is used by
  `classifyCredential` (`internal/api/credential_sort.go`) and
  `ParseAndValidateToken` (`internal/domain/token.go`). A prefix whose cell
  is not the protected header's project's cell is refused with 401, before
  any key is read. The prefix is not in the AAD; this check binds it to the
  authenticated header.
- The prefix is optional on the way in, so nothing a client already holds
  breaks. A secret without it is read as today. Project paths route it by
  their path, which covers nearly every call a secret makes. Only the
  bearer-routed paths (a project's `members`, `role_assignments`,
  `invitations`, `/projects/query`, and `/platform/search` without
  `project_id`) need the prefix. There, an unprefixed secret of a remote
  cell's project reaches the platform, which answers
  `421 cell.misdirected` naming the cell, with a hint to rotate the
  secret. Rotating mints one with the prefix.
- Every server reader takes both shapes:
  - `classifyCredential` and `SideOfRequest` (`internal/api/side.go`) count
    the dots after the prefix;
  - `ParseAndValidateToken` decodes the header after the prefix;
  - `cloud-router`'s `bearer_project` (kept for local runs) does the same.
- Records are looked up by the payload's token id, not by a hash of the
  whole string, so the prefix changes nothing stored.
- Client compatibility, checked: the SDKs, the CLI and the console treat a
  project secret as opaque. `sdk-core/jwt.ts` only splits three-part JWTs.
  The Terraform provider tells a person's token from a secret by `zpat_` or
  two dots (`personShapedToken`), and a prefixed secret still has four
  dots, so it stays a secret. `zs_<cell>_` plus base64url is within RFC
  6750's `b64token` alphabet, so it is a valid bearer token. A fixed prefix
  also lets secret scanners find leaked secrets, as `zpat_` does.
- Tests: a table in `credential_sort_test.go` (prefix matches; prefix
  names another cell; prefix on a cell-less project; missing prefix on a
  cell project), `TestSealedTokensNameTheirProject` extended, and the cmd/server
  subtest from PR 11 ("a us1 secret on members …") run with the prefix.
- Check that no SDK or the CLI parses a project secret. `sdk-core/jwt.ts`
  splits three-part JWTs only. Expect no client change.

### 2. A project's search is served at the project's own path

ADR 103 §8 already says a project's search is served by its cell at
`/api/v1/projects/{id}/search`. The router fakes it with a query regex,
which the URL map cannot do.

- OpenAPI: add `searchProject` at `/projects/{project_id}/search` (same
  request and response as `search`) and regenerate. `search` with
  `project_id` naming another cell's project answers
  `421 cell.misdirected` naming the cell and the new path.
- `api.SideOfRequest` loses its query case. `SideOfPath` covers it.
- Console and CLI call the project path when they search one project.
- A project secret calling `/platform/search` without `project_id` is
  routed by its prefix (step 1), like `/projects/query`.
- Tests: the PR 11 subtest ("creates a team in a us1 project, finds it
  through us1's search") moves to the new path. The 421 case stays.

### 3. One cells list, and the URL map generated from it

- `deploy/cells/cells.json`, read by both Go and OpenTofu (`jsondecode`):
  - `platform`: `{ "region": "europe-west3", "builtin_cell": "eu1" }`
  - `cells`: `[{ "id", "jurisdiction", "region" }]`
- `cmd/cloud-router`:
  - `urlmap` gains a `cells` mode. It writes the route rules above from
    `cells.json` plus a fixed table of platform paths (moved out of
    `router.json`). The output adds `priority`, `headers` (exact, prefix,
    present, `:method`), `query` (exact, present) and `abort`.
  - The test evaluator `URLMap.decide` (`urlmap_test.go`) learns
    priorities, header and query matches and aborts.
  - `buildURLMap` refuses anything the global scheme cannot match
    (regex, header removal by prefix), as it refuses `has` today.
- Agreement tests, ported from `cells_test.go` to the generated map:
  - the 63-case table, minus the `X-Client-Region` and `project_id` query
    cases, plus the new search path and the prefixed secrets;
  - `TestCellsRouterAgreesWithSideOfPath`: every operation in the
    embedded OpenAPI document × 6 kinds of id, at `/api/v1` and at the root,
    must reach the side `api.SideOfPath` and `domain.ProjectCell` say;
  - the same with **two** remote cells in the list (`us1`, `ap1`), so a
    second cell is tested without anyone writing its rules.
- A golden file `deploy/cells/urlmap.json`, regenerated with
  `go test ./cmd/cloud-router -update` and checked for drift, as
  `staging-routes.json` is today.

### 4. The same rules locally

- `nextgen-router` takes `ROUTER_URLMAP=/etc/nextgen/urlmap.json` as an
  alternative to `ROUTER_CONFIG`. It executes the URL map with the
  evaluator from step 3, moved out of the test file. Services come from
  `ROUTER_SERVICES`.
- The router refuses to start when the URL map names a backend that
  `ROUTER_SERVICES` lacks. That silent skip is the friction this plan
  removes.
- The router removes the exact header names the URL map's
  `requestHeadersToRemove` lists: `X-Zitadel-Cell-Assertion` and
  `X-Zitadel-Cell-Vouch`. The servers already verify both (the assertion's
  signature, and `vouch_sha256` in it) and never take `X-Zitadel-Invoked-By`
  from a header, so this is defence in depth, not the boundary.
- Compose mounts `urlmap.json`. `pnpm e2e:cells` passes unchanged.
- `router.json` is deleted.

### 5. Google wiring, in a sandbox root

All of this is in a new OpenTofu root, `deploy/cloud/cells-trial/`, against
the preview project. `base/` and staging are untouched until the try-out is
done.

- `cphttp`: an opt-in transport (`NEXTGEN_CELL_PLATFORM_AUTH=google`) that
  fetches an ID token for the platform URL from the metadata server and
  sets `X-Serverless-Authorization`. It wraps the signing transport, so the
  assertion still covers method, path and body. Tests use a stand-in
  metadata server.
- `cells-trial/`, with `for_each` over `cells.json`:
  - per cell: a Cloud SQL instance (smallest tier), a service account, a
    secret for the database URL, the master key and the join token, a
    serverless NEG and a backend service;
  - the global address, the certificate (or the `run.app`-less IP for the
    trial), the URL map from `urlmap.json`, the HTTPS proxy and the
    forwarding rule;
  - a VPC with a subnet per region for Direct VPC egress, and invoker
    grants for every cell's account on the platform's service.
- Cloud Run services stay with the deploy scripts (`deploy/cloud/AGENTS.md`):
  a `cells-trial/deploy.sh` renders `release/services/cell.yaml` once per
  cell and `platform.yaml` once.

### 6. Try it

Manual and in the preview project. It needs your go-ahead, because it
creates billable resources.

1. `tofu apply` in `cells-trial/` with `cells.json` = platform + `us1`
   (`us-east4`).
2. Deploy the platform, add `us1` on it from a platform admin's console
   session, store its join token in its secret, and deploy `us1`.
3. Run `pnpm e2e:cells` with `CELLS_URL` pointed at the load balancer.
4. **Add `au1`** (`australia-southeast1`): one list entry, `tofu apply`,
   the same console step for `au1`, and deploy. Then run the e2e against
   au1 too. This is the experiment: count the steps and the files touched.
5. `tofu destroy`.

Done when the e2e passes through the load balancer for us1 and au1, and
adding au1 touched only `cells.json` plus the join token.

### 7. Every request names its owner

A local test session behind the router found three high findings, each a
request the URL map could not route or a platform path that needed a
cell's data. Step 7 fixes the cause, not the three symptoms (ADR 103 §12):

- **The rule.** A request that acts on a project's data names the project
  in its path; every other request is the platform's or any server's.
- **The checks.** `cmd/server/routes_test.go` holds every pattern the
  server mounts to it, and `internal/api/owners_test.go` every OpenAPI
  operation. A new route that names no project fails until it is put under
  its project or listed with its side and the reason.
- **IdP callback.** `/__nextgen/idp/{project_id}/{slug}/callback` for a
  project whose id names a cell; the URL map routes it like the project's
  API. The old path stays for projects created before cells, and a server
  that gets one there for another cell's project answers `303` to the
  project's own path.
- **MCP.** A project's own endpoint, `/api/v1/projects/{project_id}/mcp`,
  is served by its cell and acts on that project alone. The platform's
  `/api/v1/mcp` keeps its own tools and every project's access, and names
  the project's endpoint when a call for another cell's project is `421`.
- **MCP sign-in.** The project's endpoint publishes its own
  protected-resource metadata (RFC 9728), served by its cell and naming
  the platform's issuer. The platform issues a token whose audience is
  that one endpoint (RFC 8707 `resource`), and the cell takes it there and
  nowhere else.
- **Invitations.** Their metadata is sealed with the platform project's
  key: an invitation is the platform's data (ADR 103 §4).

Checked in the local lab (platform with eu1, us1, ap1 behind the router):
invitations to all three cells, callbacks on both paths and both prefixes,
the project MCP endpoint with a PAT and with a project secret on all three
cells, and the platform's MCP for each. 42 of 42 checks pass. A second
script signs a person in as an MCP client does: the `401` names the
project's metadata, the metadata names the platform's issuer, the platform
issues a token for the us1 project's endpoint, us1 runs a tool with it, and
the token is refused on another us1 project, an ap1 project, the platform's
MCP and the API. 12 of 12 checks pass.

Not built yet: forwarding a project's access tools from its endpoint to
the platform.

## Folding back into the stack

| Step | Lands in |
| --- | --- |
| 1 prefix | PR 2 (sealed tokens name their project) |
| 2 project search | PR 11, or a new PR before it |
| 3 list and URL map | PR 11 (replaces `router.json`) |
| 4 router runs the URL map | PR 11 and PR 12 (Compose) |
| 5 `cphttp` Google ID token | PR 7 (cell role); the OpenTofu goes in a new PR after 13 |
| 7 IdP callback path, project MCP endpoint, invitation key, route checks | PR 7 (cell role) for the server, PR 11 for the URL map rule |
| ADR 103 §8, §11 and §12 amendments | PR 0 |

## Out of scope

- Self-describing join tokens and `zitadel platform cell add`. They are
  wanted, but separate.
- Vercel. Production's edge is `vercel.json` rewrites. This plan is for the
  Google deployment (`CLOUD_PRODUCTION`).
- Moving `eu1` into a database of its own.

## Open decisions

1. **A GCP project per cell, or one project?** ADR 103 §9 wants each
   production cell isolated with only its own secrets. On Google that
   means a project per cell and a Shared VPC for egress. The trial uses one
   project.
2. **The prefix on every sealed bearer, or only project secrets?** Project
   secrets alone are enough for routing today.
3. **Keep `nextgen-router` at all?** With step 4 it is a local stand-in
   for the load balancer. Compose could instead use Envoy with the same
   rules, but that is a second translation to keep in step.
4. **Chain a platform person's sign-in into a cell (RFC 10092)?** The
   platform's authorization server exchanges a person's token (RFC 8693)
   for a short-lived JWT grant whose audience is one cell's authorization
   server; the cell checks it against the platform's JWKS, maps the
   subject and issues its own token for the project (RFC 7523), with no
   refresh token. A cell would check a signature instead of asking
   `/_cp/v1/authorize` every 10 s, never see the platform's credential,
   and the same grant could replace the word a cell gives for a project
   secret. It costs a token per cell in the console and CLI, and a role
   removed lasts until the cell's token expires. Recorded as an option in
   ADR 103 "Open", to decide with Zitadel's own OAuth.
5. **URL map size.** Each cell adds three route rules plus their match
   rules. Check the path matcher's route rule quota before the list grows
   past a handful of cells.
