# @zitadel/sdk-sveltekit

SvelteKit handle hook and helpers for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-sveltekit@latest
```

## Requirements

Peer dependencies: `@sveltejs/kit ^3.0.0` and `svelte ^5.0.0`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

### 1. Server hook

Declare the three server-only settings in `src/env.ts`, so SvelteKit 3 serves
them from `$app/env/private`: from `.env.local` in dev, and from the platform's
environment in production. A missing one fails each request with an error naming it, and SvelteKit never
bundles them for the browser. An app that already has `src/env.ts` adds the
three entries to its own `defineEnvVars` call:

```ts
import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
  ZITADEL_URL: {},
  ZITADEL_PROJECT_SECRET: {},
  ZITADEL_PROJECT_ID: {},
});
```

Then create (or extend) `src/hooks.server.ts`:

```ts
import { ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET, ZITADEL_URL } from '$app/env/private';
import { createZitadelHandle } from '@zitadel/sdk-sveltekit/server';

export const handle = createZitadelHandle({
  url: ZITADEL_URL,
  projectSecret: ZITADEL_PROJECT_SECRET,
  projectId: ZITADEL_PROJECT_ID,
  protectedRoutes: ['/admin', '/dashboard*'],
  loginPath: '/login',
});
```

Left out, `url`, `projectSecret` and `projectId` default to the same names on
`process.env`, which SvelteKit never fills from `.env` files.

The hook runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend. The project secret
   is attached as the bearer only on the `POST /sessions/exchange` handoff, and
   never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and writes the
   result to `event.locals.zitadelAuth`.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in.

Compose it with your existing hooks via `sequence()`:

```ts
import { sequence } from '@sveltejs/kit/hooks';
import { createZitadelHandle } from '@zitadel/sdk-sveltekit/server';

export const handle = sequence(createZitadelHandle({ /* … */ }), myOtherHandle);
```

### 2. Type the auth locals

`@zitadel/sdk-sveltekit/server` augments `App.Locals` with `zitadelAuth`
automatically. Make sure your `src/app.d.ts` keeps the `App` namespace:

```ts
declare global {
  namespace App {
    // zitadelAuth is merged in by @zitadel/sdk-sveltekit
    interface Locals {}
  }
}

export {};
```

### 3. Reading auth in a load function or endpoint

```ts
import { getAuth } from '@zitadel/sdk-sveltekit/server';
import { redirect } from '@sveltejs/kit';

export const load = (event) => {
  const auth = getAuth(event);
  if (!auth.isAuthenticated) throw redirect(302, '/login');
  // Forward only client-safe fields to the page — never the raw token.
  return { identifier: auth.session.identifier };
};
```

`protectedRoutes` guards full page loads (a direct visit or a reload): the hook
redirects before anything renders. Client-side navigation, such as following a
link to `/profile`, does not request the page from the server, so the hook does
not run. There the `ZitadelSession` card is the guard: when it finds no session
it navigates to its `postSignOutUrl`, so a signed-out visitor still ends at
`/login`.

To keep a page from rendering at all without a session, guard it on the server
with a load like the one above in its `+page.server.ts`. SvelteKit fetches that
load's data from the server on client-side navigation too, so the redirect runs
before the page renders either way:

```ts
// src/routes/profile/+page.server.ts
import { redirect } from '@sveltejs/kit';
import { getAuth } from '@zitadel/sdk-sveltekit/server';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = (event) => {
  if (!getAuth(event).isAuthenticated) throw redirect(303, '/login');
};
```

A universal `+page.ts` load does not work for this: it runs in the browser on
client-side navigation, where the hook's `locals` are not available.

### 4. Render the login widget

Render `ZitadelLogin` from `@zitadel/sdk-sveltekit/components`. It re-exports the widgets of
`@zitadel/sdk-svelte`, so this one package is all the app installs.

```svelte
<script lang="ts">
  import { onMount } from 'svelte';
  import { ZitadelLogin, configureZitadel } from '@zitadel/sdk-sveltekit/components';

  const project = configureZitadel({ projectId: 'demo', proxyPath: '/__nextgen' });

  let mounted = $state(false);
  onMount(() => {
    mounted = true;
  });
</script>

