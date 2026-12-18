---
name: zitadel-sdk-remix
description: >-
  Integrate Zitadel authentication into an existing or custom Remix 3 app with
  @zitadel/sdk-remix. Use when the user wants login, logout, session handling,
  or protected routes in a Remix app: adding the middleware to the router,
  reading auth state in an action or component, or rendering the
  `<zitadel-login>` and `<zitadel-session>` elements.
---

# @zitadel/sdk-remix

## When to use

Use this skill when a Remix 3 app needs Zitadel sign-in: a login and register page, a sign-out
control, a session check on the server, or a route that only signed-in users may open. The app
renders on the server through the Remix router. Its browser code loads the Zitadel elements from
this package.

Use this skill to wire Zitadel sign-in into a Remix app, new or existing, or to check that a
Zitadel setup in a Remix app is correct. The package README has the install steps and every
option; read it and the package's types for exact names and props.

## Install

Peer dependency: `remix ^3.5.0`. Install the SDK with the package manager the app uses:

```sh
pnpm add @zitadel/sdk-remix@latest
```

Create the project with the CLI in the app's directory. It writes `ZITADEL_URL`,
`ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` to `.env.local`. Use the origin of the dev
server. Do not invent a value for any of the three.

## Integrate

**1. Asset server.** Allow the SDK's package and define `process.env.NODE_ENV` for browser code
in the `createAssetServer` configuration. The browser needs the package to load the elements:

```ts
allowPackages: ['remix', '@zitadel/sdk-remix'],
scripts: {
  define: { 'process.env.NODE_ENV': JSON.stringify(nodeEnv) },
},
```

**2. Middleware.** Create the middleware once and put it in the router's `middleware` list, before
any route that reads the session. Read the three settings from `process.env`:

```ts
createZitadelMiddleware({
  url: process.env.ZITADEL_URL,
  projectId: process.env.ZITADEL_PROJECT_ID,
  projectSecret: process.env.ZITADEL_PROJECT_SECRET,
  protectedRoutes: ['/profile'],
  loginPath: '/login',
}),
```

**3. Client entry.** Import the components entry once in the client entry, so the elements
register in the browser:

```ts
import '@zitadel/sdk-remix/components'
```

**4. Elements.** Render the elements as plain tags in JSX, passing the project id and the proxy
path `/__nextgen`:

```tsx
<zitadel-login
  project-id={projectId}
  proxy-path="/__nextgen"
  purpose="login"
  post-sign-in-url="/profile"
></zitadel-login>
```

**5. Read auth on the server.** In an action, use `getAuth(context)` with the router context. It
reads what the middleware already verified and makes no network call. Use `getMe(context)` for the
signed-in user's own data, which resolves to `null` when nobody is signed in.

**6. Read auth in the browser.** Import `sessionStore`, `userStore`, `signIn` and `signOut` from
`@zitadel/sdk-remix/components`. The hooks take the component handle as their first argument.

## Widget props and events

The elements are `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>`. Their attributes
and events are in the package README and in `components.ts` types. Do not guess an attribute name.
Pass `project-id` and `proxy-path` to each element that talks to Zitadel.

**JSX typings.** Add `@zitadel/sdk-remix/jsx` to the `types` list in `compilerOptions` of
`tsconfig.json`. The entry is types-only: it declares the JSX typings of the three elements and no values.

## Read these, don't guess

- The package README: install, setup and every option.
- `src/components.ts` and `src/server.ts`: the exact exports and their types.
- The package's `public-api.json`: which names each entry must export.

## Gotchas

- **Never read the project secret in the browser.** It belongs in the server middleware only.
- **Import the components entry once.** A second import adds nothing, and a missing one leaves
  the elements unregistered.
- **Client address.** Remix gives middleware no client address, so the direct client IP joins `X-Forwarded-For` only when something installs `clientAddress` on the request context; otherwise the platform proxy's header is forwarded unchanged.
- **Keep the proxy path at `/__nextgen`.** The middleware answers that path, so the elements must
  point at it.
- **Pass `project-id` to every element.** Without it the element has no project to sign in to.
- **Do not put the middleware after a route that reads the session.** The route would see no
  verified session.
- **Keep `.env.local` out of source control.** It holds the project secret.
