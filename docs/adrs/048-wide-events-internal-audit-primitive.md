# ADR 048: Wide Events as Internal Audit Primitive

> **Status:** Implemented — 2026-10-24 (originally Proposed 2026-07-03)
> **Date:** 2026-07-03
>
> **Amendment (2026-10-24):** shipped in #808 (`internal/audit/`), with
> `x-audit` declarations (#901) and requestor context on `request.api`
> (#964). The ADR 053 §8 amendment below is only partly built: events carry
> `metadata.authorization` with `path` and `actor_home_project_id`, set today
> only for the `platform_operator` path of
> [ADR 075](075-platform-operators.md); the `team_id` rule is unchanged.
> **Context:** Audit logging for nextgen relational storage
> **Builds on:** [ADR 028](028-storage-v2-statements-and-dialects.md), [ADR 010](010-session-auth-attempt-check-model.md), [ADR 011](011-resource-identifiers.md), [ADR 047](047-dialect-id-generation.md), [ADR 008](008-users-eav-store.md), [ADR 033](033-internal-permission-management.md), [ADR 046](046-claim-lifecycle-v2.md), [oxidel ADR-023](https://github.com/zitadel/oxidel/blob/main/docs/adr/023-wide-events.md)
> **Related:** [ADR 049](049-events-api-retention-export.md) (API, retention, export)
>
> **Amended by:** [ADR 049's amendment of 2026-10-30](049-events-api-retention-export.md#amendment-2026-10-30-no-cursor-skips-a-late-commit):
> how each dialect stamps `created_at`, so that no cursor skips a late commit.
> Postgres stamps `clock_timestamp()`, not `now()`, and Spanner the commit
> timestamp.
>
> **Amendment (2026-11-10):** `events` gains seven indexes, for the list by
> category, type, actor and resource and for following one request, session or
> login flow, and a list over several categories or types is read one value at
> a time. A filter no index holds is matched over a bounded number of events a
> request. See
> [the amendment](#amendment-2026-11-10-indexes-for-the-reads-the-console-makes).
>
> **Amendment (2026-11-10, request filters):** `events` gains `status_class`
> and `operation_status` columns and three more indexes, so the list by
> resource type, by an API request's operation and by its status class is
> read from an index too. See
> [the amendment](#amendment-2026-11-10-the-resource-type-and-api-requests-by-operation-and-status).
>
> **Amendment (2026-11-11):** `events` gains a `user_id` column, the user an
> event concerns whoever acted, and an index for it, and `GET /events`
> filters on it. See
> [the amendment](#amendment-2026-11-11-the-user-an-event-concerns).
>
> **Amendment (2026-11-26):** `events` gains a `correlation_id` column, the
> chain of requests an event belongs to, and an index and a `GET /events`
> filter for it. A request inherits the ID from the stored thing that brought
> it: an authorization request, a login flow, an auth attempt, an invitation
> or a claim challenge. See
> [the amendment](#amendment-2026-11-26-a-correlation-id-that-requests-inherit).
>
> **Amendment (2026-11-27):** a new correlation ID is `corr_` and 32 hex
> digits, so it says what it is and is not mistaken for the request's trace
> ID in `metadata.trace_id`, which has the shape of its digits. See
> [the ID](#amendment-2026-11-26-a-correlation-id-that-requests-inherit).
>
> **Proposed amendment — [ADR 053 §8](053-cross-project-principals.md#8-audit-events-are-written-in-the-protected-project):**
> if ADR 053 is accepted, the emit-time rule for `team_id` changes. Today the
> column captures the resolved credential's `ScopeContext` team, which for a
> cross-project actor would be a team in the actor's *home* project. ADR 053
> restricts the column to protected-resource scope and moves the actor's home
> project, authorizing assignment ids, path, and team into non-PII
> `authorization` metadata on the event. The DDL comment and the scope table
> below still describe the pre-amendment rule.

## Context

Classic ZITADEL stores every mutation as an immutable event in an eventstore; the
audit trail and application state are the same stream. nextgen deliberately uses
**relational tables as the source of truth** instead. That removes projection
complexity and improves read performance, but it also removes the built-in audit
stream unless we add one back.

Operators, compliance reviewers, and incident responders need to answer questions
like:

- Which AI agent accessed user X's data using a delegated token?
- What did application Z do in the last hour?
- Reconstruct the full timeline for this login flow.
- Which admin changed this flow definition?

OpenTelemetry distributed tracing solves **latency debugging across services**,
not business-dimension queries. Operational logs via [`zlog`](../../apps/api/internal/instrumentation/zlog/)
are ephemeral and not tenant-queryable. We need a first-class, append-only,
queryable audit stream stored in the database.

**Scope boundary:** Event emission is defined on **v2 `AllStatements` / statement
TX only** ([`internal/storage/`](../../apps/api/internal/storage/),
[`internal/service/statement.go`](../../apps/api/internal/service/statement.go)). The v1
repository and dialect tree under `internal/storage/database/` is **retired**
([ADR 028](028-storage-v2-statements-and-dialects.md)). Product persistence is
fully on `AllStatements`. Mutating statement methods that need an audit record
call `InsertEvent` in the same transaction once `EventStatements` exists.
Operational request middleware logs ([ADR 030](030-error-model-mapping-and-reporting.md),
`zlog`) are **not** the audit source of truth.

**Pre-claim policy:** Per [ADR 046](046-claim-lifecycle-v2.md) (and
[claim-flow](../design/platform/claim-flow.md)), events are **emitted and stored
from project creation onward**, including the pre-claim window (`CreateProject`,
config push, claim init/complete, unclaimed-mode agent work). **List, get, and
export** stay gated until claim — operators and shippers cannot read or forward
unclaimed-project events (see [ADR 049](049-events-api-retention-export.md)).
No retroactive backfill is required: history already exists in `events` when
claim succeeds. This is product policy for visibility, not a storage limitation.

This ADR adapts the wide-event model from
[oxidel ADR-023](https://github.com/zitadel/oxidel/blob/main/docs/adr/023-wide-events.md)
for nextgen tenancy (`project_id` instead of `org_id`).

## Decision

### 1. One `events` table (wide event model)

All audit categories share a single append-only table. A wide event is a flat
record with all relevant context attached at write time — no joins required for
common queries.

```sql
CREATE TABLE zitadel_nextgen.events (
    -- Identity (dialect-minted managed ID per ADR 047; e.g. evt_<opaque>)
    project_id          TEXT        NOT NULL
    , id                TEXT        NOT NULL
    , event_type        TEXT        NOT NULL       -- 'user.deactivated', 'request.api', etc.
    , category          TEXT        NOT NULL       -- 'request', 'auth', 'session', 'admin', 'entity', 'signal'
    , occurred_at       TIMESTAMPTZ NOT NULL       -- when the action happened (DB clock; see §4)
    , created_at        TIMESTAMPTZ NOT NULL DEFAULT now()  -- when the row was inserted (DB clock)

    -- Authorization scope captured at emit time (immutable)
    , team_id           TEXT                    -- NULL = project-scoped; set for team-scoped credential context

    -- WHO
    , actor_id          TEXT
    , actor_type        TEXT                    -- 'human', 'service', 'system', 'agent'

    -- WHAT
    , entity_type       TEXT                    -- 'user', 'session', 'token', 'project', etc.
    , entity_id         TEXT

    -- HOW (delegation / grant provenance; see ADR 033 §5)
    , client_id         TEXT        NOT NULL DEFAULT ''
    , token_id          TEXT        NOT NULL DEFAULT ''
    , delegation_type   TEXT        NOT NULL DEFAULT ''   -- 'direct', 'delegated', 'pat_shared', 'exchanged'
    , delegation_id     TEXT        NOT NULL DEFAULT ''   -- explicit agent delegation id when applicable
    , grantor           TEXT        NOT NULL DEFAULT ''   -- principal that granted the delegation

    -- WHERE (device context; server-authoritative when set)
    , fingerprint       TEXT        NOT NULL DEFAULT ''

    -- WHEN (correlation scopes; server-authoritative)
    , request_id        TEXT
    , session_id        TEXT
    , flow_id           TEXT

    -- Arbitrary data
    , payload           JSONB       NOT NULL DEFAULT '{}'
    , metadata          JSONB       NOT NULL DEFAULT '{}'

    , PRIMARY KEY (project_id, id)
);
```

**Nullability convention:** correlation / identity dimensions that may be
absent (`team_id`, WHO/WHAT/`request_id`/`session_id`/`flow_id`) are
**nullable** (`NULL` = not applicable). Delegation and device dimensions
(`client_id`, `token_id`, `delegation_*`, `grantor`, `fingerprint`) are
`NOT NULL DEFAULT ''` (`''` = resolved, possibly empty).

Event row `id` is a dialect-minted managed identifier
([ADR 047](047-dialect-id-generation.md)): Go `NewManagedID` / statement helper
supplies the PK on INSERT (no SQL `IDENTITY` / client-supplied resource PK).

At emit time, capture `project_id` and optional `team_id` from the resolved
credential scope (`ScopeContext` per
[url-architecture.md](../design/api/url-architecture.md)). Team-scoped list/get
filters use the **stored** `team_id`, not recomputed membership. See
[ADR 049](049-events-api-retention-export.md) for API authorization rules.

Events are **not** registered in `resource_scope_index`. That table stays a
small map for durable globally-addressable resources
([ADR 033](033-internal-permission-management.md),
[url-architecture.md](../design/api/url-architecture.md)); high-volume TTL audit
rows do not belong there. `GET /events/{event_id}` is **project-scoped** (see ADR 049).

Per-sink export delivery is tracked with per-(sink, project) watermark cursors;
see [ADR 049 §3](049-events-api-retention-export.md).

**Indexes:**

- **Required now:** `(project_id, created_at, id)` for list/export keyset
  pagination ([ADR 027](027-cursor-based-pagination.md)). The keyset predicate
  is `WHERE (created_at, id) > ($1, $2) ORDER BY created_at, id`. Including
  `id` is required: many events share the same `created_at` (same millisecond),
  and without the tie-breaker column cursors are unstable and the planner cannot
  satisfy the tuple predicate as an efficient index range scan.
- **Deferred:** Additional indexes when concrete query paths and predicates are
  measured. Avoid speculative partial indexes on `NOT NULL DEFAULT ''` columns
  unless predicates exclude empty strings. The first seven were measured and
  added on 2026-11-10
  ([amendment](#amendment-2026-11-10-indexes-for-the-reads-the-console-makes)),
  and three more the same day
  ([amendment](#amendment-2026-11-10-the-resource-type-and-api-requests-by-operation-and-status)).

**Ordering:** List and export use keyset pagination on `(created_at, id)` within
`project_id` per [ADR 027](027-cursor-based-pagination.md). Forensic "when did
it happen" uses `occurred_at`.

### 2. Correlation scopes (six dimensions plus tenancy)

Every event participates in up to six independent grouping dimensions plus
tenancy. Primary correlation columns are **server-authoritative** (see §4).

| Scope | Column | Groups |
|-------|--------|--------|
| **Tenancy** | `project_id` | All events within a project |
| **Team** | `team_id` | Events emitted under a team-scoped credential |
| **Request** | `request_id` | All events from a single HTTP request |
| **Session** | `session_id` | All events from a user session |
| **Flow** | `flow_id` | All events from a login flow |
| **Device** | `fingerprint` | All events from a device |
| **App** | `client_id` | All events from an application or AI agent |
| **User** | `actor_id` | All events by a user |
| **Account** | `user_id` | All events that concern a user, whoever acted (amendment of 2026-11-11) |

Admin and forensic queries use these scopes directly:

```sql
-- What did the AI agent do?
SELECT * FROM events
WHERE project_id = $1 AND client_id = 'agent_copilot'
ORDER BY created_at, id;

-- All delegated access for user X
SELECT * FROM events
WHERE project_id = $1 AND actor_id = 'user_123' AND delegation_type != 'direct'
ORDER BY created_at, id;

-- Everything in this login flow
SELECT * FROM events
WHERE project_id = $1 AND flow_id = 'flow_xyz'
ORDER BY created_at, id;
```

Client-supplied correlation hints (if accepted at all) live in
`metadata.client_hints` and are marked **untrusted**. They are not primary
audit filter dimensions and are not indexed for forensic queries.

### 3. Event categories

| `category` | When emitted | Emission path → durability | Sampling |
|------------|--------------|----------------------------|----------|
| `request` | HTTP handler completed **and** `project_id` is known (authenticated API or public login/flow) | Path A → batched flush (N/T); visibility ≤ T; bounded crash-loss / drop-on-overflow (§4) | None |
| `auth` | Token issue/revoke/exchange, login outcomes, MFA decisions | Path B → in-TX with the mutating statement; no loss | None |
| `session` | Session create/end, step-up, handoff | Path B → in-TX with the mutating statement; no loss | None |
| `admin` | Team, API key, config push, RBAC mutations | Path B → in-TX with the mutating statement; no loss | None (mutations only) |
| `entity` | User/project lifecycle semantic events | Path B → in-TX with the mutating statement; no loss | None |
| `signal` | Platform bot/abuse signals ([ADR 019](019-captcha-gate-and-bot-signals.md)) | Path B → in-TX with the auth-attempt/check mutation | None |

Public login/flow HTTP emits `request` when the handler stamps `project_id`
(actor/token stay empty). Health/ready/live probes have no project and emit
**no** `request` event.

**Durability bars differ by path:** Path B categories are **transactional audit**
(co-committed with the mutation). Path A `request` events are **best-effort
access telemetry** (batched; may be lost on crash before drain or on bounded
overflow). Compliance readers must not treat them as the same guarantee.

### 4. Two emission paths (Go code, not database triggers)

Emission is implemented in Go application code. Database triggers and CDC are
explicitly rejected — Spanner does not support triggers, and CDC loses semantic
event names.

```mermaid
flowchart TB
  subgraph emit [Emission paths]
    MW[RequestContextMiddleware]
    Auth[AuthGate context enrichment]
    Stmt[v2 Statement mutations]
  end
  subgraph tx [Same DB transaction when mutating]
    EntitySQL[Entity INSERT UPDATE DELETE]
    EventSQL[events INSERT]
  end
  MW -->|"enqueue request event → batch flush"| EventSQL
  Auth --> MW
  Auth --> Stmt
  Stmt --> EntitySQL
  Stmt --> EventSQL
```

#### Path A — Request-wide events (`project_id` known)

Extend the existing request-ID middleware
([`internal/api/middleware/request_id.go`](../../apps/api/internal/api/middleware/request_id.go))
into a **RequestContext** middleware:

- Extract or generate `request_id` (W3C traceparent-compatible 128-bit hex).
- Resolve correlation fields from **server state**, not client headers:
  - `session_id` — authenticated token / server session record
  - `flow_id` — active auth attempt or flow engine context
  - `fingerprint` — server-derived device binding when available; otherwise omit
    (empty string)
- Optional `X-SDK-Name` and `X-SDK-Version` headers may be read for operational
  logging ([`zlog`](../../apps/api/internal/instrumentation/zlog/)) and OTEL Tier 3
  export — they are **not persisted** on audit event rows.
- Client headers named `session_id`, `flow_id`, or `fingerprint`, if accepted at
  all, go into `metadata.client_hints` as untrusted hints only.
- After the handler completes, if **`project_id` is known**, enqueue one
  `category=request` wide event containing: `operation_id`, HTTP method, route
  template, status code, duration, and actor/delegation dimensions from context
  (including `delegation_id` / `grantor` when acting under an agent delegation
  per [ADR 033 §5](033-internal-permission-management.md)). Public login/flow
  stamps `project_id` without a token (`Authenticated` stays false). `POST /projects`
  stamps the minted `project_id` after create succeeds. `createFlow` mints
  `flow_id` and stamps the actor slot **before** the state machine starts, so
  Path B `auth.attempt.created` shares `flow_id` with Path A `request.api`.
  Path B `FromContext` copies `request_id` from the HTTP middleware even when
  AuthGate did not run. Probes (`healthz` / `readyz` / `livez`) leave
  `project_id` empty and are skipped.
- Path A `request.api` may set `metadata.client` (`ip`, `user_agent`, `origin`)
  from the User-Agent middleware (IP) and length-capped `User-Agent` / `Origin`
  headers. That is observed requestor context for **export-time SIEM join** on
  `request_id`. Live bot/fraud decisions stay
  [ADR 019](019-captcha-gate-and-bot-signals.md); do not read event metadata as
  a risk-evaluator signal. Path B metadata stays `{}`. When an application's
  server makes a sign-in call, the visitor it named is in `metadata.visitor`,
  a claim and not observed
  ([ADR 103 §2](103-sign-in-calls-for-an-app-drawn-login.md)).
- Response header `X-Request-Id` echoes the assigned `request_id`.

**Durability (batched insert, DB clock):** Request-wide events are **not**
inserted synchronously per API call. Middleware enqueues into an **in-process
bounded durable-intent buffer** (not per-request awaited INSERT).

1. Each buffered item stores payload fields, `startedAt` (HTTP middleware
   entry — forensic `occurred_at`), and `enqueuedAt` (buffer residency / MaxAge
   only). Go clocks compute `wait`; they are **not** wall-clock stamps written
   to the row.
2. A flusher writes batches when either:
   - batch size reaches **N** (suggested default **100**), or
   - **T** elapsed since the oldest buffered event (suggested default **1s**).
3. Timestamps use the **database `now()` as the single time server**:

```sql
-- $wait_interval = time.Since(startedAt) at successful insert
INSERT INTO zitadel_nextgen.events (..., occurred_at, created_at, ...)
VALUES (..., now() - $wait_interval, now(), ...);
```

   - `occurred_at` — when the request **started** (`now() - wait`), so
     `request.api` sorts first among events sharing `request_id`
   - `created_at` — when the row was written (`now()` / `DEFAULT now()`)
   - Payload `duration_ms` / `status` describe completion; they are not used
     as the sort timestamp
   - Recompute `wait` at the **successful** insert (including after retries) so
     `occurred_at` stays honest.
   - Dialect note: Postgres `now()` is transaction-start time (all rows in one
     flush TX can share `created_at` — `(created_at, id)` tie-break is
     load-bearing). Spanner `CURRENT_TIMESTAMP()` is statement-eval time; commit
     timestamps have read-back restrictions — statement helpers abstract this.
4. List/export keyset pagination stays on `(created_at, id)`; forensic timing
   uses `occurred_at`.
5. **Bounded buffer:** when full, **drop the new enqueue** (preserve older
   buffered events) and increment a metric. Do not block the request path.
6. **Flush failure:** retry with backoff; on give-up, drop the batch and
   metric/alert. Not silently ignored.
7. On process shutdown: **drain** the buffer (flush remaining events) before
   exit.
8. Domain events (Path B) stay **in-TX with the mutation** — only
   `category=request` is batched.

[`zlog`](../../apps/api/internal/instrumentation/zlog/) masking
([ADR 030](030-error-model-mapping-and-reporting.md)) remains acceptable for
operational logs only — not for audit durability. A durable outbox + worker is
a future optimization beyond this in-process buffer.

#### Path B — Domain events on statement mutations

Add to [`internal/service/statement.go`](../../apps/api/internal/service/statement.go):

```go
type EventStatements interface {
    InsertEvent(ctx context.Context, event *domain.Event) error
}
```

`EventStatements` is composed into `AllStatements` alongside entity statement
interfaces.

- `InsertEvent` executes on the same `queryExecutor` / transaction as entity SQL
  ([`internal/storage/dialect/postgres/tx.go`](../../apps/api/internal/storage/dialect/postgres/tx.go)).
- Each `statement_<entity>.go` method that **mutates state** and needs an audit
  record calls `InsertEvent` with a **semantic** `event_type` (e.g.
  `project.created`, `user.deactivated`) — not row diffs or generic `UPDATE`
  mirrors.
- The service layer constructs the `domain.Event` struct (payload, correlation
  context); the statement layer persists it in-TX.
- For Path B, `occurred_at` and `created_at` are both DB `now()` at INSERT
  (wait ≈ 0); no separate wait parameter is required.
- Event `id` is minted via dialect `NewManagedID` before insert
  ([ADR 047](047-dialect-id-generation.md)).

Example event types (non-exhaustive samples). The living operation →
`event_type` → payload catalog is
[events-catalog.md](../design/api/events-catalog.md):

| `event_type` | `category` | Trigger |
|--------------|------------|---------|
| `request.api` | `request` | Authenticated HTTP handler completes |
| `project.created` | `entity` | `CreateProject` statement (including pre-claim) |
| `user.created` | `entity` | User create statement |
| `session.deleted` | `session` | Explicit session delete |
| `session.expired` | `session` | Session reaper / TTL cleanup |

Passive session expiry has no user-triggered mutation: the cleanup/reaper
statement that marks or deletes the expired session is the Path B emission
point for `session.expired` (distinct from explicit `session.deleted`).

**Path A buffer refinement:** flush also when the in-process buffer reaches
~80% of capacity `C` (with `C ≫ N`), in addition to batch size **N** and age
**T**. Drop only when the buffer is full.

### 5. AuthGate enriches delegation context

After token resolution (AuthGate / auth middleware), inject delegation dimensions
into request context:

| Dimension | Source | Validation |
|-----------|--------|------------|
| `client_id` | Token record (`tokens.application_id` or equivalent) | Guaranteed by token issuance |
| `actor_id` | Token record (`tokens.user_id`) | Guaranteed by token issuance |
| `token_id` | Token record | Guaranteed by token issuance |
| `delegation_type` | Inferred from token structure | Automatic |
| `delegation_id` | Explicit agent delegation when present ([ADR 033](033-internal-permission-management.md) §5) | Guaranteed by grant check |
| `grantor` | Principal that granted the delegation | Guaranteed by grant check |
| `project_id`, `team_id` | Resolved credential `ScopeContext` | Guaranteed by auth middleware |

The SDK's `X-Client-Id` header is **ignored** — the server resolves `client_id`
from the token itself to prevent spoofing.

`InsertEvent` and request middleware read delegation and scope dimensions from
context — no per-handler duplication. Grant check and audit record share the
same code path ([ADR 033 §5](033-internal-permission-management.md)).

**Delegation models** (same semantics as oxidel, plus explicit agent delegation):

| Mechanism | `delegation_type` | `client_id` source | `actor_id` source |
|-----------|-------------------|-------------------|-------------------|
| OIDC with `act` claim | `delegated` | Token application ID | `act.sub` claim |
| PAT shared with agent | `pat_shared` | Token `on_behalf_of_app` | Token user ID |
| Token Exchange (RFC 8693) | `exchanged` | Requesting client ID | Original subject token user |
| Agent delegation (ADR 033) | `delegated` | Agent principal / client | Acting agent; `grantor` + `delegation_id` set |
| Direct (no delegation) | `direct` | Token application ID | Token user ID |

### 6. Relationship to `checks` (ADR 010)

[`checks`](010-session-auth-attempt-check-model.md) remain the **deep forensic
store** for challenge material, failure counts, and supersession timelines.

Events store **references only**:

- `check_id`, `session_id`, `authenticator_id`, `check_type`, outcome enums
- Never `challenge_payload` or `factor_payload`

Event types like `auth.check.failed` point investigators to the `checks` table
for detail. This avoids duplicating high-volume JSONB while preserving an
audit-friendly summary at the event layer.

### 7. Event payload shapes

**Non-user resources** (project, team, flowdef, branding, …) use:

| Operation | Payload |
|-----------|---------|
| Create | Full **allowlisted snapshot** of fields the mutate API wrote |
| Update | **Delta with new values** — only changed allowlisted fields; absent = unchanged |
| Delete / simple state flip | Empty `{}` unless a reason enum is required |

Primary identity lives on the event envelope (`entity_id`, `session_id`, …),
not duplicated in payload. Secondary ids (e.g. `user_id` on a factor event,
`auth_attempt_id` on a check) are allowed. The living allowlist is
[events-catalog.md](../design/api/events-catalog.md).

#### EAV users (ADR 008)

User mutations through the header/data/registry model
([ADR 008](008-users-eav-store.md)) require special emit rules:

| Operation | Event | Payload |
|-----------|-------|---------|
| Create user | `user.created` | schema ref; **attribute keys** written; **values only** for `x-audit` fields — never primary `user_id` echo |
| Patch attributes | `user.updated` | keys touched + `x-audit` values for those keys (same rule as create) |
| Unique violation | `user.create.failed` | key name — not value |
| Deactivate | `user.deactivated` | lifecycle reason enum (identity on envelope) |

No generic auto-diff of `user_attributes` JSON. Attribute values appear in event
payloads only when explicitly allowlisted (see §8).

#### Failure events and aborted transactions

Any failure event emitted after a statement aborts (unique violation,
constraint failure, and future failure types such as some
`auth.check.failed` paths) needs a **dialect-specific** path — not only
`user.create.failed`:

| Dialect | Failure-event emission after aborted mutating TX |
|---------|--------------------------------------------------|
| **PostgreSQL** | Prefer **SAVEPOINT** before the risky statement; on failure, `ROLLBACK TO SAVEPOINT`, then `InsertEvent` in the remainder of the same TX, then commit. |
| **Spanner** | No savepoints. Abort/rollback the mutating TX, then emit the failure event in a **new short transaction**. That separate TX is inherently **weaker than co-commit** (at-most-once): a crash between rollback and the new TX loses the failure event. |

SAVEPOINT is preferred on Postgres because it keeps a single connection and
commit for the request, and `ROLLBACK TO SAVEPOINT` is cheaper than aborting
the whole TX and starting a new one.

Optional **preflight** uniqueness checks reduce how often the conflict path
runs (happy path stays one TX), but races still need the dialect-specific path
above.

**Not supported:** emitting a failure event inside an aborted transaction
without a savepoint (Postgres), or after Spanner abort without a new TX.

### 8. PII policy — deny-by-default

Opt-in blocklists (`x-sensitive: true` on every field) do not scale. Event
payloads use a **deny-by-default** model:

1. **Default:** payloads contain resource IDs, enums, key names, counts, and
   timestamps — never raw user attribute strings.
2. **Allowlist:** new schema annotation `x-audit: true` (or `x-audit:
   "identifier"`) marks fields explicitly safe to include in audit payloads
   (e.g. email as a correlation identifier). Fields without `x-audit` are omitted.
3. **Go enforcement:** typed event payload structs and an `audit.Marshal` helper
   at emit time apply schema allowlist rules for user-derived data. Handlers
   cannot accidentally dump a full user object into an event.
4. **`x-sensitive` and audit:** audit payloads do **not** use `x-sensitive`; they
   use deny-by-default + `x-audit`. The `x-sensitive` annotation remains for
   API/flow payload redaction (non-audit) — OpenAPI `user-property`, console
   input masking, and config normalize still use it. These mechanisms are
   complementary, not replacements. See
   [user-schema.md](https://github.com/zitadel/nextgen/blob/f4a3aa52a7924b8b83506fab893d40cdb01471a5/docs/design/flowengine/user-schema.md).
5. **Not log redaction:** [ADR 030](030-error-model-mapping-and-reporting.md)
   keeps secrets out of operational logs by type (`domain.Hashed`); that does
   **not** define audit allowlists.

Secrets, passwords, challenge material, and token values are **never** included
regardless of annotation.

### Amendment (2026-08-14): `x-audit` is declared; `x-sensitive` is gone

`x-audit` is now part of the user-schema dialect
(`api/openapi/endpoints/schemas/user-property.json`), declared as a boolean. The
emitter enables the value for any non-empty string other than `"false"`, so the
declaration is the narrower of the two: `x-audit: "no"` would have enabled the
value while reading as a refusal, and now fails validation at push instead.
Point 2's `"identifier"` spelling is not part of the dialect — a field used to
correlate events is marked `x-audit: true` like any other.

Point 4 above no longer holds. `x-sensitive` was removed from the dialect along
with `x-verify`, `x-editable`, and `x-mfa` — none had a consumer, and the three
surfaces that point named (OpenAPI `user-property`, console input masking,
config normalize) no longer reference it. `x-audit` is the only annotation
governing audit payloads. A value withheld from read responses is `writeOnly`,
native JSON Schema the dialect documents rather than declares, and nothing
enforces it yet. The dialect keeps `additionalProperties: true`, so a document
still carrying `x-sensitive` validates and is ignored rather than rejected.

### 9. OTEL is Tier 3 export only

OpenTelemetry remains an **export format** for forwarding to an operator's
collector (Splunk, Datadog, Grafana, etc.). ZITADEL never reads audit truth
from OTEL.

```
Wide Event (internal)  ──→  OTEL Span (Tier 3 export)
                              └─ Customer collector → their tools
```

- Internal model uses `request_id`, not `trace_id`.
- `span_id` and `parent_span_id` live in `metadata` JSON for OTEL export
  projection only.
- [`zlog`](../../apps/api/internal/instrumentation/zlog/) and
  [`zotel`](../../apps/api/internal/instrumentation/zotel/) remain operational telemetry
  separate from the audit stream. SDK name/version headers may appear in
  operational logs but not in the `events` table.

When exporting to OTEL, the projector maps: `request_id → trace_id`,
`event.id → span_id`, `metadata.parent_span_id → parent_span_id`.

## Non-goals

- Database triggers or CDC as the primary audit mechanism.
- Unscoped public request logging (no `project_id`): probes, and flow
  requests that never resolve a project (invalid cookie).
- Retroactive fabrication of events that were never stored (pre-claim history
  is stored; visibility opens at claim — see Context).

## Consequences

### Positive

- Business-dimension queries work with simple WHERE clauses — no trace tree
  traversal.
- AI agent and delegated access activity is visible via `client_id`,
  `delegation_type`, `delegation_id`, and `grantor`.
- Transactional co-commit for domain events prevents "state changed but no log"
  races.
- Spanner-safe: no triggers; Go-defined emission on `AllStatements`.
- Deny-by-default PII policy scales without per-field opt-out annotations.
- No per-project sequence counter — parallel event inserts within a project.
- Immutable `team_id` at emit time avoids leaking historical events across team
  membership changes.
- Server-authoritative correlation fields prevent forged forensic timelines.
- Batched request events avoid per-call sync INSERT latency; DB `now()` keeps
  a single time server for `occurred_at` / `created_at`.
- Pre-claim forensic history is preserved for abuse investigations once claim
  unlocks visibility ([ADR 046](046-claim-lifecycle-v2.md)).
- `resource_scope_index` stays small; events do not inflate it.

### Negative / Risks

- **Volume:** one `request` event per in-scope API call (authenticated plus
  public login/flow) adds write amplification (amortized by batch flush).
- **Delayed visibility:** request events may appear up to ~T after the action
  (batch age); forensic queries should prefer `occurred_at` when timing matters.
- **Best-effort Path A:** crash before drain, overflow drop, or flush give-up
  can lose `request` events; Path B remains TX-safe. Metrics and alerts are
  required.
- **No live project FK on `events`:** `project_id` is an opaque tenancy scope.
  Hard-deleting a project leaves audit rows (including `project.deleted`) for
  retention to purge. The shipper iterates **live claimed projects**, so
  post-delete rows are not re-exported after the project disappears (v1).
- **Missing InsertEvent:** statement methods that mutate state but forget
  `InsertEvent` create coverage gaps — catch via review and
  [`stmttest`](041-storage-statement-contract-tests.md) contract coverage when
  implemented.
- **Pre-claim visibility gate:** stored events exist before claim but
  list/export stay closed until claim ([ADR 049](049-events-api-retention-export.md)).
- **Request vs domain correlation:** request events use a separate short TX
  from entity mutations; cross-correlate via `request_id` when investigating.
- **Dialect divergence:** failure-event emission uses SAVEPOINT on Postgres and
  a new TX on Spanner (at-most-once on Spanner) — statement helpers must
  abstract this.

## Related ADRs

| ADR | Relationship |
|-----|--------------|
| [049 Events API, Retention, and Export](049-events-api-retention-export.md) | HTTP surface, sink cursors, retention purge, external export; project-scoped get |
| [028 Storage v2 Statements](028-storage-v2-statements-and-dialects.md) | `AllStatements` / `EventStatements` is the emission boundary |
| [041 Storage Statement Contract Tests](041-storage-statement-contract-tests.md) | `InsertEvent` coverage belongs in `stmttest` when implemented |
| [033 Internal Permission Management](033-internal-permission-management.md) | Actor/delegation metadata; `resource_scope_index` is **not** used for events |
| [046 Claim Lifecycle v2](046-claim-lifecycle-v2.md) | Pre-claim: store always; visibility/export gated until claim |
| [047 Dialect-Owned ID Generation](047-dialect-id-generation.md) | Event `id` is dialect-minted managed ID |
| [030 Error Model](030-error-model-mapping-and-reporting.md) | `zlog` masking ≠ audit `x-audit` allowlist |
| [010 Session/Auth Attempt](010-session-auth-attempt-check-model.md) | Checks table is deep forensic store; events reference by ID |
| [027 Cursor-Based Pagination](027-cursor-based-pagination.md) | List API pagination over events |
| [008 Users EAV Store](008-users-eav-store.md) | User event payload rules |
| [019 Captcha Gate](019-captcha-gate-and-bot-signals.md) | `signal` category alignment |

## Amendment (2026-11-10): indexes for the reads the console makes

§1 kept one secondary index, `(project_id, created_at, id)`, and deferred the
rest until a query path was measured. The console's Events screen is that path:
it opens on a project's audit events, every category but `request`, narrows
them by type, actor or resource, and follows one request, session or login
flow from an event. The one index serves none of those. A filtered
`GET /events` walked the project's events, newest first, until it had a page,
or read the whole table and sorted the matches.

**Measured** on Postgres 18 with 3,000,000 events (a project of 2,000,000,
96% of them requests, and a project of 1,000,000 requests newer than its 40
audit events), a page of 25, warm:

| Read | Before | After |
| --- | --- | --- |
| One category, where requests are newer than every audit event | 139 ms, 1,000,000 rows read | 0.03 ms |
| A category the project has no event of | 145 ms | 0.01 ms |
| One type, where requests are newer than every event of it | 147 ms, 1,000,000 rows read | 0.04 ms |
| A type the project has no event of | 124 ms, the whole table read | 0.02 ms |
| One actor in one category, next page | 9 ms | 0.05 ms |
| One resource | 43 ms | 0.04 ms |
| One request | 109 ms, the whole table read | 0.02 ms |
| One session | 361 ms, 1,984,013 rows read | 0.02 ms |
| One login flow | 107 ms, the whole table read | 0.06 ms |
| The unfiltered list | 0.04 ms | unchanged |

**Indexes.** Each read is a range of one index, already in the page's order:

| Index | Serves |
| --- | --- |
| `(project_id, category, created_at, id)` | the list by one category |
| `(project_id, event_type, created_at, id)` | the list by one type |
| `(project_id, actor_id, category, created_at, id)` | what one actor did, in one category |
| `(project_id, entity_id, category, created_at, id)` | what happened to one resource, in one category |
| `(project_id, session_id, category, created_at, id)` | the events of one session, in one category |
| `(project_id, request_id, created_at, id)` | the events of one HTTP request |
| `(project_id, flow_id, created_at, id)` | the events of one login flow |

- The actor, resource and session indexes have the category before the time.
  Each of them can hold as many events as the project, most of one category:
  an actor's and a session's API requests, a user's sign-ins. With the time
  first, the events of any other category would be what is left after walking
  past those.
- Every index ends in `(created_at, id)`, so the `created_at` bounds narrow
  any of these ranges.
- On Postgres and SQLite the indexes on a nullable id leave out the rows that
  carry none (`WHERE … IS NOT NULL`). A filter by equality implies the id is
  not null, so the planner still uses them; SQLite's plans are pinned by
  `TestListEvents_FilterPlans`.
- On Spanner they index every row and keep `created_at` and `id` descending.
  Its documentation promises a `NULL_FILTERED` index only to a query that says
  `IS NOT NULL`, and declares keys `DESC` for a descending read. These were
  not measured: no local Spanner shows a plan.

**How a list is read.** `EventService.List` puts each list onto the index
that holds the most of its filter (`planEventRead`):

- Of the ids asked for, one reads: a request, else a login flow, else a
  session, else a resource, else an actor. A request and a login flow are one
  range each. A session, a resource and an actor are a range per category,
  the ones named or every one, merged in the page's order
  (`events.ListEach`).
- With no id, several types or several categories are a range each, merged
  the same way. With the category index in place, one statement over five
  categories still walked the `created_at` index (176 ms in the measurement
  above): no single range holds several values in time order. The page token
  stays the list's own, the last row's `(created_at, id)`.
- Everything else asked for is matched, as below: the other ids, a type
  beside an id, a category beside a type, and the application, fingerprint,
  resource type and team, which no index holds.

**Cost.** `events` takes a row per API request, and every index is a write on
that path. On the measured data the table is 1,344 MB with 398 MB of indexes
before, and the seven add 1,351 MB (the flow and resource indexes 7 and 9 MB,
since few rows carry either). A bulk insert of 200,000 request rows took 1.3
to 1.8 s with the one index, 2.2 to 2.6 s with the first four and 3.7 to
6.5 s with all seven.

The session and resource indexes gained the category after this was measured.

**A budget for what no index holds.** An index for each filter is not enough.
In one WHERE, a filter beside an indexed id is matched row by row over that
id's events, and a session or a resource can hold as many as the project; the
planner may also pick the other filter's index and walk further still. So
what a read's index does not hold is never part of its WHERE:

- `ScanEvents` reads the index range in order, at most `eventScanBudget`
  (1,000) rows, and returns each row's `(created_at, id)` and whether it
  matched, a `CASE` in the select list. The database has nothing to choose
  another index by, so what a statement costs is fixed by construction.
- `events.ScanEach` merges the ranges and the page's events are loaded by id.
- When a budget runs out before the page is full, the page holds what matched
  so far, possibly nothing, and `next_page_token` is the last row read rather
  than the last row returned. With several ranges the page ends at the first
  cut in its order, since a range cut short may hold rows that belong before
  what the others read behind it. A client follows the token until a response
  has none: the API reference says so, the console's button reads
  `Keep looking`, and the CLI names the next page under an empty one.

Measured through the API on Postgres 18 with 2,700,000 events, where one
session, one resource and one actor hold 300,000 events each and the few
events a narrower filter asks for are older than all of them. Every
combination of the console's filters was sent, 960 requests, with Postgres
logging each statement's plan:

| | Most rows one statement read | Slowest statement |
| --- | --- | --- |
| Every filter in one WHERE | 300,012, to return 12 | 82 ms |
| A budget | 1,000 | 0.53 ms |

- With every filter in one WHERE, 116 of 1,015 calls read past their page.
  With the budget none of 1,164 read past it, each on the index its range
  names, with nothing sorted. A request is at most six ranges.
- 911 of the 960 have an answer of at most 500 events. Each was followed to
  its end and returned exactly the events one unbounded read under the whole
  filter finds, in order: 9,185 calls, the slowest 6.8 ms.
- The longest took 301 calls, 362 ms in all: a type that no event of one
  resource has, matched over that resource's 300,000 events. That is what a
  budget costs. A rare match deep in a large range takes many calls, each
  cheap, where one statement took one call that could be arbitrarily slow.
- For the requests' view Postgres chose the time index and skipped the few
  audit events between (33 rows read for 26). On a project whose newest
  300,000 events are all audit events it chose the category index. That
  choice is the planner's, from table-wide statistics, and is the one read
  here that is not a range by construction.

**What would turn a matched filter into a range.** An index that ends in
`(created_at, id)`, and its place in `planEventRead`. The server does not
know which category an event type belongs to; if it did, a type beside an id
would read that id's one range of the type's category rather than six.

## Amendment (2026-11-10): a server that runs only while it serves a request

§4's Path A writes a request event up to T after the response, from a
background flusher. A Vercel function is paused once its last response ends,
so that write waits for the instance's next request, and is lost with an
instance that gets none. On the hosted cloud a flush also failed as its
instance woke although the database had committed it, and its retries then
met the batch's own rows and logged it as dropped.

- **A request can wait for its event.** `events.request.flush_wait` makes a
  request wait, up to that long, until its event is written. The buffer then
  flushes as soon as it holds an event, and requests in flight together
  share a write. Unset, the default, Path A is as §4 has it. The hosted
  cloud set two seconds until it moved to containers (2026-12-23), which keep
  running between requests and flush on SIGTERM. It leaves the wait unset now.
- **Path A stays best-effort.** Past the wait, or when the flush gives up,
  the request ends without its event.
- **A duplicate after a failed attempt is a written batch.** An event keeps
  the id its first insert minted and a batch is one transaction, so the
  failed attempt was committed and only its answer was lost. A duplicate on
  the first attempt ends the batch's attempts.
- **A batch of several events that is given up on is written one event at a
  time**, after three attempts or a duplicate on the first, so an event the
  database refuses costs no other. The single writes share ten seconds; what
  is not written by then is dropped.

## Amendment (2026-11-10): the resource type, and API requests by operation and status

The console's Events screen also narrows its list to one type of resource, and
the API requests to one operation or to the failed ones. The first amendment
left the resource type matched over a budget, and a request's operation and
status were only in its payload, which no index holds.

**Columns.** A `request.api` event stores the class of its `payload.status`
in `status_class` (`1xx` to `5xx`), and its `payload.operation_id` with that
class in `operation_status` (`createUser 4xx`), both written by the request
middleware (`RequestAPIPayload.Indexed`, `events.OperationStatus`). Every
other event leaves them NULL. A request refused before an operation ran has a
class and no operation; a status outside 100 to 599, which the payload's
schema rules out, sets neither, so every operation stored has its class.

**Indexes.**

| Index | Serves |
| --- | --- |
| `(project_id, entity_type, category, created_at, id)` | the events on one type of resource, in one category |
| `(project_id, operation_status, created_at, id)` | the requests to one operation, in one status class |
| `(project_id, status_class, created_at, id)` | the requests of one status class |

- The resource type holds the category before the time, as the resource,
  actor and session do: a type's events are mostly one category's, a user's
  sign-ins beside the changes made to users.
- The operation is held with its status class, so its failed calls are a
  range apart from its successful ones, however many of those there are. A
  list by operation alone is a range per class, five, merged
  (`events.ListEach`). `GET /events` takes at most ten operations.
- The operation and its class are one column, not two. With
  `operation_id = … AND status_class = …` in a WHERE, the status class's
  index serves it too, matching the operation row by row over every request
  of that class, and Postgres takes that smaller index whenever it expects at
  most a row from either. Measured as below with two columns, 62 of 7,899
  statements did. With statistics taken before a burst of 100,000 failed
  calls of another operation, such a read removed 100,000 rows by filter to
  return none (8 to 9 ms); on the one key column it read three buffers
  (0.007 ms).
- On Postgres and SQLite these leave out the rows without the value; on
  Spanner they index every row and keep the time descending, as in the first
  amendment. Spanner was not measured: no local Spanner shows a plan.

**How a list is read.** `planEventRead` puts the resource type after every
id: it reads, by category, only when no id does, and is matched beside one.
With neither, operations read before status classes, and both before types
and categories. An operation beside an id or a resource type is matched as
its keys, in the classes named or every one.

**No backfill.** The columns stay empty on the events stored before the
migration, and the API reference says those requests are not matched.
Filling them is an UPDATE of every request event, a row per API request kept
for the retention period: one long write on Postgres, and past the mutation
limit of a transaction on Spanner. Those events age out within the retention
period instead.

**Measured** through the API on Postgres 18 with 900,084 events in one
project: 300,000 successful `getSession` calls in one session (the newest),
300,000 changes to users, 300,000 sign-ins of users, and, older than all of
them, 12 events each of `createUser` failing with 409, `createUser`
succeeding, `getSession` failing with 503 or answering 302, a request refused
before an operation ran, a change to a user and a change to a team. 24
filters, each in four time windows and both orders, 192 requests and 1,418
calls, with Postgres logging each statement's plan:

- Every statement a page read ran on the index its range names, read at most
  26 rows for a page of 25, and sorted nothing; no residual filter, no
  sequential scan. Every statement a budget read stopped at 1,000 rows, the
  slowest 0.46 ms.
- 172 of the 192 have an answer of at most 500 events; each was followed to
  its end and returned exactly the events one unbounded read under the whole
  filter finds, in order. The others matched it as far as they were read.
- The longest took 301 calls: an operation beside the session that holds
  300,000 requests, matched over them. Before, a resource type was matched
  over the time index the same way: a type with 12 events behind 900,000
  others took 901 calls, and now takes one.

**Cost.** A request event takes two more index entries, an event with a
resource type one. On the measured data, after the burst (1,000,161 events,
400,067 of them requests), the three indexes were 99 MB (resource type),
38 MB (operation) and 61 MB (status class) beside the 224 MB table.

## Amendment (2026-11-11): the user an event concerns

An event named the user it concerns wherever its type happened to: the
resource for a change to the user, the payload for a credential or an identity
link, the actor for the token a sign-in minted, and nowhere for a sign-in
check, a deleted session or a revoked token. No filter of `GET /events` reads
a payload, so what happened to one user's account, a rejected password
included, was not one read.

**Column.** `user_id` is the user an event is about, whoever acted: the user
a session, a token, a sign-in check or a credential belongs to, and the user
a change or a grant was made to. The emitter sets it (`EmitSpec.UserID`). The
[catalog](../design/api/events-catalog.md#the-user-an-event-concerns) lists
the types that do, and `TestUserEventsSetUserID` holds every emitter to that
list. Every other event leaves it NULL, and so does an event of a listed type
that concerns no user: an anonymous session, a check before the identifier
resolved, a grant to a team or a key. The actor is unchanged: `actor_id`
answers what a principal did, `user_id` what happened to an account.

**Index.**

| Index | Serves |
| --- | --- |
| `(project_id, user_id, category, created_at, id)` | what happened to one user, in one category |

- The category comes before the time for the reason the actor's does: a
  user's sign-ins are a range apart from the changes made to the user.
- On Postgres and SQLite it leaves out the rows that name no user; on Spanner
  it indexes every row and keeps the time descending, as in the first
  amendment.

**How a list is read.** `planEventRead` puts the user after the resource and
before the actor: it reads, by category, when no request, login flow, session
or resource does, and is matched beside one. An actor beside it is matched.

**No backfill.** The events stored before the migration keep no `user_id`,
and the API reference says they are not matched. They age out within the
retention period, as in the amendment before.

**Measured** through the API on Postgres 18 with 600,048 events in one
project: 300,000 sign-in checks of one user, 300,000 API requests newer than
those, which concern no user, and, older than all of them, 12 changes to that
user, 12 of its sessions, 12 of its checks made by an administrator and 12
failed checks of another user. 11 filters (the user alone, in one and in two
categories, another user, an unknown one, and the user beside an actor, a
resource, a type and a session), each in both orders, 412 calls and 1,336
statements on `events`, with Postgres logging each statement's plan:

- Every statement a page read ran on the index its range names, read at most
  26 rows for a page of 25, and sorted nothing; no residual filter, no
  sequential scan. Every statement a budget read stopped at 1,000 rows.
- Each list that ended returned exactly the events one unbounded read under
  the whole filter finds, in order. The others, stopped after 40 calls,
  matched it as far as they were read.
- An actor beside the user is matched over the user's range: newest first,
  with the actor's 12 events behind the user's 300,000, 40 calls read 40,000
  rows and had returned none yet.

Spanner was not measured: no local Spanner shows a plan.

**Cost.** One more index entry for an event that names a user. On the
measured data the index was 54 MB beside the 160 MB table, with 300,055 of
600,074 events naming a user.

## Amendment (2026-11-26): a correlation id that requests inherit

§2's scopes each name one thing: a request, a session, a login flow. Work
that takes several requests had no scope of its own, and each feature that
needed one built it by hand:

| Chain | How its requests were joined |
| --- | --- |
| A login flow, its SSO callback and its handoff exchange | `flow_id`, sealed in the `_zflow` cookie and stored on `auth_attempts` for the two requests that arrive without the cookie. Three emitters passed it through `EmitSpec.FlowID`. |
| An invitation and its replacements | `journey_id`, stored on `invitations` and written to each event's payload, which no filter of `GET /events` reads. |
| An authorization request, the sign-in it asks for and the token its code buys | Nothing. The flow state kept the request's ID and no event recorded it. `auth.request.created` named no session or flow, and the token a code bought named only the session. |
| A project claim: the CLI's init, its polls and the browser's completion | Nothing. |

Two more things followed from how the scopes reached an event:

- **Path A and Path B read different context.** The request event read the
  mutable actor slot; a domain event preferred the actor the security handler
  stamped, a copy (`actorFromContext`). A flow bound on an authenticated
  request reached its `request.api` and not its domain events. The exchange
  and the SSO callback worked around that with `EmitSpec.FlowID`, and bound
  the flow for Path A after their transaction.
- **Nothing outside the API's middleware chain had a slot.** The OAuth
  endpoints are mounted with the request ID and no more.

**Column.** `correlation_id` is the chain an event belongs to: the requests
that one piece of work took, whoever sent them. It is NULL on an event whose
request is the whole of it, and `request_id` joins those.

**Carriers.** A chain crosses requests through something the server stored or
sealed, a carrier. The carrier holds the chain's ID:

| Carrier | Holds the ID in | Read by |
| --- | --- | --- |
| Authorization request | `auth_requests.correlation_id` | the flow created for it, the issue of its code and the code's redemption |
| Login flow | the sealed flow state (`FlowState.CorrelationID`) | every request of the flow |
| Auth attempt | `auth_attempts.correlation_id` | every request that acts on the attempt: the SSO callback, through its state, the handoff exchange, and the calls of the auth attempts API |
| Invitation | `invitations.journey_id`, as before | a read, a replace, a cancel, a look at the link, an accept and a decline |
| Claim challenge | `claim_challenges.correlation_id` | the claim page's read, the status polls and the completion |

**The rule.** Two calls apply it, and no emitter passes an ID:

1. A request starts without a correlation ID.
2. A request that reads a carrier it acts on takes the carrier's ID
   (`audit.JoinCorrelation`). The first carrier read decides; a request never
   changes chain. A list reads many carriers and joins none.
3. A request that creates a carrier stores its ID on it, and mints one first
   when it has none (`audit.EnsureCorrelation`). So a flow created for an
   authorization request is in that request's chain, and its attempt with it.
4. Every event the request writes from then on carries the ID, on both paths.
   An event written before the carrier was read does not, so a handler reads
   its carrier first.

- `createFlow` kept the `auth_request_id` it was given without reading the
  request. It reads it now, to join. A request the project does not hold
  starts no chain and fails nothing: the flow gets a chain of its own.
- A replacement invitation joins the original's chain inside the
  transaction, so it does not start one before.
- The status poll joins after its proof of possession, as it tells a caller
  without the initiating secret nothing else either.

**Where a chain ends.** A session and a token are not carriers. A chain ends
with the events that create them, `session.established` and
`auth.token.issued`, and the requests they authenticate afterwards each stand
alone. If they inherited, every request of a session would be one chain,
which `session_id` already is. A step-up flow on a session starts a chain of
its own.

**One holder a request.** The correlation ID and the flow ID live in one
mutable holder, `middleware.Correlation`, planted with the request ID by the
middleware every mount passes (`WithRequestContextMiddleware`), the OAuth
endpoints and the IdP callback included. `FromContext` reads it on both
paths, so the two cannot disagree.

- `ActorContext.FlowID` and `EmitSpec.FlowID` are gone. The exchange and the
  SSO callback bind the attempt's flow and join its chain before they emit.
- `Session.FlowID` stays, with `Session.CorrelationID` beside it: the
  exchange reads its attempt inside the storage statement, and the session
  it returns is how the service learns both. Neither is stored.
- `middleware.RequestContext` declared `SessionID`, `FlowID` and
  `Fingerprint` and nothing wrote them. They are gone, with the security
  handler's reads of them.
- A server assembled without that middleware still gets a holder where the
  actor slot or the actor is stamped, so a test harness need not mount it.

**The ID.** The server mints it and reads it back only from a carrier, never
from a request header, so §2's rule holds: a client cannot name a chain. What
a client can do is present a carrier: the flow cookie, a handoff token, an
authorization code, an invitation link, a claim challenge, each a secret, or
the `auth_request_id` a login page was opened with, which is a handle. A
flow created with someone else's handle joins that sign-in's chain. It names
no resource, so it is not a managed ID of
[ADR 047](047-dialect-id-generation.md), but it says what it is, as a request
ID's `req_` does (ADR 047 §5). A new ID is `corr_` and 16 random bytes as 32
hex digits (`domain.NewCorrelationID`). The digits have the shape of a W3C
trace ID; the prefix tells the ID from the request's own trace ID in
`metadata.trace_id`, which has that shape too. A stored ID of another shape,
an invitation's older `journey_id` or one minted before the prefix, keeps its
value; a new one has this shape.

**OpenTelemetry.** The model is a trace's: the chain is the trace, a request
a span in it, and a carrier is trace context kept at rest. The ID is still
not the live trace ID of [ADR 080](080-incoming-trace-context.md):

- A request learns its chain inside the handler, from a cookie or a row,
  after its server span has started. A started span cannot change its trace.
- With `trust_remote_spans` on, the caller chooses the trace ID.
- With tracing off there is none, and the audit trail does not depend on it.

What the two share:

- A request that joins a chain sets the ID as the attribute
  `zitadel.correlation_id` of its server span. Not a span link: the chain is
  no recorded trace to link to.
- A request whose server span is sampled writes that span's trace ID to
  `metadata.trace_id`, so an event leads to its trace in the operator's
  backend. It is observed context, as `metadata.client` is: not indexed, not
  a filter, and on Path A only.
- §9's export is to take the digits of `correlation_id` after `corr_` for the
  trace ID of an event that has one, and `request_id` as before of one that
  has none; an ID of another shape is mapped to one, as a `request_id` is. Nothing projects
  events to OTEL yet, so this is not built.

**Index.**

| Index | Serves |
| --- | --- |
| `(project_id, correlation_id, created_at, id)` | the events of one chain |

- It holds the time and no category, as the request's and the login flow's
  do: a chain holds few events.
- On Postgres and SQLite it leaves out the rows without the value; on Spanner
  it indexes every row and keeps the time descending, as in the first
  amendment of 2026-11-10.

**How a list is read.** `GET /events` takes `correlation_id`
([ADR 049 §1](049-events-api-retention-export.md)). `planEventRead` puts it
after the request and the login flow and before the session: it reads, as one
range, when neither of those is named, and is matched beside one. The plan is
pinned in `TestListEvents_FilterPlans`.

**What stays.**

- `flow_id` stays a scope of its own. One chain can hold several flows, a
  sign-up that was restarted or an invitation link opened twice, and the ID
  must match the path of `/flows/{flow_id}`.
- `payload.journey_id` stays on the invitation events, equal to their
  `correlation_id`. Retiring it changes their contract, as retiring
  `payload.user_id` would have.
- There is no parent pointer. A chain is flat and read as one range; a tree
  needs a read per level. `request_id` already groups the events of one
  request inside a chain.

**Why NULL outside a chain.** Setting it on every event, to the request ID
when nothing else, would let a reader group by one column. It would also add
an index entry for every API request on Postgres and SQLite, where the
partial index otherwise holds only the chains.

**No backfill.** The events stored before the migration keep no
`correlation_id`, and neither does a carrier stored or a flow in flight
before it: a request that reads one joins no chain. They age out, as in the
amendments before.

**Not part of this.**

- An ID a client supplies: a CLI run that takes several requests, an app's
  own request ID. Those stay §2's `metadata.client_hints`, untrusted and
  unbuilt.
- The OAuth endpoints' request events. Their domain events carry the chain,
  and their `request_id` still names a request with no `request.api` event,
  so no `metadata.client`.
- A background job. One that acts on a carrier, an invitation it expires,
  is to join the carrier's chain; any other job event has none.
  [ADR 065](065-background-jobs.md) has no emitter yet.

**Measured** on Postgres 16 with 1,000,000 events in one project: 960,000 API
requests in no chain, and 4,000 sign-ins, each a chain of ten events, four of
them requests, that also share a `flow_id`:

- The index is 5.6 MB, beside the 354 MB table and the login flow's index of
  5.6 MB on the same 40,000 rows. The nine indexes that take every request
  row are 101 to 143 MB each.
- The events of one chain, newest first, are an index-only scan of that
  index: ten rows, 13 buffers, 0.06 ms. A chain no event has is 3 buffers,
  0.02 ms.
- Three inserts of 200,000 request rows took 8.8 to 9.6 s with the index and
  10.1 to 11.0 s without it, into a table that grew between the runs; three
  of 200,000 chain rows took 6.8 to 8.6 s with it and 7.1 to 7.3 s without.
  The index costs nothing that shows beside the spread of the runs.

Spanner was not measured: no local Spanner shows a plan. Its statements and
migrations pass the Spanner lane. There the index takes an entry for every
event, as each index of the first amendment does.

## Amendment (2026-12-01): a category for policy decisions

`category` gains a seventh value, `policy`, for the decision a policy gate
makes on an operation ([ADR 093](093-policy-decision-events.md)).

| `category` | When emitted | Emission path → durability | Sampling |
|------------|--------------|----------------------------|----------|
| `policy` | A policy gate allowed or denied an operation | Path B, on its own, outside any transaction → best-effort; a failed write loses the event | None |

It is the one Path B category that is not transactional audit. Compliance
readers hold it to Path A's bar, not to the other Path B categories'.

## Amendment (2026-12-02): what invoked a request

A tool call on the MCP endpoint is the operation's own request, served
in-process behind the API's whole chain
([ADR 092 §2](092-mcp-server.md#2-a-tool-call-is-the-operations-own-request)).
A project secret works there and on the API directly, and both calls were
the same `request.api` event.

- Path A records `metadata.invoked_by` on a request the server made for its
  caller: `mcp` for a call the MCP endpoint made. A request a client sent the
  API itself has none.
- It is an open string, not an enum: a later surface adds a value, and a
  reader built from today's spec keeps a value it does not know instead of
  refusing the event.
- The name follows CloudTrail's `userIdentity.invokedBy`, which names the
  service that made a call on someone's behalf, so a SIEM reads it as it
  reads that. Not `via`: beside `metadata.client`, which records headers a
  client sent, it would read as the HTTP `Via` header, which anyone sets.
  Not a flag that the actor is an agent: the endpoint cannot know that.
- It is read from a context value the endpoint sets
  (`middleware.WithInvokedBy`), the same mark that admits a token issued for
  the endpoint. No header sets it.
- It is observed context, as `metadata.client` and `metadata.trace_id` are:
  on `request.api` only, not indexed, not a filter. Path B metadata stays
  free of it (§4), so a domain event of the same call is joined to it by
  `request_id`.

## Amendment (2026-12-29): the way in is on every event

An admin of a customer's project reads its events, not the `request.api`
events of the people who work on it, which are in those people's own project.
So the join by `request_id` above gave them nothing, and a refused request
left no trace in their project.

- `metadata.invoked_by` is on every event of a request, on both paths:
  `console` (a browser session of the platform project), `cli` (the CLI's own
  `User-Agent`, so the caller's word), `mcp`. A direct API call has none.
- A request refused with `auth.permission_denied` after the server checked the
  caller's role on a project writes `authz.denied` in that project, with the
  caller and the operation. A refusal that no project's roles decide, such as
  an operation for platform admins, writes none. A caller who was
  not told that the project exists (`404`) writes none. It goes through Path
  A's buffer: a refusal has no transaction to join.
