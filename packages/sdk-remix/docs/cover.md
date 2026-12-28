# @zitadel/sdk-remix

The server side of Zitadel sign-in for Remix 3. It is a middleware that you add to the router's
middleware list, plus a few helpers: the middleware proxies the auth backend same-origin, verifies
the session on every request, and guards the routes you mark as protected. It is for developers
wiring Zitadel into a Remix app; `zitadel project create` creates the project and writes its keys to
`.env.local`. The browser side is the widget components, the hooks and two shared stores, all from
`@zitadel/sdk-remix/components`.

## Main components

- {@link server!createZitadelMiddleware} builds the middleware for the router's middleware list. Use it
  once per app; compose it with your own middleware in the same list.
- {@link server!getAuth} reads the verified auth state from the router context in an action or a
  component, after the middleware has run.
- {@link server!ensureAuthenticated} stops a signed-out request in an action or loader and returns the signed-in state, and its `accountName`, `flowPurpose` and `teamId` options pre-fill or scope the sign-in; {@link server!ensureUnauthenticated} stops a signed-in request for a sign-in page.
- {@link server!getMe} reads the signed-in user's own data on the server.
- {@link server!ZitadelMiddleware} is the type of the middleware, so it can be composed and typed.
- {@link server!ZitadelMiddlewareOptions} lists every setting the middleware accepts (`url`,
  `projectId`, `protectedRoutes`, `loginPath`, token checks, timeouts).
- {@link components!ZitadelLogin}, {@link components!ZitadelLogout} and
  {@link components!ZitadelSession} render the widgets. `flowPurpose`, `accountName` and `teamId` are written as the `flow-purpose`, `account-name` and `team-id` attributes, and no attribute is written when one is unset.
- {@link components!sessionStore} and {@link components!userStore} are the shared browser stores
  that every component on a page reads.
- {@link client!configureZitadel}, {@link client!getApi} and {@link client!getZitadelConfig}
  configure the browser API client before a widget connects.

## How it works

The middleware renders no markup. It sits in front of every request the router handles:

- `/__nextgen/*` is forwarded to your Zitadel server, so the browser only ever talks to your own
  origin. The project secret is attached as the bearer on the
  `POST /projects/{project_id}/sessions/exchange` handoff alone and never reaches the browser.
- Every other request has its session token verified against the server's JWKS with Web Crypto,
  and the result is stored on the router context, where {@link server!getAuth} reads it.
- On a protected route with no valid session the middleware redirects to `loginPath` with the
  requested path in `?next=`. If the backend cannot say whether the session is live, the route
  answers `503` instead of sending a signed-in user to the login page.

## Edge runtimes

The middleware uses only Web APIs: `fetch`, Web Crypto and `AbortSignal.timeout`. It imports no
Node module and needs no DOM, and it reads `process.env` only if `process` exists. It therefore
loads and runs on Cloudflare Workers and other edge adapters, and the package's edge spec runs it
against the built output. The client entry only re-exports the API configuration helpers and renders
nothing, and so does the server entry. Only the components entry registers the `<zitadel-*>` elements.

## Where to go next

- The [README](https://github.com/zitadel/nextgen/tree/main/packages/sdk-remix#readme) has install
  and setup steps.
- Start from {@link server!createZitadelMiddleware}, then {@link server!getAuth}.
