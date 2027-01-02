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

## Supported frameworks

| Framework | How to integrate | Tested |
| --- | --- | --- |
| Express 4 and 5 | `toNodeHandler` and `toNodeMiddleware` of `@zitadel/auth/node` | Yes |
| Plain `node:http` | `toNodeHandler` of `@zitadel/auth/node` | Yes |
| Fastify 5 | `toFastifyHook`, `toFastifyRoutes` and `fastifyContext` of `@zitadel/auth/fastify` | Yes |
| Hono 5 | `context.req.raw` is a web `Request` | Yes |
| H3 2 | `event.req` is a web `Request` | Yes |
| Other servers that give a web `Request` | `auth.routes()` and the guards take it | No |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.
