# ADR 104: Cells Ask the Platform Who Is Calling

> **Status:** Proposed
> **Date:** 2026-12-14
>
> **Amendment (2026-12-16):** the prototype's decisions, recorded in
> [§11](#11-amendment-2026-12-16-what-the-prototype-builds): projects are
> created in a cell and claimed on the platform, every project id carries
> a cell, the private protocol stays until Zitadel's own OAuth replaces it.
>
> **Amendment (2026-12-19):** every request names its owner, recorded in
> [§12](#12-amendment-2026-12-19-every-request-names-its-owner): the IdP
> callback and a project's MCP endpoint name their project, data the
> platform keeps is sealed with the platform's key, and two tests hold
> every route to its side.
>
> **Amendment (2026-12-24):** every create names its residency, recorded in
> [§11](#11-amendment-2026-12-16-what-the-prototype-builds): no team
> default, no nearest cell and no redirect choose one.
> **Context:** The hosted cloud needs customer projects stored in more than
> one region. Each region runs a cell: a server with a database of its own.
> The people who manage those projects are the platform's. A cell has to
> know who a person is without holding the platform's data, and a call
> has to reach the cell that holds its project. Self-hosted servers must
> keep working as one process on one database.
> **Amends:** [ADR 029](029-cryptography-secrets-and-key-lifecycle.md)
> "Tokens" under Encryption Decisions (a sealed token names its project in
> its protected header);
> [ADR 053](053-cross-project-principals.md) §2, §3, §4 and §8 (with cells,
> a platform principal's grants on a project live in the platform's
> database, are expanded there and take effect on cells within §6's bound;
> the authorization paths are those of §3);
> [ADR 075](075-platform-operators.md) §3 and §5 (deactivating a platform
> admin ends their access on cells within §6's bound; a cell sends the
> `request.api` events of platform people to the platform, §4);
> [ADR 087](087-search.md) §6 (in a deployment with cells, a search names
> its project, §8);
> [ADR 092](092-mcp-server.md) §1, §3 and §8 (a project's tools are served
> at the project's own MCP URL, which is the resource a token is issued
> for);
> [ADR 095](095-personal-access-tokens.md) (a revoked PAT stops working on
> a cell within §6's bound);
> [ADR 101](101-project-in-the-path-and-the-platform-tree.md) §1 (search,
> §8) and §3, the MCP bullet (a project's tools take their project from the
> URL).
> **Related:** [ADR 073](073-session-cookie-per-project.md),
> [ADR 075](075-platform-operators.md),
> [ADR 080](080-incoming-trace-context.md),
> [ADR 094](094-project-permission-model.md),
> [ADR 098](098-root-account-and-platform-admins.md),
> [ADR 099](099-roles-at-every-level.md),
> [ADR 100](100-hosted-cloud-platform.md)

## Context

- Today one server and one database hold the platform project and every
  customer project. ADR 101 put the project in every path, so an edge can
  tell from the URL alone which project a call is for, and the platform's
  own operations sit under `/api/v1/platform/…`.
- The resolver decides access with one SQL statement per question. List
  filters and `ListObjects` join role assignments, team membership edges
  and the resource scope index of the project in one query. Whatever is
  split across databases has to leave that join intact.
- Roles form a hierarchy (ADR 099): a role on the platform holds on every
  project, a role on a team holds on every project the team holds, a role
  on a project holds on its resources. The two upper levels are about the
  person; the two lower ones are about the project.
- A person's credential (console session, access token, PAT) belongs to
  the platform project and is sealed or stored there. A customer project's
  own credentials (project secrets, its end users' sessions) belong to
  that project.
- An earlier build (December 2026, kept on a branch, never merged) let
  cells read a replica of the platform's database. It made every cell
  hold every platform row, a login on the platform's copy and the means to
  unseal its keys, and every change to a platform table took two
  releases. Residency is promised for customer projects only, not for the
  platform's own data (decided 2026-12-06).

## Decision

Decided by the product owner on 2026-12-14: the cell is in new project ids
and projects never move (§8); the platform's graph holds everything about
platform people, their roles on customer projects included (§2, §4); the
revocation bound (§6); cells inside the platform's trust boundary (§9);
the hosted cloud's first step (§10). The rest of this record follows from
those and is proposed.

### 1. One binary, three roles

`NEXTGEN_ROLE` selects what a server is:

| Role | Serves | Database |
|---|---|---|
| `all` (default) | everything, as today | one, holding the platform and every project |
| `platform` | `/api/v1/platform/…`, project create and list (`POST /api/v1/projects`, `/api/v1/projects/query`), a project's access (`/api/v1/projects/{id}/role_assignments`, `/members`, `/invitations`), `/api/v1/mcp`, console sign-in; optionally a built-in cell | the platform's: people, sessions, tokens, PATs, teams, team roles, platform roles, every role a platform person or team holds on a project, invitations, the registry of projects, the cells |
| `cell` | the rest of the projects it holds: `/api/v1/projects/{id}/…`, `/oauth/{id}/…`, their IdP callbacks and MCP | the cell's: those projects, their own users, sessions, teams, flows, resources and events |

Self-hosters run `all`. The registry of projects exists in `all` too,
written in the same transaction as the project, so a self-hoster can later
run `all` as `platform` and add a cell without moving data. A release
before the registry wrote no entries, and nothing adds them later: data of
such a release is not migrated, and a server starts on an empty database. A
self-hoster
who wants regions runs one `platform` and `cell` servers that join it,
from the same binary.

### 2. Two graphs: the platform's people, and each project's own

The authorization model is one catalog, but its rows fall into two graphs
that never point into each other:

| Graph | Holds | Lives in |
|---|---|---|
| The platform's | platform people, agents and teams; their team memberships and team roles; their platform roles; the role each holds on a customer project, including which team holds it | the platform |
| A project's own | the project's own users, teams and grants, the resources and their scopes | the project's cell |

The hierarchy of ADR 099 (a role on the platform holds on every project, a
role on a team holds on every project the team holds) is evaluated in the
platform's graph. A cell's graph (its assignments and membership edges)
holds no platform user, team or agent id. A platform id still reaches a
cell's data as an opaque name, never as an edge: an event's actor and
`actor_home_project_id` (ADR 053 §8), a release's `created_by`. A cell
never resolves such an id; events answer with ids, and a listing that
expands a principal (`expand=principal`) is served by the platform, so no
call for names is needed.

The project no longer carries its holding team: `getProject` drops
`team_id` and `owning_team_id`, and the holding team is read on the
platform (the project's members, `listMyProjects`).

### 3. The one question a cell asks

When a platform credential calls a project's path on a cell, the cell sends
the credential, the path's project and the client's address to the
platform (`POST /_cp/v1/authorize`), with the endpoint it came through
(the API or the project's MCP endpoint, since a token issued for MCP is
taken only there), and gets back:

- **the principal:** who the person or agent is, whether they are active,
  the token's scopes and ceiling, the token's id and type (for the event's
  actor), the session id, when the answer expires, and for a token bound to
  its client's key the key's thumbprint. The server that took the request
  compares it with the request's DPoP proof, since only that server knows
  the method and URL the proof signs;
- **the grant set on that project:** rows of `(relation, path,
  expires_at)`, already reduced to a relation on the project. The path is
  ADR 053 §8's `direct`, `team` (a team the principal is in holds the
  role) or `owning_team` (a role on the team holding the project), or
  `platform_admin`. A platform admin's set holds `admin` with that path; a
  person with no role gets an empty set. The first three are new values of
  `metadata.authorization.path`, which records only `platform_admin` today.

The cell decides on its own, with the resolver it runs today. Roles of
platform people are project-wide, so for a platform principal the cell runs
only the project-scoped closure arm of the query, over the grant set as a
`VALUES` list, and the cell's catalog turns a project relation into what it
allows on the project's resources. The arms that read platform rows (the
user's status in their home project, home-project membership, team roles
and the holding team's row, the platform-admin check) are skipped: the
answer's `active` and grant set replace them. A non-platform path wins over
`platform_admin`, in ADR 075 §3's order. Checks, footholds (403 against
404), list filters and `ListObjects` answer as in `all`, and event
metadata keeps the path. The platform and its cells run the same catalog,
since they ship from the same release.

The seam is one interface, `PlatformAuthority`. `all` and `platform`
answer from their own database; `cell` calls `POST /_cp/v1/authorize`. A
contract suite runs the resolver's tests against both, the HTTP one
against an in-process platform, so they cannot drift.

The platform answers only for a project placed on the calling cell
(`403 cell.not_placed`), and takes nothing about the caller from the cell
but the credential, the path's project, the endpoint and the client's
address.

### 4. A project's access is the platform's

Everything about who of the platform may act on a project is platform
data, written and read on the platform:

- `/api/v1/projects/{id}/role_assignments`, `/members` and `/invitations`
  are served by the platform (§8 routes them there). Their principals are
  platform users and teams already (ADR 053 §2's rule); the platform
  validates them, keeps a team holding each project, and records the
  events. The rule that a holding team keeps an active admin
  (`proj.last_owner`, raised on team membership and team role changes) is
  already the platform's, since teams are. Invitations are accepted on
  `/api/v1/platform/invitations/accept`, as today.
- `listMyProjects` is one query on the platform: the registry and the
  person's roles. The registry keeps the project summary the list answers
  with (name, origins, timestamps); a cell sends it when it changes
  (`POST /_cp/v1/projects/{id}/summary`, signed). Fields only a cell knows
  (the password hash policy) leave that list.
- A project's claim stays on the cell, where its project secret is
  checked. Completing it sends the person's credential and the team to the
  platform, signed; the platform checks the person admins that team (a
  grant set is empty before the claim) and records the team as holding the
  project.
- Deleting a project is served by its cell, which then tells the platform
  to drop the registry entry and every role on it. The cell keeps that
  call in an outbox and retries it until the platform answers.
- The `request.api` event of a platform person's call (ADR 075 §5) belongs
  to the person's home project, which a remote cell does not hold. The
  cell queues it in the same outbox and sends it to the platform in
  batches (`POST /_cp/v1/events`, signed); an outage delays it, never
  drops it.
- Roles on a project are project-wide today. A role on one resource of a
  project for a platform person, if it comes, stores the resource's id on
  the platform and needs the cell to confirm the resource exists.

The project's own event list does not show access changes; the platform's
does. Whether the platform also writes them into the project's cell is
open. The calls a project's secret makes on its access are in the
project's own list: the cell that takes such a call and forwards it (§5)
writes its `request.api` event, and the platform writes none, since it
answers nobody for the events of a project on another cell.

### 5. How a cell sorts a credential

After §8's check of the path's cell, before decrypting anything, in this
order:

| Credential | Tell-tale | Answer |
|---|---|---|
| `zpat_…` | prefix | asked of the platform |
| A signed token (three parts) | `iss` (read unverified, only to route) | the platform's issuer: asked of the platform; any other: `401` |
| A sealed token, bearer or cookie, naming the platform | the platform's id in its protected header | asked of the platform |
| A sealed token naming another project | a project id in its header that differs from the path's | `403 auth.project_mismatch`, nothing looked up |
| A sealed token naming the path's project | the path's project id in its header | decrypted and checked by the cell |

The header names the project, not whether the token is a session or an
access token, so a mismatch found before decrypting is always
`auth.project_mismatch`. `sess.project_mismatch` keeps its place after the
session is read, on `/sessions/me` and `/users/me`.

The refusal does not depend on what is inside the token. A cell that holds
the other project may still open a refused secret, only to record the
refusal in that project's events.

Every token a project seals carries its project id in the JWE protected
header, which the content encryption authenticates, so it cannot be
swapped. Tokens sealed before this record have none. A remote cell never
issued one and refuses them; the default cell (the built-in `eu1` in the
hosted cloud, every `all` server) takes them as today until they expire
or are reissued.

A per-client-address limit sits in front of the call to the platform.
CSRF checks stay in the cell.

A project's secret can only be opened by its cell, but a project's access
is the platform's (§4). So a secret's requests on its project's access
paths (`role_assignments`, `members`, `invitations`) and on
`/projects/query` (the secret's own project) go to the secret's cell: the
router reads the sealed token's protected header, as the table above does,
and sends a secret of a `proj_us1_…` project there. The cell serves
`/projects/query` itself. It opens the secret and forwards an access
request to the platform, with its word for the secret in
`X-Zitadel-Cell-Vouch` (the project, the secret's type, id, scopes and
expiry, and the SHA-256 of the bearer). The request's assertion (§7) signs
the word with the method, path, query and body. The platform takes the
word only on that project's access paths, from the cell the project is
placed on, for the bearer the request carries. It then serves the request
as from the secret, holding on the project what every project's secret
holds from its creation (`project.admin`, limited by the secret's scopes).
The cell records the call with the status the platform answered (§4).
That row is the cell's, so the platform does not read its own. The built-in
cell takes the same way, in memory. Any other credential on these paths
is the platform's, and the cell answers it `421` naming the platform.

### 6. Caching, and what a revocation waits for

- A cell keeps the platform's answer in memory for `cache_for` (10 s),
  keyed by an HMAC of the credential, under a key the cell process keeps
  to itself, and the project, never past the credential's expiry. Refusals are kept 1 s; errors never. Nothing pushes
  invalidations to cells.
- A create that a cached answer refuses, because it does not hold the named
  team, the person's admin role on it or the named cell, is asked about once
  more: a team created a moment ago can hold a project at once.
- A sign-out, a revoked PAT, a role on a project removed, a person removed
  from a team, a platform role removed or a person deactivated takes
  effect on cells within **10 s**. On the platform's own paths it takes effect at once.
- When the platform cannot be reached within 800 ms, a request with a
  platform credential gets `503 platform.unavailable` with `Retry-After`,
  never 401 or 403, so nobody is signed out by an outage. Only a `GET`
  whose answer is cached and at most 60 s old is still served; every
  write gets the 503. So a revocation may take **60 s** to stop reads
  while the platform is down.
- A customer project's own traffic (its end users, its secrets) never
  waits on the platform. When the platform is down, nobody manages
  projects in any region; customers' sign-ins go on everywhere.

### 7. Cells are enrolled, and every call is signed

1. A platform admin adds a cell from their own session (the class of
   ADR 098's `/platform/admins`): `zitadel platform cell add us1
   --jurisdiction us --url https://…`, `POST /api/v1/platform/cells`. The
   platform records it `pending` and answers a one-time join token
   (15 minutes, single use, stored as a hash).
2. The cell starts with `NEXTGEN_ROLE=cell`, its id, the platform's URL,
   the platform's public key and the token, makes an Ed25519 key pair and
   calls `POST /_cp/v1/cells/join` with the token and its public key.
3. The platform stores the key and marks the cell `active`.

Every call between the platform and a cell carries a short assertion
signed by the sender: issuer, audience (the receiver), expiry at most
60 s (30 s skew allowed), a `jti`, the method, the path and the body's
SHA-256. A receiver keeps the `jti` of a write in its database until it
expires. A cell rotates its key with `POST /_cp/v1/cells/{id}/keys`,
signed with the old one, with an overlap. `/_cp/v1/…` is rate-limited
per cell and per client address behind it.

The calls are a fixed list. A cell asks the platform: `authorize` (§3),
`projects/{id}/summary`, the claim's completion, a project's deletion and
`events` (§4), `cells/join` and `cells/{id}/keys`. The platform asks a
cell: create a project (`PUT /_cell/v1/projects/{id}`, idempotent by id)
and abandon one.

A cell is `pending`, `active`, `draining` or `retired`. New projects go
only to `active` cells; `retired` cells are refused. An anonymous create
brings no credential, so nothing the platform answers about it says where
projects go: before one, the cell asks the platform about itself
(`POST /_cp/v1/cells/state`, signed) and keeps the answer 10 s. A cell
that is not `active` refuses it with `400 proj.residency_unknown`, naming
the residencies to choose from. When the platform cannot
answer, the cell's last answer stands; a cell that never got one creates
the project, which stays unclaimed until the platform is back.

`/_cp/v1/…` and `/_cell/v1/…` are server-to-server paths outside the
public OpenAPI document; this record is their reference, and they change
with the release that serves both sides. The `residency` field, the
`cell.*` errors and `platform.unavailable` are new to the public API.

### 8. A project call reaches its cell, or no cell

- **The cell is in the id.** A project created in a deployment with cells
  gets `proj_<cell>_<ulid>` (`proj_eu1_01J…`), and every id check takes
  that shape. The edge routes it with a static rule. A project never moves
  between cells; one that has to is exported and created again under a new
  id. An id without a cell (every project created before this record,
  every project of an `all` server) belongs to the default cell.
- **The edge** sends `/api/v1/platform/…`, `POST /api/v1/projects`,
  `/api/v1/projects/query`, a project's `role_assignments`, `members` and
  `invitations`, `/api/v1/mcp` and console sign-in to the platform, and
  every other path naming a project to that project's cell: the API,
  `/oauth/{id}`, its well-known documents, its IdP callbacks and its MCP
  endpoint. It drops `X-Zitadel-*` headers a client sent.
- **IdP callbacks name the project:** the callback becomes
  `/idp/{project_id}/{slug}/callback` (served under the same `/__nextgen`
  prefix as today). Customers register the new redirect URI.
- **A project's MCP tools** are served by its cell at
  `/api/v1/projects/{project_id}/mcp`, with the same `/x/{set}` and
  `/readonly` suffixes, and take their project from the URL. That URL is
  the resource (RFC 8707) a token for a project's tools is issued for. A
  tool whose
  operation the edge routes to the platform (a project's roles, members,
  invitations) is sent on to the platform as the edge would send it.
  `/api/v1/mcp` on the platform keeps the platform's own tools. The
  platform relays no project's data, so a project's data never crosses
  into another region on its way.
- **A cell, before any lookup:** an id whose cell is another cell gets
  `421 cell.misdirected` naming that cell, read from the id alone. A
  project the cell does not hold gets `404`, like one that does not
  exist. A cell relays one thing only: its own project's secret on that
  project's access paths, to the platform, with its word for it (§5).
- **Project create** (`POST /api/v1/projects` with `residency`): the
  platform picks an active cell of that jurisdiction, mints the id,
  records the project `reserving`, asks the cell to create it (idempotent
  by id; the cell writes the project and its keys and answers with the
  project's secret), then, in one transaction, marks it `active` and, when
  a person creates it, records their team as the one holding it. A
  project created before sign-in has no holding team until it is claimed.
  A retried create whose first answer was lost gets no secret: the cell
  never mints a second one, and the platform abandons that id and creates
  under a new one. A sweeper settles a create that stopped half way. In
  `all` it is one transaction, as today.
- **Search names its project.** `POST /api/v1/platform/search` searches
  the platform's data; a project's search is served by its cell at
  `/api/v1/projects/{id}/search`. Searching the newest 10 of a person's
  projects at once (ADR 087 §6) reads, on the platform, only those of its
  built-in cell; the answer names the others in `other_cell_project_ids`
  and marks every type incomplete, and the console searches each of them
  at its own path, so the platform still calls no cell.

### 9. What a cell can see

A platform credential reaches the cell as the client sent it, so a cell
could replay a person's console session. Cells the hosted cloud runs are
inside the platform's trust boundary; their own keys limit what a cell
can claim, not what it sees. A cell run by someone else (in a customer's
own cloud) needs the console and CLI to exchange the credential at the
platform for one bound to that project and cell first; that is not part
of this record.

In the hosted cloud every production cell is a Vercel project of its own
with only its own secrets, since the services of one Vercel project share
their environment.

### 10. The hosted cloud's first step

Today's server in `fra1` and its database become the `platform` role with
a built-in cell `eu1`: same data, same ids, no migration, and `eu1` is the
default cell. `eu1` asks the platform through the same HTTP contract over
an in-memory transport (same encoding and checks, no network), so the
HTTP path is used by every EU request. It enrolls itself when the platform
first starts, as §7 says; a start that stopped on the way is finished by
the next one, which replaces the unused join token, or signs with the key
the platform took already. The first remote cell is `us1` in
`iad1`, a Vercel project with its own PlanetScale database.

`eu1` shares the platform's database and secrets, so EU projects do not
get the separate database and secrets `us1` has. Moving `eu1` into a
database of its own is a migration for later.

### 11. Amendment (2026-12-16): what the prototype builds

These decisions replace the parts of §1 to §10 they contradict.

- **The private protocol stays for now.** Cells enroll and sign their
  calls as §7 says. Zitadel's own OAuth (client credentials with
  `private_key_jwt`, introspection with roles, audience-bound tokens,
  ADR 082 steps 5 and 6) replaces it later. Until then every question a
  cell asks the platform goes through the one `PlatformAuthority`
  interface, and the signing code stays in its own package, so the swap
  touches nothing else.
- **Every project id carries a cell.** Every server has a cell id, `all`
  included (`NEXTGEN_CELL_ID`, `local` by default for `all`). The server
  stores it in its database on first start and refuses to start when the
  configuration names another. Every project id is `proj_<cell>_<ulid>`;
  an id without a cell is refused, except by a server of the default cell
  (`local`): an `all` server upgraded from a release before cells holds the
  projects that release created, and serves them under their ids.
  `proj_platform` is the one exception: it belongs to the platform, never
  to a cell. Deployments with cells start from an empty database, so no id
  is rewritten. A move between cells, when it
  comes, keeps the id: the registry records the new cell and the edge
  checks a map of moved projects before its static rule.
- **Projects are created in a cell and claimed on the platform.** This
  replaces §8's create. `POST /api/v1/projects` goes to the cell its
  `?residency=` names. The
  cell mints the id, writes the project and answers with its secret,
  which never leaves the cell. An anonymous project stays unclaimed and is
  deleted when ADR 046's 14-day window closes. Before it deletes, the cell
  asks the platform which team holds its projects it believes unclaimed
  (`POST /_cp/v1/projects/holders`, signed): a claim the platform recorded
  but whose answer the cell lost is recorded on the cell instead, and while
  the platform cannot answer nothing is deleted. The cell asks on every run
  of the job, so it also learns of such a claim within the job's period. For a person who is signed
  in, the cell completes the claim on the platform in the same request; a
  claim that is refused or cannot reach the platform leaves the project
  unclaimed, and the answer says so. The platform learns of a project at
  its claim, records it in the registry with its holding team, and checks
  the team's limits there.
- **Every create names its residency; a wrong cell is `421`** (amended
  2026-12-24). A create without `?residency=` is refused with
  `400 proj.residency_required`, which lists the active cells, whether or not
  a person is signed in. Until then a team had a default residency, a create
  without one was redirected there (`307`), and an anonymous one went to the
  cell nearest the client. A project never moves, so a person who did not
  notice where it went could only create it again: the choice is theirs to
  make, and nothing makes it for them. The CLI asks for it at a terminal and
  refuses a run that cannot be asked; the console preselects none. A residency
  no active cell has is `400 proj.residency_unknown`. A request that says where
  it goes, by its residency or by the cell in a project id, and still
  reaches another cell is `421 cell.misdirected`: the edge has a wrong rule
  or the client used one cell's own address. The MCP endpoint calls the API
  in its own process and cannot reach another cell, so `createProject` there
  answers that nothing was created and where the project belongs. A server
  without cells takes no residency. A project read answers its residency, so
  a client need not read it from the id: a server without cells mints ids
  that name a cell too.
- **Every server-to-server call runs from a cell to the platform.** With
  create on the cell, the platform calls no cell (§7's `/_cell/v1` is not
  built); only cells sign, and only the platform verifies.
- **Platform accounts live with the platform.** Data residency covers a
  project's data. People, teams, sessions and PATs of the platform stay in
  the platform's region.
- **The prototype runs in Docker Compose on SQLite**: a router, a platform
  with built-in eu1 and a remote us1. The hosted cloud's cells run on
  Google Cloud, and `cmd/cloud-router` carries §8's static routing rule.
- **Self-hosted cells are not part of the prototype.** `all` stays the
  default and its behavior is unchanged apart from the project id's shape.
- **A grant may name a scope.** §3's rows are `(relation, path,
  expires_at)` with an optional scope: a team or a resource of the
  project, and its id. No operation gives a platform person a role on one
  team or resource of a project, but the schema and the resolver allow
  it, so the grant set carries it and a cell answers such a grant as `all`
  does.

### 12. Amendment (2026-12-19): every request names its owner

A try-out of §8 and §11 behind a router running §8's URL map found three
requests the edge could not route: an IdP callback (its path named no
project), an invitation to a remote cell's project (the platform sealed its
metadata with the project's key, which only the cell holds) and a tool call
on the platform's MCP endpoint for a remote cell's project (the platform
answered `421` inside the result). Each broke one of two rules this record
assumed and did not state. These decisions state them and replace the parts
of §8 they refine.

- **Every request names its owner in its path.** A request that acts on a
  project's data names the project in its path, where the edge reads it
  (§8); every other request is the platform's, or is answered by whichever
  server gets it (the probes, the OpenAPI document, the operators'
  triggers, CSP reports). A project id in a query or a body does not route:
  the one operation that takes one, `POST /api/v1/platform/search`, is the
  platform's, and answers `421` naming the project's cell.
- **Two tests hold every route to this.** One walks every pattern the
  server mounts (`cmd/server/routes_test.go`), the other every operation
  of the OpenAPI document (`internal/api/owners_test.go`). A route that
  names no project fails unless it is listed with its side and why no
  project's data needs its cell there. A third (`cmd/cloud-router`)
  already holds the URL map to the servers' own sides.
- **Data is sealed with the key of the side that keeps it.** A project's
  access is the platform's (§4), so an invitation's metadata is sealed
  with the platform project's key. One sealed with the project's key
  before is still read, by the key its value names.
- **IdP callbacks.** A project whose id names a cell registers
  `/__nextgen/idp/{project_id}/{slug}/callback`, and the URL map sends it
  to that cell. A project whose id names no cell (created before cells)
  keeps `/__nextgen/idp/{slug}/callback`, which its providers have
  registered. A server that gets a callback on that path whose state names
  another cell's project answers `303` to the project's own path on the
  same origin, relative, so an SDK's proxy keeps it on the app. Only the
  browser carries the code on; nothing of it is read or kept. A server
  answers `421` to a project's callback path of another cell.
- **A project's MCP endpoint is its cell's.** `/api/v1/projects/{id}/mcp`
  lists the operations under the project's own path that its cell serves,
  and acts on that project alone: a call that leaves `project_id` out
  means it, and one that names another project is refused. A project's
  access tools stay on the platform's `/api/v1/mcp`, which serves them for
  every cell's project (§4); §8's forwarding of them from the cell is not
  built. A project tool on `/api/v1/mcp` for another cell's project answers
  `421` and names the project's own endpoint.
- **A project's MCP endpoint is a resource of its own.** Its cell serves
  its protected-resource metadata (RFC 9728) at
  `/.well-known/oauth-protected-resource/api/v1/projects/{id}/mcp`: the
  resource is the endpoint's URL and the authorization server is the
  platform's issuer, so a standard MCP client that holds no credential
  signs the person in at the platform and asks for a token naming that URL
  (RFC 8707). The platform's issuer accepts such a `resource` only for an
  id that names a cell, and the token's audience is that one URL. The cell
  takes it on that project's endpoint alone, and asks the platform about it
  with endpoint `mcp` and the project (§3); the platform answers only when
  the audience is that project's endpoint. The same token is refused on
  another project's endpoint, on `/api/v1/mcp` and on the API. The
  endpoint also takes a project secret, a PAT, and a token issued for
  `/api/v1/mcp`. No token chaining (RFC 10092) is needed for this: the
  person signs in once, at the platform, for the project they named.
- **The platform never calls a cell** (§11) still holds. Where the
  platform needed a cell's key or data, the data was the platform's, and
  it now uses its own key; where a request needed the cell, it now names
  the cell's project so the edge sends it there.

## Consequences

### Positive

- A cell holds no platform data, login or key, and its graph no platform
  id; platform ids reach it only as opaque actor names.
- The hierarchy of roles is evaluated in one graph, on one database: a
  platform admin's or a team's reach over projects needs nothing copied
  into cells.
- A project's access is written in one place. The rule that a holding team
  keeps an admin, `listMyProjects` and removing a person everywhere are
  single-database queries on the platform.
- Decisions about a project's resources stay in the cell, with the
  resolver `all` runs, so list filters and `ListObjects` keep their join.
- Customers' end users never depend on the platform being up.
- The platform and cells meet at a versioned HTTP contract, not at each
  other's tables, so a cell can run in another network or cloud.
- Routing costs nothing at the edge, and the id says where a project's
  data is.

### Negative

- A console call on a far cell pays one round trip to the platform per
  credential and project per 10 s: 160 to 230 ms from `iad1` to `fra1`
  through Vercel, measured in December 2026. Opening several projects
  pays it once for each.
- Granting or removing a role on a project takes up to 10 s on its cell,
  like every revocation, and up to 60 s for reads while the platform is
  down.
- Managing a project's access always goes to the platform, wherever the
  project is; a US project's members are edited in `fra1`.
- The platform is a single point of failure for managing projects in
  every region.
- More moving parts than one database: the client, the `/_cp` calls,
  enrollment, signing, the project summary and the outbox a cell sends,
  the create sweeper.
- Every client breaks once more: IdP redirect URIs, project MCP URLs,
  `listMyProjects` without cell-only fields, `getProject` without its
  holding team, and search across projects in a deployment with cells.
- A project never moves to another cell under the same id.

## Alternatives considered

- **Role assignments of platform people in the cell.** The cell would
  hold the assignments and decide alone, with only "who is this" from the
  platform. But a cell would store platform user and team ids, the
  platform would need an index of every cell's assignments to list a
  person's projects, cells would have to ask the platform about other
  people (lookups, references, team expansion), and the rule that a
  holding team keeps an admin would span two databases. Chosen first,
  replaced the same day.
- **Cells read a replica of the platform's database.** Local reads, no
  call per credential; but every cell holds every platform row and a login
  to read them, table changes take two releases, and replication has to
  cross networks. Possible later on the platform's side, as regional
  readers answering the same `/_cp/v1/authorize`, without changing cells.
- **The platform decides each check.** The cell would send the resource's
  scope with every question. The resolver's list filters and
  `ListObjects` join assignments with the resource scope index in one
  query, which the platform cannot do without the cell's data.
- **Signed tickets the console fetches per project.** No call from the
  cell, but a second credential to mint, carry and revoke. Kept for cells
  run by someone else (§9).
- **No cell in the id, a placement lookup at the edge.** Projects could
  move, at 2 to 10 ms and a cache per request, and with a lookup that can
  fail. Rejected: moves are rare and residency is the promise.

## Open

- **Chaining a platform person's sign-in into a cell (RFC 10092).** RFC
  10092, OAuth Identity and Authorization Chaining Across Domains
  (December 2026), fits §3, §9 and the swap §11 plans. The platform's
  authorization server exchanges a person's token (RFC 8693) for a
  short-lived JWT authorization grant whose `aud` is one cell's
  authorization server alone (RFC 10092 §2.3.3); the client presents it
  there (RFC 7523 jwt-bearer); the cell checks it against the platform's
  JWKS, maps the subject, and issues its own access token for that
  project, with no refresh token (§5.4), the client asking the platform
  again instead. The grant can carry the project and the person's roles,
  narrowed to that project (claims transcription, §2.5). Gains: a cell
  never sees the platform's credential (§9, cells run by someone else), a
  cell checks a signature instead of asking `/_cp/v1/authorize` per
  credential and project every 10 s, and the same grant could replace the
  word a cell gives for a project secret (§5, `X-Zitadel-Cell-Vouch`).
  Costs: the console and CLI hold one token per cell they reach, a role
  removed takes effect when the cell's token expires instead of within
  10 s unless the cell still asks for writes, and the platform signs
  grants for every cell. To decide with Zitadel's own OAuth (§11).
- Custom domains: the edge needs a host-to-cell map.
- The SDK's `/__nextgen` proxy on a customer's own domain: how it reaches
  the right cell.
- Trace context over the hop (ADR 080) and the metrics a cell reports for
  it (latency, cache hits).
- Whether access changes are also written into the project's own events
  (§4).
