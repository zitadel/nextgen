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

## Secrets in logs

A hash or a secret that reaches a log line, an error message or a response
is a security hole, and no test sees it.

- Hashes: a value the server keeps only as a hash (a password's encoded hash,
  a `HashSecret` digest of a token, code, key or client secret) is a
  `domain.Hashed`, never a `string` or `[]byte`. Check it with `Equal`,
  `Matches` or `Verify`; never read its raw value through `Value()` outside
  the storage layer and its tests. A `Hashed` comes from `HashOf`,
  `HashPassword`, `Scan` (storage) or `ImportedPasswordHash` (a password hash
  another system computed); flag a new caller of `ImportedPasswordHash` and a
  `Scan` outside storage and tests. A test builds one from a literal with
  `domaintest.Hashed` and reads one back with `domaintest.RawHash`; flag an
  import of `domaintest` from a non-test file and a new local copy of either.
- Secrets: a value the server holds in plain text because it hands it on (a
  client secret or token shown to the caller once, a secret sent to an
  upstream provider, a decrypted secret variable) is a `domain.Secret`.
  Call `Reveal()` only where the value leaves the server: an API response
  field, a request to a provider, an encrypter. Flag a `Reveal()` anywhere
  else, and a `Secret` turned back into a `string` field.
- New fields: a new field, parameter or column that holds such a hash takes
  `domain.Hashed`, and one that holds such a plain secret takes
  `domain.Secret`. A plain string for either is Important.
- Exceptions: a hash inside a payload persisted as JSON stays a `string`,
  because `domain.Hashed` marshals to `[redacted]`. The known ones are
  `SSOStatePayload.BindingNonceHash` (JSON) and, not yet moved,
  `SSOCallbackCheck.StateHash`, `AuthRequest.BindingHash` and
  `HandoffToken.TokenHash` (`[]byte`). Keep such a field off logs by hand.
- Holders: fmt cannot call the methods of an unexported field, so `%+v` of a
  struct with an unexported `domain.Hashed` prints the hash. A `Hashed` field
  is exported, or its struct has its own `LogValue` and `Format`. A
  `domain.Secret` keeps its value behind a pointer, so fmt prints an address.
- Cursors: never give a hash column an `Accessor` in its storage schema. A
  cursor is JSON a client holds, so a column with one can back an order and
  put the hash in it.
- Errors: an error message carries codes and ids, never a value. Flag an
  error built with `%v` or `%s` of a request body, a token, a password or a
  struct that holds one, and a database error whose text includes the
  driver's `Detail`, which holds row values.
- Logs: flag a log attribute that names a secret (`password`, `token`,
  `secret`, `authorization`, `cookie`) and passes its value, and a struct
  logged whole when it holds one and has no `LogValue` of its own.
- Severity: any of these is Important, as a security hole. A CodeQL "clear-text
  logging" alert on a `domain.Hashed` is a false positive once the value goes
  through the type.
