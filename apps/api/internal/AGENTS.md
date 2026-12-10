# Agent Instructions — `internal/`

## Integration tests share one database

A Go integration test package (`internal/api/integration_test`,
`internal/storage/stmttest`) runs every test in one database, so rows a test
leaves behind slow every test after it: the authz list predicate's cost grows
with the rows in its tables.

- Clean up what a test creates. Create fixtures under the test's own project:
  `helpers.Harness.EnsureProjectService` registers the delete, and the authz
  tables (`resource_scope_index`, `authz_assignments`,
  `authz_membership_edges`) cascade from `projects`.
- Clean up anything written outside the test's project (the platform
  project, the catalog tables) with the test's own `t.Cleanup` and
  `context.Background()`, except the platform project's revisions.
- Never delete a revision (schema, flow definition, IDP connection, policy,
  branding) from the platform project: a test that deploys it pins them all.
- A project created over HTTP goes through the cached handler's unwrapped
  service; remove it with `Harness.CleanupProject`.

## Integration tests check the wire against the spec

- Every answer of the harness's test server is checked against the OpenAPI
  spec; fix the server or the spec for a mismatch, never the check.
- A test that mounts the API on a server of its own puts
  `Harness.SpecChecked` in the chain it passes to `MountAPI`.

## Errors

Services and storage return `domain.Error` values, which match by `Code`
through any wrapping.

- Ask "is this that error?" with `errors.Is`:
  `errors.Is(err, domain.ErrAuthAttemptNotFound())`. Use `errors.As` only to
  read a field, and switch on codes only where they map to statuses, as
  `errorResponse` (`internal/api/error_handler.go`) does.
- Write a mapping as `switch x.Code` or `if x.Code ==` with an `http.Status*`
  constant: the spec's [error responses](../api/openapi/AGENTS.md) are read from it.
- Run `turbo run generate --filter=@zitadel/server` after changing a mapping.
- An error nobody classified is a server fault and ends as a 5xx; keep that
  in every layer that turns a service error into something else.
- A layer that turns errors into refusals (401, 403) refuses only the errors
  that mean "no" and passes every server fault through, so it keeps its own
  5xx (`domain.IsServerFault`, as `errorResponse` reads it):

  ```go
  if errors.Is(err, domain.ErrTokenRevoked()) { // an answer that means "no"
      return ErrDenied
  }
  if domain.IsServerFault(err) { // 500, 501 or 503, decided by errorResponse
      return err
  }
  return domain.ErrInternal(err) // anything else: we could not decide
  ```

- A refusal for an error that means "we could not decide" (the database
  failed, say) tells clients their session is dead, and the SDKs clear their
  cookie on a 401: an outage would sign every user out.
- A handler a browser lands on, outside the API, answers a failure with
  `internal/errorpage`, never HTML of its own; an API path answers the
  envelope even to a browser ([ADR 076](../../../docs/adrs/076-error-pages-and-unmatched-routes.md)).

## The platform project's configuration

- A resource a project deploys or registers (what a release ships, a
  deployment serves, an origin admits, an application) sets `configuration`
  on its `resourceAccess`: on the reserved platform project its writes ask
  for the admin role
  ([Console ADR 0004 §1](../../console/docs/adrs/0004-console-deployment-modes.md#1-every-bootstrapped-deployment-has-one-reserved-platform-project)).
- `TestEveryGatedResourceIsClassedForThePlatformProject` fails until a new
  resource is classed as configuration or as the platform project's own.

## Tracing

- Never start a Server-kind span in a handler: every request already has one
  (`middleware.WithServerSpan`). Name it through `middleware.ServerSpan`.

## Format and fix before push

Run `turbo run format --filter=@zitadel/server` before pushing Go changes. It
only checks (`gofmt -l` on tracked `*.go`); on failure run `gofmt -w` on the
listed paths and re-run it. `ci / full-pr` runs it under the server's `lint`.

`turbo run fix --filter=@zitadel/server` runs `go fix -diff`, also in `lint`;
on failure run `go fix -tags noconsole ./...` in `apps/api` until it is clean.

## Redirect targets

A URL the server sends a browser to, or stores to send one to later, comes
from a caller until proven otherwise.

- Parse it with `httputil.ParseRedirectTarget` and nothing else, never
  `url.Parse` plus checks by hand: a browser and a Go parser read the same
  string differently (a backslash is a slash, `%2e` a dot, a tab is dropped,
  a leading `//` names another host), and an open redirect lives in that gap.
- The function decides whether the URL is safe for a browser; the caller
  still decides which hosts it accepts (for example, the request's origin).
- A new way around the check goes into
  `internal/httputil/testdata/redirect_targets.json`, and the fix into the
  function and into the API mock's port (`packages/api-mock/src/redirect-target.ts`),
  which reads the same file. Never add a second check at the call site.
