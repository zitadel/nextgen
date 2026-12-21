# Agent Instructions — `packages/api-mock`

`@zitadel/api-mock` stands in for the Zitadel API: MSW handlers for the typed
`@zitadel/api` Flow API and the platform API, and a standalone server built on
the same handlers. Storybook, the component, SDK and CLI tests use it in
process; the demos run the server (`turbo run start --filter=@zitadel/api-mock`).

It is not published, but it builds to `dist/` (tsdown) like every package:
consumers resolve its export map (`@zitadel/source` points in-repo tooling at
the source) and depend on `@zitadel/api-mock#build`.

## The flow shape mirrors the real default flow

A mock flow that drifts from the server's makes every consumer prove the wrong
thing. The authority is
[`packages/config/defaults/default-login.json`](../config/defaults/default-login.json),
which the server embeds (`configdefaults.DefaultLoginFlowDefinition()`).

- Diff a step fixture against that JSON before changing it.
  `src/fixtures/default-conformance.spec.ts` fails a fixture that misses a
  declared action or grows one beyond its documented allowlist.
- Never invent a step shape for a test or a design: the flow definition
  changes first.
- Sign-in is split: `identifier` → `password` → `done`, never a combined
  email-and-password card.
- Credential fields are keyed by the schema pointer `x-auth-methods#password`
  (`PASSWORD_FIELD`), never `"password"`, which the server refuses with
  `req.invalid`.
- The steps `zitadel connection add` adds (`register-sso`,
  `sso-conflict`) follow
  [`default-login.scaffold.json`](../../docs/design/idp/schemas/default-login.scaffold.json),
  which the CLI's `applySsoToFlow` test keeps in step with the generator.
- The documented exceptions: `identifier` keeps a `recover` navigate (the
  default flow has no recovery step yet); `passkey-upsell`/`passkey-setup`
  stay for direct actor injection; `register-sso` serves
  `given_name`/`family_name` and a `sign_in` navigate where the scaffold
  collects `email` with one `submit`.

## Architecture

- The xstate machine (`src/flow-machine.ts`) picks the step. Its state names,
  the `FlowStepName` union, are the wire step names; there is no mapping.
- Fixtures (`src/fixtures/login.ts`) return orval's `CreateFlow201`, which is
  structurally the get and submit responses too, so one set serves all three
  handlers (`src/handlers.ts`). Never declare shadow step, field or branding
  types.
- Only `setupMock(worker)` and the test-only `./vitest-browser` harness may
  use `msw/browser`: the same handlers must run in node.

## Adding a flow step

1. Add a state named as on the wire to `src/flow-machine.ts`, wire it into its
   `SUBMIT` transition, and add the name to `FlowStepName`.
2. Add a fixture builder returning `CreateFlow201` to `src/fixtures/login.ts`
   (or a sibling for other flows), wrapped with `wrap(...)`.
3. Add its `case` to `currentResponse()` in `src/handlers.ts`.
4. Walk the new branch through the typed orval client in `src/index.spec.ts`.

## Fixtures for error paths

Emails that trigger error paths (`REGISTRATION_ERRORS`, `LOGIN_ERRORS`,
`PASSKEY_UPSELL_ERRORS`) are in `src/lib/authn/authn-store.ts`; any other email
takes the happy path, unless `setupMockHandlers({ accounts })` opts into the
default flow's switch between sign-in and sign-up (its JSDoc has the rules).

## The provider's return

- The `sso` submit answers `sso-redirect` and records the submission's
  `return_target`. As on the engine (`internal/api/flow.go`), the target must
  pass `parseRedirectTarget` (`src/redirect-target.ts`, a port of
  `httputil.ParseRedirectTarget`) and be on the request origin, or the submit
  is refused with `req.invalid`, so a client the server would refuse fails
  against the mock too.
- The refused and accepted targets are one list,
  `internal/httputil/testdata/redirect_targets.json`, read by the Go tests and
  `src/redirect-target.spec.ts`. A new way around the check goes there and
  into both implementations.
- The return is `GET /__nextgen/idp/callback` (or `/idp/callback`), not a
  submit, as on the engine (`internal/api/idp_callback.go`): its query
  (`code`, `email`, `error`) decides the next step, and it answers with a
  `303` to the recorded target. `returnFromProvider(...)` drives the same
  transition in process.

## Authorization requests

- Open a request with the handle's `openAuthRequest(...)`, then start the flow with its `id` as
  `auth_request_id`: the mock serves no authorization endpoint, so nothing else opens one.
- The `consent` step is in no flow definition: its fixture follows `consentStep` in
  `internal/flowengine/auth_request.go`, which is its authority.
