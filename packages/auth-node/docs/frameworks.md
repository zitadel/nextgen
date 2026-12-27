# Frameworks

The library works with the Fetch `Request` and `Response` types, and `@zitadel/auth/node` adapts it to Node servers. The tests of the library cover the frameworks of this table.

| Framework | How it connects |
| --- | --- |
| Express 4 and 5 | `toNodeHandler` for the routes, `toNodeMiddleware` for guards and sessions |
| H3 2, with its `serve` | pass `event.req` |
| Hono 5, with `@hono/node-server` | pass `context.req.raw` |

Any other server that gives a `Request` and takes a `Response` can use `auth.routes()` and `wrap` in the same way, but the tests do not cover it. A framework that needs more than this gets its own package, `@zitadel/auth-<framework>`.

## Express

Mount the routes of the library before any body parser, because they read the body themselves. `toNodeMiddleware` takes a guard or `auth.middleware()`. It calls `next` when the request can go on, and writes the redirect or the refusal otherwise. `nodeContext` gives the session and the caller.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { nodeContext, toNodeHandler, toNodeMiddleware } from "@zitadel/auth/node";
import express from "express";

declare const auth: ZitadelAuth;

const app = express();
app.use("/auth", toNodeHandler(auth.routes()));
app.get("/orders", toNodeMiddleware(auth.guards.login()), (req, res) => {
  res.send(nodeContext(req)?.session?.userId);
});
app.get("/", toNodeMiddleware(auth.middleware()), (req, res) => {
  res.send(nodeContext(req)?.session?.userId ?? "guest");
});
app.listen(3000);
```

A guard that reads the body, such as a signature check, leaves it as a `Buffer` in `req.body`. The body parsers of Express then do not run for that request.

## H3

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { H3, serve } from "h3";

declare const auth: ZitadelAuth;

const routes = auth.routes();
const orders = wrap(auth.guards.login(), async (_request, { session }) => new Response(session?.userId));

const app = new H3();
app.all("/auth/**", (event) => routes(event.req));
app.get("/orders", (event) => orders(event.req));
serve(app, { port: 3000 });
```

## Hono

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { serve } from "@hono/node-server";
import { Hono } from "hono";

declare const auth: ZitadelAuth;

const routes = auth.routes();
const orders = wrap(auth.guards.login(), async (_request, { session }) => new Response(session?.userId));

const app = new Hono();
app.all("/auth/*", (context) => routes(context.req.raw));
app.get("/orders", (context) => orders(context.req.raw));
serve({ fetch: app.fetch, port: 3000 });
```
