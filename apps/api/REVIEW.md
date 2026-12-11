# Code Review Instructions: the API server

`apps/api` is the Go server: the OpenAPI contract under `api/openapi/`, the
HTTP handlers and routes under `internal/api/` and `cmd/server/`, the business
logic in `internal/service/`, and storage per dialect under `internal/storage/`.
The checks below add to the root `REVIEW.md`, and each section covers one
concern.

## Events

Check a change against the event catalog
(`docs/design/api/events-catalog.md`, ADR 048) when it adds or changes a
semantic mutation, an HTTP mount or an event type. A missing required event is
a hole in a customer's audit trail and webhooks, and tests do not catch every
missing emitter.

- Writes: every new or changed semantic mutation (a create, update, delete,
  state flip, or factor or authz write) in a service, a bootstrap step or a job
  handler emits its Path B event in the same transaction: `audit.Emit`, or
  `audit.EmitSystem` when no caller acts. Rules:
  `apps/api/internal/service/AGENTS.md#events-stay-in-sync-with-mutations`.
  Never flag a write the catalog lists under Non-events.
- Outcomes: a refuse, deny or fail branch emits a failure type only when the
  catalog lists one for that path. Never ask for a type the catalog lacks.
- New event types: check the catalog row and the payload's allowlist (no
  secrets, values only for `x-audit` fields). The generator and
  `apps/api/internal/audit/catalog_producers_test.go` check the rest.
- New endpoints: an API operation gets Path A `request.api` through `chain` in
  `apps/api/cmd/server/server.go`. A new mount outside `chain` wraps
  `audit.WithRequestEventMiddleware`, as the OAuth mount does, or has a
  comment saying why no caller's trail needs it.
- Removed writes: only when a type loses its last live producer does it leave
  the live Path B table. Move it to Retired if rows were ever stored under it.
- Tests: when a change adds or changes an emit, a test asserts the emitted
  type, entity and payload (pattern:
  `apps/api/internal/service/event_payload_emit_test.go`).
- Severity: a semantic mutation without its Path B event, or a mount without
  Path A and without a comment saying why, is Important. So is a payload that
  breaks the allowlist, as a security hole. A missing assert in a test is a
  Nit.
