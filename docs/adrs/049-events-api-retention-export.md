# ADR 049: Events API, Retention, and External Export

> **Status:** Proposed
> **Date:** 2026-07-03
> **Context:** Operator and integrator access to the wide event audit stream
> **Builds on:** [ADR 048](048-wide-events-internal-audit-primitive.md), [ADR 027](027-cursor-based-pagination.md), [ADR 033](033-internal-permission-management.md), [ADR 036](036-api-credential-planes.md), [ADR 046](046-claim-lifecycle-v2.md), [ADR 047](047-dialect-id-generation.md)
> **Related:** [resource-map](../design/api/resource-map.md)
>
> **Amendment (2026-10-27):** §2's purge can run on a scheduler's request
> instead of on the server's own timer, and it runs as the server's role, not
> a dedicated one. See
> [the amendment](#amendment-2026-10-27-who-starts-the-purge-and-as-which-role).
>
> **Amendment (2026-10-30):** §3's shipper and §1's ascending pages list only
> settled events, so no cursor skips an event whose transaction commits late.
> See [the amendment](#amendment-2026-10-30-no-cursor-skips-a-late-commit).
>
> **Amendment (2026-11-10):** §4's gate lets the deployment's platform project
> through without a claim, for reads and export alike. See
> [the amendment](#amendment-2026-11-10-the-platform-project-needs-no-claim).
>
> **Amendment (2026-11-10):** §4's gate lets platform operators read every
> project, and §3's deployment sinks ship every project, claimed or not. See
> [the amendment](#amendment-2026-11-10-platform-operators-see-every-project).
>
> **Amendment (2026-12-29):** §3's sinks get the last events of a deleted
> project, `project.deleted` among them, and platform admins read its events.
> See
> [the amendment](#amendment-2026-12-29-a-deleted-projects-last-events-ship).
>
> **Amendment (2026-12-30):** a project's own export is called a
> **destination**, not a sink or a webhook. See
> [the amendment](#amendment-2026-12-30-a-projects-own-export-is-a-destination).

## Context

[ADR 048](048-wide-events-internal-audit-primitive.md) defines the internal wide
event model: one `events` table, two Go emission paths, and deny-by-default PII
policy. Operators and external systems also need:

- A **query API** for incident response and regulatory review.
- **Reliable-enough export** to external sinks within the local retention window.

Classic ZITADEL exposes events via the Event API and supports SIEM streaming.
nextgen consolidates identity events and admin/configuration changes into a
**single `/events` endpoint** filtered by `category`, replacing the earlier
split between `/events` and `/audit_events` in the resource map sketch.

## Decision

### 1. Unified `/events` API

One list endpoint and one get-by-id endpoint cover all event categories.

```http
GET /events?project_id=…
         &category=…
         &event_type=…
         &actor_id=…
         &client_id=…
         &session_id=…
         &flow_id=…
         &request_id=…
         &fingerprint=…
         &entity_type=…
         &entity_id=…
         &team_id=…
         &created_after=…
         &created_before=…
         &order=desc
         &page_token=…

GET /events/{event_id}?project_id=…   # project scope required (see below)
```

**Filter semantics:**

| Parameter | Type | Notes |
|-----------|------|-------|
| `project_id` | required (implicit from credential scope, or explicit when dual-scoped) | Tenancy boundary |
| `category` | enum, repeatable | `request`, `auth`, `session`, `admin`, `entity`, `signal` |
| `event_type` | string, repeatable | Exact match; prefix filter (`user.`) is a future extension |
| `actor_id` | string | Who triggered the event |
| `client_id` | string | Application or agent |
| `session_id` | string | Session correlation |
| `flow_id` | string | Login flow correlation |
| `request_id` | string | HTTP request correlation |
| `correlation_id` | string | The chain of requests one piece of work took ([ADR 048, amendment of 2026-11-26](048-wide-events-internal-audit-primitive.md#amendment-2026-11-26-a-correlation-id-that-requests-inherit)) |
| `fingerprint` | string | Device correlation |
| `entity_type` | string | Resource type affected |
| `entity_id` | string | Resource ID affected |
| `team_id` | string | Filter by emit-time team scope |
| `created_after` | RFC 3339 timestamp | Inclusive lower bound on **`created_at`** |
| `created_before` | RFC 3339 timestamp | Exclusive upper bound on **`created_at`** |
| `order` | `asc` \| `desc` | Keyset direction on `(created_at, id)`. Default **`desc`** (newest first) |
| `page_token` | opaque string | [ADR 027](027-cursor-based-pagination.md) cursor |

`created_after` / `created_before` filter insert time. ADR 048 recommends
`occurred_at` for forensic "when did it happen". Path A `request.api`
`occurred_at` is request start; `created_at` lags by handler duration plus
buffer delay (~T, 1s). `occurred_after` / `occurred_before` are a **future
extension** (predicate filters only — keyset pagination stays on
`(created_at, id)`).

**Response shape** (list items):

```json
{
  "id": "evt_01HZY…",
  "project_id": "proj_abc",
  "team_id": "team_xyz",
  "event_type": "auth.token.issued",
  "category": "auth",
  "occurred_at": "2026-07-03T12:00:00Z",
  "created_at": "2026-07-03T12:00:00.050Z",
  "actor_id": "user_xyz",
  "actor_type": "human",
  "entity_type": "token",
  "entity_id": "tok_987",
  "client_id": "app_dashboard",
  "token_id": "tok_abc",
  "delegation_type": "direct",
  "delegation_id": "",
  "grantor": "",
  "fingerprint": "fp_device123",
  "request_id": "0af7651916cd43dd8448eb211c80319c",
  "session_id": "sess_456",
  "flow_id": "",
  "payload": { "scope": ["openid", "profile"] },
  "metadata": {}
}
```

`GET /events/{event_id}` may additionally include delivery status (RECOMMENDED):

```json
{
  "deliveries": [
    { "sink_id": "sink_01HZA…", "delivered_at": "2026-07-03T12:00:05Z" },
    { "sink_id": "sink_01HZB…", "delivered_at": "2026-07-03T12:00:05Z" }
  ]
}
```

- `payload` and `metadata` are returned **as stored** — already redacted at emit
  time per [ADR 048 §8](048-wide-events-internal-audit-primitive.md).
- List response wraps items in `{ "events": [...], "next_page_token": "..." }` per
  [ADR 027](027-cursor-based-pagination.md). No total count. List omits
  `deliveries` to keep payloads small.

**Pagination:** Keyset cursor on `(created_at, id)` within `project_id`,
consistent with [ADR 027](027-cursor-based-pagination.md) and v2 storage list
options. Index: `(project_id, created_at, id)`.

**Permissions and scope:**

- Callers require an `events.read` permission. Exact catalog entry is TBD; it
  will be a **system-catalog** permission
  ([ADR 032](032-permission-catalogs.md) / [ADR 033](033-internal-permission-management.md)),
  not a parallel ad-hoc RBAC. Design-doc drift: [system-permission-catalog.md](../design/api/system-permission-catalog.md)
  still lists separate `event.read` / `audit_event.read` and `/audit_events` —
  those split permissions are **retired** with the unified `/events` surface;
  align the catalog in a follow-up.
- `/events` is an **operator / confidential-plane** surface
  ([ADR 036](036-api-credential-planes.md)) — not public-plane.
- Authorization uses the **immutable emit-time scope** stored on the event
  (`project_id`, optional `team_id` from [ADR 048](048-wide-events-internal-audit-primitive.md)),
  not recomputed actor/resource membership.
- **Project-scoped** credentials see all events in the project (subject to
  `events.read` and the pre-claim visibility gate).
- **Team-scoped** credentials see only events where `events.team_id` equals the
  credential's team. Events are visible within the scope that created them
  unless a future admin override is defined.
- Filtering by current `actor_id` membership or resource team is **rejected** —
  users and resources can move teams; that must not leak or hide historical
  events.

**`GET /events/{event_id}` — project-scoped (no `resource_scope_index`):**

Events are **not** registered in `resource_scope_index` ([ADR 048](048-wide-events-internal-audit-primitive.md)).
That index stays for durable resources only.

1. Resolve `project_id` from the credential scope, or require an explicit
   `project_id` query/body field when the credential is not single-project.
2. Authorize `events.read` for that project (and team rules when applicable).
3. Load `WHERE project_id = $scope AND id = $path_id`.
4. Apply emit-time `team_id` filtering for team-scoped credentials.
5. Miss or deny → **404** (no existence leak across projects).

Authorize-after-fetch across projects (load by global id, then check) is
rejected. Flat-by-ID without project scope is rejected for events.

**OpenAPI:** A design sketch may live under `docs/design/api/` until the
endpoint is added to `api/openapi/`. Implementation is out of scope for this ADR.

**Removed:** `/audit_events` and `/audit_events/{id}`. Admin and configuration
events use `category=admin` on `/events`.

### 2. Retention and immutability

Events are append-only within their retention window.

**Application DB role:**

- `INSERT` and `SELECT` on `events` — no `UPDATE` or `DELETE` from application
  code during normal operation.
- `INSERT`/`UPDATE` on `event_sink_cursors` — shipper only.
- The retention background job uses a dedicated role with `DELETE` permission on
  `events`. Sink cursors are independent of event rows (no cascade from purge).

**Retention policy:**

- Configurable per deployment via server config (suggested default: **30 days**).
- Retention is **time-only**. An event is eligible when
  `created_at < now() - retention` — **not** gated on sink delivery.
- Background job deletes eligible `events` rows. Sink cursors remain as keyset
  bounds; `(created_at, id) > cursor` still works after the pointed-at event
  has been purged.
- When deleting rows that are still beyond a sink's cursor for one or more
  currently enabled sinks, increment metric `events_purged_undelivered` (no
  block, no extend). Export is best-effort within the retention window.
- Future optimization (not v1-mandatory): time-range partitioning on
  `created_at` so retention can drop partitions instead of large DELETEs.

Executable retention pattern (Postgres):

```sql
-- $1 = project_id, $2 = retention interval
DELETE FROM zitadel_nextgen.events
WHERE project_id = $1
  AND created_at < now() - $2;
```

Long-term compliance archive is the **operator's responsibility** once events
are exported to SIEM or another durable sink within the window.

**Immutability scope:** Event content is immutable for the duration rows remain
in the database. Retention purge is an explicit, scheduled operation — not an
application UPDATE that alters event content.

Link to [ADR 024](024-user-team-lifecycle-ownership.md): user/team lifecycle
purge policies are separate from event retention; this ADR does not define
user-data purge windows.

### 3. External export (per-sink delivery)

A background **shipper** delivers events to configured external sinks before
(and independently of) retention. Delivery progress is tracked per
`(sink_id, project_id)` with a keyset watermark on `(created_at, id)` —
not as a purge gate.

#### Sink resource (first-class CRUD)

Sinks are first-class rows with dialect-minted managed ids
([ADR 047](047-dialect-id-generation.md)), not fixed string names like
`"stdout"` / `"webhook"`.

```sql
CREATE TABLE zitadel_nextgen.event_sinks (
    id              TEXT        NOT NULL   -- sink_<opaque>
    , type            TEXT        NOT NULL   -- 'stdout' | 'webhook'
    , scope           TEXT        NOT NULL   -- 'deployment' | 'project'
    , project_id      TEXT                  -- NULL for deployment-scoped; set for project-scoped
    , url             TEXT        NOT NULL DEFAULT ''  -- required for type=webhook
    , enabled         BOOLEAN     NOT NULL DEFAULT TRUE
    , PRIMARY KEY (id)
    , UNIQUE (type, scope, url)    -- find-or-create natural key (ADR 047 mint on insert)
);
```

v1 CRUD + cardinality caps:

| Cap | Rule |
|-----|------|
| Deployment stdout | At most **one** enabled `type=stdout`, `scope=deployment` |
| Deployment webhook | At most **one** enabled `type=webhook`, `scope=deployment` |
| Project webhook | At most **one** enabled `type=webhook`, `scope=project` per `project_id` |

Delivery is **additive**: when all three are enabled for a project, each event
advances up to **three** independent cursors (one per sink id). Deployment-wide
sinks still keep **one cursor row per claimed project** under the same
`sink_id`. Additional sink types and unbounded multi-webhook lists are out of
scope for v1.

#### Delivery tracking

```sql
CREATE TABLE zitadel_nextgen.event_sink_cursors (
    sink_id           TEXT        NOT NULL
        REFERENCES zitadel_nextgen.event_sinks (id)
    , project_id      TEXT        NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , last_created_at TIMESTAMPTZ NOT NULL
    , last_event_id   TEXT        NOT NULL
    , PRIMARY KEY (sink_id, project_id)
);
```

Missing cursor means epoch (ship from the start of retained history). Cursors
do not cascade from `events` purge; they are independent keyset bounds.

```mermaid
flowchart LR
  subgraph perSinkProject [Per enabled sink x claimed project]
    LoadCursor[Load or epoch cursor]
    Poll["List events where created_at,id greater than cursor"]
    Deliver[POST webhook or write stdout in order]
    Advance[Upsert cursor to last success]
  end
  LoadCursor --> Poll --> Deliver --> Advance
```

**Shipper behavior:**

- One shipper loop iterating enabled sinks × claimed projects (see §4).
- For each project, enabled sinks = deployment-scoped sinks that apply globally
  **plus** that project's project-scoped webhook (if any).
- Poll: `ORDER BY created_at, id` with keyset `(created_at, id) > cursor`.
- Deliver sequentially; on success upsert the cursor to that event.
- On failure: **head-of-line block** for that `(sink, project)` only — do not
  advance past the last success; other projects for the same sink keep moving.

**Delivery semantics:**

- At-least-once delivery within the retention window. Consumers must be
  **idempotent** on `event.id`.
- No event is skipped: the shipper lists only settled events, so one whose
  transaction commits late still ships
  ([amendment 2026-10-30](#amendment-2026-10-30-no-cursor-skips-a-late-commit)).
- Shipper retries on transient failure without advancing the cursor.
- Duplicate external delivery is acceptable (crash between deliver and upsert);
  missing delivery after retention purge is accepted (metric
  `events_purged_undelivered`).

**Configuration sketch** (illustrative; real config is CRUD on `event_sinks`):

```yaml
# Deployment-scoped sinks (at most one stdout + one webhook)
event_sinks:
  - id: sink_01HZA…          # managed id from create
    type: stdout
    scope: deployment
  - id: sink_01HZB…
    type: webhook
    scope: deployment
    url: https://siem.example.com/zitadel/events
# Plus optional per-project webhook via project admin API:
# POST /projects/{id}/event_sinks { type: webhook, url: ... } → sink_01HZC…
```

### 4. Pre-claim visibility and export

Per [ADR 046](046-claim-lifecycle-v2.md) and
[ADR 048](048-wide-events-internal-audit-primitive.md):

- Events are **emitted and stored** for unclaimed projects (including
  `project.created` and pre-claim admin activity).
- Until claim succeeds, `GET /events`, `GET /events/{event_id}`, and the shipper
  treat the project as **not visible** (empty list / 404 / skip ship) — same
  gate for operators and export.
- After claim, stored history becomes readable and exportable; **no backfill
  job**.
- Retention remains **time-only** for unclaimed projects (same window); disk
  does not grow forever waiting for claim or sinks.
- The deployment's platform project is never claimed and is visible from the
  start ([amendment 2026-11-10](#amendment-2026-11-10-the-platform-project-needs-no-claim)).
- Platform operators read every project's events, and deployment sinks ship
  them, before the claim too
  ([amendment 2026-11-10](#amendment-2026-11-10-platform-operators-see-every-project)).

## Non-goals

- Event mutation API (corrections are new events, not updates).
- Real-time push subscriptions (webhook shipper is pull-based batching; SSE
  is a future extension).
- Cross-project event search (always scoped to `project_id`).
- Flat-by-ID `GET /events/{event_id}` without project scope / `resource_scope_index`
  for events.
- Unbounded multi-webhook lists or additional sink types in v1.
- Blocking retention on sink delivery.

## Consequences

### Positive

- Single API surface simplifies SDK and SIEM integration vs split
  `/events` + `/audit_events`.
- Per-`(sink, project)` watermark cursors support additive multi-sink delivery
  without a single `shipped_at` timestamp or a growing delivery-ack table.
- Time-only retention keeps disk bounded even when webhooks are down or
  misconfigured.
- Emit-time `team_id` + project-scoped get make list/get authorization safe
  under membership changes without bloating `resource_scope_index`.
- Category filter maps directly to compliance use cases (auth vs admin vs
  entity).
- Pre-claim store + visibility gate preserves forensic history for
  create-first-claim-later without exposing unclaimed projects.
- First-class sink CRUD with managed ids aligns with [ADR 047](047-dialect-id-generation.md).

### Negative / Risks

- **Best-effort export:** a slow or broken sink can miss events that age out;
  operators who need durable archive must consume within the retention window
  (or extend retention). Metric `events_purged_undelivered` surfaces the gap.
- **Webhook reliability:** at-least-once delivery requires consumer idempotency;
  document clearly. Head-of-line blocking means one poison event stalls that
  `(sink, project)` until retention drops it or ops intervenes. A sink that
  answers with a redirect has not taken the event: the shipper follows none.
- **Deployment sink identity:** v1 mints deployment sink ids through dialect
  `Ensure` on first insert (ADR 047). Identity is the natural unique key
  `(type, scope, url)`. Changing a webhook URL starts a new sink and re-ships
  retained history from epoch for that new id; the previous `event_sinks` row
  and cursors stay behind (no auto-disable in v1).
- **Deleted projects:** `events.project_id` is not a live FK, so audit rows
  survive a hard delete, and the sinks still get them
  ([amendment 2026-12-29](#amendment-2026-12-29-a-deleted-projects-last-events-ship)).
- **Request event volume:** high-traffic projects generate large `/events`
  result sets when filtering `category=request`; operators should prefer SIEM
  export over repeated full scans.
- **Permissions TBD:** `events.read` system-catalog entry must be specified and
  the design catalog's `event.read` / `audit_event.read` split retired in a
  follow-up.

## Related ADRs

| ADR | Relationship |
|-----|--------------|
| [048 Wide Events Internal Model](048-wide-events-internal-audit-primitive.md) | Table schema, categories, emission, PII, emit-time scope |
| [027 Cursor-Based Pagination](027-cursor-based-pagination.md) | List pagination contract |
| [024 User/Team Lifecycle](024-user-team-lifecycle-ownership.md) | Lifecycle purge vs event retention |
| [028 Storage v2 Statements](028-storage-v2-statements-and-dialects.md) | `AllStatements` / `EventStatements` is the emission boundary |
| [033 Internal Permission Management](033-internal-permission-management.md) | System-catalog `events.read`; events **not** in `resource_scope_index` |
| [036 API Credential Planes](036-api-credential-planes.md) | `/events` is operator/confidential-plane |
| [046 Claim Lifecycle v2](046-claim-lifecycle-v2.md) | Pre-claim: store always; visibility/export gated until claim |
| [047 Dialect-Owned ID Generation](047-dialect-id-generation.md) | Event and sink managed ids |

## Amendment (2026-10-27): who starts the purge, and as which role

§2's background job runs in the server's process: one purge as the server
starts, then one every `events.retention.interval`. That fits a server that
runs until it is stopped. A server that runs only while it serves a request,
as a Vercel function does, cannot keep a timer: its purge starts at a cold
start, outside the request that started the instance, and its hourly runs
happen only while an instance is up. On the hosted cloud those runs failed
while connecting to the database.

**Trigger.** `events.retention.trigger_secret` hands the schedule to a
scheduler outside the process.

- Unset, the default, a server purges on its own timer as before.
- Set, the server keeps no timer. Each `GET` or `POST` to
  `/cron/events-retention` that carries the secret as a bearer token runs one
  purge; any other request to the path gets 401.
- A run is the same purge: it deletes what is older than the window. A missed
  run leaves its events to the next, and a second run at the same time
  deletes what the first left, or nothing; within one process, runs wait for
  each other. It deletes in batches that commit on their own, so a run that
  is out of time keeps what it deleted.
- The path is the operator's, not the API's: it is not in the OpenAPI
  document and takes no API credential.
- The hosted cloud calls it hourly from a Vercel Cron Job in `vercel.json`,
  which sends the project's `CRON_SECRET` as the bearer token; the launcher
  makes it the trigger secret ([runbook](../runbooks/cloud.md#operating)).

[ADR 065](065-background-jobs.md) proposes moving the purge onto an in-process
job loop with no HTTP surface. On such a platform that loop needs a trigger
like this one.

**Role.** §2 gives the purge a dedicated role with `DELETE` on `events` and
the application none. No deployment has one: the server opens one pool and
purges through it, as the server's role. On the hosted cloud that role
inherits `pg_write_all_data`, so it may delete from every table. A dedicated
role needs a second connection for the purge and an application role with
grants of its own in place of `pg_write_all_data`. Until a deployment needs
that, the code holds the line: one statement deletes events,
`DeleteEventsOlderThan`, and only the purge calls it.

## Amendment (2026-10-30): no cursor skips a late commit

§3's shipper reads `(created_at, id) > cursor`, and so does every page of
`GET /events?order=asc` after the first. Such a reader skips an event for good
when the event commits after the reader has moved past it. On Postgres
`created_at` was `now()`, the start of the transaction, so a transaction that
began first and committed last left its events behind cursors that had already
passed later ones. Path B events commit with their mutation
([ADR 048](048-wide-events-internal-audit-primitive.md)), so any slow mutation
could do it, and sinks missed those events without a trace.

**Guarantee.** Forward readers list only *settled* events: those no open
transaction can still commit an event before. The shipper delivers every event
committed within the retention window, in `(created_at, id)` order within a
project. Delivery stays at least once, since a crash between delivery and the
cursor upsert repeats events, so consumers still drop duplicates by `id`.
Paging `GET /events?order=asc` forward returns every committed event once.

**Cost.** An event is listed once every transaction that may still commit an
earlier event of its project has ended. A transaction that stays open holds
back its own project's export and ascending lists, never another project's,
and never makes a reader skip. Descending lists are not bounded: nothing reads
them as a feed.

| Dialect | `created_at` | Settled events |
|---|---|---|
| Postgres | `clock_timestamp()` at the insert, which first takes a shared advisory lock keyed by the project and the current second; the transaction holds it until it ends | Those before the oldest second from which a writer of the project still holds a lock, read from `pg_locks` before the list |
| Spanner | The commit timestamp (`allow_commit_timestamp`) | All: a strong read sees every event up to its timestamp, and a later commit sorts after them |
| SQLite | The clock, raised past every event already stored in the project; the one writer holds its lock from the stamp to the commit | All |

`EventsSettledBefore` returns the bound; `ListEventsAfterCursor` and the
ascending list apply it.

**Rejected:**

- *A safety lag*, listing only events older than now minus a margin, holds
  only while every transaction that writes an event ends within the margin.
  Nothing bounds a Path B transaction: Postgres 17's `transaction_timeout`
  would abort every slow mutation, a serverless instance frozen mid-transaction
  outlives any margin, and on Spanner the application servers' clock skew adds
  to it. A lag also delays every event, not only those behind an open
  transaction.
- *A snapshot `xmin` guard* bounds transaction IDs, not times. Postgres
  assigns an ID at a transaction's first write, not when it stamps an event,
  so a finished transaction with an older ID can have stamped its events after
  a running one: listing only IDs older than the oldest running one still
  passes the running one's events.
- *The oldest `xact_start` in `pg_stat_activity`* holds every project back by
  the database's oldest open transaction, a retention purge or a dump
  included. It also sees only the sessions of the reader's role, and only
  while `track_activities` is on.

## Amendment (2026-11-10): the platform project needs no claim

§4 hides a project's events until it is claimed, so that nobody reads its
history before an accountable owner exists
([ADR 046](046-claim-lifecycle-v2.md)). The platform project is never
claimed: it is the deployment's own, with its operators from the start. Its
events were stored but shown to no one, so the console's Events screen for it stayed
empty.

**Decision.** The platform project's events are visible as a claimed
project's are.

- `GET /events` and `GET /events/{event_id}` read them, and the shipper exports
  them: one gate for reads and export, as §4 says.
- The platform project is the one the server already names for claims and
  grants: the built-in project under `platform.bootstrap_project`, or named
  by `platform.project_id`. Without one, every project waits for its
  claim, as before.
- Unclaimed customer projects stay hidden, except from platform operators
  ([next amendment](#amendment-2026-11-10-platform-operators-see-every-project)).
  The gate's reason, no history before an owner, does not apply to a project
  that has its admins from the start.
- Who may read is unchanged: `events.read` on the platform project decides,
  so only those who already administer it gain anything.
- An export without a cursor for the platform project ships its retained
  history from the start (§3), once.

## Amendment (2026-11-10): platform operators see every project

§4 hides an unclaimed project from everyone who holds `events.read` on it,
the deployment's platform operators
([ADR 075](075-platform-operators.md)) included. Its reason is the project's
own secret: a bearer with no identity behind it should not read history
before an accountable owner exists ([ADR 046](046-claim-lifecycle-v2.md)).
Operators are not anonymous. The server's configuration names them, they
administer every project, and they can already read and change everything an
unclaimed project holds. Hiding its events from them hid only what happens on
their own platform.

**Decision.** A platform operator reads every project's events, claimed or
not, and the deployment's sinks ship them.

- `GET /events` and `GET /events/{event_id}` show an operator an unclaimed
  project's events as they show a claimed project's. Everyone else, the
  project's own secret and a platform user who is not an operator included,
  still gets an empty list or a 404 until the claim.
- The gate asks whether the caller is an operator (ADR 075 §3) only about a
  project that exists and is unclaimed. Only a session homed in the platform
  project costs a read. If the lookup fails, the request fails; it never
  answers with an empty page.
- An operator's read of an unclaimed project is marked on the request's events
  the way ADR 075 §5 marks an operator's writes.
- A project that is gone shows nothing, to an operator too (until the
  [amendment of 2026-12-29](#amendment-2026-12-29-a-deleted-projects-last-events-ship)).
- Deployment-scoped sinks ship every live project. They are set in the
  server's configuration, which ADR 075 §4 makes the root of operator trust,
  so they belong to the operators. When project-scoped sinks exist, a
  project's sink will ship only what its own readers see, and nothing before
  the claim.
- Each shipper tick now reads a cursor and a page for every project and sink,
  unclaimed projects included. A project's retained history ships from the
  start (§3), without waiting for the claim.

## Amendment (2026-12-29): a deleted project's last events ship

The shipper walked only the projects that exist, and a project's cursors were
deleted with it. `project.deleted` commits in the transaction that marks the
project deleted, from when no list of projects has it, so no sink ever got it, nor the events of the seconds before. With
`deleteProject` in the API, an external audit log would miss every deletion.

**Decision.** A deleted project ships until each sink has its last event,
before and after the `projects.purge` job
([runtime](../design/jobs/runtime.md#projectspurge)) removes its rows.

- `event_sink_cursors.project_id` has no foreign key: the cursor outlives the
  project, as its events do. Without it, a sink would get the project's
  retained history again.
- After the live projects, each tick asks per sink which deleted projects have
  an event after the sink's cursor. The `project.deleted` event names them,
  through a partial index, so a deletion has to record that event to ship.
- The retention purge deletes the cursors of a deleted project once its last
  event is gone. This is the one write to `event_sink_cursors` that is not the
  shipper's (§2).
- Platform admins read a deleted project's events, `project.deleted` among
  them, until retention removes them. Without it, nobody could see in the API
  who deleted a project. Everyone else's access ends with the project. This
  replaces the [amendment of 2026-11-10](#amendment-2026-11-10-platform-operators-see-every-project),
  under which a project that is gone showed nothing to an operator either.

## Amendment (2026-12-30): a project's own export is a destination

§3 plans a webhook that a project's admin sets up: an event sink with
`scope=project` at `POST /projects/{id}/event_sinks`. The resource map called
the same thing `/projects/{id}/webhooks`, and the permission catalog
`webhook.*`. None of it is built on `main`, where every sink is the
operator's, set in the server's configuration. So the three names can still
become one.

**Decision.** A project's own export is a **destination**, at
`/projects/{id}/destinations`, with the permissions `destination.read`,
`destination.write` and `destination.delete`. The contract reserves these in
place of `webhook.*`. §3's `scope=project`, its limit of one webhook per
project and its path are withdrawn. Where §3 and the
[amendment of 2026-11-10](#amendment-2026-11-10-platform-operators-see-every-project)
speak of a project-scoped sink, read destination: it sends only what the
project's own readers see, and nothing before the claim.

- A destination receives the project's events and has a `type`: `webhook` is
  built first, `otlp` for an OpenTelemetry collector next. Another place that
  takes events is another type, not another resource.
- No sign-in and no API call waits for a destination. What it missed is sent
  again for as long as Zitadel keeps the event.
- A **hook** is the other case: Zitadel waits for the answer, because the
  answer changes what happens next. The claims hook of
  [ADR 082 §6](082-oauth-and-oidc-server.md#6-claims) is the only one planned.
  It is a field of the API it runs for, so a slow backend holds up that API
  and not every sign-in. A later hook, such as a check during sign-up, has to
  say first what happens when it is down.
- A **sink** stays what the server's configuration calls it, under
  `events.export.sinks`: the operator's export of the whole deployment. It
  sends one unsigned event per request, a destination sends signed batches.
  Once both send the same format, a sink can be called a destination as well.
- The MVP branch has a first version of destinations
  ([#3849](https://github.com/zitadel/nextgen/pull/3849)). Two things have to
  change before it moves to `main`: its path, which is `/destinations` there,
  and the five seconds for which it holds every event back, a lag that the
  [amendment of 2026-10-30](#amendment-2026-10-30-no-cursor-skips-a-late-commit)
  rejects.
- Two things are neither. SCIM keeps another system's users in step and is a
  config of an application
  ([identity model](../design/api/identity-model.md#applications)). A mail
  provider brings messages to people ([ADR 050](050-dev-inbox.md)).

**Rejected:**

- *Webhook,* as the resource's name. An OpenTelemetry collector is not a
  webhook, so it would need a second resource for the same job. Stripe sends
  events to webhooks, Amazon EventBridge and Azure Event Grid, and calls all
  three [event destinations](https://docs.stripe.com/event-destinations). The
  docs can keep "webhooks" in a page's title, the word people search for.
- *Integration,* one word for destinations and hooks. It hides whether Zitadel
  waits, which decides what breaks when the other side is down, and one
  permission would cover both. The word is also taken: in
  [#1283](https://github.com/zitadel/nextgen/issues/1283) a client of an
  application is an integration, and so is the software a customer connects.
- *Target,* v4's word for both. Here it says what a deployment points at
  ([glossary §4](../design/glossary.md#4-resources)).
