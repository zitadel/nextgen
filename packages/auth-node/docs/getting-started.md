# Getting started

## Install

```sh
npm install @zitadel/auth
```

The package needs Node 24 or a runtime with the Fetch API and Web Crypto.

## Configure

The library reads the `ZITADEL_*` variables that `.env.example` lists. `ZITADEL_SECRET` seals the cookies. It has at least 32 characters.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";

export const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
```

The constructor does not call the server. Call `await auth.ready()` to fail at start instead of at the first request.

## Serve the login routes

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { wrap } from "@zitadel/auth/guard";
import { toNodeHandler } from "@zitadel/auth/node";
import { createServer } from "node:http";

const routes = auth.routes();
const home = wrap(auth.guards.login(), async (_request, { session }) => new Response(session?.userId));

createServer(
  toNodeHandler((request) =>
    new URL(request.url).pathname.startsWith("/auth/") ? routes(request) : home(request),
  ),
).listen(3000);
```

On Zitadel v4, access tokens carry the project ID as audience. Set `audiences` of an API to the project ID.
