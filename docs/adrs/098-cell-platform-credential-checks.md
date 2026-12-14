# ADR 098: How a Cell Checks Platform Credentials

> **Status:** Proposed. §1 (opaque tokens, no key in a cell) is implemented.
> The transport (§2–§8) was decided on 2026-12-14 and is not built: the
> cells branch still checks on a copy of the control plane's database.
> **Date:** 2026-12-08, rewritten 2026-12-14
> **Context:** How a cell learns who a platform account is and whether it
> may act on one of the cell's projects, what that costs, and what happens
> when the control plane cannot be reached.
> **Amends:** [ADR 037](037-token-lifecycle.md) §Opaque tokens, for platform
> session tokens (as decision D95 did).
> **Related:** [ADR 097](097-platform-and-projects-storage-and-trust.md),
> [ADR 029](029-cryptography-secrets-and-key-lifecycle.md), amendment of
> 2026-12-08, [ADR 034](034-external-permission-management.md),
> [ADR 053](053-cross-project-principals.md),
> [ADR 082](082-oauth-and-oidc-server.md),
> [ADR 095](095-personal-access-tokens.md), decisions D94, D95 and D97 in the
> [design decisions log](../design/decisions.md).

## Context

In a deployment with cells (ADR 097), a platform account's request to a
customer project is answered by the project's cell: the console, the CLI
or MCP acting on a project. The cell has to know who is asking and whether
they may. A customer project's end users never need the platform: they
sign in to the project, inside its cell.

The first build answered this on a read-only copy of the control plane's
database in every region (an Aurora global database's secondaries). Around
the copy it needed a heartbeat and a lag measurement, a fallback to the
control plane's writer when the copy was more than 5 s behind, a fail-closed
rule once it was 120 s behind with the writer unreachable, confirmations of
refusals on the writer with their own rate limits, and an epoch each cell
kept after an unplanned failover. A cell's login could read the whole
control plane schema, profiles and sealed keys included, because the same
process also answered the platform's own reads in its region from the copy
(a narrower role was built and removed as no boundary on 2026-12-09). And
every table a check read was a contract with every cell, changed only over
two releases.

Earlier still, for a day on 2026-12-07, a cell asked the control plane's
Check over HTTP and kept an allow for 30 s. It was removed when cells moved
to the copy.

## Decision

### 1. A cell checks credentials without a key

Unchanged from D95, and implemented:

- **Session tokens** of the platform are opaque,
  `zst_<project>.<token id>_<secret><checksum>`; the token's row keeps the
  secret's hash. A JWE session token is refused everywhere, with no
  fallback.
- **Personal access tokens** are opaque and checked by their row (ADR 095).
- **Access tokens** are JWTs signed by the platform; the public half of a
  signing key is stored in the clear (`signing_keys.public_key`) and
  published in the platform's JWKS.
- A cell holds no platform key, and a token sealed with a platform key is
  refused there unread.

### 2. A cell asks the control plane; it does not read its database

A cell has no login on the control plane's database, and no region but the
control plane's holds a copy of it. A cell asks the control plane over
HTTP, and learns only about the credentials it is shown and the projects it
holds.

The seams stay where they are: the resolver's `Remote` (the grant questions
of a Check) and the function that finds a request's person. Only what
answers them changes. Where the control plane runs in the cell's own
process (the lead region of the hosted cloud), they are answered in memory,
with no HTTP and no cache.

### 3. Credentials

| Credential                         | Checked in the cell                                  | Asked of the control plane                               |
| ---------------------------------- | ---------------------------------------------------- | -------------------------------------------------------- |
| Session token (`zst_`)             | Its form and checksum                                | Introspection: is it active, whose, until when           |
| Personal access token              | Its form and checksum                                | Introspection, as a session token                        |
| Access token (JWT)                 | Its signature against the platform's JWKS, its expiry | Introspection of the session it stands in                |

Introspection answers in one call what a request needs: whether the
credential is active, the person (user and home project), the session, its
expiry, and whether the person is a platform operator, since nearly every
request asks that. A malformed credential, or one with a wrong checksum, is
refused in the cell without a call.

An access token is not trusted for its whole life on its signature alone:
that would let a revoked session act on a cell for up to five minutes. The
session it stands in is introspected like any other.

### 4. Access

The grant questions of a Check (`check`, `batch_check`, `platform_operator`,
`grant_scopes`) are sent as they are shaped today: an OpenFGA-shaped
`CheckQuestion` (a tuple of user, relation and object, and the context a
Check of ours needs), answered by the control plane's own Check code.
Several questions go in one call, so the first request of a console page
does not wait for one round trip per question.

The control plane answers a cell only about projects its registry places in
that cell, as it does for claim questions today.

### 5. What a cell keeps, and the revocation bound

- A **yes** (an active credential, an allowed question) is kept 30 s per
  instance, keyed by a keyed hash of the credential or by the question.
- An **inactive credential** is final and kept 30 s, so a dead token sent
  again does not reach the control plane.
- A **denied question** is never kept, so a role assigned a moment ago
  works on the next request.

The recorded bound: a revoked credential, an ended session or a removed
role is refused by every cell within 30 s. It replaces the copy's 5 s, 120 s
and 2 s figures and its confirmation budgets.

