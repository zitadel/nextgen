# @zitadel/sdk-remix

Remix middleware and helpers for Zitadel. The middleware proxies the Zitadel backend on your own origin, verifies the session on every request and guards the routes you mark as protected. The `./components` entry registers the `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>` elements in the browser.

## Installation

Install the same version of the SDK that the other `@zitadel` packages in your app use:

```sh
pnpm add @zitadel/sdk-remix@latest
```

```sh
npm install @zitadel/sdk-remix@latest
```

## Requirements

Peer dependencies: `remix ^3.5.0`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Set up the project

Run `zitadel project create` in the app's directory. It creates the project and writes `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` to `.env.local`. Pass the origin your dev server listens on, for example `--origin http://localhost:3000`.

Read the settings on the server only, from the process environment. The project secret must never reach the browser.

## Configure the asset server

Remix serves your client modules through its asset server. Allow the SDK's package and define `process.env.NODE_ENV` for the browser code, so the components load in the page:

```ts
import { createAssetServer } from "remix/assets";

export const assets = createAssetServer({
  // The rest of your configuration.
  allowPackages: ["remix", "@zitadel/sdk-remix"],
  scripts: {
    define: { "process.env.NODE_ENV": JSON.stringify(nodeEnv) },
  },
});
```

## Register the middleware

Create the middleware once and put it in the middleware list of your router. It must run before any route that reads the session:

```ts
import { createRouter } from "remix/router";
import { createZitadelMiddleware } from "@zitadel/sdk-remix/server";

export const router = createRouter({
  middleware: [
    createZitadelMiddleware({
      url: process.env.ZITADEL_URL,
      projectId: process.env.ZITADEL_PROJECT_ID,
      projectSecret: process.env.ZITADEL_PROJECT_SECRET,
      protectedRoutes: ["/profile"],
      loginPath: "/login",
    }),
  ],
});
```

Left out, `url`, `projectSecret` and `projectId` fall back to the same names on `process.env`.

Remix gives middleware no client address, so the direct client IP joins the `X-Forwarded-For` chain only when something installs `clientAddress` on the request context. Otherwise the platform proxy's `X-Forwarded-For` is forwarded unchanged.

## Load the elements in the browser

Import the components entry once in your client entry. The import registers the custom elements, and the stores and helpers come from the same module:

```ts
import "@zitadel/sdk-remix/components";
```

Then render the elements as plain tags in your components. Pass the project id and the proxy path:

```tsx
<zitadel-login
  project-id={projectId}
  proxy-path="/__nextgen"
  purpose="login"
  post-sign-in-url="/profile"
></zitadel-login>
```

`<zitadel-session>` and `<zitadel-logout>` take the same `project-id` and `proxy-path` attributes. The proxy path must be `/__nextgen`, the path the middleware answers.

For the JSX typings of the three elements, add `@zitadel/sdk-remix/jsx` to the `types` list in
`compilerOptions` of `tsconfig.json`:

```json
{
  "compilerOptions": {
    "types": ["node", "remix/assets/types/hmr", "@zitadel/sdk-remix/jsx"]
  }
}
```

The `./jsx` entry is types-only. It declares no values, and it adds the typings of `<zitadel-login>`,
`<zitadel-logout>` and `<zitadel-session>` to JSX.

## Read the session on the server

In an action or a component that receives the router context, read the verified session with `getAuth`. It never makes a network call, because the middleware has already verified the token:

```ts
import { getAuth } from "@zitadel/sdk-remix/server";

const auth = getAuth(context);
if (!auth.isAuthenticated) {
  return new Response(null, { status: 302, headers: { location: "/login" } });
}
```

Read the signed-in user's own data with `getMe`. It resolves to `null` when nobody is signed in, and otherwise to an object with one method per read, such as `profile()`:

```ts
import { getMe } from "@zitadel/sdk-remix/server";

const me = await getMe(context);
const profile = me ? await me.profile() : null;
```

## Read the session in the browser

Import `sessionStore`, `userStore`, `signIn` and `signOut` from `@zitadel/sdk-remix/components`. The stores are shared by the whole page, so every component that reads them gets the same state. Use `signIn()` and `signOut()` as plain functions for your own buttons. The hooks that read the session inside a component take the component handle as their first argument, and they are listed with their return values in the SDK's hooks reference.

## Protected routes

Routes listed in `protectedRoutes` redirect to `loginPath` when no session is present. The redirect carries the requested path in `next`, and the login element returns there after sign-in. If the backend cannot say whether a session is live, the route answers `503` instead of sending a signed-in user to the login page.

