# ADR 102: Cells Ask the Platform Who Is Calling

> **Status:** Proposed
> **Date:** 2026-12-14
> **Context:** The hosted cloud needs customer projects stored in more than
> one region. Each region runs a cell: a server with a database of its own.
> The people who manage those projects are the platform's. A cell has to
> know who a person is without holding the platform's data, and a call
> has to reach the cell that holds its project. Self-hosted servers must
> keep working as one process on one database.
> **Amends:** [ADR 029](029-cryptography-secrets-and-key-lifecycle.md)
> "Tokens" under Encryption Decisions (a sealed token names its project in
> its protected header);
> [ADR 053](053-cross-project-principals.md) §3 and §4 (on a cell, the
> membership edges come from the platform and an ended membership takes
> effect within §5's bound);
> [ADR 092](092-mcp-server.md) §1 and §3 (a project's tools are served at
> the project's own MCP URL);
> [ADR 095](095-personal-access-tokens.md) (a revoked PAT stops working on
> a cell within §5's bound);
> [ADR 101](101-project-in-the-path-and-the-platform-tree.md) §3, the MCP
> bullet (a project's tools take their project from the URL).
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
and projects never move (§7); role assignments stay with the project,
with an index on the platform (§3); the revocation bound (§5); cells
inside the platform's trust boundary (§8); the hosted cloud's first step
(§9). The rest of this record follows from those and is proposed.

### 1. One binary, three roles

`NEXTGEN_ROLE` selects what a server is:

| Role | Serves | Database |
|---|---|---|
| `all` (default) | everything, as today | one, holding the platform and every project |
| `platform` | `/api/v1/platform/…`, `POST /api/v1/projects` and `/api/v1/projects/query` (create and list), `/api/v1/mcp`, console sign-in; optionally a built-in cell | the platform's: people, sessions, tokens, PATs, teams, team roles, platform roles, the registry, the access index, the cells |
| `cell` | the projects it holds: `/api/v1/projects/{id}/…`, `/oauth/{id}/…`, their IdP callbacks and MCP | the cell's: those projects, their users, sessions, flows, resources, role assignments, invitations and events |

Self-hosters run `all`. The registry of projects and the access index
(§3) exist in `all` too, written in the same transaction as the change
they record, so a self-hoster can later run `all` as `platform` and add a
cell without moving data. A self-hoster who wants regions runs one
`platform` and `cell` servers that join it, from the same binary.

### 2. The one question a cell asks: who is this?

A cell sends a platform credential to the platform, with the path's
project and the client's address, and gets back a **principal bundle**:
who the person (or agent) is, whether they are active, the teams they
are a member of, the roles they hold on those teams, the roles they hold
on the platform (admin, editor, viewer), the token's scopes and ceiling,
the token's id and type (for the event's actor), the session id and when
the bundle expires.

The cell then decides on its own, with the resolver it runs today: the
bundle's rows stand in for the membership, team-role and platform-role
joins, as `VALUES` lists; the role assignments, the resource scopes and
the catalog closure are the cell's own. "May this person administer
project P?" is then, in one query: a project admin assignment on P (the
cell's row), or membership in a team holding a role on P (the bundle's
team, the cell's assignment), or team admin of the team that holds P (the
bundle's team role, the cell's holding row), or platform admin (the
bundle's row, which closes onto every project with no row in the cell, as
ADR 075 and ADR 099 model it). Checks, footholds (403 against 404), list
filters and `ListObjects` answer as in `all`. The platform and its cells
run the same catalog, since they ship from the same release.

The seam is one interface, `PrincipalSource`. `all` and `platform` read
their own database; `cell` calls `POST /_cp/v1/principal`. A contract suite
runs the resolver's tests against both, the HTTP one against an
in-process platform, so they cannot drift.

The platform answers only for a project placed on the calling cell
(`403 cell.not_placed`). About the caller, it takes nothing from the cell
but the credential, the path's project and the client's address.

### 3. Role assignments stay with the project

Every role assignment on a customer project is stored in that project's
cell, whoever its principal is, as ADR 053 §2 already says: a grant lives
with what it protects. So are the project's members and its invitations.
The paths that change them stay project paths and need no forwarding.

An assignment records whether its principal is homed in the platform
(`principal_home`). Every change to one that is writes an outbox row in
the same transaction, and the cell pushes it to the platform's **access
index** (`POST /_cp/v1/access-index`, signed, idempotent by sequence),
together with the project summary the platform lists (name, origins,
timestamps). The platform answers `listMyProjects` from the registry, the
index and the person's teams: a platform viewer or admin sees every
project, a team's members see the projects the index says the team holds.
Fields only a cell knows (the password hash policy) leave that list. The
index is derived, seconds behind, and can be rebuilt from the cells.

A cell asks the platform about other platform people only where an
operation needs it, and only about people the index already ties to that
cell's projects, or the one a write it is checking names:

| Call | For |
|---|---|
| `POST /_cp/v1/principals/lookup` | assigning a role by identifier or email (the cell keeps its `202` answer that does not say whether the person exists) |
| `POST /_cp/v1/principals/refs` | names, emails and status on member and assignment lists |
| `POST /_cp/v1/teams/expand` | a team's members and team roles; a person's memberships (the inviter check on accept) |
| `GET /_cp/v1/tombstones` | deleted people and teams, so cells drop their assignments |

Names and emails of platform people pass through a cell for those pages
and are not stored there. They are platform data, which carries no
residency promise.

ADR 099's rule that a team holding a project keeps at least one active
admin (`proj.last_owner`) fires on the platform's operations (a team role
or a member removed, a person or a team deleted) but reads assignments in
cells. The platform finds the projects in the index and asks each cell
(`POST /_cell/v1/projects/{id}/last-admin-check`) before it commits. A race
with an assignment changed in the cell in the same moment is accepted; a
cell that finds a project left without an admin flags it for a platform
admin. In `all` it stays one locked transaction.

### 4. How a cell sorts a credential

Before decrypting anything:

| Credential | Tell-tale | Checked by |
|---|---|---|
| `zpat_…` | prefix | the platform |
| A signed token (three parts) | `iss` is the platform's issuer (read unverified, only to route) | the platform |
| A sealed token, bearer or cookie | the project id in its protected header: the platform's id, or a project's | the platform; or its project's cell if held here; otherwise `401` |
| A project secret on another project's path | header project differs from the path's | `403 auth.project_mismatch` (`sess.project_mismatch` for a session), nothing looked up |

Every token a project seals carries its project id in the JWE protected
header, which the content encryption authenticates, so it cannot be
swapped. Tokens sealed before this record have none. A remote cell never
issued one and refuses them; the default cell (the built-in `eu1` in the
hosted cloud, every `all` server) takes them as today until they expire
or are reissued.

A per-client-address limit sits in front of the call to the platform.
CSRF checks stay in the cell.

### 5. Caching, and what a revocation waits for

- A cell keeps a bundle in memory for `cache_for` (10 s), keyed by the
  credential's SHA-256, never past the credential's expiry. Refusals are
  kept 1 s; errors never. Nothing pushes invalidations to cells.
- A sign-out, a revoked PAT, a person removed from a team or a platform
  role removed takes effect on cells within **10 s**. A role changed on a
  project takes effect at once, since the project's cell holds it.
- When the platform cannot be reached within 800 ms, a request with a
  platform credential gets `503 platform.unavailable` with `Retry-After`,
  never 401 or 403, so nobody is signed out by an outage. Only a `GET`
  whose bundle is cached and at most 60 s old is still served; every
  write gets the 503. So a revocation may take **60 s** to stop reads
  while the platform is down.
- A customer project's own traffic (its end users, its secrets) never
  waits on the platform. When the platform is down, nobody manages
  projects in any region; customers' sign-ins go on everywhere.

### 6. Cells are enrolled, and every call is signed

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

What the platform may ask a cell is a fixed list: create a project
(`PUT /_cell/v1/projects/{id}`), abandon one, the last-admin check, and
an invitation's lookup, accept and reject on behalf of a person, carrying
that person's bundle.

A cell is `pending`, `active`, `draining` or `retired`. New projects go
only to `active` cells; `retired` cells are refused.

`/_cp/v1/…` and `/_cell/v1/…` are server-to-server paths outside the
public OpenAPI document; this record is their reference, and they change
with the release that serves both sides.

### 7. A project call reaches its cell, or no cell

- **The cell is in the id.** A project created in a deployment with cells
  gets `proj_<cell>_<ulid>` (`proj_eu1_01J…`), and every id check takes
  that shape. The edge routes it with a static rule. A project never moves
  between cells; one that has to is exported and created again under a new
  id. An id without a cell (every project created before this record,
  every project of an `all` server) belongs to the default cell.
- **The edge** sends `/api/v1/platform/…`, `POST /api/v1/projects`,
  `/api/v1/projects/query`, `/api/v1/mcp` and console sign-in to the
  platform, and every path naming a project to that project's cell: the
  API, `/oauth/{id}`, its well-known documents, its IdP callbacks and its
  MCP endpoint. It drops `X-Zitadel-*` headers a client sent.
- **IdP callbacks and invitation links name the project:** the callback
  becomes `/idp/{project_id}/{slug}/callback` (served under the same
  `/__nextgen` prefix as today), and the console's invitation link
  `/invitations/{project_id}/accept#token=…`, the token still in the
  fragment. Customers register the new redirect URI.
- **A project's MCP tools** are served by its cell at
  `/api/v1/projects/{project_id}/mcp`, with the same `/x/{set}` and
  `/readonly` suffixes, and take their project from the URL.
  `/api/v1/mcp` on the platform keeps the platform's own tools. The
  platform relays no project's data, so a project's data never crosses
  into another region on its way.
- **A cell, before any lookup:** an id whose cell is another cell gets
  `421 cell.misdirected` naming that cell, read from the id alone. A
  project the cell does not hold gets `404`, like one that does not
  exist. A cell never relays.
- **Project create** (`POST /api/v1/projects` with `residency`): the
  platform picks an active cell of that jurisdiction, mints the id,
  records the project `reserving`, asks the cell to create it with the
  creator's bundle (idempotent by id; the cell writes the project, its
  keys and the creator's role in one transaction), then marks it
  `active` and writes the index row. A sweeper settles a create that
  stopped half way. In `all` it is one transaction, as today.
- `POST /api/v1/platform/search` searches the platform's data only.

### 8. What a cell can see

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

### 9. The hosted cloud's first step

Today's server in `fra1` and its database become the `platform` role with
a built-in cell `eu1`: same data, same ids, no migration, and `eu1` is the
default cell. `eu1` asks the platform through the same HTTP contract over
an in-memory transport (same encoding and checks, no network), so the
HTTP path is used by every EU request. The first remote cell is `us1` in
`iad1`, a Vercel project with its own PlanetScale database.

`eu1` shares the platform's database and secrets, so EU projects do not
get the separate database and secrets `us1` has. Moving `eu1` into a
database of its own is a migration for later.

## Consequences

### Positive

- A cell stores no platform data and holds no platform login or key.
- Decisions run in one place, on one catalog, with the code `all` runs.
  Role assignments need no forwarding and no second writer.
- Customers' end users never depend on the platform being up.
- The platform and cells meet at a versioned HTTP contract, not at each
  other's tables, so a cell can run in another network or cloud.
- Routing costs nothing at the edge, and the id says where a project's
  data is.

### Negative

- A console call on a far cell pays one round trip to the platform per
  credential per 10 s: 160 to 230 ms from `iad1` to `fra1` through Vercel,
  measured in December 2026.
- Revocation takes up to 10 s on cells, and up to 60 s for reads while
  the platform is down.
- The platform is a single point of failure for managing projects in
  every region.
- More moving parts than one database: the client, the `/_cp` calls,
  enrollment, signing, the outbox and index, the last-admin check, the
  tombstone sweep.
- Every client breaks once more: IdP redirect URIs, invitation links,
  project MCP URLs, and `listMyProjects` without cell-only fields.
- A project never moves to another cell under the same id.

## Alternatives considered

- **Cells read a replica of the platform's database.** Local reads, no
  call per credential; but every cell holds every platform row and a login
  to read them, table changes take two releases, and replication has to
  cross networks. Possible later on the platform's side, as regional
  readers of the same `/_cp/v1/principal`, without changing cells.
- **The platform decides each check.** The cell would send the resource's
  scope with every question. The resolver's list filters and
  `ListObjects` join assignments with the resource scope index in one
  query, which the platform cannot do without the cell's data.
- **Role assignments of platform people in the platform.** Listing a
  person's projects would be one query without an index, but every
  assignment write, its checks against the cell's resources and its
  cleanup would cross to the platform, and every check would need the
  assignments back.
- **Signed tickets the console fetches per project.** No call from the
  cell, but a second credential to mint, carry and revoke. Kept for cells
  run by someone else (§8).
- **No cell in the id, a placement lookup at the edge.** Projects could
  move, at 2 to 10 ms and a cache per request, and with a lookup that can
  fail. Rejected: moves are rare and residency is the promise.

## Open

- Custom domains: the edge needs a host-to-cell map.
- The SDK's `/__nextgen` proxy on a customer's own domain: how it reaches
  the right cell.
- Trace context over the hop (ADR 080) and the metrics a cell reports for
  it (latency, cache hits).
