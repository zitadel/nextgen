# Agent Instructions — `packages/api-mock`

`@zitadel/api-mock` stands in for the Zitadel API: MSW handlers for the sign-in
calls, the session endpoints and the platform API, and a standalone server built on
the same handlers. Storybook, the component, SDK and CLI tests use it in
process; the demos run the server (`turbo run start --filter=@zitadel/api-mock`).

It is not published, but it builds to `dist/` (tsdown) like every package:
consumers resolve its export map (`@zitadel/source` points in-repo tooling at
the source) and depend on `@zitadel/api-mock#build`.

## The sign-in calls mirror the server

A fake that answers what the server would not makes every page test prove the
wrong thing. The authority is `internal/service/app_sign_in*.go`, with the
rules in [ADR 104](../../docs/adrs/104-sign-in-calls-from-a-browser.md).

- `src/sign-in.ts` keeps what each sign-in has proven and derives the next
  actions from it. It has no steps or screens: those are the login's own
  (`packages/components/src/orchestrator/sign-in-driver.ts`).
- The project behind it is `applySignInSettings({ password, passkey, providers,
  secondFactor, signUpOpen, fields, captcha })`. What a call leaves out is as in
  a new project (`packages/config/defaults`), so set only what a test is about.
- An answer lists only what the call's `can` names, and a page that can show
  nothing of it gets `sign_in.action_not_supported`, so a page that forgot an
  action fails here too.
- Never invent an answer for a test or a design: the API changes first.
  Answers are orval types; never declare shadow types.
- It speaks to a browser: it hands out `handoff_token`, and a body field only a
  server may send is refused with `req.invalid`.
- Not mirrored: the attempt's cookie and `Origin` rules, `continue_session` and
  `max_age`, `prompt=none` and remembered consent, the 15 minutes an attempt
  lives, more than one user schema, and password policies beyond the length.
- Only `setupMock(worker)` and the test-only `./vitest-browser` harness may
  use `msw/browser`: the same handlers must run in node.

## People and error paths

- Everybody who signs in has an account and any password is right, except for
  the fixtures in `src/lib/authn/authn-store.ts`: `wrong@example.com` (always
  refused), `server@example.com` (a 500) and `exists@example.com` (taken, so
  its sign-up is refused). `setupMockHandlers({ accounts })` lists the accounts
  there are instead.
- `refuseNextSignInCall(status, body)` answers the next of the three calls with
  any other error once, `delayNextSignInCallUntil(released)` holds it. Use them
  for every such case, not a new fixture address.
- `registerCredential(email, id)` gives somebody a passkey. The fake checks its
  id, never its signature.
- The sign-up's captcha is a real proof of work whose first counter solves it.
  `signupProof(attemptId)` in `src/fixtures/signup-pow.ts` is its answer.

## The provider's return

- A `redirect` needs a `return_to` that passes `parseRedirectTarget`
  (`src/redirect-target.ts`, a port of `httputil.ParseRedirectTarget`) and is
  on the request origin, or the call is refused with `req.invalid`, so a client
  the server would refuse fails against the mock too.
- The refused and accepted targets are one list,
  `internal/httputil/testdata/redirect_targets.json`, read by the Go tests and
  `src/redirect-target.spec.ts`. A new way around the check goes there and
  into both implementations.
- The return is `GET /__nextgen/idp/callback` (or `/idp/callback`), as on the
  server (`internal/api/idp_callback.go`): its query (`state`, `code`, `email`,
  `error`) is what the provider said, and it answers with a `303` to the
  `return_to`. The next `verifySignIn` settles it. `returnFromProvider(...)`
  leaves a sign-in at that point in process and returns its `attempt_id`. With
  `remembered` the provider signed the person in from an older session, which
  does not count for a new passkey: the answer sends them there again.
- `applyTerminalResume()` makes every resumed sign-in one that is done, for the
  hosts that render the login before the page listens.

## Authorization requests

- Open a request with the handle's `openAuthRequest(...)`, then sign in with its `id` as
  `auth_request_id`: the mock serves no authorization endpoint, so nothing else opens one.
- The request's binding cookie is not checked: a handle nobody opened is the one refusal
  (`sign_in.auth_request_invalid`).

## Sessions

- `applySession(...)` is how a test reaches the signed-in state: `GET /projects/{project_id}/sessions/me` then answers
  with that session, so a session read reports an authenticated user without a sign-in.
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

- `applyBranding(...)` goes out with every answer that carries the branding; clear it between tests with
  `clearBranding()`. Its type stays open (`CreateSignIn200Branding &
  Record<string, unknown>`) so this package never depends on the components'
  types.
- `createMockApp({ issuer })` (`src/server.ts`, the `./server` export) applies
  `defaultDevBranding` on boot. `setupMockHandlers()` / `setupMock()` apply
  nothing unless the caller does.

## Testing

- `pnpm test` runs both Vitest projects: `unit` (node, `*.spec.ts`) and
  `browser` (Chromium, `*.browser.spec.ts`; needs
  `pnpm exec playwright install`). `pnpm test:unit` is the fast lane.
- `src/sign-in.spec.ts` is the contract of the three calls: for a wrong answer,
  add its case there first.
- `src/spec-conformance.spec.ts` checks each answer it gets against the OpenAPI
  spec, and fails a server route with no success answer. Only answers through
  that file's `fetch` count: test a new handler and its refusals there.
- The check proves an error code is one the operation declares, not that it is
  the right one, and `default` lets any error status through.
- When the mock and the spec disagree, the spec wins; where the spec is wrong
  about the server, fix the spec first. A route the spec lacks goes in
  `src/__tests__/spec-exceptions.ts` with its reason.
