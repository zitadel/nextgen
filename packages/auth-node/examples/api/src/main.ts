import { createServer } from "node:http";

import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { ZitadelAudience, ZitadelResourceUrl, ZitadelRole } from "@zitadel/auth/identifier";
import { toNodeHandler } from "@zitadel/auth/node";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
const audience = process.env.API_AUDIENCE;
const orders = auth.resource(ZitadelResourceUrl.from("http://localhost:3001"), {
  roles: [ZitadelRole.from("admin")],
  ...(audience !== undefined && audience !== "" && { audiences: [ZitadelAudience.from(audience)] }),
});

const listOrders = wrap(orders.guard(), async (_request, { principal }) => {
  return new Response(`Orders of ${principal?.id ?? ""}\n`, {
    headers: { "content-type": "text/plain; charset=utf-8" },
  });
});

function notFound(): Response {
  return new Response("404 page not found\n", {
    status: 404,
    headers: { "content-type": "text/plain; charset=utf-8" },
  });
}

createServer(
  toNodeHandler(async (request) => {
    const { pathname } = new URL(request.url);
    if (pathname === "/.well-known/oauth-protected-resource") {
      return orders.document.toResponse();
    }
    if (pathname === "/orders") {
      return listOrders(request);
    }
    return notFound();
  }),
).listen(3001, "localhost");
