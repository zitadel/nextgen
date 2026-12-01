# @zitadel/sdk-tanstack-start

TanStack Start request middleware and helpers for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-tanstack-start@latest
```

## Requirements

Peer dependencies: `@tanstack/react-start >=1.168.10`, `react >=18` and `react-dom >=18`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

### 1. Request middleware

Register a global request middleware in `src/start.ts` — the file TanStack Start
auto-loads as its server entry. It must export a `startInstance` from
`createStart`; wire the auth middleware via `requestMiddleware`. Having this
file opts the app out of TanStack Start's automatic CSRF protection for server
functions, so restore it with `createCsrfMiddleware` and list it before auth:

```ts
import { createCsrfMiddleware, createMiddleware, createStart } from '@tanstack/react-start';
import { createZitadelRequestMiddleware } from '@zitadel/sdk-tanstack-start/server';

const csrfMiddleware = createCsrfMiddleware({
  filter: (ctx) => ctx.handlerType === 'serverFn',
});

const authMiddleware = createMiddleware({ type: 'request' }).server(
  createZitadelRequestMiddleware({
    url: process.env.ZITADEL_URL,
    projectSecret: process.env.ZITADEL_PROJECT_SECRET,
    protectedRoutes: ['/admin', '/dashboard*'],
    loginPath: '/login',
  }),
);

export const startInstance = createStart(() => ({
  requestMiddleware: [csrfMiddleware, authMiddleware],
}));
```

The middleware runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend. The project secret
   is attached as the bearer only on the `POST /sessions/exchange` handoff, and
   never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and places the
   result on the request context as `zitadelAuth`, which server functions
   receive.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in.

The proxy/verify/protect decision is also exported as the framework-agnostic
`handleZitadelRequest(request, options)` if you prefer to wire it into a custom
server entry.

### 2. Reading auth in a server function, and guarding a route

Server functions receive the request middleware's context, so read auth there
with `getAuth(context)`. A route's own `beforeLoad` context does **not** carry
it — and on client-side navigation `beforeLoad` runs in the browser, where no
request middleware ran at all. Guard a route by calling a server function from
`beforeLoad`; the call goes to the server on every navigation:

```ts
import { createServerFn } from '@tanstack/react-start';
import { createFileRoute, redirect } from '@tanstack/react-router';
import { getAuth } from '@zitadel/sdk-tanstack-start/server';

// A server function's return value is serialised to the browser, so return
// only client-safe fields: `getAuth` also carries the raw session token.
const fetchAuth = createServerFn().handler(({ context }) => {
  const auth = getAuth(context);
  return auth.isAuthenticated
    ? { isAuthenticated: true as const, userId: auth.session.userId }
    : { isAuthenticated: false as const };
});

export const Route = createFileRoute('/admin')({
  beforeLoad: async () => {
    const auth = await fetchAuth();
    if (!auth.isAuthenticated) throw redirect({ to: '/login' });
    return { userId: auth.userId };
  },
});
```

Never return `getAuth(context)` itself from a server function. Its `session`
carries the raw session token (`session.token`), and a server function's result
reaches browser scripts. Return only `userId` and other client-safe fields.

`protectedRoutes` alone only guards full document requests (a hard load or
reload), not client-side `<Link>` navigation. Without a `beforeLoad` guard, the
`ZitadelSession` card is the guard on client-side navigation: when it finds no
session it navigates to its `postSignOutUrl`, so a signed-out visitor still ends
at `/login`. The `beforeLoad` guard above keeps the route from rendering at all.

### 3. Render the login widget

Use the typed React wrappers from the `/components` entry. They are
`@zitadel/sdk-react`'s components, rendered on the client only: on the server and
during hydration they render nothing, and right after hydration they mount the
widget with every prop in place, so it never starts a flow with its defaults.
The `/client` entry only configures the SDK; it exports no components.

```tsx
import { ZitadelLogin } from '@zitadel/sdk-tanstack-start/components';
import { configureZitadel } from '@zitadel/sdk-tanstack-start/client';

const project = configureZitadel({ projectId: 'demo', proxyPath: '/__nextgen' });

export function LoginPage() {
  return <ZitadelLogin project={project} purpose="login" postSignInUrl="/admin" />;
}
```

`ZitadelSession` renders the signed-in "signed in as" card with a sign-out
button, and `ZitadelLogout` a sign-out control on its own:

```tsx
import { ZitadelSession } from '@zitadel/sdk-tanstack-start/components';