{#if mounted}
  <ZitadelLogin {project} purpose="login" postSignInUrl="/admin" />
{/if}
```

The widget mounts on the client only: its config is set as element properties,
which server-rendered markup cannot carry, so it is created in the browser with
its config in place. `onMount` never runs during SSR, unlike the deprecated
`$app/environment` check, which warns on every dev render.

To read the project id from the environment, use Vite's
`import.meta.env.VITE_ZITADEL_PROJECT_ID`, which SvelteKit exposes to the
browser (`zitadel setup` seeds it in `.env.local`).

`ZitadelSession` renders the signed-in "signed in as" card with a sign-out
button, and `ZitadelLogout` a sign-out control on its own. Mount them the same
way:

```svelte
{#if mounted}
  <ZitadelSession {project} postSignOutUrl="/login" />
{/if}
```

The widgets' events surface as optional callbacks: `onFlowStep`, `onFlowInput`,
`onFlowComplete`, `onFlowRedirect` and `onFlowError` on `ZitadelLogin`, and
`onSignout` on `ZitadelLogout` and `ZitadelSession`. Pass
`locales={businessLocales}` (exported from `@zitadel/sdk-sveltekit/components`) to show
work-email copy for a business audience.

## Middleware options

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). `projectSecret` is a plain option of every server SDK. A route in `protectedRoutes` matches the raw path and the percent-decoded path, so `/%61dmin` is protected like `/admin`.

| Option              | Type                 | Default              | Description                                                                                    |
| ------------------- | -------------------- | -------------------- | ---------------------------------------------------------------------------------------------- |
| `url`               | `string`             | `ZITADEL_URL` env    | Full URL of the Zitadel auth backend. A trailing slash is ignored.                             |
| `projectSecret`     | `string`             | `ZITADEL_PROJECT_SECRET` env | Project secret, sent as the bearer on the handoff exchange only (server-only)               |
| `release`           | `string`             | `ZITADEL_RELEASE` env | The release a flow start the browser sent without `X-Zitadel-Release` is pinned to; a pin the browser sent wins |
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `VITE_ZITADEL_PROJECT_ID` env | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts |
| `proxyPath`         | `string`             | `"/__nextgen"`       | Path prefix proxied to the auth backend                                                        |
| `protectedRoutes`   | `string[]`           | `[]`                 | Paths requiring a valid session. Trailing `*` matches sub-paths                                |
| `ignoredRoutes`     | `string[]`           | `[]`                 | Paths skipped entirely — no JWT check. Trailing `*` matches sub-paths                          |
| `loginPath`         | `string`             | `"/login"`           | Where to redirect unauthenticated users                                                        |
| `allowedAlgorithms` | `string[]`           | `["RS256", "ES256"]` | JWT `alg` values to accept. Other algorithms are rejected before JWKS is fetched               |
| `allowedTokenTypes` | `string[]`           | `["JWT", "at+JWT"]`  | Accepted `typ` header values (case-insensitive). Set to `[]` to disable this check             |
| `clockSkewMs`       | `number`             | `5000`               | Clock skew tolerance in ms for `exp`, `nbf`, `iat`                                              |
| `jwksTimeoutMs`     | `number`             | `5000`               | Timeout in ms for JWKS endpoint requests                                                        |
| `proxyTimeoutMs`    | `number`             | `5000`               | Timeout in ms for upstream proxy requests                                                       |
| `audience`          | `string \| string[]` | not validated        | Expected `aud` claim value(s). When omitted, audience is not checked                           |

A signed-out request for a protected route is redirected with an absolute URL on the origin of the request, such as `https://app.example.com/login?next=%2Fadmin`. The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them from the request only when the client sent none. It cannot tell a trusted CDN or load balancer from a client, and the server builds the OAuth issuer and the `Secure` decision for session cookies from those headers, so strip them at the edge when clients can reach the app directly.

## How JWT verification works

1. Bearer token from `Authorization` header is checked first; the app's session cookie, `__Host-zitadel_session_<projectId>` (`zitadel_session_<projectId>` over plain http to a loopback host), is the fallback
2. Tokens with an `alg` not in `allowedAlgorithms` (`RS256`, `ES256` by default) are rejected before any JWKS fetch
3. Tokens with a `typ` not in `allowedTokenTypes` are rejected immediately
4. The public key is fetched from `{url}/auth/keys` (JWKS) via the Web Crypto API, cached for 5 minutes per `kid`
5. The signature is verified **before** any claim checks
6. `iss` must be present and must equal `url`
7. `exp` must be present and in the future (with `clockSkewMs` tolerance); `nbf` and `iat` are validated when present
8. Opaque (non-JWT) tokens fall back to validation via `GET /sessions/me`

## Pinning a release

Set the build's release to the id `zitadel deploy` or `zitadel preview` printed, and pass it to `configureZitadel()`; the login widget sends it as `X-Zitadel-Release` when a flow starts.

```ts
import { PUBLIC_ZITADEL_RELEASE } from "$env/static/public";

configureZitadel({ projectId, release: PUBLIC_ZITADEL_RELEASE });
```

The pin travels in the browser bundle, so a tab that still runs an older build keeps asking for the release it was built against after a newer one is deployed. The server-side proxy also pins a flow start the browser sent without a pin to the `release` option, else `ZITADEL_RELEASE`; that covers a bundle without a pin, not a stale tab. The server serves the pinned release while the newest deployment on the page's origin lets a pin reach it (`zitadel settings pinning --keep N`), and its newest release otherwise, never an error. `onFlowStep` reports the release that served as `servedRelease`.

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).