A cache shared between instances (a table, or the regional cache of ADR
097's open question) is not part of this. It comes only if a measurement
shows the per-instance cache misses too often.

### 6. When the control plane cannot be reached

A call waits at most 800 ms. One that fails is not tried again for 5 s.
Answers already kept are served until they expire; after that a request a
platform credential authenticates gets 503, never 401 or 403, so an outage
signs nobody out of the console.

Misses are limited per client address, so a caller sending made-up
credentials spends its own budget and not the control plane's.

A customer's end users never wait on the control plane: their requests do
not cross to it (§7).

### 7. Placement

Every database keeps the registry entries of the projects it holds (D94). A
cell places a project it holds from its own database, with the
jurisdiction and edge cache policy the control plane sends on create and on
change. A project id the cell does not hold is relayed to the control
plane, which places it. A placement found is kept: a project does not move.

### 8. How a cell is known to the control plane

For now, a cell signs each call with its own key, binding the purpose, the
body and the time, as it signs a claim question today; ADR 029's amendment
moves that to Ed25519 keys per component.

These calls have the shape of the product's own APIs on purpose: a cell is
a resource server that accepts the platform's tokens and asks an
authorization service. When the platform's OAuth server offers token
introspection and client credentials with `private_key_jwt` (ADR 082, steps
5 and 6) and a public Check (ADR 034), each cell becomes a service
application of the platform project and calls those, and the private
endpoints go. Until then they are private, in the public shape.

### 9. The epoch stays in the control plane

After an unplanned failover of the control plane's database, an operator
raises the platform epoch, and the control plane's introspection refuses
every credential created before it. Cells keep no epoch: within 30 s they
stop accepting what the control plane refuses.

### 10. Two deployments, one seam

Most deployments are one server; the hosted cloud runs cells. Both use the
same code: the resolver's `Remote` and the function that finds a request's
person are answered either in process or over HTTP, and configuration
alone chooses.

|                          | One server (self-hosted)            | A cell in the hosted cloud, or off Vercel                        |
| ------------------------ | ----------------------------------- | ---------------------------------------------------------------- |
| Who answers              | The server, on its own database     | The control plane over HTTP; in process where it runs beside the cell (the lead region) |
| What it is configured with | Nothing for this                  | The control plane's URL and the cell's own key, no database DSN of the control plane |
| Cache                    | None                                | Yes answers, 30 s per instance                                   |
| A revocation takes effect | On the next request                | Within 30 s                                                      |
| Control plane unreachable | Not a case                         | 503 for platform accounts once kept answers expire               |

The platform is read from its database in one place only: the control
plane's answerer (introspection and the grant questions), which a server
calls in process. HTTP is a transport around that same answerer, used only
when the question crosses to another process: the control plane's endpoint
calls it, and a cell's client adds the encoding, the cache and the timeout.
There is no second implementation that reads the database.

A self-hosted server never sets a control plane URL. So that the transport
is not exercised only in the cloud, a CI lane runs the API suite with the
server asking its own answerer over HTTP on every pull request; the run
without cells stays the release gate (ADR 097 §8). A self-hoster who runs
cells later configures them as the cloud does.

Always asking over HTTP, a single server included, was rejected: every
self-hosted server would pay for a call to itself, a URL and key to
configure and a 30 s revocation bound, to protect a transport a test lane
covers.

## Consequences

- A compromised cell learns only about credentials it is shown and its own
  projects. It cannot read platform accounts, token hashes, sealed keys or
  the access of other cells' projects.
- Platform data stays in the control plane's region and its recovery copy
  (ADR 097 §7).
- The control plane's schema is no longer a contract with cells; the
  introspection and Check calls are, and they are versioned as an API.
- Revocation reaches a cell within 30 s, where the copy took about a second.
- Admin calls on a cell depend on the control plane's servers as well as
  its database: a control plane broken by a deploy stops them after 30 s.
  With the copy they went on. With the control plane's database down, the
  copy gave 120 s and this gives 30 s.
- A request the control plane relays to a cell in another region makes that
  cell call the control plane back for its checks, one more round trip.
- Gone with the copy: the heartbeat and its `pg_cron` job, the lag rule and
  the writer fallback, the confirmations and their budgets, a cell's epoch,
  the cell's login on the control plane's database, the secondaries in
  cell regions, and the settings `NEXTGEN_CELL_PLATFORM_DSN`,
  `NEXTGEN_CELL_PLATFORM_PRIMARY_DSN` and
  `NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER`.

## Open

- **Measure before production.** Time a signed call from a US cell to the
  control plane, warm, after idle and against a cold control plane, and
  count platform-credential requests per instance. Expected: a warm p95
  under 200 ms, and a 30 s per-instance cache absorbing most calls. If the
  p95 after idle is over a second, keep instances warm or share the cache.

## Alternatives considered

- **A copy of the control plane's database in every region.** The first
  build (2026-12-07 to 2026-12-14). It saved about one round trip on admin
  traffic, and paid for it with the machinery in the Context, a cell that
  could read the whole platform, platform data in every region, and a
  schema contract with every cell. Rejected on 2026-12-14.
- **HTTP with the copy as a fallback.** Keeps every cost of the copy.
  Rejected.
- **Access tokens verified on their signature alone.** No call, but a
  revoked session acts on cells for up to five minutes. Rejected; this
  stays what a customer's own app may choose.
