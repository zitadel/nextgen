# @zitadel/sdk-astro

The server side of Zitadel sign-in for Astro. It is a middleware plus a few helpers: the middleware
proxies the auth backend same-origin, verifies the session on every request, and guards the routes
you mark as protected. It is for developers wiring Zitadel into an Astro app;
`zitadel project create` creates the project and writes its keys to `.env.local`. Astro has no component
lifecycle, so the browser side is the `<zitadel-*>` custom elements and two shared stores, both
from `@zitadel/sdk-astro/components`, not hooks.

## Main components

- {@link server!createZitadelMiddleware} builds the middleware for `src/middleware.ts`. Use it once
  per app; compose it with your own middleware through `sequence()`.
- {@link server!getAuth} reads the verified auth state from the request context in a page,
  endpoint or action, after the middleware has run.
- {@link server!ensureAuthenticated} guards a page and returns `{ redirect }` when it must stop the request, and its `accountName` and `purpose` options pre-fill the sign-in or open the sign-up screen;
  {@link server!ensureUnauthenticated} returns `{ redirect }` for a signed-in visitor on a sign-in page.
- {@link server!getMe} reads the signed-in user's own data on the server.
- {@link server!ZitadelMiddleware} is the type of the middleware, so it can be composed and typed
  without importing it from Astro.
- {@link server!ZitadelMiddlewareOptions} lists every setting the middleware accepts (`url`,
  `projectId`, `protectedRoutes`, `loginPath`, token checks, timeouts).
- {@link components!sessionStore} and {@link components!userStore} are the shared browser stores
  that every `<script>` and island on a page reads.
- {@link client!configureZitadel}, {@link client!getApi} and {@link client!getZitadelConfig}
  configure the browser API client before a widget connects.

## How it works

The middleware renders no markup. It sits in front of every on-demand request:

- A prerendered page passes untouched, because it has no request to judge.
- `/__nextgen/*` is forwarded to your Zitadel server, so the browser only ever talks to your own
  origin. The project secret is attached as the bearer on the
  `POST /projects/{project_id}/sessions/exchange` handoff alone and never reaches the browser.
- Every other request has its session token verified against the server's JWKS with Web Crypto,
  and the result is written to `context.locals.zitadelAuth`. `App.Locals` is augmented for you,
  so {@link server!getAuth} is typed.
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

- The [README](https://github.com/zitadel/nextgen/tree/main/packages/sdk-astro#readme) has install
  and setup steps.
- Start from {@link server!createZitadelMiddleware}, then {@link server!getAuth}.