- The request's binding cookie is not checked: a handle nobody opened is the one refusal
  (`flow.auth_request_invalid`).

## Sessions

- `applySession(...)` is how a test reaches the signed-in state: `GET /projects/{project_id}/sessions/me` then answers
  with that session, so a session read reports an authenticated user without driving a flow.
  `clearSession()` and `reset()` put it back to signed out.
- `refuseNextSessionRead(status, body)` makes the next `GET /projects/{project_id}/sessions/me` answer that status and
  body once, then the normal answer resumes; use it for every refusal case, not a per-status helper.
- `delayNextSessionReadUntil(released)` holds the next `GET /projects/{project_id}/sessions/me` until the promise
  resolves, then answers normally; `reset()` clears both.
- `failNextSessionReadWithNetworkError()` makes the next `GET /projects/{project_id}/sessions/me` fail as a network error
  (the caller's `fetch` rejects) once; use it for every unreachable-backend case. `reset()` clears it.
- A seeded session signs out as on the server: `GET /projects/{project_id}/sessions/me/csrf` hands out its token, and
  `DELETE /projects/{project_id}/sessions/me` with that token answers 204 and clears the session; without it, 403 and the
  session is kept. A session of another project is refused the same way.
- `failNextSignOutWithNetworkError()` makes the next `DELETE /projects/{project_id}/sessions/me` fail as a network error
  once, leaving the session. `reset()` clears it.
- `refuseNextSignOut(status, body)` makes the next `DELETE /projects/{project_id}/sessions/me` answer that status and body
  once, leaving the session; use it for every server-error case on sign-out. `reset()` clears it.
- Seed the `project_id` of the project the test configured. A reader counts a session of another
  project as signed out, which is the case to seed deliberately rather than by accident.
- It is the one seam every framework's session read tests through, so a new SDK that gains
  a session hook (ADR 090 keeps them off the standard surface for now) needs no
  new mock support.
- The self handlers (`src/self-handlers.ts`) serve the seeded person's own records: `GET` of
  `users/me`, `users/me/schema`, `password`, `sessions`, `passkeys`, `identity_links`, `consents` and `teams`,
  and `PATCH users/me`, `PATCH` and `DELETE` of `users/me/passkeys/{id}`, `DELETE users/me/consents/{id}`, and
  `DELETE sessions/{id}` with a session cookie. A signed-out mock or a session with no `user_id` answers `401`.
- Add the self handlers through `withSelfHandlers`, in Node and test setups only: they import the spec's zod
  validators, whose `new Function` probe a strict CSP reports as an eval, so `setupMockHandlers` (loaded in
  the browser) must not import them.
- A write carries the session's `X-Zitadel-CSRF` token (`403 auth.csrf_invalid` without it), and the mutation
  shows in the next read: a profile merge (`null` deletes, the identifier may not go), a passkey rename, a passkey
  delete (the last passkey is `409`, and a removal ends the other sessions), a consent revoke, and another session's
  revoke. Revoking the seeded session clears it.
- Each seed gives one person two passkeys, one consent, one identity link, one team, and one other session.
  The record follows the seeded session: `applySession(...)` replaces it, `clearSession()` and `reset()` drop it.
- The personal access token routes take the session cookie as well as a bearer; a cookie write carries the CSRF token.
- Not mirrored: the 15-minute sign-in window, auth attempts (`auth_attempt_id` always refuses), the root account, and
  the rule that a token's person is homed in the platform project.

## Branding

- `applyBranding(...)` overlays every response; clear it between tests with
  `clearBranding()`. Its type stays open (`CreateFlow201Branding &
  Record<string, unknown>`) so this package never depends on the components'
  types.
- `createMockApp({ issuer })` (`src/server.ts`, the `./server` export) applies
  `defaultDevBranding` on boot. `setupMockHandlers()` / `setupMock()` apply
  nothing unless the caller does.

## Testing

- `pnpm test` runs both Vitest projects: `unit` (node, `*.spec.ts`) and
  `browser` (Chromium, `*.browser.spec.ts`; needs
  `pnpm exec playwright install`). `pnpm test:unit` is the fast lane.
- `src/index.spec.ts` is the handlers' contract: for a step-routing
  regression, add its case there first.
- `src/spec-conformance.spec.ts` checks each answer it gets against the OpenAPI
  spec, and fails a server route with no success answer. Only answers through
  that file's `fetch` count: test a new handler and its refusals there.
- The check proves an error code is one the operation declares, not that it is
  the right one, and `default` lets any error status through.
- When the mock and the spec disagree, the spec wins; where the spec is wrong
  about the server, fix the spec first. A route the spec lacks goes in
  `src/__tests__/spec-exceptions.ts` with its reason.
