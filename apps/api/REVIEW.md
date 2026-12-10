# Code Review Instructions: the API server

`apps/api` is the Go server: the OpenAPI contract under `api/openapi/`, the
HTTP handlers and routes under `internal/api/` and `cmd/server/`, the business
logic in `internal/service/`, and storage per dialect under `internal/storage/`.
The checks below add to the root `REVIEW.md`, and each section covers one
concern.

## Events

Semantic state changes require their cataloged events
(`docs/adrs/048-wide-events-internal-audit-primitive.md`). A missing required
event is a hole in a customer's audit trail and webhooks. Tests do not catch
every missing emitter, so check every change against the catalog.

- Writes: every new or changed semantic mutation in a service, a bootstrap
  step or a job handler emits its Path B event in the same transaction:
  `audit.Emit`, or `audit.EmitSystem` when no caller acts. Respect the explicit
  no-event cases in `docs/design/api/events-catalog.md`. Rules:
  `apps/api/internal/service/AGENTS.md#events-stay-in-sync-with-mutations`.
- Outcomes: a write path that refuses, denies or fails emits the failure type
  the catalog lists for it (`docs/design/api/events-catalog.md`).
- New event types: each has its `EventType` constant, payload struct, generator
  entries, webhook, catalog row and an entry in `livePathBProducers`
  (`apps/api/internal/audit/catalog_producers_test.go`). The generator checks
  the OpenAPI part. Only a reviewer checks the catalog row and the payload's
  allowlist.
- New endpoints: an API operation gets Path A `request.api` through `chain` in
  `apps/api/cmd/server/server.go`. A new mount outside `chain` wraps
  `audit.WithRequestEventMiddleware`, or has a comment saying why no caller's
  trail needs it, as the retention trigger has.
- Removed writes: only when a type loses its last live producer does it leave
  the live Path B table. Move it to Retired if rows were ever stored under it.
- Tests: a test of the write asserts the emitted type, entity and payload
  (pattern: `apps/api/internal/service/event_payload_emit_test.go`).
- Severity: a write or endpoint without its event is Important, because it
  breaks the scoped `AGENTS.md` rule. A payload that breaks the catalog's
  allowlist (a secret or a non-`x-audit` value) is Important as a security
  hole.