export function ProfilePage() {
  return <ZitadelSession project={project} postSignOutUrl="/login" />;
}
```

The widgets' events surface as optional callbacks: `onFlowStep`, `onFlowInput`,
`onFlowComplete`, `onFlowRedirect` and `onFlowError` on `ZitadelLogin`, and
`onSignout` on `ZitadelLogout` and `ZitadelSession`. Pass
`locales={businessLocales}` (also exported from `/components`) to show work-email copy
for a business audience.

`/components` also exports every type `@zitadel/sdk-react` does, so a callback can be
typed without installing `@zitadel/sdk-react`:

```tsx
import type { ZitadelFlowCompleteDetail } from '@zitadel/sdk-tanstack-start/components';

const onFlowComplete = (detail: ZitadelFlowCompleteDetail) => console.log(detail.redirect_uri);
```

## Middleware options

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). `projectSecret` is a plain option of every server SDK. A route in `protectedRoutes` matches the raw path and the percent-decoded path, so `/%61dmin` is protected like `/admin`.

| Option              | Type                 | Default                      | Description                                                          |
| ------------------- | -------------------- | ---------------------------- | -------------------------------------------------------------------- |
| `url`               | `string`             | `ZITADEL_URL` env            | Full URL of the Zitadel auth backend. A trailing slash is ignored.   |
| `projectSecret`     | `string`             | `ZITADEL_PROJECT_SECRET` env | Project secret, sent as the bearer on the handoff exchange only           |
| `release`           | `string`             | `ZITADEL_RELEASE` env | The release a flow start the browser sent without `X-Zitadel-Release` is pinned to; a pin the browser sent wins |
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `VITE_ZITADEL_PROJECT_ID` env | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts |
| `proxyPath`         | `string`             | `"/__nextgen"`               | Path prefix proxied to the auth backend                              |
| `protectedRoutes`   | `string[]`           | `[]`                         | Paths requiring a valid session. Trailing `*` matches sub-paths      |
| `ignoredRoutes`     | `string[]`           | `[]`                         | Paths skipped entirely — no JWT check. Trailing `*` matches sub-paths |
| `loginPath`         | `string`             | `"/login"`                   | Where to redirect unauthenticated users                              |
| `allowedAlgorithms` | `string[]`           | `["RS256", "ES256"]`         | JWT `alg` values to accept                                           |
| `allowedTokenTypes` | `string[]`           | `["JWT", "at+JWT"]`          | Accepted `typ` header values (case-insensitive)                     |
| `clockSkewMs`       | `number`             | `5000`                       | Clock skew tolerance in ms for `exp`, `nbf`, `iat`                  |
| `jwksTimeoutMs`     | `number`             | `5000`                       | Timeout in ms for JWKS endpoint requests                            |
| `proxyTimeoutMs`    | `number`             | `5000`                       | Timeout in ms for upstream proxy requests                           |
| `audience`          | `string \| string[]` | not validated                | Expected `aud` claim value(s)                                       |

A signed-out request for a protected route is redirected with an absolute URL on the origin of the request, such as `https://app.example.com/login?next=%2Fadmin`. The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them from the request only when the client sent none. It cannot tell a trusted CDN or load balancer from a client, and the server builds the OAuth issuer and the `Secure` decision for session cookies from those headers, so strip them at the edge when clients can reach the app directly.

## Pinning a release

Set the build's release to the id `zitadel deploy` or `zitadel preview` printed, and pass it to `configureZitadel()`; the login widget sends it as `X-Zitadel-Release` when a flow starts.

```ts
configureZitadel({ projectId, release: import.meta.env.VITE_ZITADEL_RELEASE });
```

The pin travels in the browser bundle, so a tab that still runs an older build keeps asking for the release it was built against after a newer one is deployed. The server-side proxy also pins a flow start the browser sent without a pin to the `release` option, else `ZITADEL_RELEASE`; that covers a bundle without a pin, not a stale tab. The server serves the pinned release while the newest deployment on the page's origin lets a pin reach it (`zitadel settings pinning --keep N`), and its newest release otherwise, never an error. `onFlowStep` reports the release that served as `servedRelease`.

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).
