import { createServer } from "node:http";

import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { toNodeHandler } from "@zitadel/auth/node";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
const routes = auth.routes();
const home = wrap(
  auth.guards.login(),
  async (_request, { session }) => new Response(`Hello ${session?.userId}`),
);

createServer(
  toNodeHandler((request) =>
    new URL(request.url).pathname.startsWith("/auth/") ? routes(request) : home(request),
  ),
).listen(3000);
